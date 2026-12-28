package pm

import "image"

// ChoiceBarWidth is the logical width of a vertical PM list scrollbar.
const ChoiceBarWidth = verticalScrollWidth

// ChoiceViewport describes the rows in a drop-down list. First is the
// zero-based top row. Height is the available space in logical PM pels.
type ChoiceViewport struct {
    First, Visible, Total int
    Height                int
}

// ChoiceBar paints and tracks a drop-down using the frame scrollbar's PM
// metrics, arrows, grip and repeat intervals. Coordinates are relative to the
// bar in logical pels. It returns the device raster, new first row and delay
// in milliseconds for a held button. No row is selected by scrolling.
func (p *Presentation) ChoiceBar(
    view ChoiceViewport,
    dpi int,
    action string,
    x, y int,
) (*image.RGBA, int, int) {
    if dpi < logicalDPI || dpi > maxControlDPI || view.Height <= 0 ||
        view.Height > maxSurfaceAxis * logicalDPI / dpi ||
        view.Visible < 1 || view.Total <= view.Visible || view.Total > wordMask {
        p.choiceDrag = nil

        return nil, view.First, noScrollRepeat
    }

    rows := scrollbar{
        position: max(0, min(view.First, view.Total - view.Visible)),
        last:     view.Total - view.Visible,
        visible:  view.Visible,
        total:    view.Total,
    }
    bar := rows.layout(0, ChoiceBarWidth, view.Height, svCyVScrollArrow, false)

    switch action {
        case "open":
            p.choiceDrag = nil

        case "press":
            p.choiceDrag = nil

            if code := bar.part(x, y); code != noScrollCommand {
                p.choiceDrag = &scrollDrag{code: code, x: x, y: y, offset: y - bar.top}
            }

        case "drag", "release":
            if drag := p.choiceDrag; drag != nil {
                drag.x, drag.y = x, y

                if drag.code == scrollTrack {
                    rows.position = bar.dragPosition(drag)
                }
            }

            if action == "release" {
                p.choiceDrag = nil
            }
    }

    if drag := p.choiceDrag; drag != nil {
        if action == "repeat" {
            drag.repeated = true
        }

        if (action == "press" || action == "repeat") && bar.part(drag.x, drag.y) == drag.code {
            switch drag.code {
                case scrollLineUp:
                    rows.position--

                case scrollLineDown:
                    rows.position++

                case scrollPageUp:
                    rows.position = max(rows.first, rows.position - rows.visible)

                case scrollPageDown:
                    rows.position = min(rows.last, rows.position + rows.visible)
            }
        }

        bar = rows.layout(0, ChoiceBarWidth, view.Height, svCyVScrollArrow, false)

        bar.trackPress(drag)
    }

    client := ClientView{Width: ChoiceBarWidth, Height: view.Height}
    width := (client.Width * dpi + logicalDPI / 2) / logicalDPI
    height := (client.Height * dpi + logicalDPI / 2) / logicalDPI
    layer := image.NewRGBA(image.Rect(0, 0, width, height))

    client.drawFrameBar(bar, p.controlFace())
    client.paintControls(layer, dpi)

    return layer, rows.position, bar.delay
}
