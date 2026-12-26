package pm

import "testing"

// pressDialogButton clicks a control from the original dialog template.
func pressDialogButton(t *testing.T, m *Machine, id int) {
    t.Helper()

    for _, c := range m.dialogItems {
        if c.ID == id {
            if err := m.Click(c.X+c.W/2, m.Canvas().Height-c.Y-c.H/2); err != nil {
                t.Fatal(err)
            }

            return
        }
    }

    t.Fatalf("missing button %d in %s", id, m.Title())
}

// TestEditorAbout checks both original RLE24 resources and the dialog
// dimensions the guest derives from GpiQueryBitmapParameters.
func TestEditorAbout(t *testing.T) {
    for _, archive := range []string{"edp100.zip", "edp101b2.zip"} {
        m := loadTest(t, archive, "", "")

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        if err := m.Command(999); err != nil {
            t.Fatal(err)
        }

        v := m.Canvas()

        if v == nil || !v.Dialog || v.Width != 360 || v.Height != 236 ||
            v.Picture == nil || v.Picture.W != 340 || v.Picture.H != 180 ||
            v.Picture.X != 10 || v.Picture.Y != 10 {
            t.Fatalf("%s did not paint its full About logo", archive)
        }

        pressDialogButton(t, m, 1)

        if m.Modal() || m.Stopped() {
            t.Fatalf("%s failed to return from About", archive)
        }
    }
}

// TestEditorDialogs checks the modeless calculator and all four Options
// commands with an open document, including the return to its editor.
func TestEditorDialogs(t *testing.T) {
    m := loadTest(t, "edp101b2.zip", "", "")

    if _, err := m.Drive.Put("NOTES.TXT", []byte("Hello world")); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    m.Choose = func() string { return "C:\\NOTES.TXT" }

    if err := m.Command(24330); err != nil {
        t.Fatal(err)
    }

    editor := m.FrameHandle()

    if err := m.Command(601); err != nil {
        t.Fatal(err)
    }

    if m.FrameHandle() == editor || m.Modal() || m.Title() != "Calc" {
        t.Fatal("calculator did not open independently")
    }

    for _, id := range []int{'2', '+', '3', '='} {
        pressDialogButton(t, m, id)
    }

    if len(m.dialogItems) == 0 || m.titles[m.dialogItems[0].Handle] != "5" {
        t.Fatal("unexpected calculator result")
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    for command, page := range map[int]int{701: 1, 1001: 2, 1002: 5, 1003: 6} {
        if err := m.Command(command); err != nil {
            t.Fatal(err)
        }

        book := m.books[m.children[pair{m.clientHWND, 100}]]

        if !m.Modal() || m.HostFrame() != editor ||
            book == nil || len(book.pages) != 6 || book.active != page {
            t.Fatalf("wrong notebook for command %d", command)
        }

        if command == 701 {
            exerciseTabs(t, m, book)
        }

        pressDialogButton(t, m, 1)

        if m.Modal() || m.FrameHandle() != editor || m.ExitCode >= 0 || len(m.TakeDialogs()) > 0 {
            t.Fatalf("did not return to the editor after command %d", command)
        }
    }
}

// exerciseTabs visits the visible notebook through its own page turn buttons.
func exerciseTabs(t *testing.T, m *Machine, book *notebook) {
    t.Helper()

    for _, item := range m.dialogItems {
        if item.Handle != book.handle {
            continue
        }

        for page := 2; page <= len(book.pages); page++ {
            tabs, _ := m.bookLayout(item, book)
            next := tabs[len(tabs)-1]

            if err := m.Click(next.x+next.w-5, m.Canvas().Height-next.y-next.h+5); err != nil {
                t.Fatal(err)
            }

            if book.active != page {
                t.Fatalf("expected page %d, got %d", page, book.active)
            }
        }

        return
    }

    t.Fatal("missing notebook")
}

// TestModalCleanup leaves a dialog suspended when the host releases the guest.
func TestModalCleanup(t *testing.T) {
    m := loadTest(t, "mixom200.zip", "MIXOMAT.EXE", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    book := m.books[m.children[pair{m.clientHWND, 100}]]

    if !m.Modal() || book == nil || len(book.pages) != 18 {
        t.Fatal("missing settings notebook")
    }

    checkNotebookThemes(t, m, book)
    exerciseTabs(t, m, book)

    if err := m.Key(0, 8, 0); err != nil {
        t.Fatal(err)
    }

    pressDialogButton(t, m, 700)

    if !m.Modal() || len(m.TakeDialogs()) > 0 {
        t.Fatal("unable to reopen settings")
    }

    m.Close()
}

// checkNotebookThemes exercises every major tab and the active page heading.
// It also checks that a theme change leaves the original dialog intact.
func checkNotebookThemes(t *testing.T, m *Machine, book *notebook) {
    t.Helper()

    initial := m.Canvas()

    for _, theme := range []string{"warp3", "ecs", "candybarz", "native", "warp4"} {
        m.SetControlTheme(theme)

        view := m.Canvas()

        if book.active != 1 || len(view.Fields) != 1 || view.Fields[0].Text != "220H" {
            t.Fatalf("%s lost the selected port", theme)
        }

        if theme == "warp3" {
            if view.Width <= initial.Width {
                t.Fatal("missing Warp 3 tab column")
            }

            continue
        }

        if view.Width != initial.Width || view.Height != initial.Height {
            t.Fatalf("%s did not restore the original page size", theme)
        }
    }

    for _, item := range m.dialogItems {
        if item.Handle != book.handle {
            continue
        }

        seen := make(map[int]bool)

        for range len(book.pages) {
            tabs, _ := m.bookLayout(item, book)

            var arrow bookTab

            for _, tab := range tabs {
                if tab.part == majorTab {
                    seen[tab.page] = true
                }

                if tab.part == scrollTabs && tab.page == 1 {
                    arrow = tab
                }
            }

            for _, run := range m.Canvas().Runs {
                if run.Window == book.handle && run.Width() < run.Font.Metrics().Width(run.Text) {
                    t.Fatalf("clipped notebook label %q", run.Text)
                }
            }

            if arrow.section <= book.first {
                break
            }

            x := arrow.x + arrow.w/2
            y := initial.Height - arrow.y - arrow.h/2

            if err := m.Click(x, y); err != nil {
                t.Fatal(err)
            }

            if book.active != 1 || book.first != arrow.section {
                t.Fatal("tab scrolling changed the active page or stalled")
            }
        }

        for i, page := range book.pages {
            if page.style&64 != 0 && !seen[i+1] {
                t.Fatalf("unreachable tab %q", page.tab)
            }
        }

        return
    }

    t.Fatal("missing Mixomat notebook")
}
