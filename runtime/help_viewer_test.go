package pm

import (
    "strings"
    "testing"
)

// TestHelpViewerInvalid rejects empty, truncated and unrelated files before
// opening a window or attempting to interpret a program.
func TestHelpViewerInvalid(t *testing.T) {
    for _, data := range [][]byte{nil, []byte("HSP"), []byte("MZ")} {
        if m, err := NewHelpViewer("BROKEN.HLP", data); err == nil || m != nil {
            t.Fatalf("opened invalid book %q", data)
        }
    }
}

// TestHelpViewerSplit opens the Toolkit's GPI reference and navigates an
// actual pair of automatic panels using a mouse and the keyboard.
func TestHelpViewerSplit(t *testing.T) {
    const (
        heading      = "GpiPlayMetaFile"
        parentCount  = 261 // Split function entries in Toolkit 4.5 GPI2.INF.
        keywordCount = 522 // Primary terms in its original index.
        navWidth     = 30  // Authored width in percent.
        fullWidth    = 100
    )

    data := fixtureFile(t, "PMANYWHERE_TEST_GPI", "")
    m, err := NewHelpViewer("GPI2.INF", data)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    w := m.viewer
    parents := 0

    for i, topic := range w.book.Topics {
        if topic.Hidden || topic.WidthPercent != navWidth {
            continue
        }

        if !w.open(helpPosition{topic: i}) || w.page.fixedLinks == 0 ||
            w.page.divider != (helpRight - helpLeft) * navWidth / fullWidth ||
            len(w.page.runs) <= w.page.fixedRuns {
            t.Fatalf("no dependent article in %q", topic.Title)
        }

        parents++
    }

    if parents != parentCount || len(w.book.Index) != keywordCount {
        t.Fatalf("decoded %d split entries and %d keywords", parents, len(w.book.Index))
    }

    for _, term := range w.book.Index {
        if term.Text == heading {
            w.follow(term.Topic)

            break
        }
    }

    if w.page.title != heading || w.page.fixedLinks == 0 {
        t.Fatal("index missed the reference topic")
    }

    w.paint()

    for _, run := range w.page.runs {
        if strings.TrimSpace(run.Text) == "/" {
            t.Fatal("a fixed-width example split its comment terminator")
        }
    }

    for i, link := range w.page.links[:w.page.fixedLinks] {
        if strings.HasSuffix(w.book.Topics[link.topic].Title, " - Parameters") {
            w.openLink(i)
            w.paint()

            break
        }
    }

    if !w.current.selected {
        t.Fatal("missing Parameters panel")
    }

    if err := m.Scroll(true, false); err != nil || w.current.top <= 0 {
        t.Fatalf("the right hand page did not scroll: %v", err)
    }

    old := w.current

    for _, link := range w.page.links[:w.page.fixedLinks] {
        if !strings.HasSuffix(w.book.Topics[link.topic].Title, " - Remarks") {
            continue
        }

        if err := m.Click(helpLeft + link.bounds.Min.X, helpTop + link.bounds.Min.Y); err != nil ||
            !w.current.selected || w.current.panel != link.topic || w.current.topic != old.topic {
            t.Fatalf("fixed panel lost its click after scrolling: %v", err)
        }

        break
    }

    if w.current.panel == old.panel {
        t.Fatal("missing Remarks link")
    }

    if err := m.Command(helpPrevious); err != nil || w.current != old {
        t.Fatalf("history lost the split page position: %v", err)
    }

    if err := m.Key(noCharacter, vkTab, noModifiers); err != nil || w.current.top != old.top {
        t.Fatalf("focusing a fixed link scrolled the article: %v", err)
    }

    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil || !w.current.selected ||
        w.current.panel != w.page.links[0].topic {
        t.Fatalf("keyboard failed to select the first panel link: %v", err)
    }
}

// TestHelpViewer exercises the standalone reader on PMTree's own library.
// It must keep its copy after import and never create a guest CPU or modal owner.
func TestHelpViewer(t *testing.T) {
    const (
        library      = "PMTREE.HLP"
        topicCount   = 89 // Panels in the original PMTree 3.0 library.
        keywordCount = 90 // Eight primary terms and 82 subentries in the IPFC index.
        oneSearch    = 1  // Committing the dialog adds one history position.
        matches      = 3  // Desktop occurs in three original sections.
    )

    data := fixtureFile(t, "PMANYWHERE_TEST_PMTREE", library)
    m, err := NewHelpViewer(library, data)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    clear(data)

    if err := m.RunBatchWithEvents(func() { t.Fatal("reader entered a CPU slice") }); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    reader := m.viewer

    if m.handle != nullHandle || m.Modal() || !m.ScrollableDialog() ||
        m.Title() != "Help for PMTREE Program" || m.HelpTopicCount() != topicCount ||
        reader.current.topic != helpContents || len(reader.page.links) != topicCount {
        t.Fatal("invalid initial reader state")
    }

    if err := m.Scroll(true, false); err != nil || reader.current.top <= 0 {
        t.Fatalf("wheel did not move the contents, %v", err)
    }

    scrolled := reader.current

    if err := m.Command(helpShowIndex); err != nil || reader.current.topic != helpIndex {
        t.Fatalf("opening the index failed, %v", err)
    }

    if len(reader.page.links) != keywordCount || reader.page.runs[0].Text != "Enter Metafile Name Dialog" ||
        reader.page.runs[1].Text != "Cancel Button" || reader.page.runs[1].X <= reader.page.runs[0].X {
        t.Fatal("the help viewer lost the book's keyword index or indentation")
    }

    if err := m.Command(helpPrevious); err != nil || reader.current != scrolled {
        t.Fatalf("lost the reading position, %v", err)
    }

    for _, key := range []int{vkHome, vkTab, vkEnter} {
        if err := m.Key(noCharacter, key, noModifiers); err != nil {
            t.Fatal(err)
        }
    }

    if reader.page.title != "PMTREE Main Window" {
        t.Fatalf("keyboard link opened %q", reader.page.title)
    }

    if err := m.Key(noCharacter, vkBackspace, noModifiers); err != nil || reader.current.topic != helpContents {
        t.Fatalf("keyboard history failed, %v", err)
    }

    if err := m.Key('s', noVirtualKey, kcCtrl); err != nil ||
        reader.search == nil || m.focus != reader.search.field {
        t.Fatalf("search shortcut missed its entry field, %v", err)
    }

    if err := m.SetField(reader.search.field, "Desktop", litNone); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(didOK); err != nil || reader.current.topic != helpResults ||
        len(reader.page.links) != matches || len(reader.previous) != oneSearch {
        t.Fatalf("duplicate or missing search after a field commit, %v", err)
    }

    result := reader.current
    target := reader.page.links[0]

    if err := m.Click(helpLeft + target.bounds.Min.X, helpTop + target.bounds.Min.Y); err != nil ||
        reader.current.topic != target.topic {
        t.Fatalf("search link missed its topic, %v", err)
    }

    if err := m.Command(helpPrevious); err != nil || reader.current != result {
        t.Fatalf("lost the query after following a search result, %v", err)
    }

    m.SystemLanguage = "de"

    if err := m.Run(); err != nil || reader.current != result ||
        reader.page.title != "Suchergebnisse (3) - Desktop" {
        t.Fatalf("changing language lost the current search, %v", err)
    }

    if err := m.Quit(); err != nil || !m.stopped || m.ExitCode != rcOK {
        t.Fatalf("closing a standalone book failed, %v", err)
    }
}
