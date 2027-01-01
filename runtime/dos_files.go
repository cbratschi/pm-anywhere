package pm

import "strings"

// dosEnumAttribute enumerates packed extended attributes from the private file table.
func (m *Machine) dosEnumAttribute(p params) int {
    return m.enumAttributes(p)
}

// dosResetBuffer waits for a pipe peer to read previously written bytes.
// Ordinary files are coherent immediately on the in-memory drive.
func (m *Machine) dosResetBuffer(p params) int {
    const allFiles = 0xffffffff // Flush all open files for this process.

    if result, retry := m.resumePipeControl(pipeFlush); retry {
        return result
    }

    if s := m.pipes[p[0]]; s != nil && s.named != nil {
        if peer := s.named.peer; peer != nil && len(peer.data) != 0 {
            return m.blockPipe(pipeRequest{operation: pipeFlush, endpoint: s, handle: p[0]})
        }

        return rcOK
    }

    //virtual files are immediately coherent within the sandbox
    if p[0] != allFiles && p[0] >= firstFileHandle && m.Drive.handles[p[0]] == nil {
        return rcInvalidHandle
    }

    return rcOK
}

// dosSearchPath searches virtual guest paths for a file.
func (m *Machine) dosSearchPath(p params) int {
    return m.searchPath(p)
}

// dosSetFileInfo updates metadata only through a writable open handle.
func (m *Machine) dosSetFileInfo(p params) int {
    f := m.Drive.handles[p[0]]

    if f == nil {
        return rcInvalidHandle
    }

    if f.mode & openAccessMask == openAccessReadOnly {
        return rcAccessDenied
    }

    return m.setFileInfo(f.key, p)
}

// dosSetPathInfo resolves a guest path and updates its metadata.
func (m *Machine) dosSetPathInfo(p params) int {
    name := m.pathText(p[0])

    if diskettePath(name) {
        return rcNotReady
    }

    return m.setFileInfo(m.Drive.resolve(name), p)
}

// dosQueryFileInfo checks the requested status level and returns open file metadata.
func (m *Machine) dosQueryFileInfo(p params) int {
    f := m.Drive.handles[p[0]]

    if f == nil {
        return rcInvalidHandle
    }

    if p[1] != filQueryEAsFromList && fileStatusSize(p[1]) == 0 {
        return rcInvalidLevel
    }

    return m.fileInfo(f.key, p)
}

// dosQueryPathInfo reads file status by virtual path.
func (m *Machine) dosQueryPathInfo(p params) int {
    return m.pathInfo(p)
}

// dosFindFirst starts a directory search and writes its first results.
func (m *Machine) dosFindFirst(p params) int {
    return m.findFirst(p)
}

// dosFindNext continues a directory search in the caller's buffer.
func (m *Machine) dosFindNext(p params) int {
    return m.findNext(p[0], p[1], p[2], p[3])
}

// dosFindClose releases the private search handle.
func (m *Machine) dosFindClose(p params) int {
    if m.searches[p[0]] == nil {
        return rcInvalidHandle
    }

    delete(m.searches, p[0])

    return rcOK
}

// dosSetRelMaxFH adjusts the advertised file limit and reports the applied delta.
func (m *Machine) dosSetRelMaxFH(p params) int {
    delta := int(int32(m.word(p[0])))
    limit := min(maxOpenFiles, max(firstFileHandle, m.fileLimit + delta))

    m.words(p[0], limit - m.fileLimit)
    m.words(p[1], limit)

    m.fileLimit = limit

    return rcOK
}

// dosQueryFHState reports the virtual read and write mode for a valid handle.
// Driver and named pipe handles preserve access from the original open.
func (m *Machine) dosQueryFHState(p params) int {
    state, valid := m.fileState(p[0])

    if !valid {
        return rcInvalidHandle
    }

    if !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    m.words(p[1], m.handleMode(p[0], state))

    return rcOK
}

