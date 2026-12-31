package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestStaticLabelMargins compares adjacent label glyphs with and without an
// overlapping layout margin. A requested background still covers that margin.
func TestStaticLabelMargins(t *testing.T) {
    const (
        captionID = 601 // Independent sibling windows in a stock dialog.
        valueID   = 602
        groupID   = 603 // Transparent group surrounding both captions.
        origin    = 0   // Lower-left corner, in PM pels.
        valueX    = 44  // The label's final dialog unit overlaps the value.
        height    = 16
        overlap   = pixelsPerDialogUnit
        value     = "378"
        clearBits = 0 // Restore default left alignment or sibling painting.
    )

    m := newAPIMachine(t)

    m.addSystemControl(groupID, wcStatic, ssGroupBox, "Group", origin, origin, apiSurfaceExtent, apiSurfaceExtent)

    caption := m.addSystemControl(captionID, wcStatic, ssText, "Port", origin, origin, valueX + overlap, height)
    field := m.addSystemControl(
        valueID, wcStatic, ssText, value,
        valueX, origin, apiSurfaceExtent - valueX, height,
    )

    check := func(clipped bool) {
        t.Helper()

        for _, run := range m.Canvas().Runs {
            if run.Window != field {
                continue
            }

            if run.Text != value || run.Left() != valueX || clipped && run.clip.Min.X != overlap ||
                !clipped && !run.clip.Empty() {
                t.Fatalf("field at %d has clip %v with clipping %t", run.Left(), run.clip, clipped)
            }

            return
        }

        t.Fatal("missing neighboring label")
    }

    check(false)

    //a foreground color leaves the unused margin clear
    m.storeParameter(pair{caption, ppForegroundColorIndex}, le.AppendUint32(nil, clrRed))

    check(false)

    //right alignment moves the caption itself across the value
    m.setWindowStyle(caption, dtRight, dtRight)

    check(true)

    m.setWindowStyle(caption, clearBits, dtRight)
    m.setWindowStyle(field, wsClipSiblings, wsClipSiblings)

    check(true)

    m.setWindowStyle(field, clearBits, wsClipSiblings)
    m.storeParameter(pair{caption, ppBackgroundColorIndex}, le.AppendUint32(nil, clrBlue))

    check(true)

    delete(m.windows.parameters, pair{caption, ppBackgroundColorIndex})
    m.storeParameter(pair{m.clientHWND, ppBackgroundColor}, le.AppendUint32(nil, uint32(pmColor(clrBlack))))

    check(true)
}

// TestLabelOverEntry compares an entry under the unused bottom of a plain
// caption with the same field in isolation. A real background or an explicit
// sibling clip must still occlude the entry in the overlapping strip.
func TestLabelOverEntry(t *testing.T) {
    const (
        labelID     = 604 // Synthetic siblings in dialog declaration order.
        entryID     = 605
        inset       = 6 // Logical pels from the left and lower edges of the client.
        width       = apiSurfaceExtent - 2 * inset
        height      = 24 // A system cell plus both ES_MARGIN insets.
        labelHeight = 16
        overlap     = pixelsPerDialogUnit // One dialog unit of the outer bevel.
        scaled      = logicalDPI * 3 / 2  // 150 percent zoom.
        retina      = logicalDPI * 2
        clearBits   = 0 // Allow sibling overpainting again.
    )

    m := newAPIMachine(t)
    label := m.addSystemControl(
        labelID,
        wcStatic,
        ssText,
        "Name",
        inset,
        inset + height - overlap,
        width / 2,
        labelHeight,
    )
    field := m.addSystemControl(entryID, wcEntryField, entryMargin, "ABC", inset, inset, width, height)

    m.showWindow(label, false)

    reference := m.Canvas()

    m.showWindow(label, true)

    check := func(occluded bool) {
        t.Helper()

        view := m.Canvas()

        for _, dpi := range []int{logicalDPI, scaled, retina} {
            area := scaledImage(inset, view.Height - inset - height, width, overlap, dpi)
            actual := image.NewRGBA(area)
            expected := image.NewRGBA(area)

            view.PaintAtDPI(actual, dpi)
            reference.PaintAtDPI(expected, dpi)

            if bytes.Equal(actual.Pix, expected.Pix) == occluded {
                t.Fatalf("entry bevel at %d dpi, expected occlusion %t", dpi, occluded)
            }
        }
    }

    check(false)
    m.setWindowStyle(field, wsClipSiblings, wsClipSiblings)
    check(true)
    m.setWindowStyle(field, clearBits, wsClipSiblings)
    m.storeParameter(pair{label, ppBackgroundColorIndex}, le.AppendUint32(nil, clrBlue))
    check(true)
}

