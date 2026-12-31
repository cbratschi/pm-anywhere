package pm

import (
    "bytes"
    "time"
)

// dosClose releases a stream, disc or file, notifying the session when an output file
// is ready.
func (m *Machine) dosClose(p params) int {
    handle := p[0]

    delete(m.process.fileModes, handle)

    if _, ok := m.services.configFiles[handle]; ok {
        delete(m.services.configFiles, handle)

        //the caller may close TESTCFG$ before searching the returned ROM bytes
        if scan := &m.services.adapterScan; scan.handle == handle && scan.call + 1 == m.Calls {
            scan.call = m.Calls
            scan.handle = nullHandle
        }

        return rcOK
    }

    if stream, ok := m.pipes[handle]; ok {
        m.closePipe(handle, stream)

        return rcOK
    }

    if m.opticalHandle(handle) {
        return m.closeOptical(handle)
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    buf := drive.files[f.key]

    delete(drive.handles, handle)

    if drive.OutputClosed != nil && f.mode != openAccessReadOnly && len(buf) != 0 {
        for _, alias := range drive.handles {
            if alias == f {
                return rcOK
            }
        }

        drive.OutputClosed(f.key)
    }

    return rcOK
}

// dosSetFilePtr validates a signed displacement and reports the resulting absolute
// file offset.
func (m *Machine) dosSetFilePtr(p params) int {
    handle := p[0]

    if m.pipes[handle] != nil {
        return rcInvalidHandle
    }

    if m.opticalHandle(handle) {
        return m.seekOptical(p)
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    buf := drive.files[f.key]

    offset, origin := int(int32(p[1])), p[2]

    if origin > seekFromEnd {
        return rcInvalidParameter
    }

    pos := [...]int{0, f.pos, len(buf)}[origin] + offset

    if pos < 0 || pos > max(maxFile, drive.scratch) {
        return rcInvalidParameter
    }

    f.pos = pos

    m.words(p[3], pos)

    return rcOK
}

// dosRead consumes a stream or reads up to the available bytes in a guest file or
// disc.
func (m *Machine) dosRead(p params) int {
    handle := p[0]

    if r := m.mainPipe; r != nil && r.operation == pipeRead && m.atMainRoot() {
        if code, done := m.interruptedPipeTransfer(r); done {
            return code
        }
    }

    if stream, exists := m.pipes[handle]; exists {
        if stream == nil {
            return rcInvalidHandle
        }

        if stream.named != nil {
            return m.readNamedPipe(stream, p)
        }

        count := m.copyPipeData(stream, p)
        stream.data = stream.data[count:]

        return rcOK
    }

    if m.opticalHandle(handle) {
        return m.readOptical(p)
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    buf := drive.files[f.key]

    if f.mode == openAccessWriteOnly {
        return rcAccessDenied
    }

    n := min(p[2], max(0, len(buf) - f.pos))

    if n > 0 {
        m.write(p[1], buf[f.pos:f.pos + n])
        drive.touchFile(f.key, false)

        if m.readAllowance > 0 {
            m.useAllowance(time.Now(), &m.readAllowance)
        }
    }

    f.pos += n

    m.words(p[3], n)

    return rcOK
}

// writeConsole sends a DosWrite request on the original or a saved standard
// output handle to the active VIO screen or redirected console transcript.
func (m *Machine) writeConsole(p params) int {
    data := m.read(p[1], p[2])

    if m.term != nil {
        m.videoTTY(data)
    } else {
        m.output(data)
    }

    m.words(p[3], len(data))

    return rcOK
}

// dosSetVerify changes the calling process's disk write verification mode.
// An invalid BOOL leaves the previous setting in force.
func (m *Machine) dosSetVerify(p params) int {
    if p[0] != pmFalse && p[0] != pmTrue {
        return rcInvalidVerifySwitch
    }

    m.process.verifyWrites = p[0] == pmTrue

    return rcOK
}

// dosQueryVerify stores the process's current verification mode as a flat BOOL.
func (m *Machine) dosQueryVerify(p params) int {
    if !m.guestBuffer(p[0], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    m.words(p[0], guestBool(m.process.verifyWrites))

    return rcOK
}

// verifyFileWrite compares a virtual file extent with its guest input before
// DosWrite stores the transferred count, which may alias the input buffer.
// Use a fixed scratch page even for large sequential writes.
func (m *Machine) verifyFileWrite(address int, stored []byte) bool {
    var scratch [page]byte

    for len(stored) != 0 {
        size := min(len(stored), len(scratch))

        uc(memRead(m.handle, uint64(address), &scratch[0], uintptr(size)))

        if !bytes.Equal(stored[:size], scratch[:size]) {
            return false
        }

        address += size
        stored = stored[size:]
    }

    return true
}

// dosWrite writes bytes to an open guest stream or file, extending the deadline only
// for growing output.
func (m *Machine) dosWrite(p params) int {
    handle := p[0]

    if r := m.mainPipe; r != nil && r.operation == pipeWrite && m.atMainRoot() {
        if code, done := m.interruptedPipeTransfer(r); done {
            return code
        }
    }

    if stream, exists := m.pipes[handle]; exists {
        if stream == nil {
            return rcInvalidHandle
        }

        if stream.named != nil {
            return m.writeNamedPipe(stream, p)
        }

        if stream.name == "" {
            return m.writeConsole(p)
        }

        return m.writePipe(stream, p)
    }

    if m.opticalHandle(handle) {
        return m.rejectOpticalWrite(handle)
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil && (handle == stdoutHandle || handle == stderrHandle) {
        return m.writeConsole(p)
    }

    buffer, count, actual := p[1], p[2], p[3]

    if f == nil {
        return rcInvalidHandle
    }

    if f.mode == openAccessReadOnly {
        return rcAccessDenied
    }

    if count < 0 || count > maxFile || count > max(maxFile, drive.scratch) - f.pos {
        return rcDiskFull
    }

    previous := len(drive.files[f.key])
    data, code := drive.resizedFile(f, max(previous, f.pos + count))

    if code != rcOK {
        return code
    }

    if count > 0 {
        uc(memRead(m.handle, uint64(buffer), &data[f.pos], uintptr(count)))
    }

    drive.files[f.key] = data

    if m.process.verifyWrites && !m.verifyFileWrite(buffer, drive.files[f.key][f.pos:f.pos + count]) {
        const noBytesWritten = 0 // No bytes could be confirmed.

        m.words(actual, noBytesWritten)

        return rcWriteFault
    }

    f.pos += count

    m.words(actual, count)

    if len(data) > previous && count > 0 && m.outputWait > 0 {
        m.extendOutputDeadline(time.Now())
    }

    if count > 0 || len(data) != previous {
        drive.touchFile(f.key, true)
    }

    return rcOK
}

// dosSetFileSize grows or truncates an open regular file within the virtual drive
// quota.
func (m *Machine) dosSetFileSize(p params) int {
    handle := p[0]

    if m.pipes[handle] != nil {
        return rcInvalidHandle
    }

    if m.opticalHandle(handle) {
        return m.rejectOpticalWrite(handle)
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    if f.mode == openAccessReadOnly {
        return rcAccessDenied
    }

    data, code := drive.resizedFile(f, p[1])

    if code != rcOK {
        return code
    }

    if len(data) != len(drive.files[f.key]) {
        drive.touchFile(f.key, true)
    }

    drive.files[f.key] = data

    return rcOK
}

// dosOpen opens a virtual device, named pipe or regular file and writes the handle
// and open action.
func (m *Machine) dosOpen(p params) int {
    name := m.pathText(p[0])

    if device := configDeviceName(name); device != "" {
        return m.openConfigDevice(device, p)
    }

    if handle := m.openDevice(name, p[6]); handle != nullHandle {
        m.words(p[1], handle)
        m.words(p[2], fileExisted)

        return rcOK
    }

    if pipeName, named := localPipeName(name); named {
        return m.openNamedPipe(pipeName, p)
    }

    return m.openRegularFile(name, p)
}

// dosOpenL validates the 64-bit size before passing a bounded request to DosOpen.
func (m *Machine) dosOpenL(p params) int {
    //the sandbox cannot allocate files beyond its per-file quota
    if p[4] != 0 || p[3] > max(maxFile, m.Drive.scratch) {
        return rcDiskFull
    }

    //discard the checked high size word and retain the four trailing arguments
    return m.dosOpen(params{p[0], p[1], p[2], p[3], p[5], p[6], p[7], p[8]})
}

// dosSetFilePtrL accepts sign-extended offsets and clears the upper result word on
// success.
func (m *Machine) dosSetFilePtrL(p params) int {
    //the high word must be a sign extension in the bounded drive
    if int32(p[2]) != int32(p[1]) >> (dwordBits - 1) || p[4] == nullPointer {
        return rcInvalidParameter
    }

    rc := m.dosSetFilePtr(params{p[0], p[1], p[3], p[4]})

    if rc == rcOK {
        m.words(p[4] + dwordBytes, 0)
    }

    return rc
}

// dosSetFileSizeL rejects lengths that cannot fit the private drive.
func (m *Machine) dosSetFileSizeL(p params) int {
    if p[2] != 0 {
        return rcDiskFull
    }

    return m.dosSetFileSize(params{p[0], p[1]})
}

// dosSetFileLocksL applies guest byte-range locks to the selected file.
func (m *Machine) dosSetFileLocksL(p params) int {
    return m.setFileLocks(p)
}
