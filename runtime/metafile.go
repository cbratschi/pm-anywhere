package pm

// metafileAPI preserves an existing PM metafile byte-for-byte between
// virtual files. Copies share immutable storage. No host GPI or player runs.
func (m *Machine) metafileAPI(api string, p params) int {
    files := m.services.metafiles
    data := files[p[0]]

    switch api {
        case "GpiLoadMetaFile":
            key := m.Drive.resolve(m.text(p[1]))
            data = m.Drive.files[key]

            if len(data) == 0 || len(data) > maxFile || len(files) >= 256 {
                return 0
            }

            total := len(data)

            for _, other := range files {
                total += len(other)
            }

            if total > maxFile {
                return 0
            }

            data = append([]byte(nil), data...)

        case "GpiCopyMetaFile":
            if data == nil || len(files) >= 256 {
                return 0
            }

        case "GpiSaveMetaFile":
            key := m.Drive.resolve(m.text(p[1]))

            if data == nil || key == "" || key[0] != 'C' || !m.Drive.dirs[parentDir(key)] {
                return 0
            }

            if _, err := m.Drive.Put(key, data); err != nil {
                return 0
            }

            return 1

        case "GpiDeleteMetaFile":
            if data == nil {
                return 0
            }

            delete(files, p[0])

            return 1
    }

    if files == nil {
        files = make(map[int][]byte)
        m.services.metafiles = files
    }

    handle := m.next()
    files[handle] = data

    return handle
}

// maxMetafiles limits the number of guest handles sharing immutable
// PM metafile data. No host GPI or metafile player runs.
const maxMetafiles = 256

// gpiLoadMetaFile loads a bounded immutable copy of an existing virtual file.
func (m *Machine) gpiLoadMetaFile(p params) int {
    files := m.services.metafiles
    key := m.Drive.resolve(m.text(p[1]))
    data := m.Drive.files[key]

    if len(data) == 0 || len(data) > maxFile || len(files) >= maxMetafiles {
        return nullHandle
    }

    total := len(data)

    for _, other := range files {
        total += len(other)
    }

    if total > maxFile {
        return nullHandle
    }

    data = append([]byte(nil), data...)

    return m.storeMetafile(data)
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