// TestStaticFrameCrossing compares a control with an isolated reference
// wherever a decorative outline intersects the face. Its exposed ends remain.
func TestStaticFrameCrossing(t *testing.T) {
    const (
        outlineID  = 511 // A foreground frame above a control in sibling order.
        fieldID    = 512
        side       = 60 // Dialog and control geometry in logical pels.
        x          = 8
        y          = 12
        width      = 46
        height     = 20
        frameY     = y + height / 2
        frameX     = 2
        fractional = logicalDPI * 3 / 2 // 150 percent display scale.
        retina     = logicalDPI * 2     // Device pixels on a double-density display.
    )

    m := newAPIMachine(t)
    frame := m.addSystemControl(outlineID, wcStatic, ssFgndFrame, "", frameX, frameY, side, height)
    field := m.addSystemControl(fieldID, wcSpinButton, spbsJustCenter, "341", x, y, width, height)
    view := m.Canvas()

    if m.winQueryWindow(params{m.clientHWND, qwTop}) != frame {
        t.Fatal("decoration changed the guest's sibling order")
    }

    if item, _ := m.pickControl(m.clientHWND, m.clientItems(), x, frameY); item.Handle != field {
        t.Fatal("the border intercepted the field")
    }

    m.showWindow(frame, false)

    reference := m.Canvas()

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        full := image.NewRGBA(view.deviceClient(dpi))
        sample := scaledImage(x, view.Height - y - height, width, height, dpi)
        actual := image.NewRGBA(sample)
        want := image.NewRGBA(sample)

        view.PaintAtDPI(full, dpi)
        view.PaintAtDPI(actual, dpi)
        reference.PaintAtDPI(want, dpi)

        if !bytes.Equal(actual.Pix, want.Pix) {
            t.Fatalf("decorative line crossed the spin face at %d dpi", dpi)
        }

        point := scaledImage(frameX, view.Height - frameY - height, side, height, dpi).Min

        if packedRGB(full.At(point.X, point.Y)) != pmColor(clrBlack) {
            t.Fatalf("missing exposed outline at %d dpi", dpi)
        }
    }
}

// TestGroupBoxCheckbox compares a checkbox in a group caption with the same
// checkbox in isolation. The dialog puts the empty group above it in Z order.
func TestGroupBoxCheckbox(t *testing.T) {
    const (
        frameID = 513 // Sibling windows in a dialog template.
        checkID = 514
        inset   = 2 // The group sits just inside the test surface, in PM pels.
        side    = apiSurfaceExtent - 2 * inset
        margin  = 10 // Room for an exposed rule on each side of the checkbox.
        height  = 18 // Checkbox height in PM pels.
        width   = side - 2 * margin
        x       = inset + margin
        y       = inset + side - height
        scaled  = logicalDPI * 3 / 2 // 150 percent display scale.
        retina  = logicalDPI * 2     // Double-density display.
    )

    m := newAPIMachine(t)
    frame := m.addSystemControl(frameID, wcStatic, ssGroupBox, "", inset, inset, side, side)
    check := m.addSystemControl(checkID, wcButton, bsAutoCheckbox, "On", x, y, width, height)
    view := m.Canvas()

    if m.winQueryWindow(params{m.clientHWND, qwTop}) != frame {
        t.Fatal("group moved behind its caption in the guest")
    }

    if item, _ := m.pickControl(m.clientHWND, m.clientItems(), x, y + height / 2); item.Handle != check {
        t.Fatal("group intercepted the checkbox")
    }

    m.showWindow(frame, false)

    reference := m.Canvas()

    for _, dpi := range []int{logicalDPI, scaled, retina} {
        top := view.Height - y - height
        unchanged := func(sample image.Rectangle) bool {
            actual := image.NewRGBA(sample)
            isolated := image.NewRGBA(sample)

            view.PaintAtDPI(actual, dpi)
            reference.PaintAtDPI(isolated, dpi)

            return bytes.Equal(actual.Pix, isolated.Pix)
        }

        if !unchanged(scaledImage(x, top, width, height, dpi)) {
            t.Fatalf("group rule crossed the checkbox at %d dpi", dpi)
        }

        //sample the horizontal rule without including the right edge
        if unchanged(scaledImage(x + width, top, margin / 2, height, dpi)) {
            t.Fatalf("missing exposed group rule at %d dpi", dpi)
        }
    }
}
