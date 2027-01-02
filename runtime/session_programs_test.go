package pm

import (
    "strings"
    "testing"
)

// centerSubmenuItem opens the original Start popup, lets the guest timer
// expand a submenu and moves the pointer to the requested entry.
func centerSubmenuItem(t *testing.T, branch, label string) (*Machine, int, pair) {
    t.Helper()

    m := centerSession(t)
    handle, item := openCenterItem(t, m, branch, label)

    return m, handle, item
}

// openCenterItem selects a submenu item on the specified running desktop.
// The executable, menu resources, input and timer all belong to the guest.
func openCenterItem(t *testing.T, m *Machine, branch, label string) (int, pair) {
    t.Helper()

    at := centerStart(t, m)

    if err := m.Click(at.X, at.Y); err != nil {
        t.Fatal(err)
    }

    root := m.Canvas().Popup
    row := popupRow(t, root, branch)

    if err := m.PopupMove(root.Handle, row[0], row[1]); err != nil {
        t.Fatal(err)
    }

    if err := advanceTimer(t, m, root.Handle); err != nil {
        t.Fatal(err)
    }

    child := m.Canvas().Popup
    item := popupRow(t, child, label)

    if err := m.PopupMove(child.Handle, item[0], item[1]); err != nil {
        t.Fatal(err)
    }

    return child.Handle, item
}

// TestPopupSession follows the original guest's PATH lookup, icon lookup,
// submenu timer and DosStartSession request. An old popup cannot relaunch it.
func TestPopupSession(t *testing.T) {
    const target = "C:\\FBROWSER.EXE"

    m, handle, item := centerSubmenuItem(t, "Programs", "FileBrowser")
    click := func() ([]*SessionStart, error) {
        return m.PopupClickStarts(handle, item[0], item[1], firstChildSession, singleSession)
    }

    starts, err := click()

    if err != nil || len(starts) != singleSession || starts[0].Name != target {
        t.Fatal("original menu did not launch the companion", starts, err)
    }

    if _, installed := m.Drive.files[target]; installed {
        t.Fatal("discovery installed an executable on the writable drive")
    }

    if again, err := click(); err != nil || len(again) != noSessionSlots {
        t.Fatal("stale popup started another session", err)
    }

    browser, err := starts[0].Open()

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(browser.Close)

    if err := browser.Run(); err != nil || !browser.InBrowser() || browser.Stopped() {
        t.Fatal("companion did not reach its interactive pane", err)
    }
}

// TestPopupSessionKeyboard checks both Return codes in an open child popup.
// The guest receives the same session capacity as it does on a mouse release.
func TestPopupSessionKeyboard(t *testing.T) {
    const target = "C:\\FBROWSER.EXE"

    for _, key := range []int{vkEnter, vkNewline} {
        m, _, _ := centerSubmenuItem(t, "Programs", "FileBrowser")
        starts, err := m.KeyStarts(noCharacter, key, noModifiers, firstChildSession, singleSession)

        if err != nil || len(starts) != singleSession || starts[0].Name != target ||
            m.popupWindow() != nullHandle {
            t.Fatalf("key %d left the popup open or lost the launch: %v %v", key, starts, err)
        }
    }
}

// TestPopupSessionSearch verifies that an original program argument reaches
// the independent guest launch request. The test never follows the URL.
func TestPopupSessionSearch(t *testing.T) {
    const target = "C:\\FBROWSER.EXE"

    m, handle, item := centerSubmenuItem(t, "Search", "The internet...")
    starts, err := m.PopupClickStarts(handle, item[0], item[1], firstChildSession, singleSession)

    if err != nil || len(starts) != singleSession || starts[0].Name != target {
        t.Fatal("missing search companion", starts, err)
    }

    if args := starts[0].Arguments(); !strings.HasPrefix(args, "http://") {
        t.Fatalf("missing search URL in %q", args)
    }
}

// TestPackagedSession opens the original companion through both PM Return
// codes. A file written by the parent must never become the child image.
func TestPackagedSession(t *testing.T) {
    const (
        target   = "C:\\FBROWSER.EXE"
        location = "about:settings(directory)"
    )

    for _, key := range []int{vkEnter, vkNewline} {
        m := centerSession(t)
        field := m.Canvas().Fields[0]

        if _, err := m.Drive.Put(target, []byte("changed by guest")); err != nil {
            t.Fatal(err)
        }

        if err := m.Click(field.X + field.W / 2, field.Y + field.H / 2); err != nil {
            t.Fatal(err)
        }

        if err := m.SetEditor(field.Handle, location, len(location), len(location)); err != nil {
            t.Fatal(err)
        }

        ran, starts, err := m.EntryKeyStarts(field.Handle, location, key, noModifiers, firstChildSession, singleSession)

        if err != nil || !ran || len(starts) != singleSession {
            t.Fatalf("key %d handled=%t launches=%d error=%v", key, ran, len(starts), err)
        }

        start := starts[0]

        if start.Name != target || start.Arguments() != location || start.Files[target] != nil {
            t.Fatalf("key %d launched %q %q or copied executable data", key, start.Name, start.Arguments())
        }

        child, err := start.Open()

        if err != nil {
            t.Fatal(err)
        }

        t.Cleanup(child.Close)

        if err := child.Run(); err != nil {
            t.Fatal(err)
        }

        if !strings.Contains(child.Title(), "File Browser") || child.Stopped() || !child.InBrowser() {
            t.Fatalf("unexpected companion window %q stopped=%t", child.Title(), child.Stopped())
        }
    }
}

