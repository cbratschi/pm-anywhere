package pm

import (
    "bytes"
    "math"
    "time"

    "pmanywhere/internal/hostfile"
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

    delete(drive.handles, handle)

    if drive.OutputClosed != nil && f.mode != openAccessReadOnly && drive.fileSize(f.key) != 0 {
        for alias := range drive.openFiles() {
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
    return m.seekFile(p[0], int64(int32(p[1])), p[2], p[3], false)
}

// seekFile computes a signed displacement without wrapping the absolute
// offset. Only the L interface can report a result wider than a ULONG.
func (m *Machine) seekFile(handle int, offset int64, origin, result int, wide bool) int {
    if m.pipes[handle] != nil {
        return rcInvalidHandle
    }

    if result == nullPointer || origin < seekFromStart || origin > seekFromEnd {
        return rcInvalidParameter
    }

    resultBytes := dwordBytes

    if wide {
        resultBytes += dwordBytes
    }

    if !m.guestBuffer(result, resultBytes, writeAccess) {
        return rcInvalidAddress
    }

    if m.opticalHandle(handle) {
        if offset != int64(int32(offset)) {
            return rcInvalidParameter
        }

        rc := m.seekOptical(params{handle, int(offset), origin, result})

        if wide && rc == rcOK {
            m.words(result + dwordBytes, 0)
        }

        return rc
    }

    drive := m.Drive
    f := drive.handles[handle]

    if f == nil {
        return rcInvalidHandle
    }

    base := int64([...]int{0, f.pos, drive.fileSize(f.key)}[origin])

    if offset < -base {
        return rcNegativeSeek
    }

    if offset > math.MaxInt - base || !wide && offset > dwordMask - base {
        return rcInvalidParameter
    }

    pos := int(base + offset)

    if !hostfile.Native && pos > max(maxFile, drive.scratch) {
        return rcInvalidParameter
    }

    f.pos = pos

    if wide {
        m.words(result, pos, pos >> dwordBits)
    } else {
        m.words(result, pos)
    }

    return rcOK
}

// transferBuffer bounds host memory used by each native file transfer,
// independently of the ULONG byte count requested by the guest.
func (d *Drive) transferBuffer(size int) []byte {
    const transferBytes = 64 << 10 // One OS/2 segment per disk operation.

    if d.transfer == nil {
        d.transfer = make([]byte, transferBytes)
    }

    return d.transfer[:min(size, len(d.transfer))]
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

    if f.mode == openAccessWriteOnly {
        return rcAccessDenied
    }

    n := min(p[2], max(0, drive.fileSize(f.key) - f.pos))

    if n < 0 || !m.guestBuffer(p[3], dwordBytes, writeAccess) ||
        n > 0 && !m.guestBuffer(p[1], n, writeAccess) {
        return rcInvalidAddress
    }

    if n > 0 {
        if file := drive.large[f.key]; file != nil {
            for done := 0; done < n; {
                chunk := drive.transferBuffer(n - done)

                if _, err := file.stream.ReadAt(chunk, int64(f.pos + done)); err != nil {
                    f.pos += done

                    m.words(p[3], done)

                    return rcReadFault
                }

                m.write(p[1] + done, chunk)

                done += len(chunk)
            }
        } else {
            m.write(p[1], drive.fileData(f.key)[f.pos:f.pos + n])
        }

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

    if count < 0 || count > math.MaxInt - f.pos || !hostfile.Native && count > maxFile {
        return rcDiskFull
    }

    if !m.guestBuffer(actual, dwordBytes, writeAccess) ||
        count > 0 && !m.guestBuffer(buffer, count, readAccess) {
        return rcInvalidAddress
    }

    previous := drive.fileSize(f.key)
    size := max(previous, f.pos + count)

    if code := drive.resize(f.key, size); code != rcOK {
        return code
    }

    written, code := m.transferWrite(f, buffer, count)

    if code != rcOK && size > previous {
        //a short host write must not expose an unwritten sparse suffix
        drive.resize(f.key, max(previous, f.pos + written))
    }

    f.pos += written

    m.words(actual, written)

    if f.pos > previous && written > 0 && m.outputWait > 0 {
        m.extendOutputDeadline(time.Now())
    }

    if written > 0 || drive.fileSize(f.key) != previous {
        drive.touchFile(f.key, true)
    }

    return code
}

// transferWrite copies guest bytes into a prepared extent. Verify against
// the actual file before writing a count that may alias the source buffer.
func (m *Machine) transferWrite(f *file, buffer, count int) (int, int) {
    drive := m.Drive

    if count == 0 {
        return 0, rcOK
    }

    file := drive.large[f.key]

    if file == nil {
        data := drive.files[f.key][f.pos : f.pos + count]

        uc(memRead(m.handle, uint64(buffer), &data[0], uintptr(count)))

        if m.process.verifyWrites && !m.verifyFileWrite(buffer, data) {
            return 0, rcWriteFault
        }

        return count, rcOK
    }

    for done := 0; done < count; {
        chunk := drive.transferBuffer(count - done)
        pos := int64(f.pos + done)

        uc(memRead(m.handle, uint64(buffer + done), &chunk[0], uintptr(len(chunk))))

        written, err := file.stream.WriteAt(chunk, pos)

        if err != nil {
            return done + written, rcDiskFull
        }

        if m.process.verifyWrites {
            if _, err := file.stream.ReadAt(chunk, pos); err != nil || !m.verifyFileWrite(buffer + done, chunk) {
                return done, rcWriteFault
            }
        }

        done += written
    }

    return count, rcOK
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

    previous := drive.fileSize(f.key)

    if code := drive.resize(f.key, p[1]); code != rcOK {
        return code
    }

    if p[1] != previous {
        drive.touchFile(f.key, true)
    }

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

// fileArgument joins two OS/2 stack words without sign-extending the low
// ULONG. LONGLONG displacements use the sign bit of the upper word.
func fileArgument(low, high int) int64 {
    return int64(int32(high)) << dwordBits | int64(uint32(low))
}

// dosOpenL validates the signed initial file size and decodes the remaining
// arguments at their offsets following the two-word LONGLONG.
func (m *Machine) dosOpenL(p params) int {
    size := fileArgument(p[3], p[4])

    if size < 0 || size > math.MaxInt || !hostfile.Native && int(size) > max(maxFile, m.Drive.scratch) {
        return rcDiskFull
    }

    return m.dosOpen(params{p[0], p[1], p[2], int(size), p[5], p[6], p[7], p[8]})
}

// dosSetFilePtrL accepts signed 64-bit offsets and returns both result words.
func (m *Machine) dosSetFilePtrL(p params) int {
    return m.seekFile(p[0], fileArgument(p[1], p[2]), p[3], p[4], true)
}

// dosSetFileSizeL preserves the complete nonnegative LONGLONG byte count.
func (m *Machine) dosSetFileSizeL(p params) int {
    size := fileArgument(p[1], p[2])

    if size < 0 || size > math.MaxInt {
        return rcDiskFull
    }

    return m.dosSetFileSize(params{p[0], int(size)})
}

// dosSetFileLocksL applies guest byte-range locks to the selected file.
func (m *Machine) dosSetFileLocksL(p params) int {
    return m.setFileLocks(p)
}
