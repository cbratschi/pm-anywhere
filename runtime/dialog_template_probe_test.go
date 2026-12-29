package pm

import (
    "fmt"
    "strings"
    "testing"
)

// PMDLG builds its dialog in memory. IDs identify the title and the
// owner-controlled report cells separately from the dialog's entry fields.
const (
    templateFirstRun   = 1 // PMDLG counts attempts beginning with its first action.
    templateProbeID    = 470
    templateUnitX      = 32 // DLGTITEM.x and y are signed dialog units.
    templateUnitY      = 42
    templateFirstEntry = 101
    templateLastEntry  = 108
    templateFocusID    = 104 // Fourth DLGTITEM after the root.
    templateCellOffset = 220 // IdCell minus IdEntry in PMDLG.
    templateTitleRow   = 301
    templateInitRow    = 302
    templateBeforeRow  = 303
    templateReturnRow  = 304
    templateCleanupRow = 305
)

// templateReadings checks the running dialog and derives each expected
// report cell from the displayed PM rectangle, without assuming a font.
func templateReadings(t *testing.T, m *Machine, owner *Presentation, run int) map[int]string {
    t.Helper()

    const (
        caption = "Entry sizes"
        initial = "projects.xls"
        fields  = templateLastEntry - templateFirstEntry + 1
    )

    root := m.clientHWND
    view := m.Canvas()

    if !m.Modal() || m.ModalOwner() != owner || view == nil || len(view.Fields) != fields ||
        m.Title() != caption || m.windowID(root) != templateProbeID || m.windowID(m.focus) != templateFocusID ||
        m.winQueryWindow(params{root, qwOwner}) != owner.frameHWND ||
        m.winQueryWindow(params{root, qwParent}) != hwndDesktop || !owner.windowDisabled(owner.clientHWND) {
        t.Fatalf("bad template %q on run %d, focus %d", m.Title(), run, m.windowID(m.focus))
    }

    origin := m.origins[root]
    position := pair{templateUnitX * pixelsPerDialogUnit, templateUnitY * pixelsPerDialogUnit}

    if origin != position {
        t.Fatalf("template origin %v, want %v", origin, position)
    }

    identity := fmt.Sprintf(
        "Run %d %s ID %d %d,%d %dx%d",
        run,
        caption,
        templateProbeID,
        origin[0],
        origin[1],
        view.Width,
        view.Height,
    )
    want := map[int]string{
        templateTitleRow:   identity,
        templateInitRow:    "Init 1 Focus 104 Self 1 Desktop 1 Owner frame",
        templateBeforeRow:  "Before Live 1 Visible 0 Dismissed 0 Result 0",
        templateCleanupRow: "After cleanup Live 0",
    }

    for _, field := range view.Fields {
        id := m.windowID(field.Handle)
        key := id + templateCellOffset

        if id < templateFirstEntry || id > templateLastEntry || want[key] != "" || field.Text != initial {
            t.Fatalf("unexpected field %d %q", id, field.Text)
        }

        want[key] = fmt.Sprintf(
            "%d %d,%d %dx%d",
            id,
            field.X,
            view.Height - field.Y - field.H,
            field.W,
            field.H,
        )
    }

    return want
}

// TestDialogTemplateProbe loads the same private PMDLG.EXE on both
// engines. Each dismissal must leave the handle queryable until cleanup.
// Updates sent to the owner during the wait must be visible on return.
func TestDialogTemplateProbe(t *testing.T) {
    const cleanExit = 0 // The probe calls Application.Quit on Close.

    m := runControlSample(t, "PMANYWHERE_TEST_PMDLG")
    owner := m.Presentation
    actions := []struct {
        button string
        result int
    }{
        {"OK", didOK},
        {"Cancel", didCancel},
        {"Escape", didCancel},
    }

    for index, action := range actions {
        clickTrace(t, m, "Open")

        root := m.clientHWND
        want := templateReadings(t, m, owner, index + templateFirstRun)
        want[templateReturnRow] = fmt.Sprintf(
            "Return %d Live 1 Visible 0 Dismissed 1 Result %d",
            action.result,
            action.result,
        )

        if action.button == "Escape" {
            if err := m.TabDialog(m.focus, false); err != nil || m.windowID(m.focus) != templateFocusID + 1 {
                t.Fatalf("Tab left focus at %d, err %v", m.windowID(m.focus), err)
            }

            if err := m.TabDialog(m.focus, true); err != nil || m.windowID(m.focus) != templateFocusID {
                t.Fatalf("Shift+Tab left focus at %d, err %v", m.windowID(m.focus), err)
            }

            if ran, err := m.EntryKey(m.focus, m.titles[m.focus], vkEsc, noModifiers); err != nil || !ran {
                t.Fatalf("entry Escape ran %v, err %v", ran, err)
            }
        } else {
            clickTrace(t, m, action.button)
        }

        if m.Modal() || m.Presentation != owner || owner.windowDisabled(owner.clientHWND) ||
            m.winIsWindow(params{unusedParam, root}) != pmFalse {
            t.Fatalf("dialog or owner not restored after %s", action.button)
        }

        checkTemplateReports(t, m, action.button, want)
    }

    clickTrace(t, m, "Close")

    if !m.stopped || m.ExitCode != cleanExit {
        t.Fatalf("PMDLG stopped %t exit %d", m.stopped, m.ExitCode)
    }
}

