package pm

import (
    "bytes"
    "testing"
)

// TestLiveDesktopStart exercises the registered PM program through its
// original companion's popup. Both machines must keep the same C: state.
func TestLiveDesktopStart(t *testing.T) {
    const (
        document    = "C:\\DESK.TXT"
        browserPath = "C:\\FBROWSER.EXE"
    )

    d, keys := sharedTestDrive(t)
    panel := runningProgram(t, d, keys["FBCENTER.EXE"])
    handle, item := openCenterItem(t, panel, "Programs", "FileBrowser")
    starts, err := panel.PopupClickStarts(handle, item[0], item[1], firstChildSession, singleSession)

    if err != nil || len(starts) != singleSession || starts[0].Name != browserPath {
        t.Fatal("the installed program did not receive a launch request", len(starts), err)
    }

    start := starts[0]

    defer start.Close()

    child, err := start.Open()

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(child.Close)

    if err := child.Run(); err != nil || !child.InBrowser() || child.Stopped() ||
        child.DesktopDrive() != d || child.word(pib + dwordBytes) != panel.word(pib) {
        t.Fatal("the new window did not join its parent's desktop", err)
    }

    if _, err := start.Open(); err == nil {
        t.Fatal("a consumed request started a second process")
    }

    contents := []byte("created after both programs started")
    name, err := panel.Drive.Put(document, contents)

    if err != nil || !bytes.Equal(child.Drive.fileData(name), contents) {
        t.Fatal("the child received a stale copy of the drive", err)
    }

    panel.Close()
    panel.Drive.Close()

    if child.DesktopDrive() != d || !bytes.Equal(child.Drive.fileData(name), contents) {
        t.Fatal("closing the parent closed the child's drive")
    }
}
