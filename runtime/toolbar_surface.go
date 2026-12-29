package pm

import (
    "image"
    "slices"
)

// ToolbarSurface paints a complete WC_BUTTON at the requested device
// density. Stock controls share their dialog painter. Owner-drawn controls
// replay the guest's last BN_PAINT, including the original GPI text.
// Stale handles, invalid bounds and unsupported densities return nil.
func (m *Machine) ToolbarSurface(button Button, dpi int) *image.RGBA {
    if !button.OwnerDraw {
        return m.ToolbarButtonImage(button, dpi)
    }

    if dpi < logicalDPI || dpi > maxControlDPI {
        return nil
    }

    live, ok := m.toolbarControl(button.Handle)

    if !ok || !live.OwnerDraw || live.W != button.W || live.H != button.H {
        return nil
    }

    if button.surface != nil {
        return button.surface.toolbarImage(dpi)
    }

    return m.ownerToolbarView(live, nil).toolbarImage(dpi)
}

// toolbarImage replays one validated toolbar control in its own device
// rectangle, keeping caption and bitmap clipping local to the button.
func (v *ClientView) toolbarImage(dpi int) *image.RGBA {
    w := (v.Width * dpi + logicalDPI / 2) / logicalDPI
    h := (v.Height * dpi + logicalDPI / 2) / logicalDPI
    face := image.NewRGBA(image.Rect(0, 0, w, h))

    v.PaintAtDPI(face, dpi)

    return face
}

// buttonCopy locates a bitmap operation between the surrounding GPI marks.
// Its final pixels include any AND and XOR masks applied to the same area.
type buttonCopy struct {
    before int
    area   image.Rectangle
}

// recordCopy retains only the destination rectangle of a clipped bitmap.
// Consecutive mask passes share the same immutable pixels. A guest that
// exceeds the draw limit falls back to its completed logical surface.
func (target *buttonPaint) recordCopy(area image.Rectangle) {
    bounds := target.face.Bounds()
    area = area.Intersect(bounds)

    if area.Empty() {
        return
    }

    entry := buttonCopy{before: target.consumed, area: area}
    count := len(target.copies)

    if count != 0 && target.copies[count - 1] == entry {
        return
    }

    if count >= maxPictures {
        target.copies = []buttonCopy{{before: target.consumed, area: bounds}}

        return
    }

    target.copies = append(target.copies, entry)
}

// publishToolbarPS captures direct drawing to a toolbar button after the
// guest releases its PS. The owner can change the border without repainting
// the bitmap or sending a second BN_PAINT. An active callback publishes its
// own complete result, including any nested presentation-space operations.
func (p *Presentation) publishToolbarPS(h int) {
    if !p.userButton(h) || p.destroying[h] || p.buttonPaint != nil && p.buttonPaint.handle == h {
        return
    }

    for i := range p.Buttons {
        button := &p.Buttons[i]

        if button.Handle != h || !button.OwnerDraw {
            continue
        }

        bounds := image.Rect(0, 0, button.W, button.H)
        target := &buttonPaint{handle: h, face: image.NewRGBA(bounds)}

        target.fill(bounds, pmColor(sysClrButtonMiddle))
        target.flush(p.marks[h])

        updated := *button

        p.captureToolbarPaint(&updated, target)

        old := button.surface

        if old == nil || !slices.Equal(old.Marks, updated.surface.Marks) ||
            !slices.Equal(old.Runs, updated.surface.Runs) {
            *button = updated
        }

        return
    }
}

// captureToolbarPaint retains the owner's BN_PAINT result even when a
// fill is the only operation. A BS_USERBUTTON resource or title describes
// the window. The owner decides whether to paint it. Expose a logical
// bitmap only when it contains the complete drawing without scalable text.
func (p *Presentation) captureToolbarPaint(button *Button, target *buttonPaint) {
    button.surface = p.ownerToolbarView(*button, target)
    button.Face = target.face

    if len(button.surface.Runs) != 0 {
        button.Face = nil
    }
}

// ownerToolbarView captures a complete, immutable toolbar revision.
// Replay fills and lines at device density. Restrict bitmap scaling to the
// pixels actually copied by WinDrawBitmap or GpiBitBlt.
func (p *Presentation) ownerToolbarView(button Button, target *buttonPaint) *ClientView {
    view := &ClientView{Width: button.W, Height: button.H}

    view.fillControl(0, 0, button.W, button.H, pmColor(sysClrButtonMiddle))

    if target != nil {
        marks := p.marks[button.Handle]
        first := len(view.Marks)
        next := 0

        for _, op := range target.copies {
            end := min(len(marks), max(next, op.before))
            view.Marks = append(view.Marks, marks[next:end]...)
            view.Marks = append(view.Marks, Mark{
                X:      op.area.Min.X,
                Y:      op.area.Min.Y,
                W:      op.area.Dx(),
                H:      op.area.Dy(),
                pixels: target.face.SubImage(op.area).(*image.RGBA),
            })
            next = end
        }

        view.Marks = append(view.Marks, marks[next:]...)

        //retain the bitmap destinations for later direct WinGetPS updates
        if len(target.copies) != 0 {
            captured := view.Marks[first:]
            total := p.markCount + len(captured) - len(marks)

            if len(captured) <= maxWindowMarks && total <= maxSessionMarks {
                p.marks[button.Handle] = slices.Clone(captured)
                p.markCount = total
            }
        }

        for _, run := range p.Labels {
            if run.Window == button.Handle {
                run.Y = button.H - run.Y - run.Font.Metrics().Height()
                view.Runs = append(view.Runs, run)
            }
        }
    }

    return view
}