// checkTemplateReports compares PMDLG's owner readouts with the expected
// guest observations and detects missing lines or clipped text.
func checkTemplateReports(t *testing.T, m *Machine, label string, want map[int]string) {
    t.Helper()

    view := m.Canvas()

    if view == nil {
        t.Fatalf("missing owner display after %s", label)
    }

    for _, run := range view.Runs {
        id := m.windowID(run.Window)
        expected, found := want[id]

        if !found {
            continue
        }

        text := strings.Join(strings.Fields(run.Text), " ")

        if text != expected || run.Left() < 0 || run.Width() < run.Font.Metrics().Width(run.Text) ||
            run.Left() + run.Width() > view.Width {
            t.Errorf("%s report %d shows %q, want %q without clipping", label, id, text, expected)
        }

        delete(want, id)
    }

    if len(want) != 0 {
        t.Errorf("%s missing owner reports %v", label, want)
    }
}

// TestDialogTemplateReuse runs WinProcessDlg twice on one HWND. The first
// visible edit must survive dismissal. The optional hidden edit must appear
// in that same entry when the second wait starts.
func TestDialogTemplateReuse(t *testing.T) {
    const (
        firstEdit     = "first.xls"
        lastEdit      = "last.xls"
        reuseButton   = 403 // Control IDs of the two EP09 launchers.
        editButton    = 405
        firstDismiss  = templateFirstEntry + templateCellOffset // The trace occupies the eight original sizing cells.
        secondDismiss = firstDismiss + 1
        firstBack     = secondDismiss + 1
        secondBack    = firstBack + 1
        firstValue    = secondBack + 1
        secondValue   = firstValue + 1
        firstInit     = secondValue + 1
        secondInit    = firstInit + 1
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMDLG")
    owner := m.Presentation
    trials := []struct {
        label   string
        button  int
        resumed string
    }{
        {"Reuse", reuseButton, firstEdit},
        {"Edit hidden", editButton, "hidden.xls"},
    }

    for index, trial := range trials {
        clickTrace(t, m, trial.label)

        root := m.clientHWND
        field := m.focus

        if !m.Modal() || m.windowID(field) != templateFocusID || m.titles[field] != "projects.xls" {
            t.Fatalf("%s opened %q on field %d", trial.label, m.titles[field], m.windowID(field))
        }

        if err := m.SetField(field, firstEdit, litNone); err != nil {
            t.Fatal(err)
        }

        clickTrace(t, m, "OK")

        if !m.Modal() || m.clientHWND != root || m.ModalOwner() != owner ||
            !owner.windowDisabled(owner.clientHWND) || m.winWindowFromID(params{root, templateFocusID}) != field ||
            m.titles[field] != trial.resumed || m.winIsWindowVisible(params{root}) != pmTrue {
            t.Fatalf(
                "%s resumed HWND %d with %q, want %d with %q",
                trial.label,
                m.clientHWND,
                m.titles[field],
                root,
                trial.resumed,
            )
        }

        if err := m.SetField(field, lastEdit, litNone); err != nil {
            t.Fatal(err)
        }

        clickTrace(t, m, "Cancel")

        if m.Modal() || m.Presentation != owner || owner.windowDisabled(owner.clientHWND) ||
            m.winIsWindow(params{unusedParam, root}) != pmFalse ||
            m.winIsWindow(params{unusedParam, field}) != pmFalse || m.windowID(m.focus) != trial.button {
            t.Fatalf("%s did not restore the owner and retire the template", trial.label)
        }

        back := fmt.Sprintf("Focus %d F1 C1 D1 V0", trial.button)

        checkTemplateReports(t, m, trial.label, map[int]string{
            templateTitleRow:   fmt.Sprintf("Reuse %d Same dialog 1 Same field 1", index + templateFirstRun),
            templateInitRow:    "Return 1 Live 1 Visible 0 Dismissed 1 Result 1",
            templateBeforeRow:  "After clear Live 1 Visible 0 Dismissed 0 Result 1 [" + trial.resumed + "]",
            templateReturnRow:  "Return 2 Live 1 Visible 0 Dismissed 1 Result 2",
            templateCleanupRow: "After cleanup Live 0",
            firstDismiss:       "Focus 1 F0 C0 D1 V1",
            secondDismiss:      "Focus 2 F0 C0 D1 V1",
            firstBack:          back,
            secondBack:         back,
            firstValue:         "[" + firstEdit + "]",
            secondValue:        "[" + lastEdit + "]",
            firstInit:          "1 Focus 104",
            secondInit:         "1 Focus 104",
        })
    }

    clickTrace(t, m, "Close")
}

// TestDialogTemplateEarly checks dismissal during WM_INITDLG and then
// destruction by an independent owner with no PMApp child references.
func TestDialogTemplateEarly(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMDLG")
    owner := m.Presentation

    clickTrace(t, m, "Early")

    checkTemplateReports(t, m, "Early", map[int]string{
        templateInitRow:    "Init 1 Focus 104 Self 1 Desktop 1 Owner frame",
        templateBeforeRow:  "Before Live 1 Visible 0 Dismissed 1 Result 73",
        templateReturnRow:  "Return 73 Live 1 Visible 0 Dismissed 1 Result 73",
        templateCleanupRow: "After cleanup Live 0",
    })

    clickTrace(t, m, "Owner")

    checkTemplateReports(t, m, "Owner", map[int]string{
        templateInitRow:    "Init 1 Focus 104 Self 1 Desktop 1 Owner helper",
        templateBeforeRow:  "Before Live 1 Visible 0 Dismissed 0 Result 0",
        templateReturnRow:  "Return 74 Live 1 Visible 0 Dismissed 1 Result 74",
        templateCleanupRow: "After owner Owner 0 Dialog 0 Field 0 Final Live 0",
    })

    if m.Modal() || m.Presentation != owner || owner.windowDisabled(owner.clientHWND) ||
        len(owner.dismissed.windows) != 0 {
        t.Fatal("an already dismissed template remained active after cleanup")
    }

    clickTrace(t, m, "Close")
}
