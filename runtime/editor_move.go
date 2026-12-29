package pm

import (
    "sort"
    "unicode"

    "golang.org/x/text/encoding/charmap"
)

// nearest resolves both halves of a glyph using the same edges as the caret.
func (p *EditorLayout) nearest(row, x int) int {
    row = min(len(p.rows.starts) - 1, max(0, row))
    start, stop := p.rows.starts[row], p.end(row)
    n := sort.Search(stop - start, func(i int) bool {
        at := start + i

        return x * 2 < p.edge(row, at) + p.edge(row, at + 1)
    })

    return start + n
}

// move handles only operations that depend on PM cell geometry. The native
// widget owns text entry, composition, shortcuts, clipboard and Undo.
func (p *EditorLayout) move(draft EditorDraft) {
    cursor := p.guestPosition(p.Cursor)
    row := p.row
    vertical := false

    switch draft.Action {
        case "", "refresh", "focus", "idle":
            return

        case "pointer", "drag", "word", "line":
            row = min(len(p.hosts) - 1, sort.Search(len(p.hosts), func(i int) bool { return p.lineY(i + 1) > draft.Point.Y }))
            cursor = p.nearest(row, draft.Point.X)

            if draft.Action == "word" || draft.Action == "line" {
                start, end := p.rows.starts[row], p.end(row)

                if draft.Action == "word" && end > start {
                    if cursor >= end || cursor > start && p.edge(row, cursor) > draft.Point.X {
                        cursor--
                    }

                    start, end = p.word(row, cursor)
                }

                p.Anchor = p.hostPosition(start)
                cursor = end
                draft.Extend = true
            }

        case "home":
            cursor = p.rows.starts[row]

        case "end":
            cursor = p.end(row)

        case "up", "down", "pageUp", "pageDown":
            vertical = true

            if !p.vertical {
                p.preferred = p.edge(row, cursor) + p.px(p.left)
            }

            step := 1

            if draft.Action == "pageUp" || draft.Action == "pageDown" {
                step = p.visibleRows()
            }

            if draft.Action == "up" || draft.Action == "pageUp" {
                step = -step
            }

            row = max(0, min(len(p.hosts) - 1, row + step))
            cursor = p.nearest(row, p.preferred - p.px(p.left))

        default:
            //typing and native selection changes reveal the widget's insertion point
            draft.Extend = true
    }

    p.vertical, p.row, p.Cursor = vertical, row, p.hostPosition(cursor)

    if !draft.Extend && draft.Action != "drag" {
        p.Anchor = p.Cursor
    }

    p.top = max(0, min(row, max(p.top, row - p.visibleRows() + 1)))

    if p.rows.wrap == 0 {
        x := p.advance(row, cursor)
        p.left = max(0, min(x, max(p.left, x - p.visibleWidth())))
    }
}

// editorWordClass groups letters, digits and underscores into words,
// whitespace into one interval and punctuation into individual characters.
func editorWordClass(code byte) rune {
    r := charmap.CodePage850.DecodeByte(code)

    switch {
        case unicode.IsSpace(r):
            return ' '

        case unicode.IsLetter(r) || unicode.IsNumber(r):
            return '_'
    }

    return r
}

// word selects the class of the character under a double click. CP850
// characters occupy one byte even when their UTF-8 spelling is longer.
func (p *EditorLayout) word(row, cursor int) (int, int) {
    class := editorWordClass(p.rows.text[cursor])
    start, end := cursor, cursor + 1

    for start > p.rows.starts[row] && editorWordClass(p.rows.text[start - 1]) == class {
        start--
    }

    for end < p.end(row) && editorWordClass(p.rows.text[end]) == class {
        end++
    }

    return start, end
}
