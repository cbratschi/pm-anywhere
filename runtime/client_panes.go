package pm

import "image"

// clientPane describes a guest-painted HWND in top-left client coordinates.
// The full box supplies the origin even when the first row or column is
// outside the parent. Only the intersection of the ancestor clips is visible.
type clientPane struct {
    handle      int
    box         image.Rectangle
    clip        image.Rectangle
    transparent bool // A decorative static exposes other windows within its interior.
}

// clientPanes walks custom windows in PM stacking order. A compound frame
// includes siblings occupying the same horizontal band as FID_CLIENT.
// Standard controls and dialog resources use the class painter separately.
func (p *Presentation) clientPanes(includeFrame bool) []clientPane {
    client := p.clientHWND
    bounds := p.clientRect(client)
    root := client
    base := image.Pt(0, bounds.Max.Y)
    panes := []clientPane{{handle: client, box: bounds, clip: bounds}}

    if includeFrame {
        pos := p.origins[client]
        root = p.frameHWND
        base.Y += pos[1]
        bounds.Max.X += pos[0]
        panes = nil
    }

    //index the visible children once per snapshot regardless of nesting
    children := make(map[int][]int)

    for h, parent := range p.parents {
        if h == client || h == root || p.systemClasses[h] != registeredClass ||
            p.procs[h] == nullPointer || p.destroying[h] || p.hiddenWindow(h) {
            continue
        }

        children[parent] = append(children[parent], h)
    }

    if includeFrame && !p.destroying[client] && !p.hiddenWindow(client) {
        children[root] = append(children[root], client)
    }

    return p.appendPanes(panes, children, root, base, bounds, maxWindowDepth)
}

// appendPanes maps each bottom-left child origin through its ancestors.
// The child retains its own drawing origin even if a parent clips it.
func (p *Presentation) appendPanes(
    panes []clientPane,
    children map[int][]int,
    parent int,
    base image.Point,
    clip image.Rectangle,
    remaining int,
) []clientPane {
    if remaining <= 0 || clip.Empty() {
        return panes
    }

    handles := children[parent]

    p.sortWindows(handles)

    for _, h := range handles {
        rect := p.windowRect(h)

        if rect.Empty() || rect.Dx() > maxSurfaceAxis || rect.Dy() > maxSurfaceAxis {
            continue
        }

        box := image.Rect(base.X + rect.Min.X, base.Y - rect.Max.Y, base.X + rect.Max.X, base.Y - rect.Min.Y)
        visible := box.Intersect(clip)

        if visible.Empty() {
            continue
        }

        panes = append(panes, clientPane{handle: h, box: box, clip: visible})

        bottom := image.Pt(box.Min.X, box.Max.Y)
        panes = p.appendPanes(panes, children, h, bottom, visible, remaining - 1)
    }

    return panes
}

// exposedPanes clips the remaining frame from front to back, leaving the
// same visible pixels for every type of drawing in an HWND. The result
// preserves the original Z order for hosts that keep the layers separate.
// A guest cannot exceed the PM region limits with overlapping windows.
func exposedPanes(panes []clientPane) [][]image.Rectangle {
    var extent image.Rectangle

    for _, pane := range panes {
        extent = extent.Union(pane.clip)
    }

    visible := make([][]image.Rectangle, len(panes))
    uncovered := []image.Rectangle{extent}
    budget, parts := maxRegionComparisons, maxRegionParts

    var next []image.Rectangle

    for i := len(panes) - 1; i >= 0 && len(uncovered) > 0; i-- {
        budget -= len(uncovered)

        if budget < 0 {
            break
        }

        pane := panes[i]

        if pane.clip.Empty() {
            continue
        }

        next = next[:0]

        for _, r := range uncovered {
            if area := r.Intersect(panes[i].clip); !area.Empty() {
                if parts == 0 {
                    return visible
                }

                visible[i] = append(visible[i], area)

                parts--
            }

            if pane.transparent {
                continue
            }

            next = splitRect(next, r, pane.clip)

            if len(next) > maxRegionParts {
                return visible
            }
        }

        if !pane.transparent {
            uncovered, next = next, uncovered
        }
    }

    return visible
}

