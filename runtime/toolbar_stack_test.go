package pm

import (
    "image"
    "slices"
    "testing"
)

// TestToolbarEntryStack swaps two overlapping controls with different
// presentation surfaces. Each pel belongs to one window only. The stock
// field's clip uses strip coordinates and the push keeps local coordinates.
func TestToolbarEntryStack(t *testing.T) {
    const (
        width     = 90 // Logical PM pels in a nested holder.
        height    = 24
        barHeight = 32
        left      = 23 // Nonzero offsets distinguish local and strip bounds.
        bottom    = 3
        top       = barHeight - bottom - height
        buttonX   = 31
        buttonW   = 18
        right     = buttonX + buttonW
        origin    = 0 // Lower left corner of the parent.
        stripID   = 31
        groupID   = 32
        duplicate = 33 // Independent HWNDs under the same owner.
        single    = 1  // One editable field, one separately hosted button.
    )

    m := newCallbackMachine(t, nil)
    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, systemClassPrefix | wcStatic})
    client := m.sizes[m.clientHWND]
    strip := m.winCreateWindow(params{
        frame, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        origin, client[1], client[0], barHeight, frame, hwndTop, stripID,
    })
    holder := m.winCreateWindow(params{
        strip, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        left, bottom, width, height, strip, hwndTop, groupID,
    })
    entry := m.winCreateWindow(params{
        holder, systemClassPrefix | wcEntryField, nullPointer, wsVisible,
        origin, origin, width, height, strip, hwndTop, duplicate,
    })
    m.formatted = true

    m.layoutToolbar()

    button := m.winCreateWindow(params{
        holder, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
        buttonX, origin, buttonW, height, strip, hwndTop, duplicate,
    })
    view := m.ToolbarContent()
    expected := []image.Rectangle{
        image.Rect(left, top, left + buttonX, top + height),
        image.Rect(left + right, top, left + width, top + height),
    }

    if view == nil {
        t.Fatal("missing toolbar surface")
    }

    if len(view.Fields) != single || view.Fields[0].Handle != entry ||
        !slices.Equal(view.Fields[0].Clips, expected) || len(m.Buttons) != single ||
        m.Buttons[0].Handle != button || m.Buttons[0].Clipped() {
        t.Fatal("an entry behind a button must expose exactly two parts", view.Fields, m.Buttons)
    }

    m.winSetWindowPos(params{entry, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

    view = m.ToolbarContent()

    if len(view.Fields) != single || view.Fields[0].Handle != entry || view.Fields[0].Clips != nil ||
        len(m.Buttons) != 0 {
        t.Fatal("the raised field did not cover the original button", view.Fields, m.Buttons)
    }

    m.winSetWindowPos(params{button, hwndTop, origin, origin, width, height, swpMove | swpSize})
    m.winSetWindowPos(params{entry, hwndTop, buttonX, origin, buttonW, height, swpMove | swpSize})

    view = m.ToolbarContent()
    expected = []image.Rectangle{
        image.Rect(origin, origin, buttonX, height),
        image.Rect(right, origin, width, height),
    }

    if len(view.Fields) != single || view.Fields[0].Clips != nil || len(m.Buttons) != single ||
        !slices.Equal(m.Buttons[0].VisibleParts(), expected) {
        t.Fatal("a button behind a field must preserve its own origin", view.Fields, m.Buttons)
    }

    for x := range width {
        point := image.Pt(left + x, bottom + height / 2)
        target := m.windowAt(strip, point, true)
        hit, _ := m.pickControl(strip, m.stripItems(strip), point.X, point.Y)
        expected := button

        if x >= buttonX && x < right {
            expected = entry
        }

        if target != expected || hit.Handle != expected {
            t.Fatalf("pel %v belongs to %#x, PM returned %#x and stock hit %#x", point, expected, target, hit.Handle)
        }
    }
}
