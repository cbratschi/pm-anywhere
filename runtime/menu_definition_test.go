package pm

import "testing"

// TestSetMenuItem checks MM_SETITEM against a direct command sharing its ID
// with an earlier submenu. PM ignores iPosition and searches this menu first.
func TestSetMenuItem(t *testing.T) {
    const (
        item      = rasterPage // Guest MENUITEM, four packed DWORDs.
        first     = 0          // First heading, deliberately different from the target.
        second    = 1          // Position of the direct target.
        cascade   = 0x2301     // Application-assigned menu identifiers.
        target    = 0xc205     // Include the high bit of a USHORT ID.
        nested    = 0xc206
        unknown   = 0x8f00
        direct    = pmFalse << wordBits // Include-submenus flag in the high word of MPARAM1.
        recursive = pmTrue << wordBits
        text      = 0x0001 // MIS_TEXT in PMWIN.H.
        button    = text | misButtonSeparator
        data      = 0x1b28 // Opaque hItem payload.
    )

    m := newAPIMachine(t)
    bar := m.menuHWND
    m.Menu = []Menu{{
        ID:    cascade,
        Label: "~Actions",
        style: text | misSubmenu,
        Children: []Menu{
            {ID: target, Label: "Subitem", style: text},
            {ID: nested, Label: "Context", style: text},
        },
    }, {
        ID:    target,
        Label: "~Guide",
        style: text,
    }}

    m.words(item, first | button << wordBits, target << wordBits | miaChecked, nullHandle, data)

    if m.send(bar, mmSetItem, direct, item) != pmTrue ||
        m.Menu[first].ID != cascade || m.Menu[first].RightAligned() || !m.Menu[second].RightAligned() {
        t.Fatal("MM_SETITEM used iPosition or changed the wrong heading", m.Menu)
    }

    if m.send(bar, mmQueryItem, direct | target, item) != pmTrue ||
        m.word(item) != second | button << wordBits ||
        m.word(item + dwordBytes) != target << wordBits | miaChecked ||
        m.word(item + 3 * dwordBytes) != data {
        t.Fatal("MM_QUERYITEM lost the original position or replacement definition")
    }

    m.words(item, first | text << wordBits, target << wordBits, nullHandle, data)

    if m.send(bar, mmSetItem, recursive, item) != pmTrue || m.Menu[second].RightAligned() ||
        m.Menu[first].Children[first].data == data {
        t.Fatal("a submenu shadowed a direct identifier")
    }

    m.words(item, first | (text | misHelp) << wordBits, nested << wordBits, nullHandle, data)

    if m.send(bar, mmSetItem, direct, item) != pmFalse ||
        m.send(bar, mmSetItem, recursive, item) != pmTrue ||
        m.Menu[first].Children[second].message() != wmHelp {
        t.Fatal("the recursive search flag did not control submenu updates")
    }

    m.words(item, second | button << wordBits, unknown << wordBits, nullHandle, data)

    if m.send(bar, mmSetItem, direct, item) != pmFalse ||
        m.send(bar, mmSetItem, direct, nullPointer) != pmFalse || m.Menu[second].ID != target {
        t.Fatal("an invalid MM_SETITEM request overwrote a live item")
    }
}
