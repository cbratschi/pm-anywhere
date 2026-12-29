package pm

import "testing"

// TestPendingFrameFocus checks the focus reported to a callback, a later
// local request and the loss of the requested window before dispatch ends.
func TestPendingFrameFocus(t *testing.T) {
    m := &Machine{Presentation: newPresentation()}
    document := m.Presentation

    m.pushFrame()

    tool := m.Presentation
    request := params{hwndDesktop, tool.clientHWND}

    if !m.ActivateFrame(document.frameHWND) || m.winSetFocus(request) != pmTrue {
        t.Fatal("could not request focus on the modeless tool")
    }

    if m.Presentation != document || m.winQueryFocus(params{hwndDesktop}) != tool.clientHWND {
        t.Fatal("the callback lost its context or could not query the new focus")
    }

    m.winSetFocus(params{hwndDesktop, document.clientHWND})
    m.activatePendingFocus()

    if m.Presentation != document || m.winQueryFocus(params{hwndDesktop}) != document.clientHWND {
        t.Fatal("a later local focus request did not supersede the first one")
    }

    m.winSetFocus(request)

    tool.destroying[tool.frameHWND] = true

    m.activatePendingFocus()

    if m.Presentation != document || m.winQueryFocus(params{hwndDesktop}) != document.clientHWND {
        t.Fatal("a destroyed frame took focus from the document")
    }
}

// TestEditorRaiseCalculator reselects a live modeless tool and returns to
// the document before opening both a guest and a system dialog.
func TestEditorRaiseCalculator(t *testing.T) {
    const (
        calculator  = 601   // Editor+ Tools > Calc.
        preferences = 701   // Editor+ Options > Preferences.
        open        = 24330 // PMApp File > Open.
        frameCount  = 2     // One editor and one modeless calculator.
    )

    m := loadTest(t, "edp101b2.zip", "", "")
    m.StandardDialogs = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    editor, focus := m.FrameHandle(), m.focus

    if err := m.Command(calculator); err != nil {
        t.Fatal(err)
    }

    tool := m.FrameHandle()

    if tool == editor || m.Title() != "Calc" || !m.ActivateFrame(editor) {
        t.Fatal("missing modeless calculator or editor")
    }

    for _, dialog := range []struct {
        command int
        title   string
    }{{
        command: preferences,
        title:   "Editor Options",
    }, {
        command: open,
        title:   "Open",
    }} {
        if err := m.Command(calculator); err != nil {
            t.Fatal(err)
        }

        if m.FrameHandle() != tool || len(m.Frames()) != frameCount || m.Modal() {
            t.Fatalf("expected the existing calculator in front, got %v", m.Frames())
        }

        if !m.ActivateFrame(editor) || m.winQueryFocus(params{hwndDesktop}) != focus {
            t.Fatal("the calculator displaced the editor's input focus")
        }

        if err := m.Command(dialog.command); err != nil {
            t.Fatal(err)
        }

        if !m.Modal() || m.HostFrame() != editor || m.Title() != dialog.title {
            t.Fatalf("expected %q above the editor, got %v", dialog.title, m.Frames())
        }

        if err := m.Command(didCancel); err != nil {
            t.Fatal(err)
        }

        if m.Modal() || m.FrameHandle() != editor || len(m.Frames()) != frameCount {
            t.Fatalf("closing %q lost the document or tool", dialog.title)
        }
    }
}

