package pm

import "testing"

// createShellObject marshals the four independent ASCIIZ arguments of
// WinCreateObject into the writable guest fixture.
func createShellObject(t *testing.T, m *Machine, class, title, setup, location string, flags int) int {
    t.Helper()

    const slot = page / 4 // One quarter of the scratch page per string.

    for index, value := range []string{class, title, setup, location} {
        if len(value) >= slot {
            t.Fatal("oversized setup fixture")
        }

        m.putText(rasterPage + index * slot, value, slot)
    }

    return callOrdinal(
        t,
        m,
        "PMWP.281",
        rasterPage,
        rasterPage + slot,
        rasterPage + 2 * slot,
        rasterPage + 3 * slot,
        flags,
    )
}

// TestWorkplaceRegistration checks abstract objects, stable IDs, combined
// updates and removal on a newly restored boot volume.
func TestWorkplaceRegistration(t *testing.T) {
    const (
        apps     = "<WP_APPSFOLDER>"
        folderID = "<TEST_FOLDER>"
        toolID   = "<TEST_PROGRAM>"
        linkID   = "<TEST_LINK>"
        setup    = "OBJECTID=<TEST_PROGRAM>;EXENAME=TOOL.EXE;PARAMETERS=original;"
        updated  = "PARAMETERS=new;"
        path     = "C:\\DESKTOP\\INSTALLED SOFTWARE\\TEST!2"
    )

    m := newAPIMachine(t)
    folder := createShellObject(t, m, wpFolder, "Test/2", "OBJECTID=" + folderID, apps, coFailIfExists)
    program := createShellObject(t, m, wpProgram, "Tool", setup, folderID, coFailIfExists)
    shadow := createShellObject(
        t,
        m,
        wpShadow,
        "Shortcut",
        "OBJECTID=" + linkID + ";SHADOWID=" + toolID,
        "<WP_PROMPTS>",
        coFailIfExists,
    )

    if folder == nullHandle || program == nullHandle || shadow == nullHandle ||
        !m.Drive.dirs[path] || m.queryObject(path) != folder ||
        callOrdinal(t, m, "PMWP.263", folder, rasterPage, guestPathBytes) != pmTrue ||
        m.text(rasterPage) != path ||
        callOrdinal(t, m, "PMWP.263", program, rasterPage, guestPathBytes) != pmFalse {
        t.Fatal("folder and abstract object paths", folder, program, shadow)
    }

    if createShellObject(t, m, wpProgram, "Tool", setup, folderID, coFailIfExists) != nullHandle ||
        createShellObject(t, m, wpProgram, "Tool", updated, folderID, coUpdateIfExists) != program ||
        createShellObject(t, m, wpShadow, "Shortcut", "SHADOWID=" + linkID, "<WP_PROMPTS>", coUpdateIfExists) != nullHandle ||
        callOrdinal(t, m, "PMWP.285", program, pmTrue) != pmTrue {
        t.Fatal("duplicate, update, cycle detection or save")
    }

    snapshot, err := m.Drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    other := newAPIMachine(t)

    if err := other.Drive.RestoreWorkspace(snapshot); err != nil {
        t.Fatal(err)
    }

    if other.queryObject(folderID) != folder || other.queryObject(toolID) != program ||
        other.queryObject(linkID) != shadow || other.workplace[program].properties["EXENAME"] != "TOOL.EXE" ||
        other.workplace[program].properties["PARAMETERS"] != "new" ||
        other.workplace[shadow].properties["SHADOWID"] != toolID {
        t.Fatal("saved object definitions did not survive restart")
    }

    if callOrdinal(t, other, "PMWP.251", folder) != pmFalse ||
        callOrdinal(t, other, "PMWP.251", shadow) != pmTrue ||
        callOrdinal(t, other, "PMWP.251", program) != pmTrue || !other.Drive.dirs[path] ||
        callOrdinal(t, other, "PMWP.251", folder) != pmTrue || other.Drive.dirs[path] {
        t.Fatal("destroying a child affected its parent or left a nonempty folder")
    }

    other.workplace = nil

    if other.queryObject(toolID) != nullHandle || other.queryObject(linkID) != nullHandle ||
        other.queryObject(folderID) != nullHandle {
        t.Fatal("a deleted object reappeared in OS2.INI")
    }
}

// TestWorkplaceRefusal keeps system names reserved and folder creation
// atomic if a read-only profile cannot accept the corresponding record.
func TestWorkplaceRefusal(t *testing.T) {
    const desktop = "<WP_DESKTOP>"

    m := newAPIMachine(t)

    if err := m.Drive.installSystemFiles(); err != nil {
        t.Fatal(err)
    }

    if createShellObject(t, m, wpFolder, "Reserved", "OBJECTID=" + desktop, desktop, coFailIfExists) != nullHandle ||
        createShellObject(t, m, wpShadow, "Dangling", "SHADOWID=<UNKNOWN>", desktop, coFailIfExists) != nullHandle ||
        callOrdinal(t, m, "PMWP.251", m.queryObject(desktop)) != pmFalse {
        t.Fatal("invalid object or removal of the system folder was accepted")
    }

    entry := m.Drive.metadata[userProfilePath]
    entry.attributes |= fileReadOnly
    m.Drive.metadata[userProfilePath] = entry

    if createShellObject(t, m, wpFolder, "New", "OBJECTID=<NEW>", desktop, coFailIfExists) != nullHandle ||
        m.Drive.dirs[desktopFolder + "\\NEW"] || m.queryObject("<NEW>") != nullHandle {
        t.Fatal("a failed profile write created a partial folder")
    }
}
