package pm

import (
    "image"

    "pmanywhere/internal/ipf"
)

// splitPanels opens an IPFC parent containing a split navigation panel and
// a dependent article. Honor the percentage widths supplied by the book.
// Only one level is expanded. For other arrangements, the caller renders
// selectable links so malformed cycles never create a chain of windows.
func (p *helpPage) splitPanels(parts []ipf.Span, book *ipf.Book, pos helpPosition) bool {
    const (
        panelCount = 2   // One stationary list and one scrolling article.
        fullWidth  = 100 // Authored widths in percent.
    )

    if len(parts) != panelCount ||
        !parts[0].Automatic || !parts[0].Split ||
        !parts[1].Automatic || parts[1].Split {
        return false
    }

    parent := book.Topics[pos.topic]
    original := parts[1].Link
    percent := parent.WidthPercent

    if percent <= 0 || percent >= fullWidth || percent + book.Topics[original].WidthPercent != fullWidth {
        return false
    }

    width := helpRight - helpLeft
    divider := width * percent / fullWidth
    offset := divider + helpPadding + helpRim
    side := helpPage{width: divider - helpPadding}
    body := helpPage{width: width - offset}

    if side.width <= 0 || body.width <= 0 {
        return false
    }

    menu, err := book.Article(parts[0].Link)

    if err != nil {
        return false
    }

    side.layout(menu, book)

    if side.height > helpViewHeight || len(side.figures) != 0 || len(side.links) == 0 {
        return false
    }

    target := original

    if pos.selected {
        target = pos.panel
    }

    article, err := book.Article(target)

    if err != nil {
        return false
    }

    body.layout(article, book)

    for i := range body.runs {
        body.runs[i].X += offset
    }

    shift := image.Pt(offset, 0)

    for i := range body.links {
        body.links[i].bounds = body.links[i].bounds.Add(shift)
    }

    for i := range body.figures {
        body.figures[i].position = body.figures[i].position.Add(shift)
    }

    p.height = body.height
    p.divider = divider
    p.fixedRuns = len(side.runs)
    p.fixedLinks = len(side.links)
    p.runs = append(side.runs, body.runs...)
    p.links = append(side.links, body.links...)
    p.figures = body.figures

    return true
}

// linkScroll translates a link between document and viewport coordinates.
// A fixed topic list stays clickable when its article scrolls.
func (w *helpWindow) linkScroll(index int) int {
    if index < w.page.fixedLinks {
        return 0
    }

    return w.current.top
}
