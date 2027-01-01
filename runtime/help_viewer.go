package pm

import (
    "fmt"
    "strings"

    "pmanywhere/internal/ipf"
    "pmanywhere/internal/pmfont"
)

// NewHelpViewer opens an OS/2 HLP or INF document as an independent PM
// session. The reader owns a snapshot of the selected file. It needs no
// original executable, CPU, DLL, companion file or suspended owner.
func NewHelpViewer(name string, data []byte) (*Machine, error) {
    return NewHelpViewerAt(name, data, "")
}

// NewHelpViewerAt opens an independent IPF reader at a named panel,
// index entry or topic heading. An unknown term leaves the contents open.
func NewHelpViewerAt(name string, data []byte, keyword string) (*Machine, error) {
    drive := NewDrive()
    file, err := drive.Put(name, data)

    if err != nil {
        return nil, err
    }

    w := &helpWindow{}
    opened := false

    defer func() {
        if !opened {
            w.views.Close()
            drive.Close()
        }
    }()

    source, err := drive.fileView(file, &w.views)

    if err != nil {
        return nil, err
    }

    book, err := ipf.Open(source)

    if err != nil {
        return nil, err
    }

    m := &Machine{
        Presentation: newPresentation(),
        Drive:        drive,
        Image:        &Image{},
        ExitCode:     exitPending,
    }
    w.Machine = m
    w.book = book
    m.viewer = w
    m.frameFlags = fcfTitleBar | fcfSysMenu | fcfDlgBorder
    m.focus = m.clientHWND
    title := book.Title

    if title == "" {
        title = name
    }

    topic := viewTopic(book, strings.TrimSpace(keyword))

    if !w.open(helpPosition{topic: topic}) || topic == helpContents && len(w.page.links) == 0 {
        if !w.open(helpPosition{topic: book.First()}) {
            return nil, fmt.Errorf("no readable OS/2 help topic in %s", name)
        }
    }

    w.prepare(title)

    opened = true

    return m, nil
}

// viewTopic resolves VIEW's case-insensitive lookup. Command references
// often use a heading such as "COPY - Copy files" without an IPFC index.
func viewTopic(book *ipf.Book, keyword string) int {
    if keyword == "" {
        return helpContents
    }

    if topic, ok := book.NamedPanel(keyword); ok {
        return topic
    }

    for _, term := range book.Index {
        if strings.EqualFold(term.Text, keyword) {
            return term.Topic
        }
    }

    for i, entry := range book.Topics {
        heading, _, _ := strings.Cut(entry.Title, " - ")

        if strings.EqualFold(heading, keyword) || strings.EqualFold(entry.Title, keyword) {
            return i
        }
    }

    return helpContents
}

// independentViewer returns the standalone book that owns this frame or
// its Search dialog. A suspended LX application's Help Manager has no viewer.
func (p *Presentation) independentViewer() *helpWindow {
    if p == nil {
        return nil
    }

    if p.modal != nil && p.previous != nil {
        return p.previous.viewer
    }

    return p.viewer
}

// HelpTopicCount reports the number of IPF topics in a standalone reader.
// A guest that displays its own help is still a program and returns zero.
func (p *Presentation) HelpTopicCount() int {
    if reader := p.independentViewer(); reader != nil {
        return len(reader.book.Topics)
    }

    return 0
}

// translate refreshes reader controls and generated headings. Original
// article text, the typed query and the reading position stay unchanged.
func (w *helpWindow) translate() {
    if w.language == w.SystemLanguage || w.search != nil {
        return
    }

    w.language = w.SystemLanguage

    w.buttons()
    w.menus()
    w.shortcuts()

    if w.current.topic < 0 {
        w.open(w.current)
    }

    w.paint()
}

// topicTitle returns the authored caption or a readable numbered fallback.
func (w *helpWindow) topicTitle(topic int) string {
    const firstNumber = 1 // Human-readable fallback for untitled topics.

    if title := w.book.Topics[topic].Title; title != "" {
        return title
    }

    return fmt.Sprintf(w.label("help.topic"), topic + firstNumber)
}

// results displays the matching section titles or authored index terms.
// The search scope determines whether the book's body or its index is read.
func (w *helpWindow) results(page *helpPage, pos helpPosition) {
    const noLink = -1 // Status lines are not selectable.

    pattern := helpPattern(pos.query)
    row := pmfont.Default.Metrics().Height() + helpRowGap

    if pos.scope == searchIndex {
        for _, term := range w.book.Index {
            if pattern.MatchString(term.Text) {
                page.text(term.Text, 0, page.height, pmfont.Default, term.Topic)

                page.height += row
            }
        }
    } else {
        matches, complete := w.book.SearchSections(pattern.MatchString)

        if !complete {
            status := w.label("help.search.incomplete")

            page.text(status, 0, page.height, pmfont.Default, noLink)

            page.height += row
        }

        for _, i := range matches {
            page.text(w.topicTitle(i), 0, page.height, pmfont.Default, i)

            page.height += row
        }
    }

    format := w.label("help.search.results")
    page.title = fmt.Sprintf(format, len(page.links), pos.query)

    if len(page.links) == 0 {
        status := w.label("help.search.empty")

        page.text(status, 0, page.height, pmfont.Default, noLink)

        page.height += row
    }
}

// dismiss closes a standalone reader or resumes an application's help call.
func (w *helpWindow) dismiss() {
    if w.viewer == w {
        w.stopped = true
        w.ExitCode = rcOK

        return
    }

    w.modal.done = true
}

// dispatch drains the independent reader's PM queue without entering a
// guest CPU. A nested system dialog has its own queue and focus.
func (w *helpWindow) dispatch() {
    w.translate()

    for len(w.queue) != 0 && !w.stopped {
        msg := w.retrieveMessage(true)

        if w.modal != nil {
            if msg[0] == w.clientHWND {
                w.modal.system(msg)
            }

            if w.modal.done {
                w.finishSearch()
            }
        } else if msg[0] == w.clientHWND || msg[1] == wmChar {
            w.message(msg)
        }
    }
}
