package pm

import (
    "sort"
    "strings"

    "pmanywhere/internal/pmfont"
)

// TextViewport describes the visible MLE editing area inside the PM scroll
// controls. Distances use logical pels. First counts host characters where
// each guest CRLF becomes a single LF.
type TextViewport struct {
    Width, Height   int
    RowHeight       int
    TopRow, First   int
    Left, TextWidth int
}

// multilineRows indexes visual lines in guest bytes. The immutable text,
// logical font and wrap width determine when a new layout is needed.
type multilineRows struct {
    text    string
    metrics *pmfont.Metrics
    wrap    int
    starts  []int
    widest  int
    page    TextViewport
}

// MLE text insets match the standard PM entry bevel at logical resolution.
const (
    mleInsetX = 3
    mleInsetY = 2
    mleTab    = "    " // The current PM text painter expands a tab to four spaces.
)

// advance measures a CP850 cell, excluding the CR in a CRLF sequence.
func (r *multilineRows) advance(b byte) int {
    switch b {
        case '\r':
            return 0

        case '\t':
            return r.metrics.Measure([]byte(mleTab))
    }

    return r.metrics.Measure([]byte{b})
}

// indexRows wraps at the latest space or tab, or within a word that does
// not fit a line. A trailing LF always leaves room for a new insertion.
func (e *multiline) indexRows(metrics *pmfont.Metrics, wrap int) *multilineRows {
    if r := e.rows; r != nil && r.text == e.text && r.metrics == metrics && r.wrap == wrap {
        return r
    }

    r := &multilineRows{
        text:    e.text,
        metrics: metrics,
        wrap:    wrap,
        starts:  []int{0},
    }

    start, split, width := 0, 0, 0

    for i := 0; i < len(e.text); i++ {
        b := e.text[i]

        if b == '\n' {
            r.widest = max(r.widest, width)
            start, width = i + 1, 0
            r.starts = append(r.starts, start)

            continue
        }

        advance := r.advance(b)

        if wrap > 0 && i > start && width + advance > wrap && advance > 0 {
            if split > start {
                i = split
            }

            start, width = i, 0
            r.starts = append(r.starts, start)

            i--

            continue
        }

        width += advance

        if b == ' ' || b == '\t' {
            split = i + 1
        }
    }

    r.widest = max(r.widest, width)
    e.rows = r

    return r
}

// row returns the visual line containing a guest byte or insertion point.
func (r *multilineRows) row(offset int) int {
    return sort.Search(len(r.starts), func(i int) bool { return r.starts[i] > offset }) - 1
}

// multilinePage exposes the same text geometry to the painter, scrollbar
// hit testing and host editor. Neither scrolling nor a resize changes the
// selection or edits the guest text.
func (e *multiline) multilinePage(item dialogItem, metrics *pmfont.Metrics) *multilineRows {
    width, height := item.W, item.H

    if item.Style & mlsVScroll != 0 {
        width = max(1, width - systemValue(svCxVScroll))
    }

    if item.Style & mlsHScroll != 0 {
        height = max(1, height - systemValue(svCyHScroll))
    }

    available := max(1, width - 2 * mleInsetX)
    line := max(1, metrics.Height())
    visible := max(1, (height - 2 * mleInsetY) / line)
    wrap := 0

    if item.Style & mlsWordWrap != 0 {
        wrap = available
    }

    r := e.indexRows(metrics, wrap)
    top := r.row(e.top)

    if e.reveal {
        caret := r.row(e.end)
        top = min(caret, max(top, caret - visible + 1))

        if item.Style & mlsHScroll != 0 && wrap == 0 {
            x := 0

            for i := r.starts[caret]; i < e.end; i++ {
                x += r.advance(e.text[i])
            }

            e.left = min(x, max(e.left, x - available))
        }

        e.reveal = false
    }

    top = max(0, min(top, len(r.starts) - visible))
    e.top = r.starts[top]
    e.left = max(0, min(e.left, r.widest - available))

    if wrap > 0 || item.Style & mlsHScroll == 0 {
        e.left = 0
    }

    r.page = TextViewport{
        Width:     width,
        Height:    height,
        RowHeight: line,
        TopRow:    top,
        First:     e.hostOffset(e.top),
        Left:      e.left,
        TextWidth: r.widest,
    }

    return r
}

// drawRows paints visible lines at the PM origin. Skip a partially hidden
// leading cell so the text cannot overwrite the entry field's left edge.
func (r *multilineRows) drawRows(v *ClientView, item dialogItem, font pmfont.Face, x, y, ink int) {
    end := y + r.page.Height - mleInsetY
    available := r.page.Width - 2 * mleInsetX
    y += mleInsetY

    for row := r.page.TopRow; row < len(r.starts) && y + r.page.RowHeight <= end; row++ {
        first, last := r.starts[row], len(r.text)

        if row + 1 < len(r.starts) {
            last = r.starts[row + 1]
        }

        shift := -r.page.Left

        for first < last && shift < 0 {
            shift += r.advance(r.text[first])

            first++
        }

        //each CP850 display cell uses at least one pel
        last = min(last, first + max(0, available - shift) + 1)
        line := strings.TrimRight(r.text[first:last], "\r\n")

        if line != "" && available > shift {
            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         x + mleInsetX + shift,
                Y:         y,
                Text:      strings.ReplaceAll(decode([]byte(line)), "\t", mleTab),
                Color:     clrBlack,
                resolved:  ink + 1,
                Font:      font,
                clipWidth: available - shift,
            })
        }

        y += r.page.RowHeight
    }
}
