package pm

import (
    "slices"
    "testing"
)

// TestInstalledProgramObjects checks fresh profile reads and the gap between
// selecting a program and starting it after the system drive is reopened.
func TestInstalledProgramObjects(t *testing.T) {
    useTestEngine(t)

    const (
        app         = "C:\\TOOLS\\EDIT.EXE"
        document    = "C:\\MY NOTES.TXT"
        oneProgram  = 1 // A single object, regardless of how many filters match.
        twoHandlers = 2 // Distinct programs may open the same document.
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    if _, err := drive.Put(app, sessionImage("EDIT", true)); err != nil {
        t.Fatal(err)
    }

    if _, err := drive.Put(document, []byte("test")); err != nil {
        t.Fatal(err)
    }

    if err := drive.RegisterWorkplaceProgram(app, "Editor"); err != nil {
        t.Fatal(err)
    }

    for _, name := range []string{app, document, "D:\\OTHER.EXE", "MISSING.EXE"} {
        if err := drive.RegisterWorkplaceProgram(name, "Editor"); err == nil {
            t.Errorf("accepted duplicate or invalid executable %s", name)
        }
    }

    rows, err := drive.WorkplacePrograms("")

    if err != nil || len(rows) != oneProgram || rows[0].Title != "Editor" || rows[0].Executable != app {
        t.Fatalf("registered programs %+v: %v", rows, err)
    }

    m, entry, err := drive.StartWorkplaceProgram(rows[0].Key, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if entry.Terminal || m.command != nil || m.network.transport != nil ||
        m.Drive.resolve("EDIT.EXE") != app || drive.resolve("EDIT.EXE") == app {
        t.Fatal("incorrect startup directory, presentation or permissions", entry, m.Drive.cwd)
    }

    if _, _, err := drive.StartWorkplaceProgram(rows[0].Key, document); err == nil {
        t.Fatal("unassociated launch")
    }

    shell, err := drive.installedShell()

    if err != nil {
        t.Fatal(err)
    }

    const (
        folder      = "<WP_APPSFOLDER>"
        viewerSetup = "EXENAME=" + app + ";ASSOCTYPE=Other,Note"
        setup       = "EXENAME=EDIT.EXE;STARTUPDIR=C:\\TOOLS;ASSOCFILTER=*.Doc,*.txt;ASSOCTYPE=Note;PARAMETERS=/open %*"
    )

    if shell.createWorkplaceObject(wpProgram, "Editor", setup, folder, coUpdateIfExists) == nullHandle {
        t.Fatal("failed to update Editor")
    }

    if _, _, err := drive.StartWorkplaceProgram(rows[0].Key, ""); err == nil {
        t.Fatal("accepted stale program key")
    }

    const proposed = "C:\\NEW.DOC"

    matches, err := drive.HasWorkplaceHandler(proposed)

    if err != nil || !matches || drive.HasPath(proposed) {
        t.Fatal("could not preview a matching filename without creating it", err)
    }

    if _, err := drive.WorkplacePrograms(proposed); err == nil {
        t.Fatal("preview allowed a missing document to launch")
    }

    if matches, err := drive.HasWorkplaceHandler("C:\\NEW.WPI"); err != nil || matches {
        t.Fatal("unrelated extension matched", err)
    }

    rows, err = drive.WorkplacePrograms(document)

    if err != nil || len(rows) != oneProgram || rows[0].Arguments != "/open \"" + document + "\"" {
        t.Fatalf("filename handler %+v: %v", rows, err)
    }

    if shell.createWorkplaceObject(wpProgram, "Viewer", viewerSetup, folder, coFailIfExists) == nullHandle {
        t.Fatal("failed to register Viewer")
    }

    //single EAT_ASCII record containing the four-byte type name
    drive.ea[document] = packAttributes([]fileAttribute{{name: ".TYPE", value: []byte("\xfd\xff\x04\x00Note")}})
    rows, err = drive.WorkplacePrograms(document)

    if err != nil || len(rows) != twoHandlers || rows[0].Title != "Editor" || rows[1].Title != "Viewer" {
        t.Fatalf("type handlers %+v: %v", rows, err)
    }
}

// TestAssociationTypes exercises serialized EAT_MVMT and EAT_MVST records.
// A partial second item must invalidate the entire type list.
func TestAssociationTypes(t *testing.T) {
    for _, record := range []string{
        "\xdf\xff\x00\x00\x02\x00\xfd\xff\x01\x00A\xfd\xff\x02\x00BC",
        "\xde\xff\x00\x00\x02\x00\xfd\xff\x01\x00A\x02\x00BC",
    } {
        if names := attributeTypes([]byte(record)); !slices.Equal(names, []string{"A", "BC"}) {
            t.Fatalf("decoded %q as %q", record, names)
        }

        for i := range len(record) {
            if len(attributeTypes([]byte(record[:i]))) != 0 {
                t.Fatalf("accepted truncated association %q", record[:i])
            }
        }
    }
}

// TestWorkplaceParameters keeps substitution confined to the guest command
// line, including a literal percent sign in a file name.
func TestWorkplaceParameters(t *testing.T) {
    const document = "C:\\TEXT\\MY %FILE.TXT"

    for template, expected := range map[string]string{
        "%":                        "",
        "":                         "\"" + document + "\"",
        "read":                     "read \"" + document + "\"",
        "\"%*\"":                   "\"" + document + "\"",
        "%**D %**P %**F %**N %**E": "C: C:\\TEXT \"MY %FILE.TXT\" \"MY %FILE\" TXT",
    } {
        if actual, ok := workplaceArguments(template, document); !ok || actual != expected {
            t.Errorf("%q produced %q, want %q", template, actual, expected)
        }
    }

    for _, unsupported := range []string{"%[Prompt]", "%**", "%**Z", "bad\x00input"} {
        if _, ok := workplaceArguments(unsupported, document); ok {
            t.Errorf("accepted %q", unsupported)
        }
    }
}
