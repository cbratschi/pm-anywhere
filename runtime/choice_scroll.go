package pm

import "image"

// ChoiceBarWidth is the logical width of a vertical PM list scrollbar.
const ChoiceBarWidth = verticalScrollWidth

// ChoiceViewport describes the rows in a PM list. First is the zero-based
// top row. Height is the available space in logical PM pels. ListHandle
// identifies a standalone WC_LISTBOX. A drop-down uses NULLHANDLE.
type ChoiceViewport struct {
    First, Visible, Total int
    Height, ListHandle    int
}

// Navigate previews a drop-down selection without committing it to the
// owner. It returns the highlighted row and first visible row, retaining
// the current viewport when the cursor is already in view. An invalid
// row or an unrecognized key returns LIT_NONE.
func (view ChoiceViewport) Navigate(cursor, key int) (row, first int) {
    row = nextListRow(cursor, view.Total, view.Visible, key)

    if row == litNone {
        return litNone, view.First
    }

    first = min(row, max(view.First, row - view.Visible + 1))

    return row, min(first, max(0, view.Total - view.Visible))
}

// ChoiceBar paints and tracks a list using the frame scrollbar's PM
// metrics, arrows, grip and repeat intervals. Coordinates are relative to the
// bar in logical pels. It returns the device raster, new first row and delay
// in milliseconds for a held button. No row is selected by scrolling.
func (p *Presentation) ChoiceBar(
    view ChoiceViewport,
    dpi int,
    action string,
    x, y int,
) (*image.RGBA, int, int) {
    //IBM specifies a disabled bar even in an empty standalone list box
    c := p.fieldControl(view.ListHandle)
    live := c != nil && (c.Class == wcListBox || c.simpleCombo()) && view.Total == len(c.items)
    blocked := live && p.windowDisabled(view.ListHandle)

    if live {
        view.Visible = p.listPage(c)

        if blocked || action != "scroll" {
            view.First = max(0, c.topIndex())
        }
    }

    disabled := blocked || view.Total <= view.Visible
    captured := p.choiceDrag != nil && p.choiceDrag.handle == view.ListHandle

    if captured && (disabled || action == "open" || action == "press") {
        p.choiceDrag = nil
    }

    if dpi < logicalDPI || dpi > maxControlDPI || view.Height <= 0 ||
        view.Height > maxSurfaceAxis * logicalDPI / dpi ||
        view.Visible < 1 || view.Total < 0 || view.Total > wordMask ||
        disabled && view.ListHandle == nullHandle {
        if captured {
            p.choiceDrag = nil
        }

        return nil, view.First, noScrollRepeat
    }

    last := max(0, view.Total - view.Visible)

    if live && action != "scroll" {
        //LM_SETTOPINDEX may explicitly request a partially filled last page
        last = max(last, view.First)
    }

    rows := scrollbar{
        position: max(0, min(view.First, last)),
        last:     last,
        visible:  view.Visible,
        total:    view.Total,
    }
    barHeight := view.Height

    if live && c.listBarHeight(p.sizes[c.Handle][1]) > 0 {
        // Both axes share the last line of the vertical bevel. The horizontal
        // layer owns that line and clips it out of the host's list surface.
        barHeight += listEdge
    }

    bar := rows.layout(0, ChoiceBarWidth, barHeight, svCyVScrollArrow, blocked)

    switch action {
        case "wheel":
            //A wheel action carries a signed row count in x, not a hit point.
            if !disabled {
                rows.position = min(rows.last, max(rows.first, rows.position + max(-view.Total, min(view.Total, x))))
                bar = rows.layout(0, ChoiceBarWidth, barHeight, svCyVScrollArrow, blocked)
            }

        case "press":
            if code := bar.part(x, y); !disabled && code != noScrollCommand {
                p.choiceDrag = &scrollDrag{
                    handle: view.ListHandle,
                    code:   code,
                    x:      x,
                    y:      y,
                    offset: y - bar.top,
                }
            }

        case "drag", "release":
            if drag := p.choiceDrag; drag != nil && drag.handle == view.ListHandle {
                drag.x, drag.y = x, y

                if drag.code == scrollTrack {
                    rows.position = bar.dragPosition(drag)
                }
            }

            if captured && action == "release" {
                p.choiceDrag = nil
            }
    }

    if drag := p.choiceDrag; drag != nil && drag.handle == view.ListHandle {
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

        bar = rows.layout(0, ChoiceBarWidth, barHeight, svCyVScrollArrow, blocked)

        bar.trackPress(drag)
    }

    if live {
        c.port.top = rows.position
    }

    client := ClientView{Width: ChoiceBarWidth, Height: view.Height}
    width := (client.Width * dpi + logicalDPI / 2) / logicalDPI
    height := (client.Height * dpi + logicalDPI / 2) / logicalDPI
    layer := image.NewRGBA(image.Rect(0, 0, width, height))

    client.drawFrameBar(bar, p.controlFace())
    client.paintControls(layer, dpi)

    return layer, rows.position, bar.delay
}
