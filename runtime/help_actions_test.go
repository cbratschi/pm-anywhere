package pm

import (
    "slices"
    "testing"

    "pmanywhere/internal/ipf"
    "pmanywhere/internal/pmfont"
)

// testHelpReader opens a synthetic IPF directory with a hidden article
// between two visible ones. It needs neither a guest CPU nor a host font.
func testHelpReader(t *testing.T, document bool) *helpWindow {
    t.Helper()

    book := &ipf.Book{
        Title:    "Test reader",
        Document: document,
        Topics: []ipf.Topic{{
            Title: "First",
        }, {
            Title:  "Details",
            Hidden: true,
        }, {
            Title: "Last",
        }},
        Index: []ipf.Keyword{{
            Text:  "Hidden panel",
            Topic: 1,
        }, {
            Text:  "Last chapter",
            Topic: 2,
        }},
    }
    m := &Machine{
        Presentation: newPresentation(),
        Image:        &Image{},
        ExitCode:     exitPending,
    }
    w := &helpWindow{Machine: m, book: book}
    m.viewer = w
    m.frameFlags = fcfTitleBar | fcfSysMenu | fcfDlgBorder

    t.Cleanup(m.Close)

    if !w.open(helpPosition{topic: helpContents}) {
        t.Fatal("could not open the sample contents")
    }

    w.prepare(book.Title)

    return w
}

// TestHelpControls compares the HLP and INF control areas to PMHELP.H
// and the Warp 4 Help window. Each is an ordinary PM button with an HWND.
func TestHelpControls(t *testing.T) {
    const (
        maxGap        = 3 // Logical pels separating buttons in Warp 4.
        buttonHeight  = 28
        narrowWindow  = 320 // Width of the reference Help frame.
        documentWidth = 460 // The seven controls fit the IPF default document.
    )

    for _, document := range []bool{false, true} {
        w := testHelpReader(t, document)
        want := []string{"Pr~evious", "~Search...", "~Print...", "~Index"}
        width := narrowWindow

        if document {
            want = append(want, "~Contents", "~Back", "~Forward")
            width = documentWidth
        }

        if len(w.Canvas().Fields) != 0 {
            t.Fatal("an unopened search must not occupy the heading")
        }

        var labels []string

        right := 0

        for _, item := range w.dialogItems {
            if item.Class != wcButton {
                continue
            }

            if item.ID != helpPrevious + len(labels) || !item.pushButton() ||
                w.controls[item.Handle] == nil || w.parents[item.Handle] != w.clientHWND ||
                item.H != buttonHeight || item.X < right || item.X - right > maxGap {
                t.Fatalf("unexpected IPF control %+v after %v", item, labels)
            }

            labels = append(labels, w.titles[item.Handle])
            right = item.X + item.W
        }

        if !slices.Equal(labels, want) || right > width {
            t.Fatalf("IPF controls %v occupy %d pels", labels, right)
        }

        print := w.children[pair{w.clientHWND, helpPrint}]

        if enabled, _ := w.MenuState(helpPrint); enabled || !w.Disabled[print] {
            t.Fatal("a print command is enabled without a print service")
        }

        count := len(w.dialogItems)
        w.SystemLanguage = "de"

        if err := w.Run(); err != nil || len(w.dialogItems) != count ||
            w.titles[print] != "~Drucken..." || !w.Disabled[print] {
            t.Fatalf("translated controls lost their handles or states, %v", err)
        }
    }
}

