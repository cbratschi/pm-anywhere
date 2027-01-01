package pm

import (
    "bytes"
    "strings"
    "testing"
    "time"
)

// TestIndependentSession validates the foreground STARTDATA contract and
// verifies that only one matching request can consume a host reservation.
func TestIndependentSession(t *testing.T) {
    const (
        approvedSessionID = 42 // Host reservation shared by the guest session and process.
        data              = rasterPage
        path              = data + 64
        sid               = data + 256
        pid               = sid + dwordBytes
        module            = "C:\\SAMPLE.EXE"
    )

    m := newAPIMachine(t)
    p := params{data, sid, pid}
    image := []byte("Original")
    library := []byte("Library")

    if err := m.setSessionSource(module, image, map[string][]byte{"APP.DLL": library}); err != nil {
        t.Fatal(err)
    }

    image[0] = 'X'
    library[0] = 'X'

    if string(m.process.source.Image) != "Original" ||
        string(m.process.source.Libraries["APP.DLL"]) != "Library" {
        t.Fatal("application code aliases the input buffers")
    }

    m.words(data, 60, 0, 0, path)
    m.putText(path, module, 128)

    if m.dosStartSession(p) != rcAccessDenied {
        t.Fatal("started without a user command")
    }

    m.process.sessionID = approvedSessionID

    for _, wrong := range []string{"C:\\OTHER.EXE", "D:\\SAMPLE.EXE", "C:\\SUB\\SAMPLE.EXE"} {
        m.putText(path, wrong, 128)

        if m.dosStartSession(p) != rcAccessDenied {
            t.Fatal("accepted another program", wrong)
        }
    }

    m.putText(path, module, 128)

    for _, field := range []int{0, 4, 8, 16, 20, 24, 28, 32, 36, 40, 52, 56} {
        original := m.word(data + field)

        m.words(data + field, 1)

        if m.dosStartSession(p) != rcAccessDenied || m.word(sid) != 0 || m.word(pid) != 0 {
            t.Fatalf("accepted unsupported STARTDATA field at offset %d", field)
        }

        m.words(data + field, original)
    }

    m.words(data + 28, 3 << 16)

    if m.dosStartSession(p) != rcOK ||
        m.word(sid) != approvedSessionID ||
        m.word(pid) != approvedSessionID {
        t.Fatal("missing independent session identifiers")
    }

    if m.dosStartSession(p) != rcAccessDenied {
        t.Fatal("reused a session reservation")
    }
}

// TestPMViewNewSession exercises the original New Window menu command. The
// second instance starts without an image and owns independent files and CPU.
func TestPMViewNewSession(t *testing.T) {
    m, _ := pmViewPair(t)
    title := m.Title()
    original, err := m.Drive.CopyFile(m.Name)

    if err != nil {
        t.Fatal(err)
    }

    files := []string{
        m.Name,
        "OTHER.EXE",
        "EXTRA.DLL",
        "UNLISTED.RUN",
        "ALBUM\\NOTE.TXT",
    }

    for _, name := range files {
        if _, err := m.Drive.Put(name, []byte("parent")); err != nil {
            t.Fatal(err)
        }
    }

    const note = "ALBUM\\NOTE.TXT"

    key := m.Drive.resolve(note)
    modified := time.Date(2001, time.February, 10, 17, 47, 48, 0, time.UTC)

    m.Drive.SetModified(note, modified)

    denied, err := m.SessionCommand(1002, 0)

    if err != nil || denied != nil {
        t.Fatal("ignored host capacity", err)
    }

    request, err := m.SessionCommand(1002, 32)

    if err != nil || request == nil || m.Title() != title || m.Modal() {
        t.Fatal("missing second session", err, m.Title())
    }

    if !bytes.Equal(original, request.Image) {
        t.Fatal("guest overwrote its launch image")
    }

    child, err := request.Open()

    if err != nil {
        t.Fatal(err)
    }

    defer child.Close()

    if err := child.Run(); err != nil {
        t.Fatal(err)
    }

    if !child.Modal() || child.Title() != "About PMView" {
        t.Fatal("expected the trial startup dialog", child.Title())
    }

    clickPMViewLabel(t, child, "OK")

    if !child.Modal() || child.Title() != "Tip of the Day" {
        t.Fatal("expected the startup tip", child.Title())
    }

    clickPMViewLabel(t, child, "Close")

    if child.handle == m.handle || child.Stopped() || child.Busy() ||
        child.Modal() || !strings.Contains(child.Title(), "PMView") ||
        strings.Contains(child.Title(), ".BMP") {
        t.Fatal("unexpected child", child.Title(), child.TakeDialogs())
    }

    for _, name := range []string{"OTHER.EXE", "EXTRA.DLL", "UNLISTED.RUN"} {
        if _, err := child.Drive.CopyFile(name); err == nil {
            t.Fatal("copied executable", name)
        }
    }

    content, err := child.Drive.CopyFile(note)

    if err != nil || string(content) != "parent" || child.Drive.metadata[key].written != fileStamp(modified) {
        t.Fatal("missing snapshot", err)
    }

    if _, err := child.Drive.Put(note, []byte("child")); err != nil {
        t.Fatal(err)
    }

    if err := child.Quit(); err != nil {
        t.Fatal(err)
    }

    content, err = m.Drive.CopyFile(note)

    if err != nil || string(content) != "parent" || m.Drive.metadata[key].written != fileStamp(modified) ||
        !child.Stopped() ||
        m.Stopped() || m.Title() != title {
        t.Fatal("the two sessions interfered", child.Title(), m.Title(), err)
    }
}
