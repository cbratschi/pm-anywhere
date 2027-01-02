package pm

import (
    "bytes"
    "testing"
)

// TestLiveFileHandles verifies DosStartSession inheritance, including an
// override set after DosOpen. The last live alias owns the final close.
func TestLiveFileHandles(t *testing.T) {
    const (
        path       = "C:\\ALIAS.TXT"
        access     = openAccessReadWrite | openShareDenyNone
        childFlags = openNoCache
    )

    d, keys := sharedTestDrive(t)
    parent := runningProgram(t, d, keys["FBCENTER.EXE"])

    var closed []string

    parent.Drive.OutputClosed = func(path string) {
        closed = append(closed, path)
    }

    if _, err := parent.Drive.Put(path, []byte("shared offset")); err != nil {
        t.Fatal(err)
    }

    rc, shared, _ := parent.Drive.open(path, openActionOpenIfExists, access)

    if rc != rcOK || parent.dosSetFHState(params{shared, childFlags}) != rcOK {
        t.Fatal("cannot prepare an inheritable HFILE", rc)
    }

    rc, private, _ := parent.Drive.open(path, openActionOpenIfExists, access)

    if rc != rcOK || parent.dosSetFHState(params{private, pipeNoInherit}) != rcOK {
        t.Fatal("cannot disable handle inheritance", rc)
    }

    child, rc := parent.prepareDesktopChild("C:\\FBROWSER.EXE", "", ssfInheritParent)

    if rc != rcOK {
        t.Fatal("could not start the inheriting guest", rc)
    }

    t.Cleanup(child.Close)

    if err := d.joinDesktop(child, parent.desktopPID); err != nil {
        t.Fatal(err)
    }

    out := child.mapPages(page, false)

    if child.Drive.handles[private] != nil || child.Drive.handles[shared] != parent.Drive.handles[shared] ||
        child.dosQueryFHState(params{shared, out}) != rcOK || child.word(out) != access | childFlags {
        t.Errorf("incorrect inheritance or state %#x", child.word(out))
    }

    if parent.dosClose(params{shared}) != rcOK || len(closed) != 0 {
        t.Errorf("parent released an output still open in the child: %v", closed)
    }

    const finalClose = 1 // One callback for the shared open file description.

    if child.dosClose(params{shared}) != rcOK || len(closed) != finalClose || closed[0] != path {
        t.Errorf("missing or duplicate close for the last alias: %v", closed)
    }
}

// TestLiveProfile checks a shared binary profile, window placement and the
// last process's saved file. A fresh volume must restore both guests' writes.
func TestLiveProfile(t *testing.T) {
    const (
        application = "PanelTest"
        name        = "Position"
        appID       = application + "\x00"
        keyID       = name + "\x00"
        path        = "C:\\LATE.TXT"
    )

    d, keys := sharedTestDrive(t)
    editor := runningProgram(t, d, keys["EDITOR.EXE"])
    browser := runningProgram(t, d, keys["FBROWSER.EXE"])
    data := []byte("a\x00b")
    record := profileName{app: application, key: name}
    user := editor.process.profiles.profilePath(hiniUserProfile)

    if code := editor.updateProfile(user, record, data); code != rcOK {
        t.Fatal(code)
    }

    values, code := browser.loadProfile(user)

    if code != rcOK || !bytes.Equal(values[record], data) {
        t.Fatal("running peer read stale OS2.INI data", code)
    }

    label := editor.mapPages(page, false)

    editor.write(label, []byte(appID + keyID))

    if editor.winStoreWindowPos(params{label, label + len(appID), editor.frameHWND}) != pmTrue {
        t.Fatal("could not store the first window's placement")
    }

    if _, ok := browser.Drive.placements[placementKey{application, name}]; !ok {
        t.Error("the window placement was visible only in the storing process")
    }

    editor.Close()

    if _, err := browser.Drive.Put(path, data); err != nil {
        t.Fatal(err)
    }

    image, err := d.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    if err := d.RestoreWorkspace(image); err == nil {
        t.Error("replacing an active volume would separate its existing processes")
    }

    if err := d.RestoreWorkspaceFiles(image.Entries, image.Status, image.RootStatus); err == nil {
        t.Error("native restore also needs an idle system drive")
    }

    browser.Close()

    saved, err := d.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    restored := NewDrive()

    defer restored.Close()

    if err := restored.RestoreWorkspace(saved); err != nil {
        t.Fatal(err)
    }

    values, ok := decodeProfile(restored.fileData(user))

    if !ok || !bytes.Equal(values[record], data) || !bytes.Equal(restored.fileData(path), data) {
        t.Fatal("the snapshot lost data from one of the guests")
    }
}
