package pm

import (
    "slices"
    "strings"
    "testing"
)

// TestEntryCharacter distinguishes editing a line from owner navigation.
// A synchronous owner may nest a different keystroke or form an owner cycle.
func TestEntryCharacter(t *testing.T) {
    const (
        entryID   = 0x5e41 // Two unrelated dynamic controls under the client.
        otherID   = 0x5e42
        observer  = 0 // Only synthetic owner in this import table.
        origin    = 0 // Lower-left client origin.
        flags     = kcVirtualKey | singleKey
        firstKey  = vkUp << wordBits
        nestedKey = vkDown << wordBits
    )

    m := newCallbackMachine(t, nil)
    owner := m.clientHWND
    entry := m.addSystemControl(entryID, wcEntryField, wsVisible, "", origin, origin, registryWidth, registryHeight)
    other := m.addSystemControl(otherID, wcEntryField, wsVisible, "", origin, origin, registryWidth, registryHeight)

    var received []event

    capture := func(_ *Machine, p params) int {
        received = append(received, event{p[0], p[1], p[2], p[3]})

        if p[3] == firstKey {
            return m.send(entry, wmChar, flags, nestedKey)
        }

        return pmTrue
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "EntryOwner", call: capture}}}
    m.procs[owner] = trapAddress(observer)

    local := []pair{
        {flags, vkHome << wordBits},
        {flags | kcShift, vkLeft << wordBits},
        {flags | kcCtrl, vkInsert << wordBits},
        {flags | kcKeyUp, firstKey},
        {flags | kcChar, firstKey | 'x'},
    }

    for _, key := range local {
        if m.send(entry, wmChar, key[0], key[1]) != unhandledMessage || len(received) != 0 {
            t.Fatalf("entry editing leaked %v to the owner", key)
        }
    }

    if m.send(entry, wmChar, flags, firstKey) != pmTrue ||
        m.send(entry, wmChar, flags | kcShift | kcChar, firstKey | 'x') != pmTrue {
        t.Fatal("owner return code was lost")
    }

    expected := []event{
        {owner, wmChar, flags, firstKey},
        {owner, wmChar, flags, nestedKey},
        {owner, wmChar, flags | kcShift | kcChar, firstKey | 'x'},
    }

    if !slices.Equal(received, expected) {
        t.Fatalf("WM_CHAR delivery %v, want %v", received, expected)
    }

    if m.winSetOwner(params{entry, other}) != pmTrue || m.winSetOwner(params{other, entry}) != pmTrue ||
        m.send(entry, wmChar, flags, firstKey) != unhandledMessage ||
        m.winSetOwner(params{entry, nullHandle}) != pmTrue ||
        m.send(entry, wmChar, flags, firstKey) != unhandledMessage ||
        m.winSetOwner(params{entry, owner}) != pmTrue ||
        m.send(entry, wmChar, flags, firstKey) != pmTrue {
        t.Fatal("cyclic or absent owner affected a later keystroke")
    }
}

// TestEditorOwnerFocus prevents a delayed draft commit from reclaiming focus
// after another PM control has received the pointer. EM_QUERYSEL returns
// ordered CP850 bounds even for a backward selection.
func TestEditorOwnerFocus(t *testing.T) {
    const (
        entryID  = 0x4b34 // Two unrelated sibling controls under the test client.
        otherID  = 0x4b71
        reserved = 0 // Both EM_QUERYSEL parameters are reserved.
        origin   = 0 // Lower-left corner in client pels.
        prefix   = "É"
        edited   = prefix + "té"
        invalid  = edited + "☀" // Outside the PM code page.
        pastEnd  = len(edited)  // UTF-8 length deliberately exceeds the CP850 length.
        first    = 1            // First CP850 character after the accented prefix.
        end      = 3            // Exclusive end of the guest text.
        bounds   = first | end << wordBits
    )

    m := newCallbackMachine(t, nil)
    entry := m.addSystemControl(entryID, wcEntryField, wsVisible, edited, origin, origin, registryWidth, registryHeight)
    other := m.addSystemControl(otherID, wcEntryField, wsVisible, "", origin, registryHeight, registryWidth, registryHeight)
    m.focus = other

    if err := m.SetEditor(entry, edited, end, first); err != nil {
        t.Fatal(err)
    }

    if got := m.send(entry, emQuerySel, reserved, reserved); got != bounds || m.focus != other {
        t.Fatalf("EM_QUERYSEL %#x, focus %#x", got, m.focus)
    }

    if err := m.SetEditor(entry, edited, first, pastEnd); err == nil {
        t.Fatal("accepted a selection past the CP850 end")
    }

    if err := m.SetEditor(entry, invalid, entryStart, first); err == nil {
        t.Fatal("accepted an unrepresentable edit")
    }

    if got := m.send(entry, emQuerySel, reserved, reserved); got != bounds || m.titles[entry] != edited ||
        m.focus != other || m.inputFocus != nullHandle {
        t.Fatalf("invalid draft changed EM_QUERYSEL, text or focus, got %#x", got)
    }
}