// dosQueryHType distinguishes local devices, pipes and regular files.
func (m *Machine) dosQueryHType(p params) int {
    const (
        diskFile           = 0      // HANDTYPE_FILE
        characterDevice    = 1      // HANDTYPE_DEVICE
        pipeHandle         = 2      // HANDTYPE_PIPE
        characterAttribute = 0x8000 // Character device bit in the driver attribute word.
        noDeviceAttributes = 0      // Regular file, no device-driver flags.
    )

    if configHandleNumber(p[0]) {
        if _, ok := m.services.configFiles[p[0]]; !ok {
            return rcInvalidHandle
        }

        if !m.guestBuffer(p[1], dwordBytes, writeAccess) || !m.guestBuffer(p[2], dwordBytes, writeAccess) {
            return rcInvalidAddress
        }

        m.words(p[1], characterDevice)
        m.words(p[2], characterAttribute)

        return rcOK
    }

    if s, exists := m.pipes[p[0]]; exists && s == nil {
        return rcInvalidHandle
    } else if s != nil && s.name != "" {
        if !m.guestBuffer(p[1], dwordBytes, writeAccess) || !m.guestBuffer(p[2], dwordBytes, writeAccess) {
            return rcInvalidAddress
        }

        m.words(p[1], pipeHandle)
        m.words(p[2], noDeviceAttributes)

        return rcOK
    }

    if m.term != nil && p[0] < firstFileHandle && m.Drive.handles[p[0]] == nil {
        const (
            consoleInput  = 0x01 // Device supports standard input.
            consoleOutput = 0x02 // Device supports standard output.
        )

        m.words(p[1], characterDevice)
        m.words(p[2], characterAttribute | consoleInput | consoleOutput)

        return rcOK
    }

    if p[0] >= firstFileHandle && m.Drive.handles[p[0]] == nil && !m.opticalHandle(p[0]) {
        return rcInvalidHandle
    }

    m.words(p[1], diskFile)
    m.words(p[2], noDeviceAttributes)

    return rcOK
}

// dosCopy copies a guest path according to the requested overwrite policy.
func (m *Machine) dosCopy(p params) int {
    return m.Drive.copyPath(m.pathText(p[0]), m.pathText(p[1]), p[2])
}

// dosCreateDir creates a directory and parses optional guest attributes.
func (m *Machine) dosCreateDir(p params) int {
    return m.createDirectory(m.pathText(p[0]), p[1])
}

// dosDeleteDir removes an eligible empty directory.
func (m *Machine) dosDeleteDir(p params) int {
    return m.Drive.removeDirectory(m.pathText(p[0]))
}

// dosDelete removes a closed file from the writable guest drive.
func (m *Machine) dosDelete(p params) int {
    return m.Drive.changeFile(m.pathText(p[0]), "", false)
}

// dosForceDelete applies the same sandbox restrictions as DosDelete.
func (m *Machine) dosForceDelete(p params) int {
    return m.dosDelete(p)
}

// dosMove renames a closed virtual file.
func (m *Machine) dosMove(p params) int {
    return m.Drive.changeFile(m.pathText(p[0]), m.pathText(p[1]), true)
}

// dosSetDefaultDisk selects a mounted guest drive for relative paths.
func (m *Machine) dosSetDefaultDisk(p params) int {
    if disketteNumber(p[0]) {
        return rcNotReady
    }

    letter := m.Drive.disk(p[0])

    if p[0] == currentDisk || letter == unmountedDrive {
        return rcInvalidDrive
    }

    m.Drive.current = letter

    return rcOK
}

// dosSetCurrentDir updates the working directory of a single guest drive.
func (m *Machine) dosSetCurrentDir(p params) int {
    name := m.pathText(p[0])

    if diskettePath(name) {
        return rcNotReady
    }

    dir := m.Drive.resolve(name)

    if name == ".." {
        //navigate one virtual parent without allowing traversal in host imports
        dir = parentDir(m.Drive.resolve("."))
    }

    if !m.Drive.dirs[dir] {
        return rcPathNotFound
    }

    m.Drive.cwd[dir[0]] = strings.ReplaceAll(dir[len("C:\\"):], "\\", "/")

    return rcOK
}

// dosQueryCurrentDisk returns the one-based current drive and the logical
// drive bitmap. Installed diskette drives are visible even without media.
func (m *Machine) dosQueryCurrentDisk(p params) int {
    m.words(p[0], int(m.Drive.current - 'A') + 1)
    m.words(p[1], m.Drive.mask | disketteMask)

    return rcOK
}

