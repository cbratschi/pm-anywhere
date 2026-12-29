package pm

import "testing"

// routingChild adds a guest-painted child with no resource ID. Synthetic
// geometry makes hidden and clipped siblings observable without a host.
func routingChild(m *Machine, parent int, origin, size pair) int {
    const firstImport = 0 // The synthetic guest has one window procedure.

    h := m.next()
    m.parents[h] = parent
    m.procs[h] = trapAddress(firstImport)
    m.origins[h], m.sizes[h] = origin, size
    m.values[pair{h, qwlStyle}] = wsVisible

    return h
}

// TestFrameRoutingGeometry gives overlapping children arbitrary handles.
// A second visible editor makes designation as a single field ambiguous.
func TestFrameRoutingGeometry(t *testing.T) {
    const (
        barHeight   = 28 // All synthetic dimensions are logical PM pels.
        fieldWidth  = 100
        captionSize = 40
        buttonWidth = 24
        editHeight  = 18
        paneHeight  = 120
        edgeSliver  = 2 // Only two columns of the larger pane are visible.
        hiddenStyle = 0 // No WS_VISIBLE.
    )

    m := newAPIMachine(t)
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    m.sizes[m.clientHWND] = pair{defaultClientWidth, defaultClientHeight}
    width, height := m.sizes[m.clientHWND][0], m.sizes[m.clientHWND][1]
    strip := routingChild(m, m.frameHWND, pair{0, height}, pair{width, barHeight})
    button := routingChild(m, strip, pair{width - buttonWidth, 0}, pair{buttonWidth, barHeight})
    m.systemClasses[button] = wcButton
    m.Buttons = []Button{{Handle: button}}
    label := routingChild(m, strip, pair{}, pair{captionSize, barHeight})
    m.titles[label] = "Search"
    field := routingChild(m, strip, pair{captionSize, 0}, pair{fieldWidth, barHeight})
    first := routingChild(m, field, pair{}, pair{fieldWidth, editHeight})
    m.systemClasses[first] = wcEntryField
    clipped := routingChild(m, strip, pair{width, 0}, pair{fieldWidth, barHeight})
    second := routingChild(m, clipped, pair{}, pair{fieldWidth, editHeight})
    m.systemClasses[second] = wcEntryField

    if caption, control, entry := m.navigation(); caption != label || control != field || entry != first {
        t.Fatalf("offscreen editor displaced the visible one: %d %d %d", caption, control, entry)
    }

    m.origins[clipped] = pair{captionSize + fieldWidth, 0}

    if caption, control, entry := m.navigation(); caption != nullHandle || control != nullHandle || entry != nullHandle {
        t.Fatal("two visible editors were collapsed into a single navigation field")
    }

    m.values[pair{second, qwlStyle}] = hiddenStyle

    if _, _, entry := m.navigation(); entry != first {
        t.Fatal("hidden editor blocked the visible one")
    }

    small := routingChild(m, m.clientHWND, pair{}, pair{fieldWidth, paneHeight})
    large := routingChild(m, m.clientHWND, pair{edgeSliver - width, 0}, pair{width, height})
    fixed := routingChild(m, m.clientHWND, pair{}, pair{width, height})
    m.systemClasses[fixed] = wcStatic

    if m.customPane(m.clientHWND) != small || m.childArea(large) != edgeSliver * height {
        t.Fatal("unclipped dimensions or a subclassed stock control took over the client")
    }

    m.origins[large] = pair{}

    if m.customPane(m.clientHWND) != large {
        t.Fatal("newly visible pane was ignored")
    }

    m.values[pair{large, qwlStyle}] = hiddenStyle

    if m.customPane(m.clientHWND) != small {
        t.Fatal("hidden pane kept receiving input")
    }
}

// TestFrameRoutingPopup follows two nested desktop windows and restores
// the actual prior control, with a client fallback when it becomes stale.
func TestFrameRoutingPopup(t *testing.T) {
    const (
        fieldWidth  = 130 // Guest control and popup dimensions in PM pels.
        fieldHeight = 22
        popupHeight = 80
        hiddenStyle = 0 // WS_VISIBLE explicitly cleared.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.imports = []boundImport{{flatExport: &flatExport{name: "PopupControl", call: (*Machine).winDefWindowProc}}}
    m.parents[m.clientHWND] = m.frameHWND
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND
    field := routingChild(m, m.clientHWND, pair{}, pair{fieldWidth, fieldHeight})
    popup := routingChild(m, hwndDesktop, pair{}, pair{fieldWidth, popupHeight})
    submenu := routingChild(m, hwndDesktop, pair{}, pair{fieldWidth, popupHeight})

    for _, reason := range []string{"active", "disabled", "hidden", "destroyed"} {
        m.Disabled[field] = false
        m.values[pair{field, qwlStyle}] = wsVisible
        m.destroying[field] = false

        m.winSetFocus(params{hwndDesktop, field})
        m.winFocusChange(params{hwndDesktop, popup})
        m.winSetFocus(params{hwndDesktop, submenu})

        if m.popupFocus != field || m.popupWindow() != submenu {
            t.Fatal("nested popup forgot the original focus")
        }

        want := m.clientHWND

        switch reason {
            case "active":
                want = field

            case "disabled":
                m.Disabled[field] = true

            case "hidden":
                m.values[pair{field, qwlStyle}] = hiddenStyle

            case "destroyed":
                m.destroying[field] = true
        }

        if err := m.DismissPopup(); err != nil || m.focus != want || m.popupFocus != nullHandle {
            t.Fatalf("%s focus %d, expected %d after dismissal: %v", reason, m.focus, want, err)
        }
    }
}
