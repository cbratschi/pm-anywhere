package pm

import (
    "image"
    "regexp"
    "strings"
)

// searchPrompt and related IDs are private to the IPF Search dialog.
const (
    searchPrompt = helpUserIDBase + iota
    searchQuery
    searchCurrent
    searchMarked
    searchSections
    searchIndex
    searchMarkedLibraries
    searchLibraries
    searchHelp
)

// helpSearchDialog keeps the query and scope on a separate modal presentation.
type helpSearchDialog struct {
    field int
    query string
    scope int
}

// beginSearch opens the same standard PM dialog over either kind of reader.
// The logical client dimensions and two columns follow the Search window
// in the Toolkit IPF Reference, topic 20. No host libraries are enumerated.
func (w *helpWindow) beginSearch() {
    const (
        width        = 327
        height       = 188
        left         = 23 // Left column of prompts and scope radio buttons in logical pels.
        right        = 176
        promptY      = 147
        promptWidth  = 90
        fieldX       = left + promptWidth
        fieldWidth   = 184
        fieldHeight  = 22
        queryLimit   = 128 // Maximum query length in guest code-page bytes.
        firstRow     = 110
        rowPitch     = 28
        radioWidth   = 144
        radioHeight  = 20
        buttonX      = 15
        buttonY      = 12
        buttonWidth  = 77
        buttonHeight = 24
        buttonPitch  = 105
    )

    standalone := w.viewer == w
    d := &helpSearchDialog{scope: searchSections}

    if w.current.topic >= 0 {
        d.scope = searchCurrent
    } else if w.current.topic == helpResults {
        d.scope = w.current.scope
    }

    w.search = d
    label := w.local("Search for:", "Suchen nach:")

    w.startSystemDialog(w.local("Search", "Suchen"), width, height, didCancel, w.searchMessage)
    w.addSystemControl(searchPrompt, wcStatic, ssText, label, left, promptY, promptWidth, fieldHeight)

    d.field = w.addSystemControl(
        searchQuery,
        wcEntryField,
        entryMargin,
        w.query,
        fieldX,
        promptY,
        fieldWidth,
        fieldHeight,
    )
    w.controls[d.field].limit = queryLimit
    w.focus = d.field

    scopes := []struct {
        id        int
        label     string
        x, y      int
        available bool
    }{{
        id:        searchCurrent,
        label:     w.local("~This section", "~Dieser Abschnitt"),
        x:         left,
        y:         firstRow,
        available: w.current.topic >= 0,
    }, {
        id:    searchMarked,
        label: w.local("~Marked sections", "~Markierte Abschnitte"),
        x:     left,
        y:     firstRow - rowPitch,
    }, {
        id:        searchSections,
        label:     w.local("~All sections", "~Alle Abschnitte"),
        x:         left,
        y:         firstRow - 2 * rowPitch,
        available: true,
    }, {
        id:        searchIndex,
        label:     "~Index",
        x:         right,
        y:         firstRow,
        available: len(w.book.Index) != 0,
    }, {
        id:    searchMarkedLibraries,
        label: w.local("Marked ~libraries", "Markierte B~ibliotheken"),
        x:     right,
        y:     firstRow - rowPitch,
    }, {
        id:    searchLibraries,
        label: w.local("All li~braries", "Alle ~Bibliotheken"),
        x:     right,
        y:     firstRow - 2 * rowPitch,
    }}

    for _, scope := range scopes {
        style := bsAutoRadioButton
        state := unchecked

        if scope.id == searchCurrent {
            style |= wsGroup
        }

        if !scope.available {
            style |= wsDisabled
        } else if scope.id == d.scope {
            state = checked
        }

        handle := w.addSystemControl(
            scope.id,
            wcButton,
            style,
            scope.label,
            scope.x,
            scope.y,
            radioWidth,
            radioHeight,
        )

        w.setButtonCheck(w.controls[handle].dialogItem, state)
    }

    button := func(id, style, x int, text string) {
        w.addSystemControl(id, wcButton, style, text, x, buttonY, buttonWidth, buttonHeight)
    }

    button(didOK, bsDefault | wsGroup, buttonX, w.local("~Search", "~Suchen"))
    button(didCancel, bsPushButton, buttonX + buttonPitch, w.local("~Cancel", "~Abbrechen"))
    button(searchHelp, bsPushButton, buttonX + 2 * buttonPitch, w.local("~Help", "~Hilfe"))

    if !standalone {
        w.finishSearch()
    }
}