// markClips intersects one retained drawing with disjoint pane parts.
// An unrelated child can split an intact border into several bands.
// Collapse them only if no covered pel lies inside the combined bounds.
// The returned slice reuses the caller's scratch storage.
func markClips(dst []image.Rectangle, bounds image.Rectangle, visible []image.Rectangle) []image.Rectangle {
    dst = dst[:0]

    for _, part := range visible {
        if clip := bounds.Intersect(part); !clip.Empty() {
            dst = append(dst, clip)
        }
    }

    if len(dst) > 1 {
        envelope := regionBounds(dst)

        if clipArea(dst) == int64(envelope.Dx()) * int64(envelope.Dy()) {
            dst = append(dst[:0], envelope)
        }
    }

    return dst
}

// paintPanes projects each window's retained GPI marks, text, icons and
// inversions through its visible region. Bound the work of splitting
// retained operations independently of the number of windows.
func (p *Presentation) paintPanes(v *ClientView, panes []clientPane, regions [][]image.Rectangle) {
    labels := make(map[int][]TextRun)
    icons := make(map[int][]IconRun)

    for _, line := range p.Labels {
        labels[line.Window] = append(labels[line.Window], line)
    }

    for _, icon := range p.icons {
        icons[icon.Window] = append(icons[icon.Window], icon)
    }

    budget := maxRegionComparisons

    var single [1]image.Rectangle

    clips := single[:0]

    for i, visible := range regions {
        if len(visible) == 0 {
            continue
        }

        pane := panes[i]
        h := pane.handle
        retained := len(p.marks[h]) + len(labels[h]) + len(icons[h]) + len(p.inversions.windows[h])
        budget -= retained * len(visible)

        if budget < 0 {
            return
        }

        for _, mark := range p.marks[h] {
            mark.X += pane.box.Min.X
            mark.Y += pane.box.Min.Y
            area := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)
            bounds := area

            if !mark.clip.Empty() {
                bounds = bounds.Intersect(mark.clip.Add(pane.box.Min))
            }

            clips = markClips(clips, bounds, visible)

            for _, clip := range clips {
                if len(v.Marks) >= maxRegionParts {
                    return
                }

                draw := mark
                draw.clip = image.Rectangle{}

                if clip != area {
                    //clipping a disk or a bitmap must not rescale its complete source
                    draw.clip = clip
                }

                v.Marks = append(v.Marks, draw)
            }
        }

        for _, line := range labels[h] {
            pane.drawText(v, line, visible)
        }

        for _, icon := range icons[h] {
            pane.drawIcon(v, icon, visible)
        }

        for _, edge := range p.inversions.windows[h] {
            area := pane.translate(edge)

            for _, part := range visible {
                if r := area.Intersect(part); !r.Empty() {
                    if len(v.Outline) >= maxRegionParts {
                        return
                    }

                    v.Outline = append(v.Outline, Mark{
                        X:   r.Min.X,
                        Y:   r.Min.Y,
                        W:   r.Dx(),
                        H:   r.Dy(),
                        RGB: rgbMask,
                    })
                }
            }
        }
    }
}

// translate converts a child-relative PM rectangle into host coordinates.
func (pane clientPane) translate(area image.Rectangle) image.Rectangle {
    return image.Rect(
        pane.box.Min.X + area.Min.X,
        pane.box.Max.Y - area.Max.Y,
        pane.box.Min.X + area.Max.X,
        pane.box.Max.Y - area.Min.Y,
    )
}

