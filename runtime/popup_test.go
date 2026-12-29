package pm

import "testing"

// clickAddressCaption presses inside the actual caption in the unmodified
// File Browser fixture. The application owns the resulting bookmark menu.
func clickAddressCaption(m *Machine) error {
    box := m.Browser().Caption
    x, y := box.X + box.W / 2, -box.Y - box.H / 2

    if err := m.BeginDrag(x, y, noModifiers); err != nil {
        return err
    }

    return m.DragTo(x, y, true)
}

// clickAddressArrow activates the visible space to the right of the entry.
// The guest decides which popup, if any, should receive focus.
func clickAddressArrow(m *Machine) error {
    view := m.Browser()
    field := view.Field
    start := view.Entry.X + view.Entry.W
    x, y := (start + field.X + field.W) / 2, -field.Y - field.H / 2

    if err := m.BeginDrag(x, y, noModifiers); err != nil {
        return err
    }

    return m.DragTo(x, y, true)
}

// TestPopupKeyboardReopen closes a window through WM_CHAR, leaving the
// guest to move it under HWND_OBJECT before it reuses the same window.
// The next focus change must repaint it even if the size did not change.
func TestPopupKeyboardReopen(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for _, step := range []string{"initial", "reopened"} {
        if err := clickAddressCaption(m); err != nil {
            t.Fatal(err)
        }

        menu := m.Browser().Popup

        if menu == nil || len(menu.Marks) == 0 || len(menu.Runs) == 0 || len(menu.Icons) == 0 {
            t.Fatalf("missing %s menu content", step)
        }

        if err := m.Key(noCharacter, vkEsc, noModifiers); err != nil {
            t.Fatal(err)
        }

        if m.focus == menu.Handle || m.parents[menu.Handle] != hwndObject {
            t.Fatalf("focus on a detached %s menu", step)
        }
    }
}

// popupRow returns a point inside a visible label in the English File Browser
// fixture. The guest still hit-tests the click and builds the resulting menu.
func popupRow(t *testing.T, menu *PopupView, title string) pair {
    t.Helper()

    if menu != nil {
        for _, row := range menu.Runs {
            if row.Text == title {
                return pair{row.X + 1, row.Y + row.Font.Metrics().Height() / 2}
            }
        }
    }

    t.Fatalf("missing popup row %q", title)

    return pair{}
}

// TestBookmarkContext opens the original guest menu without a preceding move,
// then replaces a live submenu. A delayed event for a dismissed popup must
// never affect a newly opened one or change the desktop pointer.
func TestBookmarkContext(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := clickAddressCaption(m); err != nil {
        t.Fatal(err)
    }

    root := m.Browser().Popup
    link := popupRow(t, root, "My Homepage")
    settings := popupRow(t, root, "Settings")

    if err := m.PopupContextAt(root.Handle, link[0], link[1]); err != nil {
        t.Fatal(err)
    }

    first := m.Browser().Popup

    popupRow(t, first, "Edit...")

    if first.Handle == root.Handle || len(first.Parents) != 1 ||
        first.Parents[0].Handle != root.Handle || len(first.Marks) == 0 {
        t.Fatal("context menu lost its owner or its first paint")
    }

    if err := m.PopupKey(vkEsc); err != nil {
        t.Fatal(err)
    }

    if m.popupWindow() != root.Handle {
        t.Fatal("Escape did not return to Bookmarks")
    }

    if err := m.PopupMove(root.Handle, settings[0], settings[1]); err != nil {
        t.Fatal(err)
    }

    if err := advanceTimer(t, m, root.Handle); err != nil {
        t.Fatal(err)
    }

    submenu := m.Browser().Popup

    popupRow(t, submenu, "General")

    if err := m.PopupContextAt(root.Handle, link[0], link[1]); err != nil {
        t.Fatal(err)
    }

    current := m.Browser().Popup

    popupRow(t, current, "Insert...")

    if len(current.Parents) != 1 || current.Parents[0].Handle != root.Handle {
        t.Fatal("the previous submenu stayed open")
    }

    pointer := m.pointer

    if err := m.PopupContextAt(submenu.Handle, link[0], link[1]); err != nil {
        t.Fatal(err)
    }

    if err := m.PopupContextAt(current.Handle, current.W, current.H); err != nil {
        t.Fatal(err)
    }

    if m.pointer != pointer || m.popupWindow() != current.Handle {
        t.Fatal("a stale or out-of-bounds click changed the active popup")
    }

    if err := m.DismissPopup(); err != nil {
        t.Fatal(err)
    }

    if m.popupWindow() != nullHandle || m.desktopChild(root.Handle) != nullHandle {
        t.Fatal("focus loss left the popup or its parent on the desktop")
    }
}

