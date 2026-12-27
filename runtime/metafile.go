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
