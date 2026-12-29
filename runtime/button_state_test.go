package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "testing"

    "golang.org/x/image/bmp"
)

// TestButtonState checks the USHORT parameters and style-dependent return
// values of BM_QUERYHILITE, BM_SETHILITE and BM_SETDEFAULT.
func TestButtonState(t *testing.T) {
    const high = wordMask << wordBits // The upper USHORT must not affect a false value.

    for _, kind := range []int{
        bsPushButton, bsCheckbox, bsAutoCheckbox, bsRadioButton, bsAutoRadioButton, bs3State, bsAuto3State,
    } {
        for _, nested := range []bool{false, true} {
            m, h := parityControl(t, kind, nested)
            push := kind == bsPushButton

            if m.send(h, bmSetHilite, pmTrue, unusedParam) != pmFalse ||
                m.send(h, bmQueryHilite, unusedParam, unusedParam) != guestBool(push) ||
                m.winDefWindowProc(params{h, bmSetHilite, high}) != pmTrue ||
                m.send(h, bmQueryHilite, unusedParam, unusedParam) != pmFalse ||
                m.send(h, bmSetHilite, pmFalse, unusedParam) != pmFalse {
                t.Fatalf("incorrect highlight handling for style %#x, nested %t", kind, nested)
            }

            if m.send(h, bmSetDefault, pmTrue, unusedParam) != guestBool(push) ||
                (m.clientItems()[0].Style & bsDefault != 0) != push ||
                (m.values[pair{h, qwlStyle}] & bsDefault != 0) != push ||
                m.send(h, bmSetDefault, high, unusedParam) != guestBool(push) ||
                m.controls[h].Style & bsDefault != 0 {
                t.Fatalf("incorrect default state for style %#x, nested %t", kind, nested)
            }
        }
    }
}

// recordButtonPaint copies the packed USERBUTTON fields to the synthetic
// owner's memory before the nested WM_CONTROL callback returns.
func recordButtonPaint(m *Machine, p params) int {
    const (
        count    = rasterPage
        record   = count + dwordBytes
        state    = 2 * dwordBytes // HWND and HPS precede fsState and fsStateOld.
        previous = state + dwordBytes
    )

    if p[1] == wmControl && p[2] >> wordBits == bnPaint {
        m.words(count, m.word(count) + 1)
        m.words(record, p[2], m.word(p[3]), m.word(p[3] + state), m.word(p[3] + previous))
    }

    return unhandledMessage
}

// TestButtonOwnerPaint requires a synchronous BN_PAINT for each command,
// including the first one before the owner has painted an initial surface.
func TestButtonOwnerPaint(t *testing.T) {
    const (
        id       = 0xe127 // A high control ID must remain a USHORT in WM_CONTROL.
        owner    = 0      // Index of the synthetic owner's window procedure.
        count    = rasterPage
        notify   = count + dwordBytes
        handle   = notify + dwordBytes
        state    = handle + dwordBytes
        previous = state + dwordBytes
        hilite   = bdsHilited | bdsDefault
    )

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "ButtonOwner", call: recordButtonPaint}}}
    m.procs[m.clientHWND] = trapAddress(owner)
    h := m.addSystemControl(id, wcButton, bsUserButton, "", 0, 0, registryWidth, registryHeight)

    type transition struct {
        msg, value, result, old, next int
    }

    changes := []transition{
        {bmSetDefault, pmTrue, pmTrue, unchecked, bdsDefault},
        {bmSetHilite, pmTrue, pmFalse, bdsDefault, hilite},
        {bmSetCheck, checked, unchecked, hilite, hilite | checked},
        {bmSetHilite, pmFalse, pmTrue, hilite | checked, bdsDefault | checked},
        {bmSetDefault, pmFalse, pmTrue, bdsDefault | checked, checked},
        {bmSetCheck, unchecked, checked, checked, unchecked},
    }

    for i, step := range changes {
        got := m.send(h, step.msg, step.value, unusedParam)

        if got != step.result || m.word(count) != i + 1 || m.word(notify) != id | bnPaint << wordBits ||
            m.word(handle) != h || m.word(previous) != step.old || m.word(state) != step.next {
            t.Fatalf("step %d returned %d with BN_PAINT %#x -> %#x, want %+v",
                i, got, m.word(previous), m.word(state), step)
        }

        if m.send(h, bmQueryHilite, unusedParam, unusedParam) != pmFalse ||
            m.send(h, bmQueryCheck, unusedParam, unusedParam) != unchecked {
            t.Fatal("a BS_USERBUTTON exposed a stock push or check response")
        }
    }
}

