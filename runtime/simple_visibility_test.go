package pm

import "testing"

// TestSimpleComboVisibility enables and hides the implicit CBS_SIMPLE children
// independently. Their visible style must survive WM_ENABLE and the parent
// must publish its selected row again when the list becomes interactive.
func TestSimpleComboVisibility(t *testing.T) {
    const (
        id       = 286 // Synthetic combo with room for an entry and two rows.
        origin   = 0
        height   = 3 * registryHeight
        selected = 0
        label    = "Selected"
        count    = 1
    )

    m := newAPIMachine(t)
    m.sizes[m.clientHWND] = pair{defaultClientWidth, defaultClientHeight}

    parent := m.winCreateWindow(params{
        m.clientHWND,
        systemClassPrefix | wcComboBox,
        nullPointer,
        wsVisible | cbsSimple,
        origin,
        origin,
        registryWidth,
        height,
        m.clientHWND,
        hwndTop,
        id,
    })
    list := m.winWindowFromID(params{parent, comboListID})
    edit := m.winWindowFromID(params{parent, comboEditID})

    m.putText(rasterPage, label, guestPathBytes)

    if m.send(list, lmInsertItem, selected, rasterPage) != selected ||
        m.send(parent, lmSelectItem, selected, pmTrue) != pmTrue {
        t.Fatal("cannot select the test row")
    }

    for _, child := range []int{list, edit} {
        if m.winQueryWindowULong(params{child, qwlStyle}) & wsVisible == 0 ||
            m.winIsWindowVisible(params{child}) != pmTrue {
            t.Fatalf("CBS_SIMPLE child %#x lacks WS_VISIBLE", child)
        }

        for _, enabled := range []int{pmFalse, pmTrue} {
            if m.winEnableWindow(params{child, enabled}) != pmTrue ||
                m.winIsWindowEnabled(params{child}) != enabled ||
                m.winIsWindowVisible(params{child}) != pmTrue ||
                m.send(parent, cbmIsListShowing, unusedParam, unusedParam) != pmTrue {
                t.Fatalf("WinEnableWindow(%#x, %d) changed visibility", child, enabled)
            }
        }
    }

    if m.winShowWindow(params{list, pmFalse}) != pmTrue ||
        m.winEnableWindow(params{list, pmFalse}) != pmTrue ||
        m.winEnableWindow(params{list, pmTrue}) != pmTrue ||
        m.send(parent, cbmIsListShowing, unusedParam, unusedParam) != pmFalse ||
        m.winIsWindowVisible(params{edit}) != pmTrue ||
        m.winShowWindow(params{list, pmTrue}) != pmTrue {
        t.Fatal("explicit list visibility was lost or affected the entry")
    }

    if m.winShowWindow(params{parent, pmFalse}) != pmTrue ||
        m.winIsWindowVisible(params{list}) != pmFalse ||
        m.winQueryWindowULong(params{list, qwlStyle}) & wsVisible == 0 ||
        m.winShowWindow(params{parent, pmTrue}) != pmTrue ||
        m.send(parent, cbmIsListShowing, unusedParam, unusedParam) != pmTrue {
        t.Fatal("parent visibility overwrote the list's own visible style")
    }

    //WinProcessDlg builds one frame item for the compound control
    m.dialogItems = m.frameItems(m.clientHWND)

    m.positionDialogItems(m.clientHWND)

    const (
        controlCount = 1 // Only the combo participates in frame stacking.
        fieldCount   = 2 // Its entry and list both need a host field.
    )

    if len(m.dialogItems) != controlCount || m.dialogItems[0].Handle != parent {
        t.Fatal("implicit children were promoted to independent frame controls")
    }

    if view := m.Canvas(); view != nil && len(view.Fields) == fieldCount &&
        view.Fields[0].Handle == parent && view.Fields[0].Editable {
        for _, field := range view.Fields {
            if field.Handle == list && field.Selected == selected &&
                len(field.Choices) == count && field.Choices[selected] == label {
                return
            }
        }
    }

    t.Fatal("the shared client lost the selected row after re-enabling the list")
}
