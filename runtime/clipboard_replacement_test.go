package pm

import "testing"

// clipboardTextBlock allocates an unnamed, giveable CF_TEXT buffer as
// required by WinSetClipbrdData for CFI_POINTER.
func clipboardTextBlock(t *testing.T, m *Machine, text string) int {
    t.Helper()

    const flags = objGiveable | pagCommit | dataPermissions

    if m.dosAllocSharedMem(params{rasterPage, nullPointer, page, flags}) != rcOK {
        t.Fatal("could not allocate clipboard data")
    }

    address := m.word(rasterPage)

    m.putText(address, text, page)

    return address
}

// TestClipboardReplacement checks that replacing a transferred pointer
// releases the old allocation and retains the new data until emptying.
func TestClipboardReplacement(t *testing.T) {
    m := newAPIMachine(t)
    old := clipboardTextBlock(t, m, "first")
    next := clipboardTextBlock(t, m, "second")

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, old, cfText, cfiPointer}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, next, cfText, cfiHandle | cfiPointer}) != pmFalse ||
        !m.giveable[old] || m.winQueryClipbrdData(params{pmAnchor, cfText}) != old {
        t.Fatal("a failed replacement discarded the original")
    }

    if m.winSetClipbrdData(params{pmAnchor, next, cfText, cfiPointer}) != pmTrue ||
        m.alloc[old] != 0 || m.giveable[old] || !m.giveable[next] ||
        m.winQueryClipbrdData(params{pmAnchor, cfText}) != next || m.text(next) != "second" {
        t.Fatal("a successful replacement must release only the previous buffer")
    }

    if m.winEmptyClipbrd(params{pmAnchor}) != pmTrue || m.giveable[next] ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue {
        t.Fatal("the replacement survived emptying")
    }
}

// TestClipboardReplacementRetained guards application-owned buffers and
// pointers that are still referenced by a second clipboard format.
func TestClipboardReplacementRetained(t *testing.T) {
    const displayText = 3 // CF_DSPTEXT in PMWIN.H.

    m := newAPIMachine(t)
    owned := clipboardTextBlock(t, m, "application")
    shared := clipboardTextBlock(t, m, "shared")

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, owned, cfText, cfiPointer | cfiOwnerFree}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, shared, cfText, cfiPointer}) != pmTrue ||
        !m.giveable[owned] {
        t.Fatal("replacement released application-owned data")
    }

    if m.winSetClipbrdData(params{pmAnchor, shared, displayText, cfiPointer}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, owned, cfText, cfiPointer | cfiOwnerFree}) != pmTrue ||
        !m.giveable[shared] || m.winQueryClipbrdData(params{pmAnchor, displayText}) != shared {
        t.Fatal("replacement released a pointer retained by another format")
    }

    if m.winEmptyClipbrd(params{pmAnchor}) != pmTrue || !m.giveable[owned] || m.giveable[shared] ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue || m.freePages(owned) != rcOK {
        t.Fatal("empty must retain only the application-owned allocation")
    }
}
