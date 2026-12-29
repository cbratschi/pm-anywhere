package pm

import (
    "image"
    "testing"
)

// TestButtonPalette exercises a legacy indexed background, inherited PM
// button colors and the pressed and borderless variants at logical size.
func TestButtonPalette(t *testing.T) {
    const (
        id     = 73 // Local push-button identifier in this synthetic dialog.
        width  = 50 // Logical pels, with a central sample well inside the rim.
        height = 24
        center = width / 2
        bevel  = 2        // First pel of the raised highlight inside the default outline.
        parent = 0x154464 // Explicitly different RGB values expose implicit recoloring.
        light  = 0xc3efed
        dark   = 0x562052
        local  = 0x018756
        edge   = 0 // First row, reserved for the default indicator.
    )

    p := newPresentation()
    button := p.addSystemControl(id, wcButton, bsPushButton | bsDefault, "Key", 0, 0, width, height)
    item := p.dialogItems[0]
    face := pair{p.clientHWND, ppButtonBackgroundColor}

    p.storeParameter(face, le.AppendUint32(nil, parent))
    p.storeParameter(pair{p.clientHWND, ppButtonBorderDarkColor}, le.AppendUint32(nil, dark))
    p.storeParameter(pair{button, ppButtonBorderLightColor}, le.AppendUint32(nil, light))

    if color := p.buttonParameterColor(button, ppButtonBackgroundColor, dark); color != parent {
        t.Fatalf("inherited button color = %#x", color)
    }

    p.storeParameter(pair{button, ppBackgroundColorIndex}, le.AppendUint32(nil, clrDarkBlue))

    for _, pressed := range []bool{false, true} {
        view := &ClientView{Width: width, Height: height, Dialog: true}

        p.drawPushButton(view, item, edge, pressed)

        strip := image.NewRGBA(image.Rect(0, 0, width, height))
        top, bottom := light, dark

        view.paintControls(strip, logicalDPI)

        if pressed {
            top, bottom = bottom, top
        }

        if strip.RGBAAt(center, height / 2) != rasterColor(pmColor(clrDarkBlue)) ||
            strip.RGBAAt(center, edge) != rasterColor(pmColor(clrBlack)) ||
            strip.RGBAAt(center, bevel) != rasterColor(top) ||
            strip.RGBAAt(center, height - 1 - bevel) != rasterColor(bottom) {
            t.Fatalf("wrong face, default rim or bevel, pressed %t", pressed)
        }
    }

    p.storeParameter(pair{button, ppButtonBackgroundColor}, le.AppendUint32(nil, local))

    item.Style |= bsNoBorder
    view := &ClientView{Width: width, Height: height, Dialog: true}

    p.drawPushButton(view, item, edge, true)

    strip := image.NewRGBA(image.Rect(0, 0, width, height))

    view.paintControls(strip, logicalDPI)

    if strip.RGBAAt(center, height / 2) != rasterColor(local) ||
        strip.RGBAAt(center, edge) != rasterColor(local) {
        t.Fatal("borderless button lost the local PP_BUTTONBACKGROUNDCOLOR")
    }
}