// TestBookmarkEdit reopens a dismissed menu without hovering, then exercises
// Escape and Enter in the original dialog. The change stays in the
// test machine's virtual drive and is discarded when the guest exits.
func TestBookmarkEdit(t *testing.T) {
    const (
        original    = "My Homepage"
        replacement = "Local Bookmark"
        noCharacter = 0  // This key event contains a virtual key only.
        noModifiers = 0  // No KC_SHIFT, KC_CTRL, or KC_ALT.
        entryText   = -1 // SetField receives a text edit.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    owner := m.Presentation

    if err := clickAddressCaption(m); err != nil {
        t.Fatal(err)
    }

    first := m.Browser().Popup

    popupRow(t, first, original)

    if err := m.DismissPopup(); err != nil {
        t.Fatal(err)
    }

    if err := clickAddressCaption(m); err != nil {
        t.Fatal(err)
    }

    menu := m.Browser().Popup

    if menu == nil || menu.Handle != first.Handle || len(menu.Marks) == 0 ||
        len(menu.Runs) != len(first.Runs) {
        t.Fatal("reopening the same menu required a mouse move to paint")
    }

    for _, key := range []int{vkEsc, vkEnter} {
        link := popupRow(t, menu, original)

        if err := m.PopupContextAt(menu.Handle, link[0], link[1]); err != nil {
            t.Fatal(err)
        }

        context := m.Browser().Popup
        edit := popupRow(t, context, "Edit...")

        if err := m.PopupClickAt(context.Handle, edit[0], edit[1]); err != nil {
            t.Fatal(err)
        }

        if !m.Modal() || m.ModalOwner() != owner || m.Title() != "Bookmark" {
            t.Fatal("WinProcessDlg did not suspend the menu owner")
        }

        field := bookmarkNameField(t, m)

        if err := m.SetField(field.Handle, replacement, entryText); err != nil {
            t.Fatal(err)
        }

        if err := m.Key(noCharacter, key, noModifiers); err != nil {
            t.Fatal(err)
        }

        if m.Modal() || m.Presentation != owner || m.popupWindow() != first.Handle {
            t.Fatal("closing the editor did not restore the original bookmark menu")
        }

        menu = m.Browser().Popup
    }

    popupRow(t, menu, replacement)
}

// bookmarkNameField checks that all fields fit and that the three static
// labels retain their identities even though PMApp gives them the same ID.
func bookmarkNameField(t *testing.T, m *Machine) FieldView {
    t.Helper()

    labels := map[string]bool{"Name: ": false, "Link: ": false, "Description: ": false}
    canvas := m.Canvas()

    if canvas == nil || !canvas.Dialog || len(canvas.Fields) != len(labels) {
        t.Fatal("expected a field for every bookmark property")
    }

    for _, item := range m.clientItems() {
        if item.X < 0 || item.Y < 0 ||
            item.X + item.W > canvas.Width || item.Y + item.H > canvas.Height {
            t.Fatalf("control %d extends beyond the dialog", item.Handle)
        }

        if item.Class == wcStatic && m.windowID(item.Handle) != wordMask {
            t.Fatal("lost the shared static control ID")
        }
    }

    for _, run := range canvas.Runs {
        if _, ok := labels[run.Text]; ok {
            labels[run.Text] = true
        }
    }

    for text, found := range labels {
        if !found {
            t.Fatalf("missing bookmark label %q", text)
        }
    }

    for _, field := range canvas.Fields {
        if field.Text == "My ~Homepage" {
            return field
        }
    }

    t.Fatal("canceling a bookmark edit changed the stored name")

    return FieldView{}
}