// searchMessage accepts a query only on the explicit Search command.
// EN_CHANGE can result from clicking Cancel and must not submit the form.
func (w *helpWindow) searchMessage(msg event) {
    switch msg[1] {
        case closeMsg:
            w.modal.done = true

        case command:
            action := msg[2] & wordMask

            if action == didOK {
                for _, item := range w.dialogItems {
                    if item.radioButton() && !w.Disabled[item.Handle] && w.checks[item.Handle] == checked {
                        w.search.scope = item.ID

                        break
                    }
                }

                w.search.query = strings.TrimSpace(w.titles[w.search.field])

                if w.search.query == "" && w.search.scope != searchIndex {
                    w.focus = w.search.field

                    return
                }
            } else if action != didCancel && action != searchHelp {
                return
            }

            w.modal.result = action
            w.modal.done = true
    }
}

// finishSearch restores the document before displaying a new result list,
// opening the complete index or highlighting matches in the current section.
func (w *helpWindow) finishSearch() {
    result := w.processDialog(w.clientHWND, w.modal)
    d := w.search
    w.search = nil

    switch result {
        case didOK:
            w.query = d.query

            switch {
                case d.scope == searchCurrent:
                    pos := w.current
                    pos.query, pos.scope = d.query, d.scope

                    w.visit(pos)

                    if len(w.page.matches) != 0 {
                        w.current.top = w.page.matches[0].Min.Y
                    }

                case d.scope == searchIndex && d.query == "":
                    w.follow(helpIndex)

                default:
                    w.visit(helpPosition{topic: helpResults, query: d.query, scope: d.scope})
            }

        case searchHelp:
            w.follow(helpUsage)
    }

    w.translate()
    w.paint()
}

// helpPattern interprets IPF global file-name characters. Matching is
// case-insensitive and whitespace may span line or formatting boundaries.
// All other punctuation is literal, including regular expression operators.
func helpPattern(query string) *regexp.Regexp {
    text := strings.Join(strings.Fields(query), " ")
    wildcards := strings.NewReplacer("\\*", "\\S*", "\\?", "\\S", " ", "\\s+")

    return regexp.MustCompile("(?i)" + wildcards.Replace(regexp.QuoteMeta(text)))
}

// findMatches maps a bounded set of text matches back into the article's PM
// rectangles. Adjacent runs may have different fonts, colors and baselines.
func (p *helpPage) findMatches(query string) {
    runs := p.runs[p.fixedRuns:]
    starts := make([]int, len(runs))

    var text strings.Builder

    for i, run := range runs {
        if i > 0 && run.Y != runs[i - 1].Y {
            text.WriteByte(' ')
        }

        starts[i] = text.Len()

        text.WriteString(run.Text)
    }

    hits := helpPattern(query).FindAllStringIndex(text.String(), maxWindowMarks)
    first := 0

    for i, run := range runs {
        start := starts[i]
        end := start + len(run.Text)

        for first < len(hits) && hits[first][1] <= start {
            first++
        }

        for j := first; j < len(hits) && hits[j][0] < end; j++ {
            left := max(start, hits[j][0]) - start
            right := min(end, hits[j][1]) - start

            if right <= left {
                continue
            }

            metrics := run.Font.Metrics()
            x := run.X + metrics.Width(run.Text[:left])
            limit := run.X + metrics.Width(run.Text[:right])
            area := image.Rect(x, run.Y, limit, run.Y + metrics.Height())
            p.matches = append(p.matches, area)

            if len(p.matches) >= maxWindowMarks {
                return
            }
        }
    }
}
