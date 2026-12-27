package pm

import (
    "bytes"
    "image"
    "slices"

    "golang.org/x/image/draw"
)

// fileIconAPI decodes an OS/2 icon file, an LX resource or the object's
// private ICONFILE setting. The guest can free the pointer after painting.
func (m *Machine) fileIconAPI(api string, p params) int {
    icons := m.services.fileIcons

    if api == "WinFreeFileIcon" {
        if icons[p[0]] == nil {
            return 0
        }

        delete(icons, p[0])

        return 1
    }

    if len(icons) >= 256 {
        return 0
    }

    key := m.Drive.resolve(m.text(p[0]))

    if !m.objectExists(key) {
        return 0
    }

    for _, obj := range m.workplace {
        if obj.path == key && obj.properties["ICONFILE"] != "" {
            key = m.Drive.resolve(obj.properties["ICONFILE"])

            break
        }
    }

    art := m.loadIconFile(key)

    if art == nil {
        return 0
    }

    if icons == nil {
        icons = make(map[int]*image.RGBA)
        m.services.fileIcons = icons
    }

    handle := fileIconBase + m.next()
    icons[handle] = art

    return handle
}

// winFreeFileIcon releases a previously loaded private file icon.
func (m *Machine) winFreeFileIcon(p params) int {
    icons := m.services.fileIcons

    if icons[p[0]] == nil {
        return pmFalse
    }

    delete(icons, p[0])

    return pmTrue
}

// winLoadFileIcon decodes an OS/2 icon file, LX resource or the object's private
// ICONFILE setting.
func (m *Machine) winLoadFileIcon(p params) int {
    const maxFileIcons = 256 // Bound cached file icon surfaces per session.

    icons := m.services.fileIcons

    if len(icons) >= maxFileIcons {
        return nullHandle
    }

    key := m.Drive.resolve(m.text(p[0]))

    if !m.objectExists(key) {
        return nullHandle
    }

    for _, obj := range m.workplace {
        if obj.path == key && obj.properties["ICONFILE"] != "" {
            key = m.Drive.resolve(obj.properties["ICONFILE"])

            break
        }
    }

    art := m.loadIconFile(key)

    if art == nil {
        return nullHandle
    }

    if icons == nil {
        icons = make(map[int]*image.RGBA)
        m.services.fileIcons = icons
    }

    handle := fileIconBase + m.next()
    icons[handle] = art

    return handle
}

// loadIconFile returns a 32-pixel color pointer with its transparency mask.
// Other executables are parsed only for resources and are never started.
func (m *Machine) loadIconFile(key string) *image.RGBA {
    data := m.Drive.files[key]
    source := m.Image

    var art image.Image

    if bytes.HasPrefix(data, []byte("BA")) ||
        bytes.HasPrefix(data, []byte("CI")) ||
        bytes.HasPrefix(data, []byte("CP")) {
        art = decodeIconFile(data, false)
    } else if bytes.HasPrefix(data, []byte("MZ")) || bytes.HasPrefix(data, []byte("LX")) {
        if key != m.Name {
            other, err := Load(data)
            if err != nil {
                return nil
            }

            source = other
        }

        var ids []int

        for key := range source.resources {
            if key.kind == 1 {
                ids = append(ids, key.id)
            }
        }

        slices.Sort(ids)

        for _, id := range ids {
            if art = source.Icon(id); art != nil {
                break
            }
        }
    }

    if art == nil {
        return nil
    }

    scaled := image.NewRGBA(image.Rect(0, 0, 32, 32))

    draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), art, art.Bounds(), draw.Src, nil)

    return scaled
}

// drawPointer retains an icon at the requested PM coordinates. A file
// pointer keeps its pixels even after WinFreeFileIcon releases the handle.
func (m *Machine) drawPointer(p params) int {
    if len(m.icons) >= 512 {
        return 0
    }

    art := m.services.fileIcons[p[3]]
    id := p[3]

    if art == nil {
        id -= resourcePointerBase

        if m.Image.Resource(rtPointer, id) == nil {
            return 0
        }
    }

    size := 32

    if p[4] & 4 != 0 {
        size = 16
    }

    m.icons = append(m.icons, IconRun{
        Window:   p[0],
        Resource: id,
        Inverted: p[4] & 2 != 0,
        Source:   image.Rect(0, 0, 32, 32),
        X:        int(int32(p[1])),
        Y:        int(int32(p[2])),
        W:        size,
        H:        size,
        artwork:  art,
    })

    m.paintSerial++

    return 1
}