// TestEntryKeyNotifications reads the Pascal owner's visible notification
// log after untouched and changed drafts, then replays a late focus loss.
func TestEntryKeyNotifications(t *testing.T) {
    const draft = "Élan"

    m := runControlSample(t, "PMANYWHERE_TEST_PMENTRY")

    clickTrace(t, m, "Focus 101")
    clickTrace(t, m, "Clear log")

    field := m.Canvas().Fields[0]
    send := func(text string) {
        t.Helper()

        ran, err := m.EntryKey(field.Handle, text, vkPageDown, noModifiers)

        if err != nil || !ran || m.focus != field.Handle {
            t.Fatalf("entry key for %q ran=%v focus=%d err=%v", text, ran, m.focus, err)
        }
    }

    changes := func() int {
        count := 0

        for _, run := range m.Canvas().Runs {
            if strings.Contains(run.Text, "EN_CHANGE") {
                count++
            }
        }

        return count
    }

    send(field.Text)

    if changes() != 0 {
        t.Fatal("unchanged draft generated EN_CHANGE")
    }

    send(draft)
    send(draft)

    if err := m.Key(noCharacter, vkTab, noModifiers); err != nil {
        t.Fatal(err)
    }

    if err := m.SetField(field.Handle, draft, litNone); err != nil {
        t.Fatal(err)
    }

    const once = 1 // A single edit before traversal, regardless of repeats.

    if m.focus == field.Handle || changes() != once || m.titles[field.Handle] != draft {
        t.Fatalf("entry after blur has focus %d, %d changes and text %q", m.focus, changes(), m.titles[field.Handle])
    }

    if ran, err := m.EntryKey(field.Handle, field.Text, vkPageUp, noModifiers); err != nil || ran ||
        m.titles[field.Handle] != draft || changes() != once {
        t.Fatalf("late key changed an inactive entry: ran=%v err=%v", ran, err)
    }
}

// TestFileBrowserEntryKey lets the LX owner choose its own focus target
// after navigation from Home. The toolbar accepts both forms of Enter.
func TestFileBrowserEntryKey(t *testing.T) {
    const (
        root  = "C:\\"
        page  = "about:settings(general)"
        draft = "Élan"
    )

    for _, activation := range []int{vkNewline, vkEnter} {
        m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", root)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        focus := func(handle int) {
            t.Helper()

            if _, err := m.FocusField(handle); err != nil || m.focus != handle {
                t.Fatalf("focus for HWND %d is %d: %v", handle, m.focus, err)
            }
        }

        send := func(handle int, text string, vk int) {
            t.Helper()

            if ran, err := m.EntryKey(handle, text, vk, noModifiers); err != nil || !ran {
                t.Fatalf("key %d for HWND %d ran=%v err=%v", vk, handle, ran, err)
            }
        }

        entry := m.Browser().EntryHandle

        focus(entry)
        send(entry, page, activation)

        if len(m.Browser().Fields) == 0 {
            t.Fatal("Enter did not reach the original toolbar subclass")
        }

        home := m.Browser().Fields[0]

        for _, text := range []string{home.Text, draft} {
            focus(home.Handle)

            for _, key := range []int{vkPageDown, vkPageUp, vkDown} {
                send(home.Handle, text, key)

                if m.focus != home.Handle || m.Browser().Fields[0].Text != text {
                    t.Fatalf("key %d moved focus from Home or lost its draft", key)
                }
            }

            send(home.Handle, text, vkUp)

            if m.systemClasses[m.focus] != wcButton || m.titles[m.focus] != "~Apply" ||
                m.Browser().Fields[0].Text != text {
                t.Fatalf("Up focused %q and left Home %q", m.titles[m.focus], m.Browser().Fields[0].Text)
            }
        }
    }
}
