package pm

import (
    "bytes"
    "hash/crc32"
    "image"
    "math"
    "slices"
    "testing"
)

// The fixture uses arbitrary window IDs and a deliberately nonzero parent
// origin. A shared PM class must work without a known executable or resource.
const (
    parityWidth  = 208 // Client width in logical pels.
    parityHeight = 60  // Client height in logical pels.
    parityLeft   = 12  // Visible button position in the client.
    parityBottom = 20
    parityW      = 164 // Leave a large unused area after the short caption.
    parityH      = 22
    parityID     = 0x5a21
    parityTitle  = "~Option"
)

// parityControl places the same button in a standard system dialog or in
// a nested WinCreateWindow hierarchy. It returns the actual button handle.
func parityControl(t *testing.T, style int, nested bool) (*Machine, int) {
    t.Helper()

    m := newAPIMachine(t)
    m.workerFrame = false
    m.sizes[m.clientHWND] = pair{parityWidth, parityHeight}

    if !nested {
        handle := m.addSystemControl(
            parityID,
            wcButton,
            style,
            parityTitle,
            parityLeft,
            parityBottom,
            parityW,
            parityH,
        )

        return m, handle
    }

    const (
        parentX = 7 // Child coordinates are relative to this container.
        parentY = 5
        text    = rasterPage // Writable title buffer in the guest.
    )

    parent := m.next()
    m.parents[parent] = m.clientHWND
    m.values[pair{parent, qwlStyle}] = wsVisible
    m.origins[parent] = pair{parentX, parentY}
    m.sizes[parent] = pair{parityWidth - parentX, parityHeight - parentY}

    m.putText(text, parityTitle, len(parityTitle) + 1)

    handle := m.winCreateWindow(params{
        parent,
        systemClassPrefix | wcButton,
        text,
        style | wsVisible | wsTabStop,
        parityLeft - parentX,
        parityBottom - parentY,
        parityW,
        parityH,
        m.clientHWND,
        nullHandle,
        parityID,
    })

    return m, handle
}

// TestControlParity checks pixels, focus and pointer capture across both
// creation paths. The desktop and WASM adapters consume these same layers.
func TestControlParity(t *testing.T) {
    const (
        single = logicalDPI
        scaled = single * 3 / 2 // 150 percent in a single-density window.
        retina = scaled * 2     // The same window with a double-density backing.
        x      = parityLeft + parityW / 2
        y      = parityHeight - parityBottom - parityH / 2
    )

    for _, style := range []int{bsPushButton, bsDefault, bsAutoCheckbox, bsAutoRadioButton, bsAuto3State} {
        system, a := parityControl(t, style, false)
        nested, b := parityControl(t, style, true)
        system.checks[a], nested.checks[b] = checked, checked
        system.focus, nested.focus = a, b

        for _, m := range []*Machine{system, nested} {
            if len(m.dialogStops(m.clientItems())) != 1 || m.clientItems()[0].ID != parityID {
                t.Fatal("different keyboard order or translated button ID", style)
            }
        }

        for _, press := range []bool{false, true} {
            if press {
                expected := system.clientItems()[0].pushButton()

                if system.PressButton(x, y) != expected || nested.PressButton(x, y) != expected ||
                    system.buttonOrigin != a || nested.buttonOrigin != b {
                    t.Fatal("different button capture", style)
                }
            }

            left, right := system.Canvas(), nested.Canvas()

            if left == nil || right == nil || left.Focus != a || right.Focus != b ||
                !slices.Equal(left.Buttons, right.Buttons) || len(left.Runs) != 1 || len(right.Runs) != 1 {
                t.Fatal("different hit areas, focus or captions", style)
            }

            for _, dpi := range []int{single, scaled, retina} {
                first, second := left.ControlLayer(dpi), right.ControlLayer(dpi)

                if first == nil || second == nil || !bytes.Equal(first.Pix, second.Pix) {
                    t.Fatalf("different WC_BUTTON paint at style %#x, pressed %t, %d dpi", style, press, dpi)
                }

                left.PaintAtDPI(first, dpi)
                right.PaintAtDPI(second, dpi)

                if !bytes.Equal(first.Pix, second.Pix) {
                    t.Fatalf("different caption or metrics at style %#x, %d dpi", style, dpi)
                }
            }
        }

        if system.releaseButton(x, y) != nested.releaseButton(x, y) {
            t.Fatal("different release behavior", style)
        }

        parent := nested.parents[b]

        nested.setWindowPosition(params{parent, 0, 0, 0, 0, 0, swpHide})

        if nested.overControl(x, y) || len(nested.dialogStops(nested.clientItems())) != 0 {
            t.Fatal("hidden parent retained a live control")
        }

        nested.setWindowPosition(params{parent, 0, 0, 0, 0, 0, swpShow})

        if !nested.overControl(x, y) {
            t.Fatal("visible control lost after showing its parent")
        }
    }
}

