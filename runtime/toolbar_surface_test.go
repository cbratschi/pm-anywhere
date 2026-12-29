package pm

import (
    "bytes"
    "image"
    "testing"
)

// verifyToolbarBitmaps compares every retained raster with the corresponding
// BN_PAINT playback. At logical density the original pels must match exactly.
func verifyToolbarBitmaps(t *testing.T, m *Machine) {
    t.Helper()

    painted := false

    for _, button := range m.Buttons {
        if !button.OwnerDraw || button.Face == nil || button.surface == nil || len(button.surface.Runs) != 0 {
            continue
        }

        painted = true
        surface := m.ToolbarSurface(button, logicalDPI)

        if surface == nil || surface.Rect != button.Face.Rect || !bytes.Equal(surface.Pix, button.Face.Pix) {
            t.Fatalf("BN_PAINT playback changed toolbar bitmap %#x", button.Command)
        }
    }

    if !painted {
        t.Fatal("no owner-painted bitmap available")
    }
}

// TestToolbarLabelHover exercises a real BS_USERBUTTON whose WinDrawText
// label and outline are separate GPI operations. A revision must change even
// though the legacy bitmap-only field is nil in all three states.
func TestToolbarLabelHover(t *testing.T) {
    const (
        caption   = "Unregistered" // File Browser's registration button.
        scaled    = logicalDPI * 3 / 2
        retina    = scaled * 2
        singleRun = 1
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    current := func() Button {
        t.Helper()

        for _, button := range m.Buttons {
            if button.OwnerDraw && button.Label == caption && button.Face == nil && button.surface != nil {
                return button
            }
        }

        t.Fatal("missing guest-painted registration label")

        return Button{}
    }
    idle := current()
    reference := ClientView{
        Width:  idle.W,
        Height: idle.H,
        Marks:  m.marks[idle.Handle],
    }

    for _, run := range m.Labels {
        if run.Window == idle.Handle {
            run.Y = idle.H - run.Y - run.Font.Metrics().Height()
            reference.Runs = append(reference.Runs, run)
        }
    }

    if len(reference.Runs) != singleRun || reference.Runs[0].Text != caption ||
        len(idle.surface.Runs) != singleRun || idle.surface.Runs[0] != reference.Runs[0] {
        t.Fatal("the original WinDrawText position, font or color was lost")
    }

    for _, dpi := range []int{logicalDPI, scaled, retina} {
        width := (idle.W * dpi + logicalDPI / 2) / logicalDPI
        height := (idle.H * dpi + logicalDPI / 2) / logicalDPI
        expected := image.NewRGBA(image.Rect(0, 0, width, height))
        got := m.ToolbarSurface(idle, dpi)

        reference.PaintAtDPI(expected, dpi)

        if got == nil || got.Rect != expected.Rect || !bytes.Equal(got.Pix, expected.Pix) {
            t.Fatalf("owner text differs from the retained GPI run at %d dpi", dpi)
        }
    }

    before := m.ToolbarSurface(idle, retina)

    if err := m.ToolbarPointer(idle.Handle, "enter", idle.W / 2, idle.H / 2); err != nil {
        t.Fatal(err)
    }

    raised := current()
    hover := m.ToolbarSurface(raised, retina)

    if raised == idle || hover == nil || bytes.Equal(hover.Pix, before.Pix) ||
        !bytes.Equal(m.ToolbarSurface(idle, retina).Pix, before.Pix) {
        t.Fatal("hover failed to preserve distinct immutable button revisions")
    }

    if err := m.ToolbarPointer(idle.Handle, "leave", idle.W / 2, idle.H / 2); err != nil {
        t.Fatal(err)
    }

    released := current()
    after := m.ToolbarSurface(released, retina)

    if released == raised || after == nil || !bytes.Equal(after.Pix, before.Pix) {
        t.Fatal("leave did not remove the guest's hover border")
    }
}

// paintToolbarBackground emulates a BS_USERBUTTON owner that fills the
// entire background without drawing its declared bitmap.
func paintToolbarBackground(m *Machine, p params) int {
    if p[1] == wmControl && p[2] >> wordBits == bnPaint {
        h := m.word(p[3])
        size := m.sizes[h]

        m.mark(h, 0, 0, size[0], size[1], clrDarkBlue, false)
    }

    return unhandledMessage
}

// TestToolbarOwnerFill checks the complete BN_PAINT path with a declared
// bitmap. PM must not add artwork before or after the owner paints.
func TestToolbarOwnerFill(t *testing.T) {
    const (
        bitmapID   = 127
        stripID    = 0x7352
        buttonID   = 0xaf63
        caption    = "#127"
        terminator = 1 // NUL byte in the title buffer.
        owner      = 0 // Index of the synthetic owner procedure.
        single     = 1 // One button in the strip.
    )

    m := newCallbackMachine(t, nil)
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    m.Image.resources = map[resourceID][]byte{{rtBitmap, bitmapID}: paletteBMP(t)}
    m.imports = []boundImport{{flatExport: &flatExport{name: "StripOwner", call: paintToolbarBackground}}}
    width, height := m.sizes[m.clientHWND][0], m.sizes[m.clientHWND][1]
    parent := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, height, width, registryHeight, m.frameHWND, hwndTop, stripID,
    })
    m.procs[parent] = trapAddress(owner)

    m.putText(rasterPage, caption, len(caption) + terminator)

    h := m.winCreateWindow(params{
        parent, systemClassPrefix | wcButton, rasterPage, wsVisible | bsUserButton | bsBitmap,
        0, 0, registryWidth, registryHeight, parent, hwndTop, buttonID,
    })
    m.formatted = true

    m.layoutToolbar()

    if len(m.Buttons) != single || m.Buttons[0].Resource != bitmapID {
        t.Fatal("missing owner resource")
    }

    for _, painted := range []bool{false, true} {
        want := pmColor(sysClrButtonMiddle)

        if painted {
            m.send(h, paint, unusedParam, unusedParam)

            want = m.resolveColor(h, clrDarkBlue)
        }

        button := m.Buttons[0]
        got := m.ToolbarSurface(button, logicalDPI)

        if got == nil || (button.Face != nil) != painted || (button.surface != nil) != painted {
            t.Fatalf("missing owner paint state, painted %t", painted)
        }

        for y := range registryHeight {
            for x := range registryWidth {
                if packedRGB(got.At(x, y)) != want {
                    t.Fatalf("unexpected owner pixel at %d,%d, painted %t", x, y, painted)
                }
            }
        }
    }
}