// TestButtonDefaultKey routes keyboard actions to the live owner even
// when the button and a menu share a command ID. The high word of MPARAM2
// distinguishes a keyboard activation from a pointer click.
func TestButtonDefaultKey(t *testing.T) {
    const (
        first    = 0xb782
        second   = 0xba25
        noChar   = 0 // Pure virtual key input.
        oneEvent = 1
    )

    m := newCallbackMachine(t, nil)
    m.frameFlags |= fcfDlgBorder
    m.process.mainSuspended = true
    a := m.addSystemControl(first, wcButton, bsPushButton, "One", 0, 0, registryWidth, registryHeight)
    b := m.addSystemControl(second, wcButton, bsUserButton, "Two", 0, 0, registryWidth, registryHeight)
    m.owners[b] = m.frameHWND
    m.Menu = []Menu{{ID: second, Label: "Menu"}}
    check := func(vk, owner, id int) {
        t.Helper()

        m.queue = nil
        want := event{owner, command, id, cmdSrcPushButton}

        if err := m.Key(noChar, vk, noModifiers); err != nil || len(m.queue) != oneEvent || m.queue[0].event != want {
            t.Fatalf("key %d generated %+v, want %+v, error %v", vk, m.queue, want, err)
        }
    }

    m.send(a, bmSetDefault, pmTrue, unusedParam)
    check(vkEnter, m.clientHWND, first)
    m.send(a, bmSetDefault, pmFalse, unusedParam)
    m.send(b, bmSetDefault, pmTrue, unusedParam)
    check(vkNewline, m.frameHWND, second)

    m.focus = a

    check(vkSpace, m.clientHWND, first)
    check(vkEnter, m.clientHWND, first)
}

// TestToolbarButtonImage uses the same RT_BITMAP and BS_TEXT string in a
// child and a toolbar. Their PM pixels must match at each device density.
func TestToolbarButtonImage(t *testing.T) {
    const (
        stripID    = 0x3621 // Arbitrary frame control IDs.
        buttonID   = 0xc901
        bitmapID   = 431
        title      = "#431\t~Demo"
        iconSide   = 6 // Logical pels for the synthetic bitmap.
        ink        = 0xac3283
        terminator = 1 // NUL byte in the title buffer.
        scaled     = logicalDPI * 3 / 2
        retina     = scaled * 2
        oneButton  = 1
    )

    m := newCallbackMachine(t, nil)
    bitmap := image.NewRGBA(image.Rect(0, 0, iconSide, iconSide))

    var data bytes.Buffer

    draw.Draw(bitmap, bitmap.Rect, image.NewUniform(rasterColor(ink)), image.Point{}, draw.Src)

    if err := bmp.Encode(&data, bitmap); err != nil {
        t.Fatal(err)
    }

    m.Image.resources = map[resourceID][]byte{{rtBitmap, bitmapID}: data.Bytes()}
    m.sizes[m.clientHWND] = pair{registryWidth, registryHeight}
    m.sizes[m.frameHWND] = pair{registryWidth, 2 * registryHeight}
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    strip := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, registryHeight, registryWidth, registryHeight, m.frameHWND, hwndTop, stripID,
    })

    m.putText(rasterPage, title, len(title) + terminator)

    add := func(parent int) int {
        return m.winCreateWindow(params{
            parent, systemClassPrefix | wcButton, rasterPage, wsVisible | bsBitmap | bsText,
            0, 0, registryWidth, registryHeight, parent, hwndTop, buttonID,
        })
    }
    button := add(strip)
    client := add(m.clientHWND)
    m.formatted = true

    m.layoutToolbar()

    if len(m.Buttons) != oneButton || m.Buttons[0].Handle != button || m.Buttons[0].Label != "~Demo" {
        t.Fatal("missing BS_BITMAP and BS_TEXT toolbar button", m.Buttons)
    }

    for _, state := range []int{unchecked, bdsDefault, bdsHilited | bdsDefault, bdsDisabled} {
        for _, h := range []int{button, client} {
            m.send(h, bmSetDefault, guestBool(state & bdsDefault != 0), unusedParam)
            m.send(h, bmSetHilite, guestBool(state & bdsHilited != 0), unusedParam)
            m.winEnableWindow(params{h, guestBool(state & bdsDisabled == 0)})
        }

        live := m.Buttons[0]
        view := ClientView{Width: registryWidth, Height: registryHeight}

        m.drawItem(&view, m.controls[client].dialogItem)

        if live.Highlighted != (state & bdsHilited != 0) || live.Default != (state & bdsDefault != 0) ||
            live.Disabled != (state & bdsDisabled != 0) ||
            len(view.Runs) != oneButton || view.Runs[0].Text != "Demo" {
            t.Fatal("stale state or unparsed image caption", live)
        }

        for _, dpi := range []int{logicalDPI, scaled, retina} {
            got := m.ToolbarButtonImage(live, dpi)

            if got == nil {
                t.Fatal("missing standard toolbar face", dpi)
            }

            expected := image.NewRGBA(got.Rect)

            view.PaintAtDPI(expected, dpi)

            if !bytes.Equal(got.Pix, expected.Pix) {
                t.Fatalf("different child and toolbar pixels at %d dpi, state %#x", dpi, state)
            }

            if dpi == logicalDPI {
                center := got.RGBAAt(registryWidth / 2, view.Runs[0].Y - iconSide / 2)

                if state & bdsDisabled == 0 && center != rasterColor(ink) ||
                    state & bdsDisabled != 0 && (center.R != center.G || center.G != center.B) {
                    t.Fatalf("bitmap center pixel %+v at state %#x", center, state)
                }
            }
        }
    }

    if pixel := color.NRGBAModel.Convert(DisabledButtonIcon(bitmap).At(0, 0)).(color.NRGBA); pixel.R != pixel.G ||
        pixel.G != pixel.B || bitmap.RGBAAt(0, 0) != rasterColor(ink) {
        t.Fatal("disabled image changed the resource or lost grayscale")
    }

    m.showWindow(button, false)

    if m.ToolbarButtonImage(Button{Handle: button, W: registryWidth, H: registryHeight}, scaled) != nil {
        t.Fatal("a hidden toolbar button still had an active surface")
    }
}

