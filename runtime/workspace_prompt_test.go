package pm

import (
    "bytes"
    "testing"
)

// TestWorkspacePromptViews verifies sharing modes across the owning drive,
// an attached prompt and a prompt opened from the first one.
func TestWorkspacePromptViews(t *testing.T) {
    const (
        path   = "C:\\OPEN.TXT"
        reader = openAccessReadOnly | openShareDenyWrite
        writer = openAccessWriteOnly | openShareDenyNone
    )

    useTestEngine(t)

    d, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer d.Close()

    if _, err := d.Put(path, []byte("original")); err != nil {
        t.Fatal(err)
    }

    image := sessionImage("COMMAND", false)
    first, err := d.StartCommandPrompt(image)

    if err != nil {
        t.Fatal(err)
    }

    defer first.Close()

    first.Drive.cwd['C'] = "C:\\OS2"

    second, err := first.Drive.StartCommandPrompt(image)

    if err != nil {
        t.Fatal(err)
    }

    defer second.Close()

    if d.cwd['C'] == first.Drive.cwd['C'] || second.Drive.cwd['C'] != first.Drive.cwd['C'] {
        t.Fatal("the new window lost or shared its working directory")
    }

    if rc, _, _ := first.Drive.open(path, openActionOpenIfExists, reader); rc != rcOK {
        t.Fatal(rc)
    }

    for _, view := range []*Drive{d, second.Drive} {
        if rc, _, _ := view.open(path, openActionReplaceIfExists, writer); rc != rcSharingViolation {
            t.Fatalf("open over a protected reader returned %d", rc)
        }

        if string(view.fileData(path)) != "original" {
            t.Fatal("failed open truncated the data")
        }
    }

    if err := second.Drive.MountMode("D", map[string][]byte{"READ.TXT": []byte("input")}, false); err != nil {
        t.Fatal(err)
    }

    if err := d.MountMode("E", map[string][]byte{"DOC.TXT": []byte("data")}, true); err != nil {
        t.Fatal(err)
    }

    const document = "E:\\DOC.TXT"

    ea := packAttributes([]fileAttribute{{name: ".LONGNAME", value: []byte("Document")}})
    d.ea[document] = ea
    saved, err := d.SnapshotVolume("E")

    if err != nil {
        t.Fatal(err)
    }

    delete(d.ea, document)

    if err := first.Drive.RestoreVolumeStatus("E", saved.Status, saved.RootStatus); err != nil {
        t.Fatal(err)
    }

    for _, view := range []*Drive{d, first.Drive, second.Drive} {
        if !bytes.Equal(view.ea[document], ea) {
            t.Fatal("the restored mount lost its extended attributes in a peer")
        }

        if !view.HasPath("D:\\READ.TXT") || view.Writable("D") || !view.Writable("E") {
            t.Fatalf("mount access diverged on %s", view.Letters())
        }
    }

    if rc, _, _ := second.Drive.open(systemCommand, openActionReplaceIfExists, writer); rc != rcAccessDenied {
        t.Fatalf("writable command processor returned %d", rc)
    }

    snapshot, err := second.Drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    if _, found := snapshot.Entries["OS2/CMD.EXE"]; found {
        t.Fatal("the protected command processor became a saved application")
    }

    //a host can retain the original machine until the last prompt closes
    first.LeaveDesktop()

    if rc, _, _ := second.Drive.open(path, openActionReplaceIfExists, writer); rc != rcOK {
        t.Fatalf("closing the first prompt retained its sharing lock: %d", rc)
    }
}
