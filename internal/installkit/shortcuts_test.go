package installkit

import (
    "testing"

    pm "pmanywhere/runtime"
)

// TestDatabaseShortcut keeps the empty database out of a launcher's
// shortcut list without suppressing WPI opens or an unrelated program.
func TestDatabaseShortcut(t *testing.T) {
    const folder = "C:\\TOOLS\\SETUP\\"

    drive, err := pm.NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    row := pm.WorkplaceProgram{Title: "Installer", Executable: folder + "WARPIN.EXE"}

    if emptyDatabaseShortcut(drive, row) {
        t.Fatal("an executable name alone hid an unrelated program")
    }

    for _, file := range []string{"WPIRTL.DLL", "DATBAS_C.INI"} {
        if _, err := drive.Put(folder + file, []byte("InstallDateTime")); err != nil {
            t.Fatal(err)
        }
    }

    if !emptyDatabaseShortcut(drive, row) {
        t.Fatal("a file containing a key name is not an installed package")
    }

    row.Arguments = "C:\\TOOLS.WPI"

    if emptyDatabaseShortcut(drive, row) {
        t.Fatal("a document shortcut should still open the installer")
    }
}