// TestHelpNavigation distinguishes the document hierarchy from the stack
// of visited positions. Hidden targets remain available through the index.
func TestHelpNavigation(t *testing.T) {
    const (
        first = 0 // Sample directory positions.
        last  = 2
        vkF3  = 34 // VK_F3, IPF Exit.
    )

    w := testHelpReader(t, true)

    w.follow(first)
    w.paint()
    pressDialogButton(t, w.Machine, helpForward)

    if w.current.topic != last || !w.Disabled[w.children[pair{w.clientHWND, helpForward}]] {
        t.Fatal("Forward did not skip the hidden article or stop at the last heading")
    }

    pressDialogButton(t, w.Machine, helpBack)

    if w.current.topic != first {
        t.Fatal("Back lost the first visible article")
    }

    if err := w.Key(noCharacter, vkEsc, noModifiers); err != nil || w.current.topic != last {
        t.Fatalf("Esc did not return to the previous article, %v", err)
    }

    if err := w.Key('h', noVirtualKey, kcCtrl); err != nil || w.current.topic != helpHistory ||
        !slices.Equal(w.viewed, []int{first, last, first, last}) || len(w.page.links) != len(w.viewed) {
        t.Fatalf("Viewed pages lost the order or duplicate entries %v, %v", w.viewed, err)
    }

    if err := w.Key('i', noVirtualKey, kcCtrl); err != nil || w.current.topic != helpIndex {
        t.Fatalf("Ctrl+I did not display the authored index, %v", err)
    }

    if err := w.Key('c', noVirtualKey, kcCtrl); err != nil || w.current.topic != helpContents {
        t.Fatalf("Ctrl+C did not display the table of contents, %v", err)
    }

    if err := w.Key(noCharacter, vkF3, noModifiers); err != nil || !w.stopped {
        t.Fatalf("F3 did not exit the book, %v", err)
    }
}

// TestHelpSearchDialog drives the actual input field, automatic radio
// group, default button and cancellation without a suspended application.
func TestHelpSearchDialog(t *testing.T) {
    const (
        onlyMatch = 1 // The first index entry targets the hidden topic.
        hidden    = 1
        query     = "hid* p?nel"
    )

    w := testHelpReader(t, false)
    original := w.Presentation

    pressDialogButton(t, w.Machine, helpSearch)

    if w.search == nil || w.focus != w.search.field || w.ModalOwner() != original ||
        w.HelpTopicCount() != len(w.book.Topics) || w.ScrollableDialog() {
        t.Fatal("the Search dialog did not suspend the book")
    }

    if err := w.SetField(w.search.field, "discard", litNone); err != nil {
        t.Fatal(err)
    }

    if err := w.Key(noCharacter, vkEsc, noModifiers); err != nil ||
        w.Presentation != original || w.query != "" || len(w.previous) != 0 {
        t.Fatalf("cancelling a search changed the document, %v", err)
    }

    if err := w.Key('s', noVirtualKey, kcCtrl); err != nil || w.search == nil {
        t.Fatalf("Ctrl+S did not display Search, %v", err)
    }

    pressDialogButton(t, w.Machine, searchIndex)

    if err := w.SetField(w.search.field, query, litNone); err != nil {
        t.Fatal(err)
    }

    if err := w.Key(noCharacter, vkEnter, noModifiers); err != nil ||
        w.Presentation != original || w.current.topic != helpResults ||
        len(w.page.links) != onlyMatch || w.page.links[0].topic != hidden {
        t.Fatalf("Index scope missed its keyword or hidden target %v, %v", w.page.links, err)
    }

    pressDialogButton(t, w.Machine, helpSearch)

    if err := w.SetField(w.search.field, "", litNone); err != nil {
        t.Fatal(err)
    }

    pressDialogButton(t, w.Machine, didOK)

    if w.current.topic != helpIndex || len(w.page.links) != len(w.book.Index) {
        t.Fatal("blank index query did not show every keyword")
    }
}

// TestHelpSectionMatches maps a phrase across font changes and a line break
// while keeping a fixed panel separate and punctuation literal.
func TestHelpSectionMatches(t *testing.T) {
    const (
        secondLine = 20 // Logical baseline offset of the wrapped word.
        hitRects   = 3  // One rectangle per affected text run.
    )

    page := helpPage{
        fixedRuns: 1,
        runs: []TextRun{{
            Text: "One (two) three",
            Font: pmfont.Default,
        }, {
            Text: "One ",
            Font: pmfont.Default,
        }, {
            Text: "(two)",
            X:    pmfont.Default.Metrics().Width("One "),
            Font: pmfont.Caption,
        }, {
            Text: "THREE",
            Y:    secondLine,
            Font: pmfont.Default,
        }},
    }

    page.findMatches("one (two) three")

    if len(page.matches) != hitRects || page.matches[0].Max.X != page.runs[2].X ||
        page.matches[2].Min.Y != secondLine {
        t.Fatalf("wrong highlight rectangles %v", page.matches)
    }
}
