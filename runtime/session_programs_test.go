package pm

import (
    "strings"
    "testing"
)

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
    m.process.source = sessionSource(parent, original, nil)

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