// TestChoiceFocus follows the Warp 4 System Confirmations screenshot.
// The dotted cursor hugs the text. The indicator and trailing space are clear.
func TestChoiceFocus(t *testing.T) {
    const (
        clearance = 1 // One logical PM pel on each side of the label.
        edges     = 4 // A complete rectangle.
    )

    for _, style := range []int{bsAutoCheckbox, bsAutoRadioButton} {
        m, handle := parityControl(t, style, true)
        m.focus = handle
        v := m.Canvas()
        label := v.Runs[0]
        left, top := label.Left(), label.Y
        right := left + label.Width()
        bottom := top + label.Font.Metrics().Height()
        want := image.Rect(left - clearance, top - clearance, right + clearance, bottom + clearance)

        var got image.Rectangle

        count := 0

        for _, line := range v.Marks {
            if !line.Dotted {
                continue
            }

            got = got.Union(image.Rect(line.X, line.Y, line.X + line.W, line.Y + line.H))

            count++
        }

        if count != edges || got != want || got.Min.X <= parityLeft + choiceSide ||
            got.Max.X >= parityLeft + parityW {
            t.Fatalf("style %#x has %d focus edges spanning %v, expected %v", style, count, got, want)
        }

        //all four sides follow the alternating pel pattern in Warp's Confirmations notebook
        const (
            focusGray = 0xa0a0a0 // The reference's gray cursor in the PM palette.
            period    = 2        // A single dark pel alternates with a clear pel.
        )

        layer := v.ControlLayer(logicalDPI)
        inner := want.Inset(clearance)

        for y := want.Min.Y; y < want.Max.Y; y++ {
            for x := want.Min.X; x < want.Max.X; x++ {
                if image.Pt(x, y).In(inner) {
                    continue
                }

                dot := layer.RGBAAt(x, y) == rasterColor(focusGray)

                if dot != ((x + y) % period == 0) {
                    t.Fatalf("style %#x lost focus dash phase at %d, %d", style, x, y)
                }
            }
        }
    }
}

// TestWarpIndicators compares all 169 pels per state with the Directory
// settings screenshot. The reference GIF quantizes black, shadow, face and
// white to 02, 82, CE and FE. Normalize those to PM shades before measuring
// row-major gray bytes at x=19 and y=91, 131, 271 and 171, respectively.
func TestWarpIndicators(t *testing.T) {
    const (
        side          = 13 // Ink and both recessed edges on the Warp 4 desktop.
        emptyRadio    = 0xe2289dec
        selectedRadio = 0xfc918b62
        emptyCheck    = 0xc10b40d0
        selectedCheck = 0xf312a49e
    )

    for _, sample := range []struct {
        kind, state int
        expected    uint32
    }{
        {bsRadioButton, unchecked, emptyRadio},
        {bsAutoRadioButton, checked, selectedRadio},
        {bsAutoCheckbox, unchecked, emptyCheck},
        {bsAutoCheckbox, checked, selectedCheck},
    } {
        p := newPresentation()
        v := ClientView{Width: side, Height: side}

        v.fillControl(0, 0, side, side, p.controlFace())
        v.choiceButton(0, 0, side, sample.kind, sample.state, false)

        layer := v.ControlLayer(logicalDPI)
        gray := make([]byte, 0, side * side)

        for y := range side {
            for x := range side {
                c := layer.RGBAAt(x, y)

                if c.R != c.G || c.R != c.B || c.A != math.MaxUint8 {
                    t.Fatalf("unexpected color at %d,%d: %+v", x, y, c)
                }

                gray = append(gray, c.R)
            }
        }

        if got := crc32.ChecksumIEEE(gray); got != sample.expected {
            t.Errorf("style %d state %d has shades %#x, expected %#x",
                sample.kind, sample.state, got, sample.expected)
        }
    }
}

// TestWindowFontParity checks PP_FONTNAMESIZE on a plain and floating
// parent. Returning the em size as points changes the next layout pass.
func TestWindowFontParity(t *testing.T) {
    const (
        name     = "8.Helv" // OS/2 presentation parameter in points.
        capacity = 32       // Room for a terminated point-size.face value.
    )

    m := newAPIMachine(t)
    tool := m.next()
    m.parents[tool] = hwndDesktop
    m.systemClasses[tool] = wcFrame
    m.values[pair{tool, qwlStyle}] = fsNoMoveWithOwner | fsDlgBorder
    m.floating = tool

    for _, parent := range []int{m.clientHWND, tool} {
        control := m.next()
        m.parents[control] = parent

        m.setWindowFont(parent, name)
        m.queryWindowFont(params{control, ppFontNameSize, 0, nullPointer, capacity, rasterPage})

        if got := m.text(rasterPage); got != name || m.face(control) != m.face(m.clientHWND) {
            t.Fatalf("font for parent %#x became %q (%+v)", parent, got, m.face(control))
        }
    }
}
