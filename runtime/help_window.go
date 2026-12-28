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
    helpFooter     = 52 // Button row and the paper margin beneath the article.
    helpBottom     = helpHeight - helpFooter
    helpLine       = 18
    helpViewHeight = helpBottom - helpTop
    helpStep       = helpViewHeight - helpLine
    helpWheelStep  = 2 * helpLine // Keep the reader's original two-line wheel increment.
)

// Help window command IDs are private to its own presentation.
const (
    helpPrevious     = 1
    helpClose        = 2
    helpShowIndex    = 4
    helpShowContents = 5
    helpUp           = 6
    helpDown         = 7
)

// helpPosition restores both the topic and the reading position on Previous.
type helpPosition struct {
    topic int
    top   int // Pixel offset from the start of the article.
}

// helpWindow keeps the suspended application intact while the user follows
// links. Each window owns its navigation history and decoded article.
type helpWindow struct {
    *Machine
    book      *ipf.Book
    page      helpPage
    current   helpPosition
    previous  []helpPosition
    focusLink int // Zero-based link index, or -1 before keyboard navigation.
    bar       int // WC_SCROLLBAR child belonging to this reader.
}

// showHelp runs the Help Manager on the same event loop as other PM dialogs.
// Malformed articles return an error before a new window becomes visible.
func (m *Machine) showHelp(title string, book *ipf.Book, topic int) int {
    w := helpWindow{Machine: m, book: book}

    if !w.open(helpPosition{topic: topic}) {
        return helpInvalidBook
    }

    if title == "" {
        title = book.Title
    }

    if title == "" {
        title = w.local("Help", "Hilfe")
    }

    m.pushFrame()

    m.modal = &modalDialog{
        system:     w.message,
        scrollable: true,
        handlesTab: true,
    }

    for _, h := range []int{m.frameHWND, m.clientHWND} {
        m.titles[h] = title
        m.sizes[h] = pair{helpWidth, helpHeight}
    }

    m.parents[m.frameHWND] = 1
    m.parents[m.clientHWND] = m.frameHWND

    w.buttons()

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
    m.processDialog(m.clientHWND, m.modal)

    return 0
}

// local translates system captions without changing text from the guest.
func (w *helpWindow) local(english, german string) string {
    if w.SystemLanguage == "de" {
        return german
    }

    return english
}

// buttons creates standard PM push buttons along the bottom of the help client.
func (w *helpWindow) buttons() {
    labels := []struct {
        id   int
        text string
    }{{
        id:   helpPrevious,
        text: w.local("~Previous", "~Zurück"),
    }, {
        id:   helpShowContents,
        text: w.local("~Contents", "~Inhalt"),
    }, {
        id:   helpShowIndex,
        text: w.local("~Index", "Inde~x"),
    }, {
        id:   helpUp,
        text: w.local("Page ~up", "Bild a~uf"),
    }, {
        id:   helpDown,
        text: w.local("Page ~down", "Bild a~b"),
    }, {
        id:   helpClose,
        text: w.local("C~lose", "~Schliessen"),
    }}

    for i, label := range labels {
        w.addSystemControl(label.id, 3, 0, label.text, 9 + 98 * i, 9, 92, 25)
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

        default:
            parts, err := w.book.Article(pos.topic)

            if err != nil {
                return false
            }

            page.title = w.book.Topics[pos.topic].Title

            page.layout(parts, w.book)
    }

    w.page = page
    w.current = pos
    w.focusLink = -1

    return true
}

// directory builds the visible contents tree or an alphabetical title list.
// Hidden topics remain accessible through numbered panels and internal links.
func (w *helpWindow) directory(page *helpPage, alphabetical bool) {
    titles := w.book.Topics
    page.title = w.local("Contents", "Inhalt")

    var order []int

    for i, topic := range titles {
        if !topic.Hidden && topic.Title != "" {
            order = append(order, i)
        }
    }

    if alphabetical {
        page.title = "Index"

        slices.SortStableFunc(order, func(a, b int) int {
            return strings.Compare(titles[a].Title, titles[b].Title)
        })
    }

    for _, i := range order {
        topic := titles[i]
        indent := max(0, topic.Level - 1) * 14
        face := pmfont.Default
        face.Bold = topic.Level == 1 && !alphabetical

        if alphabetical {
            indent = 0
        }

        page.text(topic.Title, indent, page.height, face, i)

        page.height += face.Metrics().Height() + 4
    }
}

// instructions describes navigation in this help service when an application
// requests the system's Using Help panel. The text is independent of the book.
func (w *helpWindow) instructions(page *helpPage) {
    page.title = w.local("Using Help", "Hilfe benutzen")
    lines := []string{
        w.local(
            "Choose Contents to browse topics or Index for an alphabetical list.",
            "Inhalt zeigt die Themen nach Kapiteln. Index sortiert sie alphabetisch.",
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
            "Choose Previous to return to the last topic. Press Esc to close Help.",
            "Zurück öffnet das letzte Thema. Esc schliesst die Hilfe.",
        ),
    }

    for _, line := range lines {
        page.text(line, 0, page.height, pmfont.Default, -1)

        page.height += pmfont.Default.Metrics().Height() + 12
    }
}

// follow records a bounded history only when the new topic opened.
func (w *helpWindow) follow(topic int) {
    old := w.current

    if !w.open(helpPosition{topic: topic}) {
        return
    }

    if len(w.previous) == 64 {
        w.previous = w.previous[1:]
    }

    w.previous = append(w.previous, old)
}

// back restores the previous article including its scroll offset.
func (w *helpWindow) back() {
    last := len(w.previous) - 1

    if last >= 0 && w.open(w.previous[last]) {
        w.previous = w.previous[:last]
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
            w.modal.done = true

            return

        case command:
            switch msg[2] & wordMask {
                case helpClose:
                    w.modal.done = true

                    return

                case helpPrevious:
                    w.back()

                case helpShowContents:
                    w.follow(helpContents)

                case helpShowIndex:
                    w.follow(helpIndex)

                case helpUp:
                    w.current.top -= helpStep

                case helpDown:
                    w.current.top += helpStep
            }

        case 0x413: // WM_BUTTON1CLICK
            x := msg[2] & wordMask - helpLeft
            y := helpHeight - 1 - (msg[2] >> wordBits & wordMask) - helpTop

            if y < 0 || y >= helpBottom - helpTop {
                return
            }

            point := image.Pt(x, y + w.current.top)

            for _, link := range w.page.links {
                if point.In(link.bounds) {
                    w.follow(link.topic)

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
            w.key(msg[3] >> 16 & 255, msg[2])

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

            bounds := links[w.focusLink].bounds
            w.current.top = min(w.current.top, bounds.Min.Y)
            w.current.top = max(w.current.top, bounds.Max.Y - (helpBottom - helpTop))

        case vkNewline, vkEnter:
            if w.focusLink >= 0 {
                w.follow(links[w.focusLink].topic)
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
