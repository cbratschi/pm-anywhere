package program

import (
    "io/fs"
    "testing"
    "time"
)

// TestSelectedImage checks the bytes at launch even when no picker ran or
// when the package changed after the user saved an explicit selection.
func TestSelectedImage(t *testing.T) {
    const (
        member = "tools/main.exe"
        helper = "tools/debug.run"
    )

    stamp := time.Time{}
    valid := resourceFixture{name: member, data: []byte("original")}
    run := resourceFixture{name: helper, data: []byte("helper")}
    aliases := resourceArchive(t, stamp, valid, resourceFixture{name: "TOOLS\\MAIN.EXE"})
    duplicate := resourceArchive(t, stamp, valid, resourceFixture{name: "Tools/Main.EXE"})
    helpers := resourceArchive(t, stamp, run, resourceFixture{name: "TOOLS\\DEBUG.RUN"})

    rejectSelectedImage(t, aliases, member)
    rejectSelectedImage(t, duplicate, member)
    rejectSelectedImage(t, helpers, helper)
    rejectSelectedImage(t, resourceArchive(t, stamp, valid, run), "main.exe")
    rejectSelectedImage(t, resourceArchive(t, stamp, valid, run), "tools\\main.exe")
    rejectSelectedImage(t, resourceArchive(t, stamp, valid, resourceFixture{name: "other.exe"}), "")
    rejectSelectedImage(t, []byte("unexpected raw image"), member)

    for _, entry := range []resourceFixture{
        {name: member, mode: fs.ModeSymlink, data: []byte("link")},
        {name: "tools/../main.exe", data: []byte("parent")},
        {name: "C:\\main.exe", data: []byte("absolute")},
        {name: helper, mode: fs.ModeSymlink, data: []byte("link")},
        {name: "../debug.run", data: []byte("parent")},
        {name: "tools/other.txt", data: []byte("note")},
    } {
        archive := resourceArchive(t, stamp, entry)

        rejectSelectedImage(t, archive, entry.name)
        rejectSelectedImage(t, archive, "")
    }

    archive := resourceArchive(
        t,
        stamp,
        valid,
        run,
        resourceFixture{name: "tools/view.dll", data: []byte("module")},
        resourceFixture{name: "tools/view.cfg", data: []byte("configuration")},
    )
    name, data, err := Decode("program.zip", archive, "TOOLS/Debug.Run")

    if err != nil || name != "DEBUG.RUN" || string(data) != string(run.data) {
        t.Fatalf("explicit helper %q (%v)", name, err)
    }

    inputs, err := ArchiveFolder(archive, "TOOLS/Debug.Run")

    if err != nil || string(inputs.Directory["VIEW.CFG"]) != "configuration" ||
        string(inputs.Libraries["VIEW.DLL"]) != "module" {
        t.Errorf("wrong helper directory or libraries (%v)", err)
    }

    //single-image registrations preserve just the archive path
    if _, _, err := Decode("program.ZIP", valid.data, ""); err == nil {
        t.Error("accepted raw bytes in place of a selected ZIP")
    }

    name, data, err = Decode("main.exe", valid.data, "")

    if err != nil || name != "MAIN.EXE" || string(data) != string(valid.data) {
        t.Errorf("ordinary raw launch %q (%v)", name, err)
    }
}

// rejectSelectedImage verifies that no loader can use rejected bytes to
// select an executable, a working directory or a set of sibling libraries.
func rejectSelectedImage(t *testing.T, archive []byte, member string) {
    t.Helper()

    if _, _, err := Decode("program.zip", archive, member); err == nil {
        t.Errorf("decoded invalid member %q", member)
    }

    if _, err := ArchiveInputs(archive, member); err == nil {
        t.Errorf("loaded inputs for invalid member %q", member)
    }

    if _, err := ArchiveFolder(archive, member); err == nil {
        t.Errorf("selected a folder for invalid member %q", member)
    }

    if _, _, err := ArchiveModules(archive, member); err == nil {
        t.Errorf("selected libraries for invalid member %q", member)
    }
}
