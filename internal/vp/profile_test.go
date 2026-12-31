package vp

import (
    "bytes"
    "os"
    "slices"
    "testing"

    pm "pmanywhere/runtime"
)

// PMINI.PAS creates the four entry fields and two lists in this order.
const (
    profilePathField = iota
    profileApplication
    profileKey
    profileApplications
    profileKeys
    profileValue
    profileFields
)

// The editor queries the two boot paths. The private name is typed by the user.
const (
    profileTestUser   = "C:\\OS2\\OS2.INI"
    profileTestSystem = "C:\\OS2\\OS2SYS.INI"
    profileTestPath   = "C:\\PRIVATE.INI"
)

// openProfileEditor starts the original LX image with an optional private INI
// from an earlier guest. Each start gets an independent virtual drive.
func openProfileEditor(t *testing.T, exe, previous []byte) *pm.Machine {
    t.Helper()

    m, err := pm.New("PMINI.EXE", exe, "")

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if previous != nil {
        if _, err := m.Drive.Put(profileTestPath, previous); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Stopped() || m.Title() != "PM INI Editor 1.0" || m.Canvas() == nil ||
        len(m.Canvas().Fields) != profileFields {
        t.Fatalf("missing PM INI Editor frame or fields in %q", m.Title())
    }

    return m
}

// profileAction clicks a visible button so PMApp dispatches the command.
func profileAction(t *testing.T, m *pm.Machine, caption string) {
    t.Helper()

    for _, run := range m.Canvas().Runs {
        if run.Text != caption {
            continue
        }

        x := run.Left() + run.Width() / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        m.PressButton(x, y)

        if err := m.Click(x, y); err != nil {
            t.Fatal(caption, err)
        }

        return
    }

    t.Fatalf("missing profile action %q", caption)
}

// profileInput sends an entry edit or selects an existing list row by name.
func profileInput(t *testing.T, m *pm.Machine, index int, text string) {
    t.Helper()

    const edit = -1 // Text edit without a selected item.

    field := m.Canvas().Fields[index]
    row := edit

    if field.List {
        row = slices.Index(field.Choices, text)

        if row < 0 {
            t.Fatalf("missing profile row %q in %v", text, field.Choices)
        }
    }

    if err := m.SetField(field.Handle, text, row); err != nil {
        t.Fatal(err)
    }
}

// profileBytes snapshots only the editor's private guest file.
func profileBytes(t *testing.T, m *pm.Machine) []byte {
    t.Helper()

    data, err := m.Drive.CopyFile(profileTestPath)

    if err != nil {
        t.Fatal(err)
    }

    return data
}

// checkProfileView checks the path, both selectors and the rendered value
// after choosing a boot profile or opening a private file.
func checkProfileView(t *testing.T, m *pm.Machine, path, app, key, value string) {
    t.Helper()

    fields := m.Canvas().Fields

    if fields[profilePathField].Text != path || fields[profileApplication].Text != app ||
        fields[profileKey].Text != key || fields[profileValue].Text != value {
        t.Fatalf(
            "profile %q, application %q, key %q, value %q",
            fields[profilePathField].Text,
            fields[profileApplication].Text,
            fields[profileKey].Text,
            fields[profileValue].Text,
        )
    }
}

// TestPascalProfile compiles and runs the PMApp editor on native and Wasm.
// A partial hex edit must neither truncate another row nor drop embedded zeros.
func TestPascalProfile(t *testing.T) {
    const (
        success = 0 // Virtual Pascal compiler exit status.
        section = "Sample"
        key     = "Palette"
        first   = "0123456789ABCDEF" // A complete row of sixteen bytes.
        text    = first + "xyz"
        last    = "FF 00 02 40"
        binary  = first + "\xff\x00\x02\x40"
    )

    source, err := os.ReadFile("../../examples/pascal/PMINI.PAS")

    if err != nil {
        t.Fatal(err)
    }

    result, err := Compile(testInstallation(t), string(source))

    if err != nil || result.Code != success {
        t.Fatal(err, result.Output)
    }

    m := openProfileEditor(t, result.EXE, nil)

    profileInput(t, m, profileApplications, "PM_SystemFonts")
    profileInput(t, m, profileKeys, "WindowTitles")

    checkProfileView(t, m, profileTestUser, "PM_SystemFonts", "WindowTitles", "9.WarpSans Bold")

    profileAction(t, m, "System")
    checkProfileView(t, m, profileTestSystem, "PM_SPOOLER", "DIR", "C:\\SPOOL;")

    profileAction(t, m, "User")
    checkProfileView(t, m, profileTestUser, "PM_ControlPanel", "Beep", "1")

    profileInput(t, m, profilePathField, profileTestSystem)
    profileAction(t, m, "Open / create")
    checkProfileView(t, m, profileTestSystem, "PM_SPOOLER", "DIR", "C:\\SPOOL;")

    profileInput(t, m, profilePathField, profileTestPath)
    profileAction(t, m, "Open / create")
    checkProfileView(t, m, profileTestPath, "", "", "")

    empty := profileBytes(t, m)

    profileInput(t, m, profileApplication, section)
    profileInput(t, m, profileKey, key)
    profileInput(t, m, profileValue, text)

    if !bytes.Equal(empty, profileBytes(t, m)) {
        t.Fatal("editing changed the file before Save")
    }

    profileAction(t, m, "Save")

    saved := profileBytes(t, m)

    if !bytes.Contains(saved, []byte(text + "\x00")) {
        t.Fatal("text lacked a terminating zero")
    }

    profileAction(t, m, "Hex")
    profileAction(t, m, "Next")

    if got := m.Canvas().Fields[profileValue].Text; got != "78 79 7A 00" {
        t.Fatalf("unexpected second row %q", got)
    }

    profileInput(t, m, profileValue, "FF")
    profileAction(t, m, "Save")

    if !bytes.Equal(saved, profileBytes(t, m)) {
        t.Fatal("short hex row overwrote the original value")
    }

    profileInput(t, m, profileValue, last)
    profileAction(t, m, "Save")

    updated := profileBytes(t, m)

    if !bytes.Contains(updated, []byte(binary)) {
        t.Fatal("hex edit damaged the unchanged row or an embedded zero")
    }

    reopened := openProfileEditor(t, result.EXE, updated)

    profileInput(t, reopened, profilePathField, profileTestPath)
    profileAction(t, reopened, "Open / create")
    profileAction(t, reopened, "Next")

    fields := reopened.Canvas().Fields

    if fields[profileApplication].Text != section || fields[profileKey].Text != key ||
        fields[profileValue].Text != last || !bytes.Equal(updated, profileBytes(t, reopened)) {
        t.Fatal("binary setting changed after a fresh launch")
    }

    //a second writer replaces the file while the editor still shows the last row
    if _, err := reopened.Drive.Put(profileTestPath, saved); err != nil {
        t.Fatal(err)
    }

    profileInput(t, reopened, profileValue, "01 02 03 04")
    profileAction(t, reopened, "Save")

    if !bytes.Equal(saved, profileBytes(t, reopened)) {
        t.Fatal("stale row overwrote an intervening edit")
    }

    profileAction(t, reopened, "Revert")

    if got := reopened.Canvas().Fields[profileValue].Text; got != text {
        t.Fatalf("revert left a stale value %q", got)
    }
}
