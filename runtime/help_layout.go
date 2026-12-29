package pm

import (
    "image"
    "image/draw"
    "strings"

    "pmanywhere/internal/ipf"
    "pmanywhere/internal/pmfont"

    xdraw "golang.org/x/image/draw"
)

// helpLink ties a rendered text range to a topic in the current book.
type helpLink struct {
    bounds image.Rectangle
    topic  int
}

// helpFigure places an original IPF image below the preceding text.
type helpFigure struct {
    position image.Point
    pixels   image.Image
}

// helpPage retains layout in top-left logical coordinates. Scrolling copies
// only visible lines and never needs to decompress the source again.
type helpPage struct {
    title      string
    height     int
    runs       []TextRun
    links      []helpLink
    figures    []helpFigure
    width      int // Logical pels for one panel. Zero uses the entire article area.
    fixedRuns  int // Initial runs belonging to the stationary navigation panel.
    fixedLinks int // Initial link hit areas in that same panel.
    divider    int // Horizontal offset of an authored panel boundary.
}

// contentWidth returns the width available to text and illustrations.
func (p *helpPage) contentWidth() int {
    if p.width > 0 {
        return p.width
    }

    return helpRight - helpLeft
}

// exampleFace keeps preformatted columns together when a narrower Courier
// cell fits the entire example. Allow one logical pel of adjustment per cell
// and keep the original height and line spacing. Longer examples still wrap.
func (p *helpPage) exampleFace(spans []ipf.Span) pmfont.Face {
    const maxAdjustment = 1 // Maximum reduction in a fixed character advance, in pels.

    face := logicalFace("Courier", pmfont.Default.Size())
    metrics := face.Metrics()
    widest, current := 0, 0

    for _, span := range spans {
        if !span.Fixed || strings.HasPrefix(span.Text, "\n") {
            current = 0

            continue
        }

        if span.Space && current != 0 {
            current += metrics.Width(" ")
        }

        current += metrics.Width(span.Text)
        widest = max(current, widest)
    }

    if widest <= p.contentWidth() {
        return face
    }

    advance := metrics.Width("M")
    minimum := advance - maxAdjustment

    for width := face.Size() - 1; width > 0; width-- {
        candidate := face
        candidate.BoxWidth = width
        cell := candidate.Metrics().Width("M")

        if cell < minimum {
            break
        }

        if widest * cell <= p.contentWidth() * advance {
            return candidate
        }
    }

    return face
}

// layout flows dictionary words through the selected screen font. Fixed
// examples use a monospaced font and preserve explicit spaces and line breaks.
func (p *helpPage) layout(spans []ipf.Span, book *ipf.Book) {
    const maxPixels = 2_000_000

    remaining, attempts := maxPixels, 0
    normal := pmfont.Default
    fixed := p.exampleFace(spans)
    line := max(normal.Metrics().Height(), fixed.Metrics().Height()) + 2
    x := 0

    for _, span := range spans {
        margin := min(24, span.Indent) * 6

        switch {
            case span.Automatic:
                //keep unusual arrangements and nested panels accessible without recursive expansion
                if x > 0 {
                    p.height += line
                    x = 0
                }

                p.text(book.Topics[span.Link].Title, margin, p.height, normal, span.Link)

                p.height += line

                continue

            case span.Picture > 0:
                if x > 0 {
                    p.height += line
                    x = 0
                }

                //count rejected records too so repeated corrupt pictures cannot exhaust the host
                if attempts < 16 && remaining > 0 {
                    attempts++

                    remaining -= p.figure(book, span, remaining)
                }

                continue

            case strings.HasPrefix(span.Text, "\n"):
                if x > 0 || span.Fixed {
                    p.height += line
                }

                if len(span.Text) > 1 && p.height != 0 {
                    p.height += line / 2
                }

                x = 0

                continue

            case span.Text == "" || !span.Fixed && x == 0 && span.Text == " ":
                continue
        }

        face := normal

        if span.Fixed {
            face = fixed
        }

        face.Bold = span.Bold
        face.Italic = span.Italic
        metrics := face.Metrics()
        width := metrics.Width(span.Text)
        gap := 0

        if span.Space && x != 0 {
            gap = metrics.Width(" ")
        }

        if x != 0 && x + gap + width > p.contentWidth() {
            p.height += line
            x = 0
            gap = 0
        }

        x = max(x, margin)
        word := span.Text

        if gap != 0 {
            word = " " + word
        }

        p.text(word, x, p.height, face, span.Link)

        x += gap + width
    }

    if x != 0 {
        p.height += line
    }
}

// text merges adjacent words on a line and retains the hit area of a link.
// Long tokens are clipped at the viewport boundary.
func (p *helpPage) text(text string, x, y int, face pmfont.Face, link int) {
    run := TextRun{
        X:         x,
        Y:         y,
        Text:      text,
        Color:     7,
        Font:      face,
        clipWidth: max(1, p.contentWidth() - x),
    }

    if link >= 0 {
        run.Color = 1
        run.Font.Underscore = true
    }

    if len(p.runs) != 0 {
        last := &p.runs[len(p.runs) - 1]

        if last.Y == y && last.Font == run.Font && last.Color == run.Color &&
            last.Text != "•" && text != "•" && len(last.Text) + len(text) <= 2048 &&
            (link < 0 || p.links[len(p.links) - 1].topic == link) {
            last.Text += text

            if link >= 0 {
                p.links[len(p.links) - 1].bounds.Max.X = last.X + last.Width()
            }

            return
        }
    }

    if link >= 0 {
        bounds := image.Rect(x, y, x + run.Width(), y + face.Metrics().Height())
        p.links = append(p.links, helpLink{bounds: bounds, topic: link})
    }

    p.runs = append(p.runs, run)
}

