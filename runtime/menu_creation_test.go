package pm

import "testing"

// TestProgramMenuTree inserts packed OS/2 MENUITEMs before the action bar
// exists. A submenu may have one incoming reference and must remain acyclic,
// even if it sits below the depth used for ordinary window queries.
func TestProgramMenuTree(t *testing.T) {
    const (
        address        = rasterPage         // MENUITEM storage in the guest's writable test page.
        menuID         = 21                 // Local cascade ID reused in separate menus.
        appendPosition = wordMask           // MIT_END in the signed iPosition field.
        firstPosition  = 0                  // Successful insertion in an empty menu.
        itemData       = 0                  // No owner-drawn item data.
        depth          = maxWindowDepth + 2 // Cross the ordinary HWND traversal limit.
    )

    m := newAPIMachine(t)
    menus := make([]int, depth)

    for i := range menus {
        handle := m.next()
        menus[i] = handle
        m.loadedMenus[handle] = nil
    }

    insert := func(parent, child int) int {
        m.words(address, appendPosition | misSubmenu << wordBits, menuID << wordBits, child, itemData)

        return m.menuMessage(parent, mmInsertItem, address, nullPointer)
    }

    first, last := menus[0], menus[len(menus) - 1]

    if insert(first, nullHandle) != mitError || insert(first, first) != mitError {
        t.Fatal("accepted a missing or self-referential submenu")
    }

    for i, handle := range menus[1:] {
        if pos := insert(menus[i], handle); pos != firstPosition {
            t.Fatalf("insert at depth %d returned %d", i, pos)
        }
    }

    if insert(first, menus[1]) != mitError || insert(last, first) != mitError {
        t.Fatal("accepted a second owner or a recursive submenu")
    }

    if len(m.loadedMenus[last]) != 0 || len(m.loadedMenus[first]) != 1 {
        t.Fatal("a rejected insertion changed the menu")
    }

    m.releaseMenu(first)

    for _, handle := range menus {
        if _, live := m.loadedMenus[handle]; live {
            t.Fatalf("menu handle %#x survived destruction", handle)
        }
    }
}
