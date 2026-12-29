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

// TestWindowPSClipping selects an application clip over a system exclusion.
// A second PS on the same window must not inherit either clip.
func TestWindowPSClipping(t *testing.T) {
    const (
        childOrigin = 20 // A ten-pel square inside the application clip.
        childSide   = 10
        areaWanted  = 800 // A 30 by 30 application region less the child.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    child, original := m.next(), m.next()
    m.parents[child] = h
    m.origins[child] = pair{childOrigin, childOrigin}
    m.sizes[child] = pair{childSide, childSide}
    m.values[pair{child, qwlStyle}] = wsVisible
    m.regions[original] = image.Rect(10, 10, 40, 40)

    ps := callOrdinal(t, m, "PMWIN.749", h, nullHandle, psfClipChildren)

    if ps == nullHandle || ps == h || m.values[pair{ps, psClipRegion}] != nullHandle ||
        callOrdinal(t, m, "PMGPI.516", ps, original, nullPointer) != regionRectangle {
        t.Fatal("WinGetClipPS did not return an independent cache space")
    }

    parts, clipped := m.drawingClip(ps)
    area := 0

    for _, r := range parts {
        if !r.In(m.regions[original]) || r.Overlaps(m.windowRect(child)) {
            t.Fatal("child or application clip was ignored", r)
        }

        area += r.Dx() * r.Dy()
    }

    borrowed := callOrdinal(t, m, "PMWIN.757", h)
    _, limited := m.drawingClip(borrowed)

    if !clipped || limited || area != areaWanted || borrowed == nullHandle ||
        borrowed == h || borrowed == ps || callOrdinal(t, m, "PMWIN.848", borrowed) != pmTrue ||
        m.values[pair{ps, psClipRegion}] != original {
        t.Fatal("nested PS changed the active clip", area)
    }

    if callOrdinal(t, m, "PMGPI.516", ps, nullHandle, rasterPage) != regionRectangle ||
        m.word(rasterPage) != original || callOrdinal(t, m, "PMWIN.848", ps) != pmTrue ||
        m.values[pair{h, psClipRegion}] != nullHandle || len(m.cachedSpaces) != 0 ||
        len(m.regions) != 1 || len(m.bands) != 0 {
        t.Fatal("system clipping changed the application region")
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

    first := callOrdinal(t, m, "PMWIN.703", h, nullHandle, nullPointer)
    outer := pair{first, psClipRegion}

    if first == nullHandle || m.values[outer] != nullHandle || m.values[key] != saved {
        t.Fatal("paint inherited the previous window clip")
    }

    temporary := m.next()
    m.values[outer] = temporary
    m.regions[temporary] = image.Rect(1, 1, 20, 35)
    second := callOrdinal(t, m, "PMWIN.703", h, nullHandle, nullPointer)
    inner := pair{second, psClipRegion}

    if second == nullHandle || m.values[inner] != nullHandle || m.values[outer] != temporary {
        t.Fatal("nested paint inherited the outer clip")
    }

    m.values[inner] = borrowed

    if callOrdinal(t, m, "PMWIN.738", second) != pmTrue || m.values[outer] != temporary ||
        m.regionType(borrowed) == regionError {
        t.Fatal("nested paint lost a borrowed region or the outer clip")
    }

    if callOrdinal(t, m, "PMWIN.738", first) != pmTrue || m.values[key] != saved ||
        m.regionType(temporary) != regionError || len(m.paintClips) != 0 {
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

// TestMetafileLifetime checks independent handles and the transfer from
// memory to a new virtual file. A failed save must leave the HMF live.
func TestMetafileLifetime(t *testing.T) {
    const (
        capacity = 64 // Filename buffers include the terminating NUL.
        source   = rasterPage
        target   = source + capacity
    )

    m := newAPIMachine(t)
    raw := []byte{0x12, 0, 0xff, 0x40, 1}

    if _, err := m.Drive.Put("A.MET", raw); err != nil {
        t.Fatal(err)
    }

    m.putText(source, "A.MET", capacity)
    m.putText(target, "B.MET", capacity)

    first := callOrdinal(t, m, "PMGPI.401", pmAnchor, source)
    second := callOrdinal(t, m, "PMGPI.365", first)

    if first == nullHandle || second == nullHandle || first == second ||
        callOrdinal(t, m, "PMGPI.375", first) != pmTrue {
        t.Fatal("invalid metafile copy or delete result")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.500", first, target), pmFalse, pmerrInvHMF)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.500", second, source), pmFalse, pmerrDosOpenFailure)

    if callOrdinal(t, m, "PMGPI.500", second, target) != pmTrue {
        t.Fatal("failed to save a valid copy")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.375", second), pmFalse, pmerrInvHMF)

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
