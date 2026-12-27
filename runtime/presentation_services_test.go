package pm

import (
    "bytes"
    "image"
    "image/color"
    "testing"
)

// TestCurrentPointText checks advancement across successive strings on
// both retained labels and the worker's immediate raster surface.
func TestCurrentPointText(t *testing.T) {
    const (
        point = rasterPage
        text  = point + 32
    )

    for _, worker := range []bool{false, true} {
        m := newAPIMachine(t)
        m.workerFrame = worker
        h := m.clientHWND

        m.words(point, 3, 20)
        m.putText(text, "Test", 8)

        callOrdinal(t, m, "PMGPI.404", h, point)

        if callOrdinal(t, m, "PMGPI.358", h, 4, text) != 4 ||
            callOrdinal(t, m, "PMGPI.441", h, point) == 0 ||
            m.word(point) <= 3 || m.word(point + 4) != 20 {
            t.Fatalf("worker=%v first current point %d,%d", worker, m.word(point), m.word(point + 4))
        }

        next := m.word(point)

        if callOrdinal(t, m, "PMGPI.358", h, 4, text) != 4 ||
            callOrdinal(t, m, "PMGPI.441", h, point) == 0 || m.word(point) != next * 2 - 3 ||
            callOrdinal(t, m, "PMGPI.358", h, 4097, text) != -1 {
            t.Fatalf("worker=%v second current point %d", worker, m.word(point))
        }

        if !worker && (len(m.Labels) != 2 || m.Labels[1].X != next) {
            t.Fatal("retained text did not advance to the current point")
        }
    }
}

// TestWindowPSClipping intersects a saved application clip with a visible
// child exclusion. A nested WinGetPS cannot release the temporary region.
func TestWindowPSClipping(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND
    child := m.next()
    original := m.next()
    m.parents[child] = h
    m.origins[child] = pair{20, 20}
    m.sizes[child] = pair{10, 10}
    m.values[pair{child, 0xfffffffe}] = 0x80000000
    m.regions[original] = image.Rect(10, 10, 40, 40)
    m.values[pair{h, -11}] = original

    ps := callOrdinal(t, m, "PMWIN.749", h, 0, 16)
    clip := m.values[pair{h, -11}]

    if ps != h || clip == 0 || clip == original {
        t.Fatal("WinGetClipPS failed")
    }

    area := 0

    for _, r := range m.regionParts(clip) {
        if !r.In(m.regions[original]) || r.Overlaps(image.Rect(20, 20, 30, 30)) {
            t.Fatal("child or application clip was ignored", r)
        }

        area += r.Dx() * r.Dy()
    }

    if area != 800 || callOrdinal(t, m, "PMWIN.757", h) != h ||
        callOrdinal(t, m, "PMWIN.848", h) == 0 || m.values[pair{h, -11}] != clip {
        t.Fatal("nested PS changed the active clip", area)
    }

    if callOrdinal(t, m, "PMWIN.848", h) == 0 || m.values[pair{h, -11}] != original ||
        len(m.clipSessions) != 0 || len(m.regions) != 1 || len(m.bands) != 0 {
        t.Fatal("temporary clipping region leaked")
    }
}

// TestPaintClipping verifies that cached paint spaces start without a
// retained window clip. Nested paints restore the outer space, while an
// explicitly supplied PS keeps its application clip.
func TestPaintClipping(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND
    key := pair{h, -11}
    saved, borrowed := m.next(), m.next()
    m.regions[saved] = image.Rect(1, 2, 15, 17)
    m.regions[borrowed] = image.Rect(7, 9, 47, 51)
    m.values[key] = saved

    if callOrdinal(t, m, "PMWIN.703", h, 0, 0) != h || m.values[key] != 0 {
        t.Fatal("paint inherited the previous window clip")
    }

    temporary := m.next()
    m.values[key] = temporary
    m.regions[temporary] = image.Rect(1, 1, 20, 35)

    if callOrdinal(t, m, "PMWIN.703", h, 0, 0) != h || m.values[key] != 0 {
        t.Fatal("nested paint inherited the outer clip")
    }

    m.values[key] = borrowed

    if callOrdinal(t, m, "PMWIN.738", h) != 1 || m.values[key] != temporary ||
        m.regionType(borrowed) == 0 {
        t.Fatal("nested paint lost a borrowed region or the outer clip")
    }

    if callOrdinal(t, m, "PMWIN.738", h) != 1 || m.values[key] != saved ||
        m.regionType(temporary) != 0 || len(m.paintClips) != 0 {
        t.Fatal("paint did not restore the application clip")
    }

    if callOrdinal(t, m, "PMWIN.703", h, h, 0) != h || m.values[key] != saved {
        t.Fatal("explicit presentation space lost its clip")
    }

    m.values[key] = borrowed

    if callOrdinal(t, m, "PMWIN.738", h) != 1 || m.values[key] != saved ||
        len(m.regions) != 2 || len(m.paintClips) != 0 {
        t.Fatal("explicit paint changed the saved or borrowed region")
    }

    callOrdinal(t, m, "PMWIN.703", h, 0, 0)

    m.releaseWindowState(h)

    if len(m.paintClips) != 0 {
        t.Fatal("destroyed window retained a paint space")
    }
}

