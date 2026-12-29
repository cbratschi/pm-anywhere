package pm

import (
    "image"
    "math"
    "slices"
    "strings"

    "pmanywhere/internal/ipf"
    "pmanywhere/internal/pmfont"
)

// Negative topic numbers identify views provided by the Help Manager.
// Every nonnegative number is a table of contents index in the guest book.
const (
    helpContents = -1
    helpIndex    = -2
    helpUsage    = -3
    helpResults  = -4
    helpHistory  = -5 // Viewed pages in session order.
    helpKeys     = -6
)

// Help window coordinates use logical 96 DPI pixels, like dialog resources.
const (
    helpWidth      = 600
    helpHeight     = 404
    helpLeft       = 16
    helpTop        = 36
    helpRight      = helpWidth - helpLeft - verticalScrollWidth
    helpPadding    = 6 // White paper between the article and the one-pel border.
    helpRim        = 1
    helpEdge       = helpPadding + helpRim
    helpFooter     = 43 // Warp 4 control area and paper margin beneath the article.
    helpBottom     = helpHeight - helpFooter
    helpLine       = 18
    helpRowGap     = 4 // Separation between selectable directory and search rows in logical pels.
    helpViewHeight = helpBottom - helpTop
    helpStep       = helpViewHeight - helpLine
    helpWheelStep  = 2 * helpLine // Keep the reader's original two-line wheel increment.
)

// helpPrevious and the other CTRL_*_ID values are defined in PMHELP.H.
// They belong to the IPF control area, independent of standard dialog IDs.
const (
    helpPrevious     = 1   // CTRL_PREVIOUS_ID
    helpSearch       = 2   // CTRL_SEARCH_ID
    helpPrint        = 3   // CTRL_PRINT_ID
    helpShowIndex    = 4   // CTRL_INDEX_ID
    helpShowContents = 5   // CTRL_CONTENTS_ID
    helpBack         = 6   // CTRL_BACK_ID
    helpForward      = 7   // CTRL_FORWARD_ID
    helpUserIDBase   = 257 // CTRL_USER_ID_BASE
)

// helpPosition restores both the topic and the reading position on Previous.
type helpPosition struct {
    topic    int
    top      int    // Pixel offset from the start of the article.
    query    string // Search to restore when returning to a results list or a highlighted section.
    scope    int    // Selected IPF search scope, or zero outside a search.
    panel    int    // Selected child topic when replacing a dependent viewport.
    selected bool   // Distinguish an explicit selection from the authored default.
}

// helpWindow keeps the suspended application intact while the user follows
// links. Each window owns its navigation history and decoded article.
type helpWindow struct {
    *Machine
    book      *ipf.Book
    page      helpPage
    current   helpPosition
    previous  []helpPosition
    viewed    []int             // Recently viewed topics in chronological order, including repeats.
    focusLink int               // Zero-based link index, or -1 before keyboard navigation.
    bar       int               // WC_SCROLLBAR child belonging to this reader.
    search    *helpSearchDialog // Active query while the book is suspended.
    query     string            // Last accepted search string in this book.
    language  string            // Language of the current system captions.
    picture   *Drawing          // Visible illustration when there is no modal owner.
}

// showHelp runs the Help Manager on the same event loop as other PM dialogs.
// Malformed articles return an error before a new window becomes visible.
func (m *Machine) showHelp(title string, book *ipf.Book, topic int) int {
    w := helpWindow{Machine: m, book: book}

    if !w.open(helpPosition{topic: topic}) {
        return helpInvalidBook
    }

    m.pushFrame()

    m.modal = &modalDialog{
        system:     w.message,
        scrollable: true,
        handlesTab: true,
    }

    w.prepare(title)
    m.processDialog(m.clientHWND, m.modal)

    return rcOK
}