// recordEnable observes both the notification and the window state visible
// from the guest at the time of the call. Child and parent share a callback.
func recordEnable(m *Machine, p params) int {
    const count = rasterPage

    if p[1] == wmEnable {
        enabled := m.winIsWindowEnabled(params{p[0]})

        m.words(count, m.word(count) + 1, p[0], p[2], p[3], enabled)
    }

    return m.winDefWindowProc(p)
}

// TestButtonEnable checks inherited disables, the WM_ENABLE target and the
// delayed repaint of an owner-drawn descendant. Explicitly disabled children
// remain disabled after the parent is re-enabled.
func TestButtonEnable(t *testing.T) {
    const (
        panelID     = 0x19a2 // A static panel with two push buttons.
        actionID    = 0x19a3
        disabledID  = 0x19a4
        observer    = 0 // Index of the shared notification observer.
        count       = rasterPage
        handle      = count + dwordBytes
        flag        = handle + dwordBytes
        reserved    = flag + dwordBytes
        enabled     = reserved + dwordBytes
        oneChange   = 1
        singlePaint = 1
    )

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "EnableObserver", call: recordEnable}}}
    panel := m.addSystemControl(panelID, wcStatic, ssText, "", 0, 0, registryWidth, registryHeight)
    add := func(id, style int) int {
        return m.winCreateWindow(params{
            panel, systemClassPrefix | wcButton, nullPointer, wsVisible | style,
            0, 0, registryWidth, registryHeight, panel, hwndTop, id,
        })
    }
    h := add(actionID, bsUserButton)
    other := add(disabledID, bsPushButton | wsDisabled)
    m.procs[panel], m.procs[h] = trapAddress(observer), trapAddress(observer)
    m.focus, m.pressed, m.buttonOrigin = h, h, h
    m.trackingButton = true
    m.queue = nil

    if m.winEnableWindow(params{panel, pmFalse}) != pmTrue ||
        m.winEnableWindow(params{panel, pmFalse}) != pmTrue ||
        m.word(count) != oneChange || m.word(handle) != panel || m.word(flag) != pmFalse ||
        m.word(reserved) != unusedParam || m.word(enabled) != pmFalse {
        t.Fatal("WM_ENABLE must observe the completed state change exactly once")
    }

    if m.winIsWindowEnabled(params{h}) != pmFalse || m.controls[h].Style & wsDisabled != 0 ||
        m.controls[panel].Style & wsDisabled == 0 || m.focus != nullHandle || m.trackingButton ||
        m.buttonState(h) != bdsDisabled || len(m.queue) != singlePaint || m.queue[0].event != (event{h, paint}) {
        t.Fatal("incorrect inherited disable, captured press or owner redraw", m.queue)
    }

    if m.winEnableWindow(params{panel, pmTrue}) != pmTrue ||
        m.word(count) != oneChange + 1 || m.word(flag) != pmTrue || m.word(enabled) != pmTrue ||
        m.winIsWindowEnabled(params{h}) != pmTrue || m.winIsWindowEnabled(params{other}) != pmFalse {
        t.Fatal("the parent enable overwrote individual button state")
    }

    if m.winEnableWindow(params{nullHandle, pmFalse}) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        m.winIsWindowEnabled(params{nullHandle}) != pmFalse || m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("invalid HWND did not report the PM error")
    }
}
