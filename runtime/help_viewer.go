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
    drive := NewDrive()
    file, err := drive.Put(name, data)

    if err != nil {
        return nil, err
    }

    book, err := ipf.Open(drive.files[file])

    if err != nil {
        return nil, err
    }

    m := &Machine{
        Presentation: newPresentation(),
        Drive:        drive,
        Image:        &Image{},
        ExitCode:     exitPending,
    }
    w := &helpWindow{Machine: m, book: book}
    m.viewer = w
    m.frameFlags = fcfTitleBar | fcfSysMenu | fcfDlgBorder
    m.focus = m.clientHWND
    title := book.Title

    if title == "" {
        title = name
    }

    w.open(helpPosition{topic: helpContents})

    if len(w.page.links) == 0 && !w.open(helpPosition{topic: book.First()}) {
        return nil, fmt.Errorf("no readable OS/2 help topic in %s", name)
    }

    w.prepare(title)

    return m, nil
}

// HelpTopicCount reports the number of IPF topics in a standalone reader.
// A guest that displays its own help is still a program and returns zero.
func (p *Presentation) HelpTopicCount() int {
    if p.viewer == nil {
        return 0
    }

    return len(p.viewer.book.Topics)
}

// searchControls places a normal entry field and push button in the header.
// The controls use the same client geometry as the reader's topic title.
func (w *helpWindow) searchControls() {
    const (
        fieldWidth  = 166 // Logical pels, leaving room for the topic heading.
        buttonWidth = 78
        top         = 3
        height      = helpTop - helpEdge - 2 * top
        bottom      = helpHeight - top - height
        buttonX     = helpRight + helpEdge - buttonWidth
        fieldX      = buttonX - helpPadding - fieldWidth
        queryLimit  = 128 // Maximum query length in guest code-page bytes.
    )

    w.search = w.addSystemControl(
        helpQuery,
        wcEntryField,
        entryMargin,
        "",
        fieldX,
        bottom,
        fieldWidth,
        height,
    )
    w.controls[w.search] = &standardControl{
        dialogItem: w.dialogItems[len(w.dialogItems) - 1],
        owner:      w.clientHWND,
        selection:  litNone,
        limit:      queryLimit,
    }

    w.addSystemControl(
        helpSearch,
        wcButton,
        bsPushButton,
        w.local("~Search", "~Suchen"),
        buttonX,
        bottom,
        buttonWidth,
        height,
    )
}

// translate refreshes reader controls and generated headings. Original
// article text, the typed query and the reading position stay unchanged.
func (w *helpWindow) translate() {
    if w.language == w.SystemLanguage {
        return
    }

    w.language = w.SystemLanguage

    w.buttons()

    button := w.children[pair{w.clientHWND, helpSearch}]
    w.titles[button] = w.local("~Search", "~Suchen")

    if w.current.topic < 0 {
        w.open(w.current)
    }

    w.paint()
}

// results displays links to matching panels, including otherwise hidden
// topics. Report an incomplete scan instead of silently losing results.
func (w *helpWindow) results(page *helpPage, query string) {
    const (
        firstNumber = 1  // Human-readable fallback for untitled topics.
        noLink      = -1 // A status line has no selectable topic.
    )

    matches, complete := w.book.Search(query)
    page.title = fmt.Sprintf(w.local("Search results (%d)", "Suchergebnisse (%d)"), len(matches))
    row := pmfont.Default.Metrics().Height() + helpRowGap

    if !complete {
        status := w.local("Some topics could not be searched.", "Einige Themen konnten nicht durchsucht werden.")

        page.text(status, 0, page.height, pmfont.Default, noLink)

        page.height += row
    }

    if len(matches) == 0 {
        status := w.local("No matching topics.", "Keine passenden Themen.")

        page.text(status, 0, page.height, pmfont.Default, noLink)

        page.height += row
    }

    for _, i := range matches {
        title := w.book.Topics[i].Title

        if title == "" {
            title = fmt.Sprintf(w.local("Topic %d", "Thema %d"), i + firstNumber)
        }

        page.text(title, 0, page.height, pmfont.Default, i)

        page.height += row
    }
}

// find submits an edited field. A blur followed by a click on Search
// delivers the same request twice and should add only one history entry.
func (w *helpWindow) find() {
    if w.search == nullHandle {
        return
    }

    query := strings.TrimSpace(w.titles[w.search])

    if query == "" {
        w.focus = w.search

        return
    }

    if w.current.topic != helpResults || query != w.current.query {
        w.visit(helpPosition{topic: helpResults, query: query})
    }

    w.focus = w.clientHWND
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
// guest CPU. Entry editors send EN_CHANGE on commit, including Return.
func (w *helpWindow) dispatch() {
    w.translate()

    for len(w.queue) != 0 && !w.stopped {
        msg := w.queue[0]
        w.queue = w.queue[1:]

        switch msg[1] {
            case wmControl:
                if msg[3] == w.search && msg[2] >> wordBits == enChange {
                    w.find()
                    w.paint()
                }

            case wmChar:
                key := msg[3] >> wordBits & wordMask
                ch := msg[3] & wordMask

                if msg[2] & kcCtrl != 0 && (ch == 'f' || ch == 'F') {
                    w.focus = w.search
                } else if w.focus == w.search && (key == vkEnter || key == vkNewline) {
                    w.find()
                    w.paint()
                } else {
                    w.message(msg)
                }

            case command, closeMsg, wmButton1Click, wmVScroll:
                if msg[0] == w.clientHWND {
                    w.focus = w.clientHWND

                    w.message(msg)
                }
        }
    }
}
