package pm

import (
    "image"
    "strings"
)

// sliderShaft draws the recessed PM track with an inset dark outline.
func (v *ClientView) sliderShaft(box image.Rectangle, face int) {
    const rim = 2 // Logical pels between the outer bevel and inner outline.

    v.fillControl(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), face)
    v.controlEdge(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), scrollShadow, scrollHighlight)

    inner := box.Inset(rim)

    if !inner.Empty() {
        ink := pmColor(clrBlack)

        v.controlEdge(inner.Min.X, inner.Min.Y, inner.Dx(), inner.Dy(), ink, ink)
    }
}

// sliderStroke is the thickness in logical pels of each edge of a marker or tick.
const sliderStroke = 1

// sliderGrip paints the raised arm and its inset position marker. The two
// sides of the marker straddle the increment center at any display density.
func (v *ClientView) sliderGrip(box image.Rectangle, vertical bool, face int) {
    const (
        bevel = 1 // Logical pels between the outer and inner grip edges.
        inset = 3 // Leave both bevels and one flat pel beside the marker.
    )

    ink := pmColor(clrBlack)

    v.fillControl(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), face)
    v.controlEdge(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), scrollHighlight, ink)

    inner := box.Inset(bevel)

    if inner.Empty() {
        return
    }

    v.controlEdge(inner.Min.X, inner.Min.Y, inner.Dx(), inner.Dy(), scrollHighlight, scrollShadow)

    if vertical {
        center := box.Min.Y + box.Dy() / 2
        width := box.Dx() - 2 * inset

        v.fillControl(box.Min.X + inset, center - sliderStroke, width, sliderStroke, ink)
        v.fillControl(box.Min.X + inset, center, width, sliderStroke, scrollHighlight)
    } else {
        center := box.Min.X + box.Dx() / 2
        height := box.Dy() - 2 * inset

        v.fillControl(center - sliderStroke, box.Min.Y + inset, sliderStroke, height, ink)
        v.fillControl(center, box.Min.Y + inset, sliderStroke, height, scrollHighlight)
    }
}

// sliderStep uses the scrollbar's triangular arrow along the slider axis.
func (v *ClientView) sliderStep(box image.Rectangle, vertical, forward bool, face int, disabled bool) {
    if box.Empty() {
        return
    }

    v.scrollButton(box.Min.X, box.Min.Y, box.Dx(), box.Dy(), face, false)

    center := box.Min.Add(box.Size().Div(2))

    v.scrollArrow(center.X, center.Y, !forward, disabled, false)

    if !vertical {
        arrow := &v.Marks[len(v.Marks) - 1]
        arrow.W, arrow.H = arrow.H, arrow.W
        arrow.X, arrow.Y = center.X - arrow.W / 2, center.Y - arrow.H / 2
        arrow.arrow = arrowLeft

        if forward {
            arrow.arrow = arrowRight
        }
    }
}

// drawSliderScale positions application-supplied labels and tick marks on
// the primary scale. A scale denser than the window has at most one visible
// tick per pel. Always retain both endpoints.
func (p *Presentation) drawSliderScale(v *ClientView, item dialogItem, s sliderLayout, x, y int) {
    if len(p.sliderTicks) == 0 && len(p.sliderLabels) == 0 {
        return
    }

    h := item.Handle
    font := p.face(h)
    metrics := font.Metrics()
    arm := s.clientRect(s.arm, item, x, y)
    steps := min(s.limit, s.high - s.low)
    near := item.Style & slsAlignment == slsBottom

    for i := 0; i <= steps; i++ {
        tick := (i * s.limit + steps / 2) / steps
        at := s.position(tick)
        length := p.sliderTickSize(h, tick)
        text := p.sliderLabels[pair{h, tick}]
        width := metrics.Width(text)
        left, top := x, y

        if s.vertical {
            center := y + item.H - at
            start := arm.Min.X - length
            left = x

            if near {
                start = arm.Max.X
                left = x + item.W - width
            }

            length = min(length, x + item.W - start)
            top = center - metrics.Height() / 2

            v.fillControl(max(x, start), center - sliderStroke, min(length, item.W), sliderStroke, scrollShadow)
            v.fillControl(max(x, start), center, min(length, item.W), sliderStroke, scrollHighlight)
        } else {
            center := x + at
            start := arm.Max.Y
            top = y + item.H - metrics.Height()

            if near {
                start = arm.Min.Y - length
                top = y
            }

            length = min(length, y + item.H - start)
            left = center - width / 2

            v.fillControl(center - sliderStroke, max(y, start), sliderStroke, min(length, item.H), scrollShadow)
            v.fillControl(center, max(y, start), sliderStroke, min(length, item.H), scrollHighlight)
        }

        if strings.TrimSpace(text) == "" || metrics.Height() > item.H {
            continue
        }

        left = max(x, min(x + item.W - width, left))
        top = max(y, min(y + item.H - metrics.Height(), top))

        v.Runs = append(v.Runs, TextRun{
            Window:    h,
            X:         left,
            Y:         top,
            Text:      text,
            Color:     clrBlack,
            Font:      font,
            clipWidth: max(1, x + item.W - left),
        })
    }
}