// prepare sets up the same PM controls and actions for a system help
// window and an independently opened book.
func (w *helpWindow) prepare(title string) {
    if title == "" {
        title = w.book.Title
    }

    if title == "" {
        title = w.local("Help", "Hilfe")
    }

    for _, h := range []int{w.frameHWND, w.clientHWND} {
        w.titles[h] = title
        w.sizes[h] = pair{helpWidth, helpHeight}
    }

    w.parents[w.frameHWND] = hwndDesktop
    w.parents[w.clientHWND] = w.frameHWND
    w.language = w.SystemLanguage

    w.buttons()
    w.menus()
    w.shortcuts()
    w.rememberTopic()

    w.bar = w.addSystemControl(
        fidVertScroll,
        wcScrollbar,
        sbsVert,
        "",
        helpRight + helpEdge,
        helpHeight - helpBottom - helpEdge,
        verticalScrollWidth,
        helpViewHeight + 2 * helpEdge,
    )

    w.paint()
}

// local translates system captions without changing text from the guest.
func (w *helpWindow) local(english, german string) string {
    return w.dialogLabel(english, german)
}

// buttons builds the standard IPF cover-page controls in PMHELP.H order.
// Widths are logical pels measured on Warp 4 and in the Toolkit IPF
// Reference. Longer translations expand only their own buttons.
func (w *helpWindow) buttons() {
    const (
        left          = 2 // Warp 4 control area, relative to the inside of the frame.
        bottom        = 3
        gap           = 3
        height        = 28
        inset         = 7 // Text clearance on each side of a translated caption.
        previousWidth = 69
        searchWidth   = 68
        printWidth    = 58
        indexWidth    = 48
        contentsWidth = 68
        backWidth     = 44
        forwardWidth  = 65
    )

    controls := []struct {
        id    int
        text  string
        width int
    }{{
        id:    helpPrevious,
        text:  w.local("Pr~evious", "~Zurück"),
        width: previousWidth,
    }, {
        id:    helpSearch,
        text:  w.local("~Search...", "~Suchen..."),
        width: searchWidth,
    }, {
        id:    helpPrint,
        text:  w.local("~Print...", "~Drucken..."),
        width: printWidth,
    }, {
        id:    helpShowIndex,
        text:  w.local("~Index", "Inde~x"),
        width: indexWidth,
    }, {
        id:    helpShowContents,
        text:  w.local("~Contents", "~Inhalt"),
        width: contentsWidth,
    }, {
        id:    helpBack,
        text:  w.local("~Back", "~Rückwärts"),
        width: backWidth,
    }, {
        id:    helpForward,
        text:  w.local("~Forward", "~Vorwärts"),
        width: forwardWidth,
    }}

    x := left

    for _, control := range controls {
        if control.id == helpShowContents && !w.book.Document {
            break
        }

        label := strings.ReplaceAll(control.text, "~", "")
        width := max(control.width, w.face(w.clientHWND).Metrics().Width(label) + 2 * inset)
        h := w.children[pair{w.clientHWND, control.id}]

        if h == nullHandle {
            w.addSystemControl(control.id, wcButton, bsPushButton, control.text, x, bottom, width, height)
        } else {
            w.titles[h] = control.text

            w.setWindowPosition(params{h, nullHandle, x, bottom, width, height, swpMove | swpSize})
        }

        x += width + gap
    }
}

// open prepares a new page before replacing the current one. Broken links
// and malformed cells leave the previous article visible.
func (w *helpWindow) open(pos helpPosition) bool {
    var page helpPage

    switch pos.topic {
        case helpContents, helpIndex:
            w.directory(&page, pos.topic == helpIndex)

        case helpUsage:
            w.instructions(&page)

        case helpKeys:
            w.keyInstructions(&page)

        case helpHistory:
            w.viewedPages(&page)

        case helpResults:
            w.results(&page, pos)

        default:
            parts, err := w.book.Article(pos.topic)

            if err != nil {
                return false
            }

            page.title = w.book.Topics[pos.topic].Title

            if !page.splitPanels(parts, w.book, pos) {
                page.layout(parts, w.book)
            }

            if pos.scope == searchCurrent {
                page.findMatches(pos.query)

                if len(page.matches) == 0 {
                    page.title += w.local(" - No matching text", " - Kein passender Text")
                }
            }
    }

    w.page = page
    w.current = pos
    w.focusLink = -1

    return true
}