// drawText keeps the original baseline and advance through partial clipping.
func (pane clientPane) drawText(v *ClientView, line TextRun, visible []image.Rectangle) {
    line.X += pane.box.Min.X
    line.Y = pane.box.Max.Y - line.Y - line.Font.Metrics().Height()
    cell := line.glyphCell()

    if line.Font.Vertical {
        width := line.Font.Metrics().Width(line.Text)
        height := line.Font.Metrics().Height()
        line.X -= height
        line.Y += height - width
        cell = image.Rect(line.Left(), line.Y, line.Left() + height, line.Y + width)
    }

    v.addVisibleText(line, cell, visible)
}

// addVisibleText splits a glyph strip without reflowing the original line.
// Previously clipped editor text retains its internal scroll position.
func (v *ClientView) addVisibleText(line TextRun, cell image.Rectangle, visible []image.Rectangle) {
    bounds := cell

    if !line.clip.Empty() {
        bounds = bounds.Intersect(line.clip.Add(cell.Min))
    }

    for _, part := range visible {
        area := bounds.Intersect(part)

        if area.Empty() {
            continue
        }

        run := line

        if !run.Font.Vertical && area.Max.X < cell.Max.X {
            run.clipWidth = area.Max.X - cell.Min.X
        }

        if area != cell {
            run.clip = area.Sub(cell.Min)
        }

        if len(v.Runs) >= maxRegionParts {
            return
        }

        v.Runs = append(v.Runs, run)
    }
}

// drawIcon clips both the destination and its corresponding source interval.
// Both rectangles use top-left image coordinates after the translation.
func (pane clientPane) drawIcon(v *ClientView, icon IconRun, visible []image.Rectangle) {
    box := pane.translate(icon.destination())

    if box.Empty() {
        return
    }

    for _, part := range visible {
        area := box.Intersect(part)

        if area.Empty() {
            continue
        }

        item := icon
        item.X, item.Y = area.Min.X, area.Min.Y
        item.W, item.H = area.Dx(), area.Dy()

        if area != box {
            item.Source = paneSource(icon.Source, box, area)

            if item.Source.Empty() {
                continue
            }
        }

        if len(v.Icons) >= maxRegionParts {
            return
        }

        v.Icons = append(v.Icons, item)
    }
}

// paneSource maps the exposed destination onto the original bitmap. Round
// outwards only for a partial source pixel in a stretched blit. Source and
// destination sizes are limited by maxIconAxis.
func paneSource(src, box, area image.Rectangle) image.Rectangle {
    if src.Empty() || src.Dx() > maxIconAxis || src.Dy() > maxIconAxis {
        return image.Rectangle{}
    }

    offset := area.Sub(box.Min)

    return image.Rect(
        offset.Min.X * src.Dx() / box.Dx(),
        offset.Min.Y * src.Dy() / box.Dy(),
        (offset.Max.X * src.Dx() + box.Dx() - 1) / box.Dx(),
        (offset.Max.Y * src.Dy() + box.Dy() - 1) / box.Dy(),
    ).Add(src.Min)
}

// hasClientPanes recognizes registered children of an ordinary PM client.
// A dialog border and a list of stock controls can coexist with these
// children. Manual frames and bitmap documents own separate surfaces.
func (m *Machine) hasClientPanes() bool {
    if m.Drawing != nil || m.manualFrame || m.modal != nil || m.viewer != nil ||
        m.clientHWND == nullHandle {
        return false
    }

    for h, parent := range m.parents {
        if parent == m.clientHWND && m.systemClasses[h] == registeredClass &&
            m.procs[h] != nullPointer && m.childArea(h) > 0 {
            return true
        }
    }

    return false
}

// clientPaneTarget accepts the client or a descendant through an unbroken
// chain of visible guest class windows. A child of a stock control stays
// with the control's class procedure.
func (m *Machine) clientPaneTarget(h int) bool {
    if !m.hasClientPanes() {
        return false
    }

    for range maxWindowDepth {
        if h == m.clientHWND {
            return true
        }

        if h == nullHandle || m.systemClasses[h] != registeredClass ||
            m.procs[h] == nullPointer || m.destroying[h] || m.hiddenWindow(h) {
            return false
        }

        h = m.parents[h]
    }

    return false
}