// TestMetafileLifetime checks lossless storage and independent handles
// without relying on metafile playback or a host file path.
func TestMetafileLifetime(t *testing.T) {
    const (
        source = rasterPage
        target = source + 64
    )

    m := newAPIMachine(t)
    raw := []byte{0x12, 0, 0xff, 0x40, 1}

    if _, err := m.Drive.Put("A.MET", raw); err != nil {
        t.Fatal(err)
    }

    m.putText(source, "A.MET", 64)
    m.putText(target, "B.MET", 64)

    first := callOrdinal(t, m, "PMGPI.401", 16, source)
    second := callOrdinal(t, m, "PMGPI.365", first)

    if first == 0 || second == 0 || first == second ||
        callOrdinal(t, m, "PMGPI.375", first) == 0 ||
        callOrdinal(t, m, "PMGPI.500", first, target) != 0 ||
        callOrdinal(t, m, "PMGPI.500", second, target) == 0 ||
        callOrdinal(t, m, "PMGPI.375", second) == 0 {
        t.Fatal("invalid metafile copy, save or delete result")
    }

    saved, err := m.Drive.CopyFile("B.MET")

    if err != nil || !bytes.Equal(saved, raw) || len(m.services.metafiles) != 0 {
        t.Fatal("metafile copy changed", saved, err)
    }
}

// TestFileIconLifetime checks private object metadata and retained pixels
// after the application frees its file pointer. The object has no associated
// viewer, so an open request must not queue the same path again.
func TestFileIconLifetime(t *testing.T) {
    const (
        name   = rasterPage
        setup  = name + 64
        mask   = 120
        pixels = mask + 256
    )

    m := newAPIMachine(t)
    data := make([]byte, pixels + 512)

    putIconHeader(data, 32, 4, mask, pixels)
    copy(data[14 + 58:], []byte{3, 2, 1})

    if _, err := m.Drive.Put("LABEL.ICO", data); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("NOTES.TXT", []byte("Guest text")); err != nil {
        t.Fatal(err)
    }

    m.putText(name, "NOTES.TXT", 64)
    m.putText(setup, "ICONFILE=LABEL.ICO;", 64)

    object := callOrdinal(t, m, "PMWP.252", name)

    if object == 0 || callOrdinal(t, m, "PMWP.250", object, setup) == 0 ||
        callOrdinal(t, m, "PMWP.286", object, 0, 1) != 0 || len(m.queue) != 0 {
        t.Fatal("invalid file association")
    }

    icon := callOrdinal(t, m, "PMWP.209", name, 1)

    if icon == 0 ||
        callOrdinal(t, m, "PMWIN.732", m.clientHWND, 2, 5, icon, 0) == 0 ||
        callOrdinal(t, m, "PMWP.216", icon) == 0 ||
        callOrdinal(t, m, "PMWP.216", icon) != 0 ||
        len(m.icons) != 1 {
        t.Fatal("file pointer did not survive a draw and release")
    }

    art := m.Image.PointerIcon(m.icons[0])

    if art == nil ||
        art.At(0, 0) != (color.RGBA{1, 2, 3, 255}) ||
        len(m.services.fileIcons) != 0 {
        t.Fatal("lost retained icon artwork")
    }

    m.Name = m.Drive.resolve("NOTES.TXT")

    if callOrdinal(t, m, "PMWP.286", object, 0, 1) != 1 || m.activeWindow != m.frameHWND {
        t.Fatal("could not restore the running program")
    }
}