// TestPackagedSessionBoundary uses two minimal LX programs and a single
// mapped page for STARTDATA. Rejected requests must leave output buffers
// and the original, limited reservation intact.
func TestPackagedSessionBoundary(t *testing.T) {
    const (
        parent       = "C:\\PARENT.EXE"
        helper       = "HELPER.EXE"
        child        = "C:\\" + helper
        folder       = "C:\\SUB"
        rawArguments = `"C:\A file.txt" /P`
        appMode      = windowAPI << byteBits // LX application type in bits eight and nine.

        //flat Toolkit STARTDATA and two ULONG output parameters
        startBytes = 60
        programAt  = 12
        inputAt    = 16
        inheritAt  = 28
        pmSession  = 3 << wordBits // SSF_TYPE_PM in the high word.
        untouched  = 0x12345678    // Sentinel for rejected guest output writes.
        data       = rasterPage
        sid        = data + startBytes
        pid        = sid + dwordBytes
        name       = pid + dwordBytes
        input      = name + maxGuestText
        unmapped   = rasterPage + page
        tail       = unmapped - len(helper) - len("\x00")
        openHandle = 11 // An arbitrary live guest file.
    )

    m := newAPIMachine(t)
    image := addressTestLX("HELPER", false)
    original := addressTestLX("PARENT", false)
    bad := addressTestLX("TEXT", false)

    le.PutUint32(image[lxModuleFlags:], appMode)
    le.PutUint32(original[lxModuleFlags:], appMode)

    m.Name = parent

    if err := m.setSessionSource(parent, original, nil); err != nil {
        t.Fatal(err)
    }

    m.SetSessionPrograms(func() map[string][]byte {
        return map[string][]byte{helper: image, "TEXT.EXE": bad}
    })
    clear(image)

    request := params{data, sid, pid}

    m.write(env, []byte(initialEnvironment))
    m.words(data, startBytes)
    m.words(data + programAt, name, input)
    m.words(data + inheritAt, pmSession | ssfInheritParent)
    m.words(sid, untouched, untouched)
    m.putText(input, rawArguments, maxGuestText)

    m.process.sessionID = firstChildSession
    m.process.sessionSlots = singleSession

    deny := func(p params) {
        t.Helper()

        if m.dosStartSession(p) != rcAccessDenied || m.word(sid) != untouched || m.word(pid) != untouched ||
            len(m.process.starts) != 0 || m.process.sessionID != firstChildSession ||
            m.process.sessionSlots != singleSession {
            t.Fatal("invalid launch consumed a slot or modified the caller")
        }
    }

    for _, path := range []string{
        folder + "\\" + helper, "C:/HELPER.EXE", ".\\HELPER.EXE",
        "D:\\HELPER.EXE", "C:\\SUB\\..\\HELPER.EXE", "TEXT.EXE",
    } {
        m.putText(name, path, maxGuestText)

        deny(request)
    }

    m.putText(name, helper, maxGuestText)

    deny(params{tail, sid, pid})
    deny(params{data, unmapped, pid})
    deny(params{data, sid, unmapped})

    m.words(data + programAt, unmapped)

    deny(request)

    m.words(data + programAt, name)

    for _, ptr := range []int{unmapped, unmapped - len(helper), input} {
        m.words(data + inputAt, ptr)
        m.write(input, []byte(strings.Repeat("a", maxGuestText)))
        m.write(tail, []byte(helper + "!"))

        deny(request)
    }

    m.putText(input, "first\nsecond", maxGuestText)

    deny(request)

    m.putText(input, rawArguments, maxGuestText)
    m.write(env, []byte("X"))

    deny(request)

    m.write(env, []byte(initialEnvironment))

    m.Drive.handles[openHandle] = &file{}

    deny(request)

    delete(m.Drive.handles, openHandle)

    m.Drive.cwd['C'] = "SUB"

    m.putText(name, child, maxGuestText)

    deny(request)

    m.Drive.cwd['C'] = ""

    m.words(data + programAt, tail)
    m.putText(tail, helper, unmapped - tail)

    if m.dosStartSession(request) != rcOK || len(m.process.starts) != singleSession ||
        m.word(sid) != firstChildSession || m.word(pid) != firstChildSession {
        t.Fatal("a valid ASCIIZ ending on the last mapped byte failed")
    }

    start := m.process.starts[0]

    if start.Name != child || start.Arguments() != rawArguments || m.dosStartSession(request) != rcAccessDenied {
        t.Fatalf("unexpected session %q %q or reused reservation", start.Name, start.Arguments())
    }
}
