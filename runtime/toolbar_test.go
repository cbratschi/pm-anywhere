package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestToolbarOwners gives two nested buttons the same high ID as a menu
// item. The client, strip and frame must each receive only their own event.
func TestToolbarOwners(t *testing.T) {
    const (
        stripID      = 0x2345 // Arbitrary IDs outside the standard FID_* range.
        groupID      = 0x3127
        duplicateID  = 0xe201 // Exercise both the high bit and bit 13 of QWS_ID.
        renamedID    = 0xc345
        barHeight    = 49 // Logical pels with unequal top and bottom margins.
        groupInset   = 3
        rowHeight    = 18
        buttonWidth  = 36
        rowCount     = 2 // Two buttons at X = 0 in separate rows.
        singleEvent  = 1
        bitmapID     = 412
        bitmapTitle  = "#412\tPaint"
        plainCaption = "#412"
        pointerClick = cmdSrcPushButton | pmTrue << wordBits
        terminator   = 1 // Trailing NUL in the guest's title buffer.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    width, height := m.sizes[m.clientHWND][0], m.sizes[m.clientHWND][1]
    strip := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, height, width, barHeight, m.frameHWND, hwndTop, stripID,
    })
    group := m.winCreateWindow(params{
        strip, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        groupInset, groupInset, buttonWidth, rowCount * rowHeight, strip, hwndTop, groupID,
    })
    add := func(owner, bottom, flags int, caption string) int {
        m.putText(rasterPage, caption, len(caption) + terminator)

        return m.winCreateWindow(params{
            group, systemClassPrefix | wcButton, rasterPage, wsVisible | flags,
            0, bottom, buttonWidth, rowHeight, owner, hwndTop, duplicateID,
        })
    }
    lower := add(strip, 0, bsBitmap | bsText, bitmapTitle)
    upper := add(m.frameHWND, rowHeight, bsPushButton, plainCaption)
    m.Menu = []Menu{{ID: duplicateID, Label: "Menu"}}
    m.formatted = true

    m.layoutToolbar()

    if len(m.Buttons) != rowCount || m.toolbarHandle() != strip || m.ToolbarHeight() != barHeight {
        t.Fatal("nested strip was not measured from the formatted frame", m.Buttons)
    }

    first, second := m.Buttons[0], m.Buttons[1]

    if first.Handle != lower || first.Command != duplicateID || first.X != groupInset || first.Y != groupInset ||
        first.Resource != bitmapID || first.Label != "Paint" ||
        second.Handle != upper || second.Command != duplicateID || second.X != groupInset ||
        second.Y != groupInset + rowHeight || second.Label != plainCaption || second.Resource != nullHandle {
        t.Fatal("guest button IDs, positions or labels changed", m.Buttons)
    }

    check := func(err error, want event) {
        t.Helper()

        if err != nil || len(m.queue) != singleEvent || m.queue[0].event != want {
            t.Fatalf("event %v, want %v, error %v", m.queue, want, err)
        }

        m.queue = nil
    }
    m.queue = nil

    check(m.ToolbarButton(lower), event{strip, command, duplicateID, pointerClick})
    check(m.ToolbarKey(upper), event{m.frameHWND, command, duplicateID, cmdSrcPushButton})
    check(m.Command(duplicateID), event{m.clientHWND, command, duplicateID, cmdSrcMenu})

    m.winSetWindowUShort(params{lower, qwsID, renamedID})
    m.winSetWindowUShort(params{upper, qwsID, duplicateID})

    if m.Buttons[0].Command != renamedID || m.Buttons[1].Command != duplicateID {
        t.Fatal("QWS_ID update did not reach the correct toolbar button")
    }

    check(m.ToolbarButton(lower), event{strip, command, renamedID, pointerClick})

    m.setWindowStyle(lower, bsSysCommand, bsSysCommand)
    check(m.ToolbarButton(lower), event{strip, wmSysCommand, renamedID, pointerClick})

    m.setWindowStyle(lower, bsHelp, bsHelp)
    check(m.ToolbarKey(lower), event{strip, wmHelp, renamedID, cmdSrcPushButton})

    m.winEnableWindow(params{group, pmFalse})

    if err := m.ToolbarButton(lower); err != nil || len(m.queue) != 0 ||
        !m.Buttons[0].Disabled || !m.Buttons[1].Disabled {
        t.Fatal("a disabled ancestor accepted input", m.queue, err)
    }

    m.winEnableWindow(params{group, pmTrue})

    if m.Buttons[0].Disabled || m.Buttons[1].Disabled {
        t.Fatal("re-enabling the strip left stale disabled images")
    }

    m.showWindow(lower, false)

    if err := m.ToolbarKey(lower); err != nil || len(m.queue) != 0 || len(m.Buttons) != rowCount - 1 {
        t.Fatal("a stale button handle activated another row", m.Buttons, m.queue, err)
    }
}