// TestDialogParameters builds an unaligned DLGTITEM parameter list and
// verifies inheritance, per-line alignment and rejection of a bad tail.
func TestDialogParameters(t *testing.T) {
    const (
        prefix    = "DLG" // The first ULONG starts on an odd byte.
        spec      = "8.Helv\x00"
        helvEm    = 11 // Eight points rounded to logical screen pixels at 96 DPI.
        width     = 180
        height    = 64
        labelID   = 41
        lines     = 2
        alignment = ssText | dtCenter | dtVCenter | dtWordBreak
        paragraph = "First line\r\nSecond"
    )

    params := le.AppendUint32(nil, ppFontNameSize)
    params = le.AppendUint32(params, uint32(len(spec)))
    params = append(params, spec...)
    params = le.AppendUint32(params, ppForegroundColorIndex)
    params = le.AppendUint32(params, dwordBytes)
    params = le.AppendUint32(params, clrDarkBlue)
    template := le.AppendUint32([]byte(prefix), uint32(len(params)))
    template = append(template, params...)

    p := newPresentation()
    label := p.addSystemControl(labelID, wcStatic, alignment, paragraph, 0, 0, width, height)
    view := &ClientView{Width: width, Height: height, Dialog: true}

    //truncate only the second value, keeping the outer length consistent
    bad := append([]byte(nil), template[:len(template) - 1]...)

    le.PutUint32(bad[len(prefix):], uint32(len(params) - 1))
    p.dialogParameters(p.clientHWND, bad, len(prefix))
    p.dialogParameters(p.clientHWND, template, wordMask)

    if len(p.windows.parameters) != 0 {
        t.Fatal("incomplete list changed the inherited font")
    }

    p.dialogParameters(p.clientHWND, template, len(prefix))
    p.drawItem(view, p.dialogItems[0])

    font := logicalFace("Helv", helvEm)

    if p.face(label) != font || len(view.Runs) != lines {
        t.Fatalf("wrong inherited face or line count: %+v %+v", p.face(label), view.Runs)
    }

    lineHeight := font.Metrics().Height()
    top := (height - lines * lineHeight) / 2

    for i, run := range view.Runs {
        if run.Font != font || run.RGB() != pmColor(clrDarkBlue) ||
            run.Left() != (width - run.Width()) / 2 || run.Y != top + i * lineHeight {
            t.Fatalf("incorrectly aligned or colored text: %+v", run)
        }
    }
}

// TestChoiceGroupCaption checks that a checkbox clears the group-box rule
// behind its caption without erasing either end of the surrounding frame.
func TestChoiceGroupCaption(t *testing.T) {
    const (
        checkID = 43
        width   = 132
        height  = 22
        margin  = 12
        rule    = 1   // OS/2 cosmetic pen, in logical pixels.
        scaled  = 144 // 150 percent at 96 logical DPI.
        inset   = 4   // Sample on either side of the right edge of the checkbox.
    )

    p := newPresentation()
    view := &ClientView{Width: width, Height: height, Dialog: true}

    view.fillControl(0, height / 2, width, rule, pmColor(clrBlack))
    p.addSystemControl(
        checkID,
        wcButton,
        bsAutoCheckbox,
        "Sound",
        margin,
        0,
        width - 2 * margin,
        height,
    )

    p.drawItem(view, p.dialogItems[0])

    for _, dpi := range []int{logicalDPI, scaled} {
        bounds := image.Rect(0, 0, width * dpi / logicalDPI, height * dpi / logicalDPI)
        surface := image.NewRGBA(bounds)

        view.paintControls(surface, dpi)

        y := (height / 2 * dpi + logicalDPI / 2) / logicalDPI
        inside := (width - margin - inset) * dpi / logicalDPI
        outside := (width - margin + inset) * dpi / logicalDPI

        if surface.RGBAAt(inside, y) != rasterColor(p.controlFace()) ||
            surface.RGBAAt(outside, y) != rasterColor(pmColor(clrBlack)) {
            t.Fatalf("group rule crossed a checkbox or lost its outer edge at %d dpi", dpi)
        }
    }
}

// TestMissingDialogIcon checks that the host's small system symbol never
// becomes a guest pointer or replaces an explicit WM_SETICON selection.
func TestMissingDialogIcon(t *testing.T) {
    const (
        dialogID   = 100
        textID     = 101
        chosenIcon = 42
        width      = 80
        height     = 20
    )

    m := newAPIMachine(t)
    m.ResourceID = dialogID
    m.missingDialogIcon = true

    m.addSystemControl(textID, wcStatic, ssText, "Information", 0, 0, width, height)

    if m.FrameIconID() != systemFrameIcon || m.IconID() != dialogID {
        t.Fatal("missing resource did not select the small host system symbol")
    }

    m.frameIconMessage(m.frameHWND, wmSetIcon, resourcePointerBase + chosenIcon)

    if m.FrameIconID() != chosenIcon {
        t.Fatal("a guest-selected pointer lost priority")
    }

    m.frameIconMessage(m.frameHWND, wmSetIcon, nullPointer)

    if m.FrameIconID() != nullHandle {
        t.Fatal("explicit icon removal was ignored")
    }
}
