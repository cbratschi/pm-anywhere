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

// TestSystemSetupShadow checks the standard WPS System Setup location
// and the link to a program in a different folder across a profile reload.
func TestSystemSetupShadow(t *testing.T) {
    const (
        configuration = "<WP_CONFIG>"
        setupPath     = desktopFolder + "\\OS!2 SYSTEM\\SYSTEM SETUP"
        programID     = "<DEMO_PROGRAM>"
        shadowID      = "<DEMO_LINK>"
        properties    = "SHADOWID=" + programID + ";OBJECTID=" + shadowID + ";"
    )

    m := newAPIMachine(t)
    folder := m.queryObject(configuration)

    if folder == nullHandle || m.workplace[folder].path != setupPath ||
        m.queryObject(setupPath) != folder || validObjectID(configuration) {
        t.Fatal("missing or replaceable System Setup folder")
    }

    if createShellObject(t, m, wpProgram, "Demo", "OBJECTID=" + programID, "<WP_DESKTOP>", coFailIfExists) == nullHandle ||
        createShellObject(t, m, wpShadow, "Demo", properties, configuration, coReplaceIfExists) == nullHandle {
        t.Fatal("cannot link a program into System Setup")
    }

    m.workplace = nil
    link := m.queryObject(shadowID)

    if link == nullHandle || m.workplace[link].properties["SHADOWID"] != programID ||
        m.workplace[link].path != setupPath {
        t.Fatal("lost the shadow or its destination after reopening the profile")
    }
}

// TestWorkplaceClassList follows the OS/2 OBJCLASS chain using only the
// buffer size returned by the first call. A short buffer must remain intact.
func TestWorkplaceClassList(t *testing.T) {
    const (
        enumerate    = "PMWP.205"
        size         = rasterPage
        buffer       = size + dwordBytes
        classOffset  = dwordBytes // The first field points to the next record.
        moduleOffset = classOffset + dwordBytes
        record       = moduleOffset + dwordBytes
        marker       = 0xabababab // Detect writes to an undersized buffer or past the end.
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, enumerate, nullPointer, size) != pmTrue {
        t.Fatal("size query failed")
    }

    required := m.word(size)
    expected := []string{"WPFolder", "WPProgram", "WPShadow"}

    if required < len(expected) * record || required > page - 2 * dwordBytes {
        t.Fatalf("unexpected OBJCLASS size %d", required)
    }

    m.words(size, required - 1, marker)

    if callOrdinal(t, m, enumerate, buffer, size) != pmFalse || m.word(buffer) != marker ||
        m.takePMError(false) & wordMask != wperrBufferOverflow || m.word(size) != required {
        t.Fatal("short class buffer was not rejected atomically")
    }

    m.words(buffer + required, marker)

    if callOrdinal(t, m, enumerate, buffer, size) != pmTrue || m.word(buffer + required) != marker {
        t.Fatal("exact-size buffer failed")
    }

    address := buffer
    end := buffer + required

    for _, want := range expected {
        if address < buffer || address > end - record {
            t.Fatalf("invalid OBJCLASS link %#x", address)
        }

        name := m.word(address + classOffset)
        module := m.word(address + moduleOffset)

        if name < buffer || name >= end || module < buffer || module >= end ||
            m.textLimit(name, end - name) != want || m.textLimit(module, end - module) != "PMWP" {
            t.Fatalf("invalid class or module for %s", want)
        }

        address = m.word(address)
    }

    if address != nullPointer || callOrdinal(t, m, enumerate, buffer, nullPointer) != pmFalse ||
        m.takePMError(false) & wordMask != wperrInvalidBuffer {
        t.Fatal("incorrect list termination or size pointer validation")
    }
}