// dosQueryCurrentDir writes the directory relative to a drive root or reports the
// required byte count.
func (m *Machine) dosQueryCurrentDir(p params) int {
    if disketteNumber(p[0]) {
        return rcNotReady
    }

    letter := m.Drive.disk(p[0])

    if letter == unmountedDrive {
        return rcInvalidDrive
    }

    dir := strings.ReplaceAll(m.Drive.cwd[letter], "/", "\\")
    size, rc := m.writePath(p[1], m.word(p[2]), dir)

    switch rc {
        case rcBufferOverflow:
            m.words(p[2], size + singleUnit)

        case rcOK:
            m.words(p[2], size)
    }

    return rc
}

// dosSetMaxFH adjusts the process handle range up to the virtual file quota.
func (m *Machine) dosSetMaxFH(p params) int {
    m.fileLimit = min(maxOpenFiles, max(firstFileHandle, p[0]))

    return rcOK
}

// dosQueryFSInfo writes allocation details or the private volume label for the
// selected drive.
func (m *Machine) dosQueryFSInfo(p params) int {
    const (
        allocationLevel = 1              // FSIL_ALLOC
        volumeLevel     = 2              // FSIL_VOLSER
        sectorOffset    = 4 * dwordBytes // FSALLOCATE.cbSector
        allocationBytes = sectorOffset + wordBytes
        volumeBytes     = 16 // Minimum FSINFO buffer for the virtual label.
        fileSystemID    = 0  // No real disk identifier is exposed.
        opticalUnit     = 1  // One sector per read-only allocation unit.
    )

    if p[0] == opticalDisk && m.media != nil && m.media.optical &&
        p[1] == allocationLevel && p[3] >= allocationBytes {
        m.words(p[2], fileSystemID, opticalUnit, cdSectors, 0)
        m.putShort(p[2] + sectorOffset, cdSectorBytes)

        return rcOK
    }

    if disketteNumber(p[0]) {
        return rcNotReady
    }

    drive := m.Drive.disk(p[0])

    if drive == unmountedDrive {
        return rcInvalidDrive
    }

    switch {
        case p[1] == allocationLevel && p[3] >= allocationBytes:
            space, err := m.Drive.volumeSpace(drive)

            if err != nil {
                return rcNotReady
            }

            //FSALLOCATE has two ULONG unit counts, even on large host volumes
            unit := m.Drive.allocationUnit()

            for space.Total / unit > dwordMask {
                unit *= 2
            }

            m.words(p[2], fileSystemID, unit / sectorBytes, space.Total / unit, space.Free / unit)
            m.putShort(p[2] + sectorOffset, sectorBytes)

        case p[1] == volumeLevel && p[3] >= volumeBytes:
            root := string(drive) + ":\\"

            m.words(p[2], m.Drive.metadata[root].created)
            m.write(p[2] + dwordBytes, []byte("\x08PMANYWRE\x00"))

        default:
            return rcInvalidLevel
    }

    return rcOK
}

// dosQueryFSAttach writes a packed local attachment record for a drive root.
func (m *Machine) dosQueryFSAttach(p params) int {
    const (
        localDrive = 3 // FSAT_LOCALDRV
        driveBytes = 2 // Letter followed by a colon.
        noFSAData  = 0 // No filesystem-specific attachment data follows the names.
    )

    name := m.pathText(p[0])

    if diskettePath(name) {
        return rcNotReady
    }

    //a drive attachment describes the volume even with a non-root current directory
    if len(name) == driveBytes && name[driveBytes - 1] == ':' {
        name += "\\"
    }

    root := m.Drive.resolve(name)

    if len(root) != driveBytes + 1 {
        return rcInvalidDrive
    }

    //FSQBUFFER2 stores four USHORTs, then terminated device and driver names
    driver := m.Drive.filesystem
    record := le.AppendUint16(nil, localDrive)
    record = le.AppendUint16(record, driveBytes)
    record = le.AppendUint16(record, uint16(len(driver)))
    record = le.AppendUint16(record, noFSAData)
    record = append(record, root[0], ':', stringTerminator)
    record = append(record, driver...)
    record = append(record, stringTerminator)

    if m.word(p[4]) < len(record) {
        return rcBufferOverflow
    }

    m.write(p[3], record)
    m.words(p[4], len(record))

    return rcOK
}
