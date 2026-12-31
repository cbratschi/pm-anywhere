package pm

import (
    "os"
    "path/filepath"
    "testing"
)

// runControlSample loads a user-supplied Pascal executable for a control test.
// Local builds remain optional so the tests need no extra guest binaries in Git.
func runControlSample(t *testing.T, variable string) *Machine {
    t.Helper()
    useTestEngine(t)

    path := os.Getenv(variable)

    if path == "" {
        t.Skip("set " + variable + " to the compiled control sample")
    }

    data, err := os.ReadFile(path)

    if err != nil {
        t.Fatal(err)
    }

    m, err := New(filepath.Base(path), data, "")

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    m.StandardDialogs = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    return m
}

// TestControlGallery checks the twelve client classes created by CONTROLS.PAS,
// the entry field's outer margin and the standard PM frame, caption and menu.
func TestControlGallery(t *testing.T) {
    const entryID = 110 // IdEntry in the gallery's Text and lists panel.

    m := runControlSample(t, "PMANYWHERE_TEST_CONTROLS")

    if m.FrameHandle() == nullHandle || m.frameFlags & fcfTitleBar == 0 ||
        m.Title() != "PM Controls 1.0" || m.MenuHandle() == nullHandle || len(m.Menu) == 0 {
        t.Fatalf(
            "missing gallery frame, title bar or menu: %q, flags %#x, %d headings",
            m.Title(),
            m.frameFlags,
            len(m.Menu),
        )
    }

    classes := make(map[int]bool)

    for _, item := range m.clientItems() {
        if m.liveWindow(item.Handle) && m.systemClasses[item.Handle] == item.Class {
            classes[item.Class] = true
        }
    }

    for _, class := range []int{
        wcComboBox, wcButton, wcStatic, wcEntryField, wcListBox, wcScrollbar,
        wcMLE, wcSpinButton, wcContainer, wcSlider, wcValueSet, wcNotebook,
    } {
        if !classes[class] {
            t.Errorf("CONTROLS.PAS did not create a live PM class #%d", class)
        }
    }

    for _, field := range m.Canvas().Fields {
        if m.windowID(field.Handle) == entryID {
            if field.Clips != nil {
                t.Fatalf("entry field %v clipped by neighboring controls to %v", field.bounds(), field.Clips)
            }

            return
        }
    }

    t.Fatal("missing entry field")
}

// TestControlChecks uses PMCHECK.PAS to read both SHORT limits through
// the original command procedure and verify that its list actually overflows.
func TestControlChecks(t *testing.T) {
    const (
        checkValues = 104 // PMCHECK.PAS IdCheck.
        rowCount    = 24  // ChoiceCount in the Pascal list fixture.
        initial     = "Signed: -32768    Unsigned: 65535"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMCHECK")

    if err := m.Command(checkValues); err != nil {
        t.Fatal(err)
    }

    client := m.Canvas()

    if client == nil {
        t.Fatal("PMCHECK.PAS did not open its PM client")
    }

    var scrolledList, readOnly, converted bool

    for _, field := range client.Fields {
        if field.List {
            scrolledList = len(field.Choices) == rowCount && field.RowHeight * rowCount > field.H
        }

        readOnly = readOnly || field.ReadOnly
    }

    for _, run := range client.Runs {
        converted = converted || run.Text == initial
    }

    if !scrolledList || !readOnly || !converted {
        t.Fatalf("PMCHECK.PAS list=%t, read-only=%t, converted=%t", scrolledList, readOnly, converted)
    }
}
