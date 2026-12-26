package pm

import (
    "testing"

    "pmanywhere/internal/ipf"
    "pmanywhere/program"
)

// TestHelpSubtable checks the word stride, the optional extension words and
// the terminating zero ID used by compiled RT_HELPSUBTABLE resources.
func TestHelpSubtable(t *testing.T) {
    data := []byte{
        3, 0,
        9, 0, 20, 1, 8, 0,
        8, 0, 40, 1, 0, 0,
        0, 0, 0, 0, 0, 0,
        7, 0, 50, 1, 0, 0,
    }

    if subtablePanel(data, 8) != 296 || subtablePanel(data, 7) != 0 ||
        subtablePanel(data[:12], 8) != 0 || subtablePanel(nil, 8) != 0 {
        t.Fatal("incorrect match in the compiled control help table")
    }
}

// pmViewBook imports the original HLP member of the optional English trial
// and checks that the reader can resolve the application's private panel IDs.
func pmViewBook(t *testing.T, m *Machine) *ipf.Book {
    t.Helper()

    archive, err := program.ReadFile("../apps/" + program.PMViewInstaller)

    if err != nil {
        t.Fatal(err)
    }

    data, err := program.PMViewHelp(archive)

    if err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("PMVIEW.HLP", data); err != nil {
        t.Fatal(err)
    }

    book, err := ipf.Open(data)

    if err != nil {
        t.Fatal(err)
    }

    if index, ok := book.Panel(1000); !ok || index != 0 {
        t.Fatal("missing general help")
    }

    if index, ok := book.NamedPanel("panel_accelerators"); !ok || index != 298 {
        t.Fatal("missing keyboard help")
    }

    return book
}

// TestPMViewHelpBook checks every original topic and illustration, including
// the compressed images in topics reachable only through links.
func TestPMViewHelpBook(t *testing.T) {
    m, _ := pmViewPair(t)
    book := pmViewBook(t, m)
    images := 0

    for i := range book.Topics {
        spans, err := book.Article(i)

        if err != nil {
            t.Fatalf("topic %d, %v", i, err)
        }

        for _, span := range spans {
            if span.Picture == 0 {
                continue
            }

            picture, err := book.Picture(span.Picture, 2_000_000)

            if err != nil || picture.Bounds().Empty() {
                t.Fatalf("topic %d, picture at %d, %v", i, span.Picture, err)
            }

            images++
        }
    }

    if len(book.Topics) != 320 || images != 13 {
        t.Fatalf("decoded %d topics and %d pictures", len(book.Topics), images)
    }
}

// requireHelpPage checks the active reader and its heading independently of
// any identically named buttons or links in the body of the page.
func requireHelpPage(t *testing.T, m *Machine, depth int, title string) {
    t.Helper()

    view := m.Canvas()

    if m.Title() != "PMView Help" || m.ModalDepth() != depth ||
        !m.ScrollableDialog() || view == nil || len(view.Runs) == 0 ||
        view.Runs[0].Text != title {
        t.Fatalf(
            "expected %q at depth %d, got %q at %d",
            title,
            depth,
            m.Title(),
            m.ModalDepth(),
        )
    }
}

// TestPMViewHelp follows mouse and keyboard links, pages through a table,
// returns to the owner's document and checks localized system help.
func TestPMViewHelp(t *testing.T) {
    m, _ := pmViewPair(t)
    owner := m.FrameHandle()

    pmViewBook(t, m)

    if err := m.Command(1129); err != nil {
        t.Fatal(err)
    }

    requireHelpPage(t, m, 1, "Contents")
    clickPMViewLabel(t, m, "General Help")
    requireHelpPage(t, m, 1, "General Help")

    if m.modal.picture == nil {
        t.Fatal("the original illustration is missing")
    }

    clickPMViewLabel(t, m, "Previous")
    requireHelpPage(t, m, 1, "Contents")
    clickPMViewLabel(t, m, "Index")
    requireHelpPage(t, m, 1, "Index")

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(1131); err != nil {
        t.Fatal(err)
    }

    requireHelpPage(t, m, 1, "Shortcut keys")

    for _, key := range []int{6, 8} {
        if err := m.Key(0, key, 0); err != nil {
            t.Fatal(err)
        }
    }

    requireHelpPage(t, m, 1, "General keys")

    first := m.Canvas().Runs[1].Text

    if err := m.Scroll(true, true); err != nil {
        t.Fatal(err)
    }

    if m.Canvas().Runs[1].Text == first {
        t.Fatal("the keyboard table did not scroll")
    }

    clickPMViewLabel(t, m, "Previous")
    requireHelpPage(t, m, 1, "Shortcut keys")

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    m.SystemLanguage = "de"

    if err := m.Command(1132); err != nil {
        t.Fatal(err)
    }

    requireHelpPage(t, m, 1, "Hilfe benutzen")

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    if m.Modal() || m.FrameHandle() != owner || m.ScrollableDialog() {
        t.Fatal("Help did not release the original image window")
    }
}

// TestPMViewHelpContext verifies the LX help table through F1 and BS_HELP.
// Both requests must preserve the current dialog and its original owner.
func TestPMViewHelpContext(t *testing.T) {
    m, _ := pmViewPair(t)
    owner := m.FrameHandle()

    pmViewBook(t, m)

    for _, test := range []struct {
        command int
        panel   string
    }{
        {1027, "Image Information"},
        {1128, "View"},
        {1003, "File Open Window"},
        {1031, "File Convert"},
        {1086, "Solarize"},
        {1007, "File Save Window"},
        {1029, "Copy/Move File"},
        {1030, "Copy/Move File"},
    } {
        if err := m.Command(test.command); err != nil {
            t.Fatal(err)
        }

        dialog := m.FrameHandle()
        title := m.Title()

        for pass := range 2 {
            if pass == 0 {
                if err := m.Key(0, 32, 0); err != nil {
                    t.Fatal(err)
                }
            } else if test.command != 1027 {
                clickPMViewLabel(t, m, "Help")
            } else {
                //image information has only a close button
                break
            }

            requireHelpPage(t, m, 2, test.panel)

            if err := m.Quit(); err != nil {
                t.Fatal(err)
            }

            if m.ModalDepth() != 1 || m.FrameHandle() != dialog || m.Title() != title {
                t.Fatalf("lost %q after closing context help", title)
            }
        }

        if err := m.Quit(); err != nil {
            t.Fatal(err)
        }

        if m.Modal() || m.FrameHandle() != owner {
            t.Fatalf("lost the owner of %q", title)
        }
    }
}
