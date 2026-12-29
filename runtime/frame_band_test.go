package pm

import (
    "slices"
    "testing"
)

// TestFrameBand exercises an unnamed frame with no toolbar buttons or
// application-specific commands. The two toolbar entries share a control ID
// with a client editor but retain separate origins, text and focus.
func TestFrameBand(t *testing.T) {
    const (
        width       = 480 // Logical PM pels in the synthetic frame.
        height      = 210
        left        = 80
        bottom      = 27
        stripHeight = 32
        innerHeight = 24
        innerY      = 4
        firstX      = 48
        secondX     = 214
        innerWidth  = 158
        fieldWidth  = 140
        fieldHeight = 20
        inset       = 2
        clientX     = 11
        movedX      = 244
        duplicate   = 0xd81 // Deliberately reused QWS_ID under different parents.
        both        = 2     // Visible toolbar editors.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.imports = []boundImport{{flatExport: &flatExport{name: "Panel", call: (*Machine).winDefWindowProc}}}
    frame, client := m.frameHWND, m.clientHWND
    m.parents[frame] = hwndDesktop
    m.parents[client] = frame
    m.children[pair{frame, fidClient}] = client
    m.frameFlags = fcfDlgBorder
    m.workerFrame = false
    m.sizes[frame] = pair{width, height}
    m.sizes[client] = pair{width - left, height}
    m.origins[client] = pair{left, bottom}
    panel := routingChild(m, frame, pair{0, bottom}, pair{left, height})
    strip := routingChild(m, frame, pair{0, bottom + height}, pair{width, stripHeight})
    a := routingChild(m, strip, pair{firstX, innerY}, pair{innerWidth, innerHeight})
    b := routingChild(m, strip, pair{secondX, innerY}, pair{innerWidth, innerHeight})
    m.Labels = []TextRun{{Window: panel, Text: "Side"}, {Window: strip, Text: "Mode"}}

    field := func(parent, x int, text string) int {
        h := m.childWindow(params{
            parent, systemClassPrefix | wcEntryField, nullPointer, wsVisible,
            x, inset, fieldWidth, fieldHeight, parent, hwndTop, duplicate,
        })
        m.titles[h] = text

        return h
    }

    first := field(a, inset, "alpha")
    body := field(client, clientX, "other")
    m.formatted = true

    m.layoutToolbar()

    check := func(count int) *ClientView {
        t.Helper()

        view := m.Browser()

        if view == nil || view.Width != width || !view.Dialog || view.Strip == nil ||
            m.ToolbarHeight() != stripHeight || len(view.Strip.Fields) != count {
            t.Fatalf("missing frame, dialog state or %d toolbar fields", count)
        }

        if len(view.Fields) != 1 || view.Fields[0].Handle != body || view.Fields[0].X != left + clientX ||
            !slices.ContainsFunc(view.Runs, func(run TextRun) bool { return run.Window == panel && run.Text == "Side" }) ||
            !slices.ContainsFunc(view.ToolText, func(run TextRun) bool { return run.Window == strip && run.Text == "Mode" }) {
            t.Fatal("client, side panel or top-level strip changed with editor count")
        }

        editor := view.Strip.Fields[0]

        if editor.Handle != first || editor.Text != "alpha" || editor.X != firstX + inset ||
            editor.Y != stripHeight - innerY - inset - fieldHeight {
            t.Fatal("first field geometry or value changed", editor)
        }

        return view.Strip
    }

    check(both - 1)

    second := field(b, inset, "beta")
    m.focus = second
    top := check(both)

    if top.Focus != second || top.Fields[1].Handle != second || top.Fields[1].Text != "beta" ||
        top.Fields[1].X != secondX + inset {
        t.Fatal("the second edit field lost its own position, value or focus")
    }

    m.setWindowPosition(params{b, hwndTop, movedX, innerY, 0, 0, swpMove})

    if got := check(both).Fields[1].X; got != movedX + inset {
        t.Fatalf("ancestor moved but entry stayed at %d", got)
    }

    m.showWindow(b, false)
    check(both - 1)
    m.showWindow(b, true)
    check(both)

    m.showWindow(strip, false)

    if v := m.Browser(); v == nil || v.Width != width || v.Strip != nil || m.ToolbarHeight() != 0 {
        t.Fatal("hiding the upper strip removed the side panel or left stale fields")
    }
}
