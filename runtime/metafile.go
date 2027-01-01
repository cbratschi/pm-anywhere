package pm

import "slices"

// maxMetafiles limits the number of guest handles sharing copy-on-write
// PM metafile data. The virtual file quota also bounds the distinct bytes.
const maxMetafiles = 256

// gpiLoadMetaFile loads a bounded private copy of an existing virtual file.
func (m *Machine) gpiLoadMetaFile(p params) int {
    key := m.Drive.resolve(m.pathText(p[1]))
    data, found := m.Drive.files[key]

    if !found {
        return m.pmFailure(pmerrDosOpenFailure)
    }

    if m.Drive.fileSize(key) == 0 {
        return m.pmFailure(pmerrDosReadFailure)
    }

    if len(m.services.metafiles) >= maxMetafiles {
        return m.pmFailure(pmerrTooManyMetafiles)
    }

    if !m.canStoreMetafile(m.Drive.fileSize(key)) {
        return m.pmFailure(pmerrHeapExhausted)
    }

    return m.storeMetafile(append([]byte(nil), data...))
}

// canStoreMetafile applies the same guest byte and handle limits to loaded
// files and to new pictures returned by DevCloseDC.
func (m *Machine) canStoreMetafile(size int) bool {
    files := m.services.metafiles

    if size <= 0 || size > maxFile || len(files) >= maxMetafiles {
        return false
    }

    return m.metafileFits(nullHandle, size)
}

// metafileFits charges each shared allocation once. Omit the handle being
// replaced so an in-place edit can use the full quota without double counting.
func (m *Machine) metafileFits(replaced, size int) bool {
    seen := make(map[*byte]bool)

    for h, file := range m.services.metafiles {
        if h == replaced || len(file) == 0 || seen[&file[0]] {
            continue
        }

        if len(file) > maxFile - size {
            return false
        }

        seen[&file[0]] = true
        size += len(file)
    }

    return true
}

// gpiCopyMetaFile shares a file's bytes until either handle is edited.
func (m *Machine) gpiCopyMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    if len(data) == 0 {
        return m.pmFailure(pmerrInvHMF)
    }

    if len(files) >= maxMetafiles {
        return m.pmFailure(pmerrTooManyMetafiles)
    }

    return m.storeMetafile(data)
}

// gpiQueryMetaFileLength returns the byte count or GPI_ALTERROR for a stale HMF.
func (m *Machine) gpiQueryMetaFileLength(p params) int {
    data := m.services.metafiles[p[0]]

    if len(data) == 0 {
        m.pmFailure(pmerrInvHMF)

        return gpiAltError
    }

    return len(data)
}

// gpiQueryMetaFileBits copies an exact slice into the caller's PBYTE buffer.
func (m *Machine) gpiQueryMetaFileBits(p params) int {
    return m.metafileTransfer(p, false)
}

// gpiSetMetaFileBits overwrites or extends the addressed file without truncation.
func (m *Machine) gpiSetMetaFileBits(p params) int {
    return m.metafileTransfer(p, true)
}

// metafileTransfer validates both signed LONGs before adding them. The
// transfer never borrows guest memory, even when updating a shared file.
func (m *Machine) metafileTransfer(p params, set bool) int {
    h, offset, length, buffer := p[0], int(int32(p[1])), int(int32(p[2])), p[3]
    data := m.services.metafiles[h]

    if len(data) == 0 {
        return m.pmFailure(pmerrInvHMF)
    }

    limit := len(data)

    if set {
        limit = maxFile
    }

    if offset < 0 || offset > limit {
        return m.pmFailure(pmerrInvMetafileOffset)
    }

    if length < 0 || length > limit - offset {
        return m.pmFailure(pmerrInvMetafileLength)
    }

    if length == 0 {
        return pmTrue
    }

    access := writeAccess

    if set {
        access = readAccess
    }

    if !m.guestBuffer(buffer, length, access) {
        return m.pmFailure(pmerrParameterRange)
    }

    if !set {
        if memWrite(m.handle, uint64(buffer), &data[offset], uintptr(length)) != ucSuccess {
            return m.pmFailure(pmerrParameterRange)
        }

        return pmTrue
    }

    size := max(len(data), offset + length)

    if !m.metafileFits(h, size) {
        return m.pmFailure(pmerrHeapExhausted)
    }

    input := make([]byte, length)

    if memRead(m.handle, uint64(buffer), &input[0], uintptr(length)) != ucSuccess {
        return m.pmFailure(pmerrParameterRange)
    }

    for other, file := range m.services.metafiles {
        if other != h && len(file) != 0 && &file[0] == &data[0] {
            private := make([]byte, size)

            copy(private, data)

            data = private

            break
        }
    }

    if size > len(data) {
        old := len(data)
        data = slices.Grow(data, size - old)[:size]

        clear(data[old:])
    }

    copy(data[offset:], input)

    m.services.metafiles[h] = data

    return pmTrue
}

// gpiSaveMetaFile creates a new virtual file. The memory metafile is
// consumed only after a successful save. Other copies stay independent.
func (m *Machine) gpiSaveMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    if data == nil {
        return m.pmFailure(pmerrInvHMF)
    }

    key := m.Drive.resolve(m.pathText(p[1]))
    _, exists := m.Drive.files[key]

    if exists || !m.Drive.writablePath(key) || m.Drive.dirs[key] || !m.Drive.dirs[parentDir(key)] {
        return m.pmFailure(pmerrDosOpenFailure)
    }

    if !m.Drive.fits(key, len(data)) {
        return m.pmFailure(pmerrInsufficientDisk)
    }

    if _, err := m.Drive.Put(key, data); err != nil {
        return m.pmFailure(pmerrDosOpenFailure)
    }

    delete(files, p[0])

    return pmTrue
}

// gpiDeleteMetaFile releases one handle while keeping other copies alive.
func (m *Machine) gpiDeleteMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    if data == nil {
        return m.pmFailure(pmerrInvHMF)
    }

    delete(files, p[0])

    return pmTrue
}

// storeMetafile assigns a guest handle to nonempty, quota-checked bytes.
func (m *Machine) storeMetafile(data []byte) int {
    if m.services.metafiles == nil {
        m.services.metafiles = make(map[int][]byte)
    }

    handle := m.next()
    m.services.metafiles[handle] = data

    return handle
}