// TestToolbarMDIEditor checks the first BN_PAINT and the owner-driven New
// action independently of the application's menu.
func TestToolbarMDIEditor(t *testing.T) {
    const (
        newID      = 0x7f0b // Original New control and bitmap in MDI Editor.
        newIcon    = 100
        singleFile = 1 // One editable document after a single click.
    )

    m := loadTest(t, "mdiedit.zip", "mdiedit.exe", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if len(m.Buttons) == 0 || m.Buttons[0].Command != newID ||
        m.Buttons[0].Resource != newIcon || m.Buttons[0].Face == nil ||
        m.ToolbarButtonImage(m.Buttons[0], logicalDPI) != nil {
        t.Fatal("missing first owner-painted New image", m.Buttons)
    }

    verifyToolbarBitmaps(t, m)

    newFile := m.Buttons[0]

    for _, phase := range []string{"enter", "down", "up"} {
        if err := m.ToolbarPointer(newFile.Handle, phase, newFile.W / 2, newFile.H / 2); err != nil {
            t.Fatal(err)
        }
    }

    if view := m.Canvas(); view == nil || len(view.Fields) != singleFile || !view.Fields[0].Multiline {
        t.Fatal("New did not create exactly one editable document")
    }
}

// TestToolbarEditor opens a file with the standard bitmap push button
// using the keyboard. The high control ID must survive owner dispatch.
func TestToolbarEditor(t *testing.T) {
    const (
        openID  = 0x7f0a // Editor+ 1.01 beta 2 File Open button.
        file    = "C:\\NOTES.TXT"
        content = "Opened from the toolbar"
    )

    m := loadTest(t, "edp101b2.zip", "", "")

    if _, err := m.Drive.Put(file, []byte(content)); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for _, button := range m.Buttons {
        if button.Disabled || button.OwnerDraw || button.Resource == nullHandle {
            continue
        }

        icon := m.Image.ButtonIcon(button.Resource)
        face := m.ToolbarSurface(button, logicalDPI)

        if icon == nil || face == nil {
            t.Fatalf("missing stock button bitmap %d", button.Resource)
        }

        //the image can reach the last bevel pel in a compact OS/2 button
        offset := face.Rect.Size().Sub(icon.Bounds().Size()).Div(2)

        for y := range icon.Bounds().Dy() {
            for x := range icon.Bounds().Dx() {
                got := packedRGB(face.RGBAAt(offset.X + x, offset.Y + y))
                want := packedRGB(icon.At(icon.Bounds().Min.X + x, icon.Bounds().Min.Y + y))

                if got != want {
                    t.Fatalf("clipped bitmap %d at (%d, %d), got %#x, want %#x", button.Resource, x, y, got, want)
                }
            }
        }
    }

    m.Choose = func() string { return file }
    handle := m.winWindowFromID(params{m.toolbarHandle(), openID})

    if err := m.ToolbarKey(handle); err != nil {
        t.Fatal(err)
    }

    if view := m.Canvas(); view == nil || len(view.Runs) == 0 || view.Runs[0].Text != content {
        t.Fatal("File Open did not reach the editor")
    }
}

// TestToolbarPMView reaches an owner-drawn button in a nested toolbar group.
// The File Open dialog should appear only after a release inside the button.
// Each transition can yield while the web host prepares the next frame.
func TestToolbarPMView(t *testing.T) {
    const outside = -1 // Pointer beyond the left edge, in logical pels.

    m, _ := pmViewPair(t)

    if len(m.Buttons) == 0 || m.toolbarHandle() == nullHandle {
        t.Fatal("no toolbar for the original image viewer")
    }

    verifyToolbarBitmaps(t, m)

    open := m.Buttons[0]
    pointer := func(phase string, x int) {
        t.Helper()

        finishPMViewStep(t, m, m.ToolbarPointer(open.Handle, phase, x, open.H / 2))
    }

    pointer("down", open.W / 2)
    pointer("up", outside)

    if m.stopped || m.Modal() {
        t.Fatal("an outside release exited the viewer or launched File Open")
    }

    pointer("down", open.W / 2)
    pointer("up", open.W / 2)

    if m.stopped || !m.Modal() || m.Title() != "File Open" {
        t.Fatal("the nested owner did not open the file dialog", m.Title())
    }
}

// TestToolbarBackground ensures that uniform owner paint is never
// reinterpreted as a request for a stock caption or bitmap.
func TestToolbarBackground(t *testing.T) {
    const (
        width  = 23 // A small owner-painted button in logical pels.
        height = 18
        icon   = 77 // Synthetic RT_BITMAP resource.
        handle = 42 // Window owning the text run.
        ink    = 0x345678
    )

    target := &buttonPaint{handle: handle, face: image.NewRGBA(image.Rect(0, 0, width, height))}
    p := Presentation{marks: map[int][]Mark{handle: {{W: width, H: height, RGB: ink}}}}
    button := Button{Handle: handle, Resource: icon, Label: "Label", W: width, H: height}

    target.fill(target.face.Bounds(), ink)
    p.captureToolbarPaint(&button, target)

    if button.Face != target.face || len(button.surface.Runs) != 0 ||
        !bytes.Equal(button.surface.toolbarImage(logicalDPI).Pix, target.face.Pix) {
        t.Fatal("a uniform owner background was replaced")
    }

    p.Labels = []TextRun{{Window: handle, Text: button.Label}}

    p.captureToolbarPaint(&button, target)

    if button.Face != nil || len(button.surface.Runs) != len(p.Labels) {
        t.Fatal("the owner text lost its scalable drawing")
    }
}

// TestToolbarPointer exercises the original guest's hover and hold timer.
// The guest cancels its own press with WM_BUTTON1UP at (-1, -1) before
// showing the history popup. A later host release must leave the page alone.
func TestToolbarPointer(t *testing.T) {
    const (
        root      = "C:\\"
        page      = "about:help"
        outside   = -1  // Pointer is a pel outside the upper left corner.
        holdDelay = 500 // File Browser 1.01 passes this many ms to WinStartTimer.
        noSerial  = 0   // No active timer.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", root)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress(page); err != nil {
        t.Fatal(err)
    }

    verifyToolbarBitmaps(t, m)

    h := browserButton(t, m, browserBackID)
    control := func() Button {
        t.Helper()

        for _, b := range m.Buttons {
            if b.Handle == h && b.Face != nil {
                return b
            }
        }

        t.Fatal("missing owner-painted Back image")

        return Button{}
    }
    original := control()
    x, y := original.W / 2, original.H / 2
    pointer := func(phase string, x, y int) {
        t.Helper()

        if err := m.ToolbarPointer(h, phase, x, y); err != nil {
            t.Fatal(err)
        }
    }

    pointer("enter", x, y)

    hover := control()

    if bytes.Equal(hover.Face.Pix, original.Face.Pix) {
        t.Fatal("WM_MOUSEENTER did not redraw the owner's raised border")
    }

    pointer("down", x, y)

    handle, delay, serial := m.PointerTimer()

    if handle != h || delay != holdDelay || serial == noSerial || m.pressed != h || !control().Highlighted ||
        bytes.Equal(hover.Face.Pix, control().Face.Pix) {
        t.Fatal("missing press feedback or guest timer", handle, delay, serial)
    }

    pointer("move", outside, outside)
    pointer("up", outside, outside)

    if err := m.PointerTimeout(h, serial); err != nil || m.popupWindow() != nullHandle ||
        m.Browser().Address != page || m.pressed != nullHandle || control().Highlighted {
        t.Fatal("a canceled press or its stale timer activated Back", err)
    }

    pointer("down", x, y)

    handle, delay, next := m.PointerTimer()

    if handle != h || delay != holdDelay || next == serial {
        t.Fatal("a second press did not restart the guest timer")
    }

    if err := advanceTimer(t, m, h); err != nil || m.popupWindow() == nullHandle ||
        m.pressed != nullHandle || m.buttonOrigin != nullHandle || control().Highlighted {
        t.Fatal("the guest did not replace the pending Back click with its history popup", err)
    }

    pointer("up", x, y)

    if m.Browser().Address != page || m.popupWindow() == nullHandle {
        t.Fatal("release after a long press activated Back")
    }

    if err := m.DismissPopup(); err != nil {
        t.Fatal(err)
    }

    pointer("down", x, y)
    pointer("up", x, y)
    pointer("leave", outside, outside)

    if m.Browser().Address != root || m.hotWindow != nullHandle || m.pressed != nullHandle {
        t.Fatal("a short click did not navigate and release the original control")
    }
}