// directory shows the contents tree or the author's keyword index. Books
// without a supported index get an alphabetical directory of visible titles.
// An explicit keyword can also lead to a hidden panel.
func (w *helpWindow) directory(page *helpPage, index bool) {
    const (
        rootLevel  = 1  // IPFC heading levels start at :h1.
        indentStep = 14 // Logical pels for each additional directory level.
    )

    titles := w.book.Topics
    page.title = w.local("Contents", "Inhalt")

    if index {
        page.title = "Index"

        if len(w.book.Index) != 0 {
            for _, term := range w.book.Index {
                indent := 0
                face := pmfont.Default
                face.Bold = !term.Secondary

                if term.Secondary {
                    indent = indentStep
                }

                page.text(term.Text, indent, page.height, face, term.Topic)

                page.height += face.Metrics().Height() + helpRowGap
            }

            return
        }
    }

    var order []int

    for i, topic := range titles {
        if !topic.Hidden && topic.Title != "" {
            order = append(order, i)
        }
    }

    if index {
        slices.SortStableFunc(order, func(a, b int) int {
            return strings.Compare(strings.ToLower(titles[a].Title), strings.ToLower(titles[b].Title))
        })
    }

    for _, i := range order {
        topic := titles[i]
        indent := max(0, topic.Level - rootLevel) * indentStep
        face := pmfont.Default
        face.Bold = topic.Level == rootLevel && !index

        if index {
            indent = 0
        }

        page.text(topic.Title, indent, page.height, face, i)

        page.height += face.Metrics().Height() + helpRowGap
    }
}

// instructions describes navigation in this help service when an application
// requests the system's Using Help panel. The text is independent of the book.
func (w *helpWindow) instructions(page *helpPage) {
    page.title = w.local("Using Help", "Hilfe benutzen")
    lines := []string{
        w.local(
            "Choose Options, Contents to browse topics or Index for an alphabetical list.",
            "Optionen, Inhalt zeigt die Themen nach Kapiteln. Index sortiert sie alphabetisch.",
        ),
        w.local(
            "Choose Search to find a word or phrase in a section or in the index.",
            "Suchen findet Wörter oder Ausdrücke in einem Abschnitt oder im Index.",
        ),
        w.local(
            "Click a blue link or press Tab and Enter to follow it.",
            "Klicken Sie auf einen blauen Verweis oder drücken Sie Tab und Eingabe.",
        ),
        w.local(
            "Use the arrow keys or Page Up and Page Down to scroll.",
            "Blättern Sie mit den Pfeiltasten oder Bild auf und Bild ab.",
        ),
        w.local(
            "Choose Previous or press Esc to go back. Press F3 to close Help.",
            "Zurück oder Esc öffnet das letzte Thema. F3 schliesst die Hilfe.",
        ),
    }

    for _, line := range lines {
        page.text(line, 0, page.height, pmfont.Default, -1)

        page.height += pmfont.Default.Metrics().Height() + 12
    }
}

// follow opens a topic at its beginning and preserves the previous position.
func (w *helpWindow) follow(topic int) {
    w.visit(helpPosition{topic: topic})
}

// openLink keeps an authored split panel visible when its table of links
// changes the other viewport. Other links replace the entire topic.
func (w *helpWindow) openLink(index int) {
    topic := w.page.links[index].topic

    if index < w.page.fixedLinks {
        w.visit(helpPosition{topic: w.current.topic, panel: topic, selected: true})

        return
    }

    w.follow(topic)
}

// visit records a bounded history only when the new topic opened.
func (w *helpWindow) visit(next helpPosition) {
    const historyLimit = 64 // Positions retained by a single Help Manager window.

    old := w.current

    if !w.open(next) {
        return
    }

    if len(w.previous) == historyLimit {
        w.previous = w.previous[1:]
    }

    w.previous = append(w.previous, old)

    w.rememberTopic()
}

// back restores the previous article including its scroll offset.
func (w *helpWindow) back() {
    last := len(w.previous) - 1

    if last >= 0 && w.open(w.previous[last]) {
        w.previous = w.previous[:last]

        w.rememberTopic()

        if w.current.query != "" {
            w.query = w.current.query
        }
    }
}

// scrollUnits converts a reader position to or from the signed 16-bit PM
// slider range. Use wide multiplication for books with long topic lists.
func scrollUnits(position, from, to int) int {
    if from <= 0 {
        return 0
    }

    clipped := min(max(position, 0), from)

    return int((int64(clipped) * int64(to) + int64(from) / 2) / int64(from))
}

