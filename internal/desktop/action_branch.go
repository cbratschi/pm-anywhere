package desktop

import (
    "slices"
    "strings"

    pm "pmanywhere/runtime"
)

// menuBranch remembers the installed direct children of a guest cascade.
// PM can insert, delete or reorder rows independently of caption changes.
type menuBranch struct {
    menu      string
    rows      []pm.Menu
    defaultID int
}

// fillActionBranch records action bars independently of temporary context menus.
func (w *window) fillActionBranch(name string, item pm.Menu, label func(string) string) {
    if !strings.HasPrefix(name, ".pmContext") {
        w.menuBranches[item.ID] = menuBranch{
            menu:      name,
            rows:      slices.Clone(item.Children),
            defaultID: item.DefaultID,
        }
    }

    w.fillMenu(name, item.Children, label)

    if item.DefaultID != 0 {
        call("defaultMenuItem", name, num(item.DefaultID))
    }
}

// sameActionRow checks structure only. Existing caption and state updates keep
// a tracked row in place without rebuilding its menu.
func sameActionRow(a, b pm.Menu) bool {
    return a.ID == b.ID && a.DefaultID == b.DefaultID &&
        (a.Label == "") == (b.Label == "") &&
        (len(a.Children) == 0) == (len(b.Children) == 0)
}

// refreshActionBranch replaces only a changed menu after WM_INITMENU.
// Keep the top-level heading, the active editor and all other menus intact.
func (w *window) refreshActionBranch(id int, items []pm.Menu) {
    old, ok := w.menuBranches[id]

    if !ok || slices.EqualFunc(old.rows, items, sameActionRow) ||
        call("pmMenu::resetActionBranch", old.menu) != "1" {
        return
    }

    rowPrefix := old.menu + ":"
    childPrefix := old.menu + "."

    w.menuIDs = slices.DeleteFunc(w.menuIDs, func(id int) bool {
        slot := w.menuLabels[id].slot

        return strings.HasPrefix(slot, rowPrefix) || strings.HasPrefix(slot, childPrefix)
    })

    for command, label := range w.menuLabels {
        if strings.HasPrefix(label.slot, rowPrefix) || strings.HasPrefix(label.slot, childPrefix) {
            delete(w.menuLabels, command)
        }
    }

    for command, branch := range w.menuBranches {
        if strings.HasPrefix(branch.menu, childPrefix) {
            delete(w.menuBranches, command)
        }
    }

    w.menuImages.clearBranch(old.menu)

    label := guestCaption

    if w.translatesMenu(w.guest.Menu) {
        label = w.label
    }

    branch := pm.Menu{
        ID:        id,
        Children:  items,
        DefaultID: old.defaultID,
    }

    w.fillActionBranch(old.menu, branch, label)
}
