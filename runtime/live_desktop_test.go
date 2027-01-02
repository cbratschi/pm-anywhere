package pm

import (
    "bytes"
    "os"
    "testing"

    "pmanywhere/program"
)

// sharedTestDrive registers original OS/2 executables in an empty C:.
// Only its owner holds the volume. No host path enters the guest.
func sharedTestDrive(t *testing.T) (*Drive, map[string]string) {
    t.Helper()
    useTestEngine(t)

    d, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(d.Close)

    for _, app := range []struct{ archive, member string }{
        {"fbrowser.zip", "FBCENTER.EXE"},
        {"fbrowser.zip", "FBROWSER.EXE"},
        {"edp101b2.zip", "EDITOR.EXE"},
    } {
        data, err := program.ReadFile("../apps/" + app.archive)

        if os.IsNotExist(err) {
            t.Skip("optional OS/2 archive missing", app.archive)
        }

        if err != nil {
            t.Fatal(err)
        }

        name, image, err := program.Decode(app.archive, data, app.member)

        if err != nil {
            t.Fatal(app.member, err)
        }

        path, err := d.Put(name, image)

        if err != nil {
            t.Fatal(err)
        }

        inputs, err := program.ArchiveInputs(data, app.member)

        if err != nil {
            t.Fatal(err)
        }

        for dll, payload := range inputs.Libraries {
            if _, err := d.Put(dll, payload); err != nil {
                t.Fatal(err)
            }
        }

        if err := d.RegisterWorkplaceProgram(path, app.member); err != nil {
            t.Fatal(err)
        }
    }

    rows, err := d.WorkplacePrograms("")

    if err != nil {
        t.Fatal(err)
    }

    keys := make(map[string]string)

    for _, row := range rows {
        keys[row.Title] = row.Key
    }

    return d, keys
}

// runningProgram starts a registered program with the same entry point the
// Workplace uses. Its program object, drive and DLLs stay inside the guest.
func runningProgram(t *testing.T, d *Drive, key string) *Machine {
    t.Helper()

    m, _, err := d.StartDesktopProgram(key, "")

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if err := m.Run(); err != nil || m.Stopped() {
        t.Fatal(m.Name, err, m.ExitCode)
    }

    return m
}

// TestLiveDrive checks file visibility, handle independence, deny-write
// behavior and isolation across two independent guest volumes.
func TestLiveDrive(t *testing.T) {
    const (
        path   = "C:\\Shared.TXT"
        writer = openAccessReadWrite | openShareDenyNone
    )

    d, keys := sharedTestDrive(t)
    left := runningProgram(t, d, keys["FBROWSER.EXE"])
    right := runningProgram(t, d, keys["EDITOR.EXE"])
    other := newAPIMachine(t)
    payload := []byte("visible on this drive")
    key, err := left.Drive.Put(path, payload)

    if err != nil || !bytes.Equal(right.Drive.fileData(key), payload) || other.Drive.HasPath(key) {
        t.Fatal("unexpected volume visibility", err)
    }

    if left.word(pib) == right.word(pib) {
        t.Fatal("two live programs have the same process ID")
    }

    rc, handle, _ := left.Drive.open(path, openActionOpenIfExists, openAccessReadOnly | openShareDenyWrite)

    if rc != rcOK || right.Drive.handles[handle] == left.Drive.handles[handle] {
        t.Fatal("handle is not process-local", rc, handle)
    }

    if rc, _, _ := right.Drive.open(path, openActionReplaceIfExists, writer); rc != rcSharingViolation ||
        !bytes.Equal(d.fileData(key), payload) {
        t.Fatal("a second process could replace a protected file", rc)
    }

    left.Close()

    if rc, _, _ := right.Drive.open(path, openActionOpenIfExists, writer); rc != rcOK {
        t.Fatal("dead process retained the lock", rc)
    }
}

// TestLiveClipboard transfers CF_TEXT from an MLE to an entry field and
// back. The destination owns its copy even after the source closes.
func TestLiveClipboard(t *testing.T) {
    const (
        firstLine   = "Guest clipboard"
        message     = firstLine + "\r\nNext line"
        replacement = "New selection"
    )

    d, keys := sharedTestDrive(t)
    editor := runningProgram(t, d, keys["EDITOR.EXE"])
    browser := runningProgram(t, d, keys["FBROWSER.EXE"])
    outside := newAPIMachine(t)

    if !editor.copyMultiline(message) || browser.winQueryClipbrdFmtInfo(params{pmAnchor, cfText}) != pmTrue {
        t.Fatal("peer did not advertise the guest text")
    }

    if _, ok := outside.entryClipboard(); ok {
        t.Fatal("clipboard leaked to a separate guest")
    }

    if text, ok := browser.entryClipboard(); !ok || text != firstLine {
        t.Fatal(text, ok)
    }

    if editor.winOpenClipbrd(params{}) != pmTrue || browser.winOpenClipbrd(params{}) != pmFalse ||
        editor.winCloseClipbrd(params{}) != pmTrue {
        t.Fatal("clipboard ownership must be exclusive across processes")
    }

    if !browser.copyMultiline(replacement) {
        t.Fatal("peer could not publish another selection")
    }

    browser.Close()

    if text, ok := editor.entryClipboard(); !ok || text != replacement {
        t.Fatal("source exit lost the selection", text, ok)
    }

    if editor.winOpenClipbrd(params{}) != pmTrue || editor.winEmptyClipbrd(params{}) != pmTrue ||
        editor.winCloseClipbrd(params{}) != pmTrue {
        t.Fatal("could not clear the shared clipboard")
    }

    late := runningProgram(t, d, keys["FBROWSER.EXE"])

    if _, ok := late.entryClipboard(); ok {
        t.Fatal("new process received stale text")
    }
}