// updateBar synchronizes the slider with a link, key, wheel or drag. Keeping
// the bar in place on short articles avoids reflow when following a link.
func (w *helpWindow) updateBar(limit int) {
    last := min(limit, math.MaxInt16)
    w.scrollbars[w.bar] = scrollbar{
        position: scrollUnits(w.current.top, limit, last),
        last:     last,
        visible:  helpViewHeight,
        total:    w.page.height,
    }
    w.Disabled[w.bar] = limit == 0
}

// message handles clicks, PM keyboard input and scrolling without passing
// the reader's commands to the original application.
func (w *helpWindow) message(msg event) {
    switch msg[1] {
        case closeMsg:
            w.dismiss()

            return

        case command:
            w.focus = w.clientHWND

            switch msg[2] & wordMask {
                case helpExit:
                    w.dismiss()

                    return

                case helpPrevious:
                    if len(w.previous) == 0 && !w.book.Document {
                        w.dismiss()

                        return
                    }

                    w.back()

                case helpShowContents:
                    w.follow(helpContents)

                case helpShowIndex:
                    w.follow(helpIndex)

                case helpBack, helpForward:
                    if topic, ok := w.adjacent(msg[2] & wordMask); ok {
                        w.follow(topic)
                    }

                case helpShowHistory:
                    if len(w.viewed) != 0 {
                        w.follow(helpHistory)
                    }

                case helpSearch:
                    w.beginSearch()

                    return

                case helpShowUsage:
                    w.follow(helpUsage)

                case helpShowKeys:
                    w.follow(helpKeys)
            }

        case wmButton1Click:
            x := msg[2] & wordMask - helpLeft
            y := helpHeight - 1 - (msg[2] >> wordBits & wordMask) - helpTop

            if y < 0 || y >= helpBottom - helpTop {
                return
            }

            for i, link := range w.page.links {
                point := image.Pt(x, y + w.linkScroll(i))

                if point.In(link.bounds) {
                    w.openLink(i)

                    break
                }
            }

        case wmVScroll: // WM_VSCROLL
            switch msg[3] >> wordBits & wordMask {
                case scrollLineUp:
                    w.current.top -= helpWheelStep

                case scrollLineDown:
                    w.current.top += helpWheelStep

                case scrollPageUp:
                    w.current.top -= helpStep

                case scrollPageDown:
                    w.current.top += helpStep

                case scrollTrack, scrollPosition:
                    bar := w.scrollbars[w.bar]
                    position := int(int16(msg[3]))

                    w.current.top = scrollUnits(position, bar.last, max(0, bar.total - bar.visible))

                default:
                    return
            }

        case wmChar: // WM_CHAR
            w.key(msg[3] >> wordBits & wordMask, msg[2])

        default:
            return
    }

    w.paint()
}

// key moves by line, page or link and lets Enter follow a focused link.
func (w *helpWindow) key(vk, flags int) {
    links := w.page.links

    switch vk {
        case vkBackspace:
            w.back()

        case vkTab:
            if len(links) == 0 {
                return
            }

            if flags & kcShift != 0 {
                w.focusLink = (max(w.focusLink, 0) + len(links) - 1) % len(links)
            } else {
                w.focusLink = (w.focusLink + 1) % len(links)
            }

            if w.focusLink >= w.page.fixedLinks {
                bounds := links[w.focusLink].bounds
                w.current.top = min(w.current.top, bounds.Min.Y)
                w.current.top = max(w.current.top, bounds.Max.Y - (helpBottom - helpTop))
            }

        case vkNewline, vkEnter:
            if w.focusLink >= 0 {
                w.openLink(w.focusLink)
            }

        case vkPageUp:
            w.current.top -= helpStep

        case vkPageDown:
            w.current.top += helpStep

        case vkEnd:
            w.current.top = w.page.height

        case vkHome:
            w.current.top = 0

        case vkUp:
            w.current.top -= helpLine

        case vkDown:
            w.current.top += helpLine

        case vkF1:
            w.follow(helpUsage)
    }
}
