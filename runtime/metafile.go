package pm

// maxMetafiles limits the number of guest handles sharing immutable
// PM metafile data. No host GPI or metafile player runs.
const maxMetafiles = 256

// gpiLoadMetaFile loads a bounded immutable copy of an existing virtual file.
func (m *Machine) gpiLoadMetaFile(p params) int {
    key := m.Drive.resolve(m.text(p[1]))
    data := m.Drive.files[key]

    if !m.canStoreMetafile(len(data)) {
        return nullHandle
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

    for _, file := range files {
        size += len(file)

        if size > maxFile {
            return false
        }
    }

    return true
}

// gpiCopyMetaFile gives an existing PM metafile another handle without duplicating
// its bytes.
func (m *Machine) gpiCopyMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    if data == nil || len(files) >= maxMetafiles {
        return nullHandle
    }

    return m.storeMetafile(data)
}

// gpiSaveMetaFile writes the exact original bytes to an eligible virtual path.
func (m *Machine) gpiSaveMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    key := m.Drive.resolve(m.text(p[1]))

    if data == nil || key == "" || key[0] != 'C' || !m.Drive.dirs[parentDir(key)] {
        return pmFalse
    }

    if _, err := m.Drive.Put(key, data); err != nil {
        return pmFalse
    }

    return pmTrue
}

// gpiDeleteMetaFile releases one handle while keeping other copies alive.
func (m *Machine) gpiDeleteMetaFile(p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    if data == nil {
        return pmFalse
    }

    delete(files, p[0])

    return pmTrue
}

// storeMetafile assigns a guest handle to immutable, already validated bytes.
func (m *Machine) storeMetafile(data []byte) int {
    if m.services.metafiles == nil {
        m.services.metafiles = make(map[int][]byte)
    }

    handle := m.next()
    m.services.metafiles[handle] = data

    return handle
}
