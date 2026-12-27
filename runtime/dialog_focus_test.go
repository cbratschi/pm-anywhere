package pm

import (
    "image"
    "testing"
)

// checkButtonFocus verifies all four inner edges and the gaps between
// consecutive marks in the rendered focus line at normal and enlarged DPI.
func checkButtonFocus(t *testing.T, view *ClientView) {
    t.Helper()

    const (
        edges       = 4 // Top, bottom and two vertical sides.
        normalDPI   = 96
        enlargedDPI = 144 // 150 percent, with the pen rounded to two device pixels.
    )

    var top Mark
    var count int

    for _, mark := range view.Marks {
        if mark.Dotted {
            count++

            if mark.W > top.W || mark.W == top.W && mark.Y < top.Y {
                top = mark
            }
        }
    }

    if count != edges || view.Focus == nullHandle {
        t.Fatalf("focus %#x has %d dotted edges", view.Focus, count)
    }

    for _, dpi := range []int{normalDPI, enlargedDPI} {
        px := func(value int) int {
            return (value * dpi + normalDPI / 2) / normalDPI
        }

        layer := image.NewRGBA(image.Rect(0, 0, px(view.Width), px(view.Height)))

        view.PaintAtDPI(layer, dpi)

        start, y := px(top.X), px(top.Y)
        stroke := px(top.H)

        if packedRGB(layer.At(start, y)) != pmColor(clrBlack) ||
            packedRGB(layer.At(start + stroke, y)) == pmColor(clrBlack) {
            t.Fatalf("focus line lost its first dot or gap at %d dpi", dpi)
        }
    }
}

// TestPMViewButtonFocus checks nested push-button groups in the original
// About dialog. Tab must stay on the controls and skip static rectangles.
func TestPMViewButtonFocus(t *testing.T) {
    const (
        about       = 1139 // Help > About PMView in the English trial.
        noChar      = 0    // Virtual keys without a CP850 character.
        noModifiers = 0
    )

    m, _ := pmViewPair(t)

    if err := m.Command(about); err != nil {
        t.Fatal(err)
    }

    for _, step := range []struct {
        key, modifiers int
        label          string
    }{
        {vkTab, noModifiers, "OK"},
        {vkTab, noModifiers, "~Order now"},
        {vkTab, noModifiers, "~How to order"},
        {vkTab, noModifiers, "OK"},
        {vkTab, kcShift, "~How to order"},
        {vkTab, noModifiers, "OK"},
    } {
        if err := m.Key(noChar, step.key, step.modifiers); err != nil {
            t.Fatal(err)
        }

        view := m.Canvas()

        if m.titles[view.Focus] != step.label {
            t.Fatalf("focused %q, want %q", m.titles[view.Focus], step.label)
        }

        checkButtonFocus(t, view)
    }

    if err := m.Key(noChar, vkEnter, noModifiers); err != nil {
        t.Fatal(err)
    }

    if m.Modal() {
        t.Fatal("Enter on OK did not close the About dialog")
    }
}

// TestStaticPalette checks indexed and direct overrides, including a black
// background on a label whose text is empty.
func TestStaticPalette(t *testing.T) {
    const (
        width     = 96 // Control rectangle in logical pixels.
        height    = 22
        textID    = 42 // Local identifier in this test dialog.
        alignment = ssText | dtRight | dtBottom
    )

    p := newPresentation()
    label := p.addSystemControl(textID, wcStatic, alignment, "Right", 0, 0, width, height)
    view := &ClientView{Width: width, Height: height, Dialog: true}

    // A foreground color index on the child overrides the parent's red RGB.
    p.windows.parameters = map[pair][]byte{
        {p.clientHWND, ppForegroundColor}: {0, 0, 255, 0},
        {label, ppForegroundColorIndex}:   {clrDarkBlue, 0, 0, 0},
        {label, ppBackgroundColor}:        {0, 0, 0, 0},
    }

    p.drawItem(view, p.dialogItems[0])

    run := view.Runs[0]

    if run.RGB() != pmColor(clrDarkBlue) || run.Left() + run.Width() != width ||
        run.Y + run.Font.Metrics().Height() != height {
        t.Fatalf("wrong static alignment or foreground %+v", run)
    }

    p.titles[label] = ""
    view.Marks = nil

    p.drawItem(view, p.dialogItems[0])

    if len(view.Marks) != 1 || view.Marks[0].RGB != pmColor(clrBlack) {
        t.Fatalf("missing empty label background %+v", view.Marks)
    }
}
