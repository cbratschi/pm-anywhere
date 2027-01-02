package pm

import (
    "bytes"
    "image"
    "slices"

    "golang.org/x/image/draw"
    "pmanywhere/internal/hostfile"
)

// maxFileIcons bounds the total resident shell icon surfaces per process.
const maxFileIcons = 256

// winFreeFileIcon releases a previously loaded private file icon.
func (m *Machine) winFreeFileIcon(p params) int {
    icons := m.services.fileIcons

    if icons[p[0]] == nil {
        return pmFalse
    }

    delete(icons, p[0])

    return pmTrue
}

// winLoadFileIcon decodes an OS/2 icon file, an installed or packaged LX
// resource, or the object's private ICONFILE setting.
func (m *Machine) winLoadFileIcon(p params) int {
    if len(m.services.fileIcons) >= maxFileIcons {
        return nullHandle
    }

    key := m.Drive.resolve(m.pathText(p[0]))

    if !m.Drive.HasPath(key) && m.process.programs[key] == nil {
        return nullHandle
    }

    for _, obj := range m.workplace {
        if obj.path == key && obj.properties["ICONFILE"] != "" {
            key = m.Drive.resolve(obj.properties["ICONFILE"])

            break
        }
    }

    return m.keepShellIcon(m.loadIconFile(key))
}

// keepShellIcon assigns a local, releasable pointer to the decoded pixels.
// Other guests can never use the source process's module or pointer handle.
func (m *Machine) keepShellIcon(art *image.RGBA) int {
    icons := m.services.fileIcons

    if art == nil || len(icons) >= maxFileIcons {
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
// Packaged programs are parsed only for resources and are never started.
func (m *Machine) loadIconFile(key string) *image.RGBA {
    var views hostfile.Scope

    defer views.Close()

    data, err := m.programImage(key, &views)

    if err != nil {
        return nil
    }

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

    return shellIconPixels(art)
}

// shellIconPixels converts a decoded source to the standard PM icon size.
func shellIconPixels(art image.Image) *image.RGBA {
    if art == nil {
        return nil
    }

    scaled := image.NewRGBA(image.Rect(0, 0, pointerSide, pointerSide))

    draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), art, art.Bounds(), draw.Src, nil)

    return scaled
}

// drawPointer retains an icon at the requested PM coordinates. A file
// pointer keeps its pixels even after WinFreeFileIcon releases the handle.
func (m *Machine) drawPointer(p params) int {
    const (
        dpMini   = 0x0004 // DP_MINI requests the half-size resource.
        dpInvert = 0x0002 // DP_INVERT reverses the visible colors.
        miniSide = pointerSide / 2
    )

    window := m.drawingWindow(p[0])
    container := m.containers[window]

    if (container == nil || container.target == nil) && len(m.icons) >= maxIconRuns {
        return pmFalse
    }

    art := m.services.fileIcons[p[3]]
    id := p[3]

    if art == nil {
        if pointerTag(id) != resourcePointerTag {
            return pmFalse
        }

        key, ok := m.pointerKey(id)

        if !ok || m.Image.pointerData(key) == nil {
            return pmFalse
        }

        id = key
    }

    size := pointerSide
    source := image.Rect(0, 0, pointerSide, pointerSide)

    if p[4] & dpMini != 0 {
        size = miniSide

        //a pointer array may contain only miniatures for different screen densities
        if art == nil {
            file := m.Image.pointerData(id)
            plane := sizedIconPlane(file, miniSide)

            if plane.side == miniSide {
                art = plane.decode(file)
                source = art.Bounds()
            }
        }
    }

    icon := IconRun{
        Window:   window,
        Resource: id,
        Inverted: p[4] & dpInvert != 0,
        Source:   source,
        X:        int(int32(p[1])),
        Y:        int(int32(p[2])),
        W:        size,
        H:        size,
        artwork:  art,
    }

    if container != nil && container.target != nil {
        //WM_DRAWITEM has its own clipped surface in container coordinates
        pixels := m.Image.PointerIcon(icon)

        if pixels == nil {
            return pmFalse
        }

        top := m.sizes[window][1] - icon.Y - icon.H
        bounds := image.Rect(icon.X, top, icon.X + icon.W, top + icon.H)

        draw.ApproxBiLinear.Scale(container.target, bounds, pixels, pixels.Bounds(), draw.Over, nil)
    } else {
        m.icons = append(m.icons, icon)
    }

    m.paintSerial++

    return pmTrue
}