// figure fits an illustration to the available width. It returns the source
// pixel count so repeated image records share one allocation budget.
func (p *helpPage) figure(book *ipf.Book, span ipf.Span, remaining int) int {
    source, err := book.Picture(span.Picture, remaining)

    if err != nil {
        return 0
    }

    var pixels image.Image = source

    size := source.Bounds().Size()
    width := p.contentWidth()

    if size.X > width {
        height := max(1, size.Y * width / size.X)
        small := image.NewRGBA(image.Rect(0, 0, width, height))

        xdraw.ApproxBiLinear.Scale(
            small,
            small.Bounds(),
            source,
            source.Bounds(),
            draw.Src,
            nil,
        )

        pixels = small
    }

    position := image.Pt(0, p.height)

    if span.Centered {
        position.X = (width - pixels.Bounds().Dx()) / 2
    }

    p.figures = append(p.figures, helpFigure{position: position, pixels: pixels})
    p.height += pixels.Bounds().Dy() + 4

    return size.X * size.Y
}

// paint maps the current page to the PM client. All captions, text, images
// and hit regions use the same logical coordinates on both host adapters.
func (w *helpWindow) paint() {
    const borderRGB = 0x777777 // Shared paper outline and split-panel divider.

    limit := max(0, w.page.height - helpViewHeight)
    top := min(max(0, w.current.top), limit)
    w.current.top = top

    w.updateBar(limit)

    for _, button := range w.dialogItems {
        switch button.ID {
            case helpPrevious:
                w.Disabled[button.Handle] = len(w.previous) == 0

            case helpUp:
                w.Disabled[button.Handle] = top == 0

            case helpDown:
                w.Disabled[button.Handle] = top == limit
        }
    }

    w.marks[w.clientHWND] = []Mark{{
        X:   helpLeft - helpEdge,
        Y:   helpTop - helpEdge,
        W:   helpRight - helpLeft + 2 * helpEdge,
        H:   helpViewHeight + 2 * helpEdge,
        RGB: borderRGB,
    }, {
        X:   helpLeft - helpPadding,
        Y:   helpTop - helpPadding,
        W:   helpRight - helpLeft + 2 * helpPadding,
        H:   helpViewHeight + 2 * helpPadding,
        RGB: 0xffffff,
    }}

    titleWidth := helpRight - helpLeft

    if w.search != nullHandle {
        titleWidth = w.origins[w.search][0] - helpLeft - helpPadding
    }

    title := pmfont.Default
    title.Bold = true
    w.Labels = []TextRun{{
        Window:    w.clientHWND,
        X:         helpLeft,
        Y:         helpHeight - 7 - title.Metrics().Height(),
        Text:      w.page.title,
        Font:      title,
        Color:     7,
        clipWidth: titleWidth,
    }}

    if w.page.divider > 0 {
        w.marks[w.clientHWND] = append(w.marks[w.clientHWND], Mark{
            X:   helpLeft + w.page.divider,
            Y:   helpTop - helpPadding,
            W:   helpRim,
            H:   helpViewHeight + 2 * helpPadding,
            RGB: borderRGB,
        })
    }

    for i, run := range w.page.runs {
        y := run.Y - top + helpTop
        height := run.Font.Metrics().Height()

        if i < w.page.fixedRuns {
            y = run.Y + helpTop
        }

        if y + height > helpBottom {
            break
        }

        if y < helpTop {
            continue
        }

        //some original screen fonts lack the OEM bullet at code point seven
        if run.Text == "•" {
            w.marks[w.clientHWND] = append(w.marks[w.clientHWND], Mark{
                X:   run.X + helpLeft + 1,
                Y:   y + height / 2 - 1,
                W:   3,
                H:   3,
                RGB: 0,
            })

            continue
        }

        run.Window = w.clientHWND
        run.X += helpLeft
        run.Y = helpHeight - y - height
        w.Labels = append(w.Labels, run)
    }

    if w.focusLink >= 0 {
        w.highlight(w.page.links[w.focusLink].bounds)
    }

    if w.viewer == w {
        w.picture = w.page.picture(top)
    } else {
        w.modal.picture = w.page.picture(top)
    }
}

// highlight shows keyboard focus without changing the guest book's link text.
func (w *helpWindow) highlight(bounds image.Rectangle) {
    area := bounds.Add(image.Pt(helpLeft, helpTop - w.linkScroll(w.focusLink)))
    area = area.Intersect(image.Rect(helpLeft, helpTop, helpRight, helpBottom))

    if area.Empty() {
        return
    }

    w.marks[w.clientHWND] = append(w.marks[w.clientHWND], Mark{
        X:   area.Min.X,
        Y:   area.Min.Y,
        W:   area.Dx(),
        H:   area.Dy(),
        RGB: 0xcae4ff,
    })
}

// picture clips all illustrations to the visible article, preserving the
// transparent pixels between figures and the surrounding PM controls.
func (p *helpPage) picture(top int) *Drawing {
    var output *image.RGBA

    bounds := image.Rect(0, 0, helpRight - helpLeft, helpBottom - helpTop)

    for _, figure := range p.figures {
        pos := figure.position.Sub(image.Pt(0, top))
        area := figure.pixels.Bounds().Add(pos)

        if !area.Overlaps(bounds) {
            continue
        }

        if output == nil {
            output = image.NewRGBA(bounds)
        }

        draw.Draw(output, area, figure.pixels, image.Point{}, draw.Src)
    }

    if output == nil {
        return nil
    }

    return &Drawing{
        Image: output,
        X:     helpLeft,
        Y:     helpTop,
        W:     bounds.Dx(),
        H:     bounds.Dy(),
    }
}
