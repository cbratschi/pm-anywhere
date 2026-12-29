package pm

import (
    "image"
    "slices"
    "testing"
)

// TestStockControlOrder compares two creation orders. A DLGTEMPLATE puts
// each new item at the bottom. WinCreateWindow accepts HWND_TOP instead.
// Changing only the sibling order must affect the caption and mouse together.
func TestStockControlOrder(t *testing.T) {
    const (
        firstID = 100 // Distinct dialog control IDs, unrelated to stacking.
        nextID  = 101
        left    = 11 // Odd origins and an odd width exercise rounded device edges.
        bottom  = 18
        width   = 43
        height  = 27
        x       = left + width / 2
        y       = apiSurfaceExtent - 1 - bottom - height / 2
    )

    for _, template := range []bool{false, true} {
        m := newAPIMachine(t)
        client := m.clientHWND
        create := func(id int, title string) int {
            if template {
                return m.addSystemControl(id, wcButton, bsPushButton, title, left, bottom, width, height)
            }

            h := m.winCreateWindow(params{
                client, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
                left, bottom, width, height, client, hwndTop, id,
            })
            m.titles[h] = title

            return h
        }

        first := create(firstID, "One")
        second := create(nextID, "Two")
        front := second

        if template {
            front = first
        }

        check := func(visible, pressed int) {
            t.Helper()

            if m.winQueryWindow(params{client, qwTop}) != visible {
                t.Fatal("the setup changed the PM sibling order")
            }

            view := m.Canvas()

            var labels []string

            for _, run := range view.Runs {
                labels = append(labels, run.Text)
            }

            if !slices.Equal(labels, []string{m.titles[visible]}) {
                t.Fatalf("template %v displayed %q instead of only %q", template, labels, m.titles[visible])
            }

            m.PressButton(x, y)

            if m.pressed != pressed {
                t.Fatalf("template %v pressed %#x with %#x on top, want %#x", template, m.pressed, visible, pressed)
            }

            m.clearPress()
        }

        check(front, front)
        m.setWindowPosition(params{second, hwndBottom, 0, 0, 0, 0, swpZOrder})
        check(first, first)
        m.setWindowPosition(params{second, hwndTop, 0, 0, 0, 0, swpZOrder})
        check(second, second)

        m.Disabled[second] = true

        check(second, nullHandle)
    }
}

// TestControlRegions compares the painter's disjoint spans with one full
// face, two abutting strips, and two strips separated by a single pel.
// A nil result covers the entire control. A non-nil empty clip hides it.
func TestControlRegions(t *testing.T) {
    const (
        cell = 13 // Odd size in pels to keep fractional edges distinct.
        gap  = 1  // One obscured pel is enough to separate two clips.
    )

    face := image.Rect(cell, cell, cell * 3, cell * 3)
    upper := image.Rect(cell, cell, cell * 3, cell * 2)
    lower := upper.Add(image.Pt(0, cell))

    if all := controlRegion(face, []image.Rectangle{lower, upper}); all != nil {
        t.Fatal("split full face kept a partial clip", all)
    }

    if none := controlRegion(face, nil); none == nil || len(none) != 0 {
        t.Fatal("fully covered control has a visible fragment", none)
    }

    left := image.Rect(cell, cell, cell * 2, cell * 2)
    right := left.Add(image.Pt(cell, 0))

    if half := controlRegion(face, []image.Rectangle{right, left}); !slices.Equal(half, []image.Rectangle{upper}) {
        t.Fatal("adjacent spans did not merge", half)
    }

    lower.Min.Y += gap
    split := controlRegion(face, []image.Rectangle{lower, right, left})

    if !slices.Equal(split, []image.Rectangle{upper, lower}) {
        t.Fatal("the covered line changed after joining adjacent spans", split)
    }
}

// TestSiblingExposure checks both directions of a swap. Raising a clipped
// window and lowering its occluder expose the same intersection in the new
// front window's local coordinates. No unrelated window should repaint.
func TestSiblingExposure(t *testing.T) {
    const (
        left   = 8 // Origin of the first panel relative to the client.
        bottom = 12
        shiftX = 21 // Unequal offsets make swapped axes and parent coordinates visible.
        shiftY = 7
        width  = 32
        height = 36
    )

    for _, move := range []int{hwndTop, hwndBottom} {
        m := newCallbackMachine(t, []byte{nearReturn})
        parent := m.clientHWND
        size := pair{width, height}
        back := routingChild(m, parent, pair{left, bottom}, size)
        front := routingChild(m, parent, pair{left + shiftX, bottom + shiftY}, size)
        moved := back

        //positioning now delivers WM_ADJUSTWINDOWPOS before the sibling swap
        for _, handle := range []int{back, front} {
            m.procs[handle] = rasterPage
            m.values[pair{handle, qwlStyle}] |= wsClipSiblings
        }

        if move == hwndBottom {
            moved = front
        }

        m.setWindowPosition(params{moved, move, 0, 0, 0, 0, swpZOrder})

        exposed := image.Rect(shiftX, shiftY, width, height)

        if !slices.Equal(m.updateParts(back), []image.Rectangle{exposed}) ||
            len(m.updateParts(front)) != 0 || len(m.updateParts(parent)) != 0 {
            t.Fatalf("SWP_ZORDER %#x exposed %v on back and %v on front", move, m.updateParts(back), m.updateParts(front))
        }

        m.finishUpdate(back)
        m.setWindowPosition(params{moved, move, 0, 0, 0, 0, swpZOrder})

        if len(m.updateParts(back)) != 0 || len(m.updateParts(front)) != 0 {
            t.Fatal("unchanged order damaged a sibling")
        }
    }
}