// TestEditorReopenCalculator closes the original modeless tool twice in one
// process. The editor must receive its close notification and retain its position.
func TestEditorReopenCalculator(t *testing.T) {
    m := loadTest(t, "edp101b2.zip", "", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    editor := m.FrameHandle()
    position := pair{190, 140}
    switches := len(m.services.switches)
    tables := len(m.tables)

    for attempt := range 2 {
        if err := m.Command(601); err != nil {
            t.Fatal(err)
        }

        if m.Stopped() ||
            m.FrameHandle() == editor ||
            m.Modal() ||
            m.Title() != "Calc" {
            t.Fatalf(
                "launch %d: %q, exit %d, %s",
                attempt + 1,
                m.Title(),
                m.ExitCode,
                m.Console(),
            )
        }

        if attempt == 0 {
            m.winSetWindowPos(params{m.clientHWND, 0, position[0], position[1], 0, 0, swpMove})
        } else {
            if got := m.origins[m.clientHWND]; got != position {
                t.Fatalf("reopened at %v, want %v", got, position)
            }

            for _, id := range []int{'7', '+', '2', '='} {
                pressDialogButton(t, m, id)
            }

            if len(m.dialogItems) == 0 || m.titles[m.dialogItems[0].Handle] != "9" {
                t.Fatal("reopened calculator did not compute the result")
            }
        }

        if err := m.Quit(); err != nil {
            t.Fatal(err)
        }

        if m.Stopped() ||
            m.FrameHandle() != editor ||
            len(m.Frames()) != 1 ||
            len(m.TakeDialogs()) != 0 {
            t.Fatalf("close %d did not return to the editor: %s", attempt + 1, m.Console())
        }

        if len(m.services.switches) != switches || len(m.tables) != tables {
            t.Errorf(
                "close %d left %d switch entries and %d accelerator tables, want %d and %d",
                attempt + 1,
                len(m.services.switches),
                len(m.tables),
                switches,
                tables,
            )
        }
    }
}

// TestEditorOptionsAfterCalculator closes two consecutive dialogs on the
// first idle turn. The preferences notebook starts threads that read and
// update controls owned by the dialog during initialization.
func TestEditorOptionsAfterCalculator(t *testing.T) {
    const (
        calculator  = 601 // Editor+ Tools > Calc.
        preferences = 701 // Editor+ Options > Preferences.
        about       = 999 // Editor+ Help > About.
    )

    for _, async := range []bool{false, true} {
        m := loadTest(t, "edp101b2.zip", "EDITOR.EXE", "")
        m.AsyncFrames = async

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        editor := m.FrameHandle()

        for _, action := range []int{calculator, preferences, about} {
            if err := m.Command(action); err != nil {
                t.Fatalf("opening %d with async=%v failed: %v", action, async, err)
            }

            if m.FrameHandle() == editor || m.Canvas() == nil {
                t.Fatalf("missing dialog %d", action)
            }

            if err := m.Quit(); err != nil {
                t.Fatalf("closing %d with async=%v failed: %v", action, async, err)
            }

            if m.FrameHandle() != editor || m.HasPreviousFrame() || m.Busy() {
                t.Fatalf("editor did not resume after %d", action)
            }
        }
    }
}

// TestEditorSearchAfterCalculator finds and replaces text twice in the same
// document. A worker's incremental redraw must not leave the old text visible.
func TestEditorSearchAfterCalculator(t *testing.T) {
    const file = "C:\\NOTES.TXT"

    m := loadTest(t, "edp101b2.zip", "", "")

    if _, err := m.Drive.Put(file, []byte("Hello world!\r\nSecond line\r\n")); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    m.Choose = func() string {
        return file
    }

    if err := m.Command(24330); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(601); err != nil {
        t.Fatal(err)
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    for _, change := range [][2]string{{"world", "there"}, {"there", "all"}} {
        submitEditorSearch(t, m, 24326, change[0])

        view := m.Canvas()

        if view == nil || view.Caret == nil || len(view.Runs) != 2 ||
            view.Caret.X != view.Runs[0].X + view.Runs[0].Font.Metrics().Width("Hello ") {
            t.Fatal("Find did not move the caret to the match")
        }

        submitEditorSearch(t, m, 24327, change[0], change[1])

        view = m.Canvas()

        if view == nil || len(view.Runs) != 2 ||
            view.Runs[0].Text != "Hello " + change[1] + "!" || view.Runs[1].Text != "Second line" {
            t.Fatal("Replace left stale text in the document")
        }
    }

    if err := m.Key(0, 33, 0); err != nil {
        t.Fatal(err)
    }

    data, err := m.Drive.CopyFile(file)

    if err != nil || string(data) != "Hello all!\r\nSecond line\r\n" {
        t.Fatalf("saved %q: %v", data, err)
    }
}

// submitEditorSearch fills the original Find or Replace dialog in tab order
// and checks that accepting it returns to the document without an error.
func submitEditorSearch(t *testing.T, m *Machine, commandID int, values ...string) {
    t.Helper()

    if err := m.Command(commandID); err != nil {
        t.Fatal(err)
    }

    view := m.Canvas()

    if !m.Modal() || view == nil || len(view.Fields) != len(values) {
        t.Fatalf("missing search fields for command %d", commandID)
    }

    for i, value := range values {
        if err := m.SetField(view.Fields[i].Handle, value, -1); err != nil {
            t.Fatal(err)
        }
    }

    pressDialogButton(t, m, 1)

    if dialogs := m.TakeDialogs(); m.Modal() || m.Stopped() || len(dialogs) != 0 {
        t.Fatalf("command %d did not return to the document: %v", commandID, dialogs)
    }
}