// TestDirectToolbarPS paints a disabled owner-drawn control from a guest
// WM_PAINT, then updates only its top edge via WinGetPS. A new complete
// WM_PAINT discards the old bitmap. No extra BN_PAINT is needed.
func TestDirectToolbarPS(t *testing.T) {
    const (
        stripID   = 0x4522 // Arbitrary synthetic control identifiers.
        buttonID  = 0xb161
        owner     = 0 // Only entry in the test import table.
        callbacks = rasterPage
        point     = rasterPage + rectBytes * 2
        side      = 6 // Original bitmap diameter in logical pels.
        left      = registryWidth / 2
        bottom    = registryHeight / 2
        top       = registryHeight - bottom - side
        edge      = 1 // One top row in device coordinates.
        single    = 1 // Only the first synchronous BN_PAINT.
        repeats   = maxWindowMarks + 1
        ink       = 0x7c12ca // A disabled owner controls its own RGB values.
        noFlags   = 0        // DBM_NORMAL
    )

    m := newCallbackMachine(t, nil)
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    m.imports = []boundImport{{flatExport: &flatExport{name: "ButtonOwner", call: recordButtonPaint}}}
    width, height := m.sizes[m.clientHWND][0], m.sizes[m.clientHWND][1]
    parent := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, height, width, registryHeight, m.frameHWND, hwndTop, stripID,
    })
    m.procs[parent] = trapAddress(owner)
    h := m.winCreateWindow(params{
        parent, systemClassPrefix | wcButton, nullPointer, wsVisible | bsUserButton | wsDisabled,
        0, 0, registryWidth, registryHeight, parent, hwndTop, buttonID,
    })
    m.formatted = true

    m.layoutToolbar()
    m.send(h, paint, unusedParam, unusedParam)

    if len(m.Buttons) != single || !m.Buttons[0].Disabled || m.word(callbacks) != single {
        t.Fatal("missing initial disabled toolbar button")
    }

    pixels := image.NewRGBA(image.Rect(0, 0, side, side))

    for y := range side {
        for x := range side {
            pixels.SetRGBA(x, y, rasterColor(ink))
        }
    }

    bitmap := m.next()
    m.bitmaps[bitmap] = pixels
    ps := callOrdinal(t, m, "PMWIN.703", h, nullHandle, nullPointer)

    m.words(point, left, bottom)

    if callOrdinal(t, m, "PMWIN.730", ps, bitmap, nullPointer, point, clrBlack, clrWhite, noFlags) != pmTrue {
        t.Fatal("WinDrawBitmap failed on an owner-drawn toolbar button")
    }

    callOrdinal(t, m, "PMWIN.738", ps)

    before := m.Buttons[0]
    idle := m.ToolbarSurface(before, logicalDPI)
    area := image.Rect(0, registryHeight - edge, registryWidth, registryHeight)

    if idle == nil || packedRGB(idle.At(left, top)) != ink || m.Drawing != nil {
        t.Fatal("direct bitmap lost its color or replaced the document")
    }

    for range repeats {
        ps = callOrdinal(t, m, "PMWIN.757", h)

        m.rectMark(ps, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, rgbMask)
        callOrdinal(t, m, "PMWIN.848", ps)
    }

    live := m.Buttons[0]
    hover := m.ToolbarSurface(live, logicalDPI)

    if live == before || !live.Disabled || packedRGB(hover.At(left, top)) != ink ||
        packedRGB(hover.At(left, 0)) != rgbMask || len(m.marks[h]) >= maxWindowMarks ||
        !bytes.Equal(idle.Pix, m.ToolbarSurface(before, logicalDPI).Pix) {
        t.Fatal("direct edge redraw lost artwork, modified an old frame or exhausted the mark budget")
    }

    m.invalidateParts(h, []image.Rectangle{area})

    ps = callOrdinal(t, m, "PMWIN.703", h, nullHandle, nullPointer)

    m.rectMark(ps, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, bitmapTestRed)
    callOrdinal(t, m, "PMWIN.738", ps)

    partial := m.ToolbarSurface(m.Buttons[0], logicalDPI)

    if packedRGB(partial.At(left, top)) != ink || packedRGB(partial.At(left, 0)) != bitmapTestRed {
        t.Fatal("partial WM_PAINT lost the unaffected bitmap")
    }

    ps = callOrdinal(t, m, "PMWIN.703", h, nullHandle, nullPointer)

    m.rectMark(ps, 0, 0, registryWidth, registryHeight, bitmapTestBlue)
    callOrdinal(t, m, "PMWIN.738", ps)

    full := m.ToolbarSurface(m.Buttons[0], logicalDPI)

    if packedRGB(full.At(left, top)) != bitmapTestBlue || packedRGB(full.At(left, 0)) != bitmapTestBlue ||
        m.word(callbacks) != single || len(m.marks[h]) != single {
        t.Fatal("complete WM_PAINT retained old output or synthesized a BN_PAINT")
    }
}
