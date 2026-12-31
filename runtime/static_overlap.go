package pm

import "image"

// plainCaption reports single-line static text without an opaque fill.
// A background requested on an ancestor also fills the entire control.
func (p *Presentation) plainCaption(item dialogItem) bool {
    if item.Class != wcStatic || item.Style & (staticKindMask | dtWordBreak | wsClipSiblings) != ssText ||
        p.titles[item.Handle] == "" || p.modal != nil && p.modal.font != nil && item.ID == didSample {
        return false
    }

    _, filled := p.presentationColor(item.Handle, ppBackgroundColor, ppBackgroundColorIndex)

    return !filled
}

// captionCover measures the painted cell of a plain label. Keep the full
// rectangle for special drawings and unsupported text layouts.
func (p *Presentation) captionCover(view *ClientView, item dialogItem, bounds image.Rectangle) image.Rectangle {
    const singleLine = 1 // Only a single complete glyph cell can narrow the cover.

    if !p.plainCaption(item) {
        return bounds
    }

    sample := &ClientView{Width: view.Width, Height: view.Height}

    p.drawItem(sample, item)

    if len(sample.Runs) != singleLine || len(sample.Outline) != 0 {
        return bounds
    }

    return bounds.Intersect(sample.Runs[0].glyphCell())
}

// staticPaintClips keeps decorative outlines behind stock control faces
// and prevents unpainted label margins from erasing sibling text. Ordinary
// windows allow sibling overpainting (PM Reference III, Window Styles).
// The original geometric clips still govern hosted controls and hit tests.
func (p *Presentation) staticPaintClips(
    view *ClientView,
    items []dialogItem,
    custom []clientPane,
    visible [][]image.Rectangle,
) {
    budget, remaining := maxRegionComparisons, maxRegionParts

    var planes []clientPane
    var cells map[int]image.Rectangle

    for i, item := range items {
        if item.Class != wcStatic || visible[i] != nil && len(visible[i]) == 0 {
            continue
        }

        kind := item.Style & staticKindMask
        frame := kind == ssGroupBox || kind >= ssFgndFrame && kind <= ssBkgndFrame

        if !frame && (visible[i] == nil || !p.plainCaption(item)) {
            continue
        }

        budget -= len(items) + len(custom)

        if budget < 0 {
            return
        }

        if planes == nil {
            planes = make([]clientPane, len(items))
            cells = make(map[int]image.Rectangle)

            for j, other := range items {
                planes[j] = p.controlPlane(other, view.Height)
            }
        }

        parent := p.windowParent(item.Handle)
        plane := planes[i]
        clips := visible[i]
        changed := false

        if clips == nil || !frame {
            clips = []image.Rectangle{plane.clip}
        }

        var cuts []image.Rectangle

        for j, peer := range planes {
            if frame && j >= i || !frame && j <= i ||
                peer.transparent || !plane.clip.Overlaps(peer.clip) {
                continue
            }

            other := items[j]
            sibling := p.windowParent(peer.handle) == parent
            cut := peer.clip

            if frame {
                if !sibling || other.Class == wcStatic || other.Style & wsClipSiblings != 0 {
                    continue
                }

                //spin controls anchor the fitted face at the bottom of their allocation
                if other.Class == wcSpinButton {
                    cut.Min.Y = max(cut.Min.Y, peer.box.Max.Y - p.spinHeight(other))
                }

                changed = true
            } else if sibling && other.Class == wcStatic {
                cell, ok := cells[peer.handle]

                if !ok {
                    cell = p.captionCover(view, other, peer.clip)
                    cells[peer.handle] = cell
                }

                if cell != cut {
                    cut = cell
                    changed = true
                }
            }

            if plane.clip.Overlaps(cut) {
                cuts = append(cuts, cut)
            }
        }

        if !changed {
            continue
        }

        if !frame {
            for _, panel := range custom {
                if panel.clip.Overlaps(plane.clip) && p.compareWindows(item.Handle, panel.handle) < 0 {
                    cuts = append(cuts, panel.clip)
                }
            }
        }

        parts, ok := subtractRegionWithin(clips, cuts, &budget)

        if !ok || len(parts) > remaining {
            return
        }

        remaining -= len(parts)
        visible[i] = controlRegion(plane.box, parts)
    }
}
