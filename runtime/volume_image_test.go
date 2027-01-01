package pm

import (
    "bytes"
    "slices"
    "testing"
)

// TestWorkspaceVolumeImage retains file bytes, empty folders and OS/2 status
// and rejects malformed restores without changing the existing workspace.
func TestWorkspaceVolumeImage(t *testing.T) {
    const name = "C:\\DOCS\\HELLO.TXT"

    d := NewDrive()

    if _, err := d.Put(name, []byte("persistent")); err != nil {
        t.Fatal(err)
    }

    if _, err := d.Put("C:\\EMPTY\\TEMP.TXT", nil); err != nil {
        t.Fatal(err)
    }

    if d.changeFile("C:\\EMPTY\\TEMP.TXT", "", false) != rcOK {
        t.Fatal("cannot delete fixture")
    }

    d.metadata[name] = newFileMetadata(fileArchived | fileHidden)

    image, err := d.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    other := NewDrive()

    if err := other.RestoreWorkspace(image); err != nil {
        t.Fatal(err)
    }

    result, err := other.CopyFile(name)

    if err != nil || !bytes.Equal(result, []byte("persistent")) || !other.dirs["C:\\EMPTY"] ||
        other.metadata[name] != d.metadata[name] {
        t.Fatal("workspace round trip mismatch", err)
    }

    const emptyFolder = "EMPTY/"

    image.Entries[emptyFolder] = []byte("unexpected data")

    if err := other.RestoreWorkspace(image); err == nil {
        t.Fatal("accepted a directory containing file data")
    }

    image.Entries[emptyFolder] = nil
    image.Entries["../ESCAPE.TXT"] = []byte("invalid")
    image.Status["../ESCAPE.TXT"] = image.Status["DOCS/HELLO.TXT"]

    if err := other.RestoreWorkspace(image); err == nil {
        t.Fatal("invalid image accepted")
    }

    result, err = other.CopyFile(name)

    if err != nil || !bytes.Equal(result, []byte("persistent")) {
        t.Fatal("failed restore changed data")
    }
}

// TestWritableMountVirtualOperations checks writable guest access without
// giving the runtime any host filesystem path.
func TestWritableMountVirtualOperations(t *testing.T) {
    d := NewDrive()
    entries := map[string][]byte{"existing.txt": []byte("old")}

    if err := d.Mount("D", entries); err != nil {
        t.Fatal(err)
    }

    if err := d.MountMode("E", entries, true); err != nil {
        t.Fatal(err)
    }

    if code, _, _ := d.open("D:\\existing.txt", openActionOpenIfExists, openAccessReadWrite); code != rcAccessDenied {
        t.Fatal("RO mount write accepted", code)
    }

    code, handle, _ := d.open("E:\\existing.txt", openActionReplaceIfExists, openAccessReadWrite)

    if code != rcOK {
        t.Fatal("RW mount write refused", code)
    }

    d.files[d.handles[handle].key] = []byte("guest")

    delete(d.handles, handle)

    if code = d.changeFile("E:\\existing.txt", "E:\\RENAMED.TXT", true); code != rcOK {
        t.Fatal("RW rename refused", code)
    }

    image, err := d.SnapshotVolume("E")

    if err != nil || !bytes.Equal(image.Entries["RENAMED.TXT"], []byte("guest")) {
        t.Fatal("RW snapshot mismatch", err)
    }

    if _, exists := image.Entries["EXISTING.TXT"]; exists {
        t.Fatal("old file retained")
    }
}

// TestWritableDriveSelection compares the Save As list with direct path
// acceptance. Open still includes the read-only mount and removable drives.
func TestWritableDriveSelection(t *testing.T) {
    m := &Machine{Drive: NewDrive(), Presentation: newPresentation()}
    m.modal = &modalDialog{}

    if err := m.Drive.Mount("D", nil); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.MountMode("E", nil, true); err != nil {
        t.Fatal(err)
    }

    control := &standardControl{}
    control.Handle = didDriveCB
    control.Class = wcComboBox
    m.controls[control.Handle] = control
    picker := filePicker{Machine: m, save: true, drive: control}

    picker.visit("C:\\")

    if !slices.Equal(control.items, []string{"C:", "E:"}) ||
        picker.path("D:\\TEST") != "" || picker.path("E:\\TEST") != "E:\\TEST" {
        t.Fatal("Save As drives disagree with guest write access", control.items)
    }

    picker.save = false

    picker.visit("D:\\")

    if !slices.Equal(control.items, []string{"A:", "B:", "C:", "D:", "E:"}) {
        t.Fatal("Open hides available drives", control.items)
    }
}

// TestWritableVolumeSpace checks DosQueryFSInfo against actual quota charges.
// Two writable files round to three allocation units. The snapshot is separate.
func TestWritableVolumeSpace(t *testing.T) {
    const (
        allocationLevel = 1              // FSIL_ALLOC
        freeOffset      = 3 * dwordBytes // FSALLOCATE.cUnitAvail
        recordSize      = 4 * dwordBytes + wordBytes
        usedUnits       = 3
        firstDisk       = 1 // OS/2 numbers drive A as one.
    )

    m := newAPIMachine(t)

    if err := m.Drive.SetDiskLimit(fixedCapacity); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("C:\\ONE", []byte("c")); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.Mount("D", map[string][]byte{"RO": []byte("snapshot")}); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.MountMode("E", map[string][]byte{"TWO": make([]byte, diskBlockBytes + 1)}, true); err != nil {
        t.Fatal(err)
    }

    for _, drive := range "CE" {
        number := int(drive - 'A') + firstDisk
        rc := m.dosQueryFSInfo(params{number, allocationLevel, rasterPage, recordSize})
        units := m.word(rasterPage + freeOffset)

        if rc != rcOK || units != fixedCapacity / diskBlockBytes - usedUnits {
            t.Fatalf("%c returned %d free units, rc %d", drive, units, rc)
        }
    }
}

// TestWorkspaceEAs preserves binary extended attributes for private C: and
// explicitly writable mounted files as well as directory metadata.
func TestWorkspaceEAs(t *testing.T) {
    const file = "C:\\DOC.TXT"

    ea := packAttributes([]fileAttribute{{name: ".LONGNAME", flags: 0x80, value: []byte{0x12, 0, 0xff, 0x80}}})
    d := NewDrive()

    if _, err := d.Put(file, []byte("doc")); err != nil {
        t.Fatal(err)
    }

    d.ea = map[string][]byte{file: ea}
    image, err := d.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    reopened := NewDrive()

    if err = reopened.RestoreWorkspace(image); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(reopened.ea[file], ea) {
        t.Fatal("private EA bytes changed")
    }

    if err = d.MountMode("D", map[string][]byte{"DOC.TXT": []byte("doc")}, true); err != nil {
        t.Fatal(err)
    }

    d.ea["D:\\DOC.TXT"] = ea

    if d.changeFile("D:\\DOC.TXT", "D:\\RENAMED.TXT", true) != rcOK {
        t.Fatal("rename failed")
    }

    mounted, err := d.SnapshotVolume("D")

    if err != nil {
        t.Fatal(err)
    }

    if err = reopened.MountMode("D", map[string][]byte{"RENAMED.TXT": []byte("changed host bytes")}, true); err != nil {
        t.Fatal(err)
    }

    if err = reopened.RestoreVolumeStatus("D", mounted.Status, mounted.RootStatus); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(reopened.ea["D:\\RENAMED.TXT"], ea) {
        t.Fatal("mounted EA lost across rename/restart")
    }
}
