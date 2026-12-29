package pm

import (
    "image"
    "slices"
)

// buttonRegion keeps a disjoint clip immutable for both host caches.
// A live captured HWND can temporarily have no exposed pels.
type buttonRegion struct {
    parts []image.Rectangle
}

// Clipped reports whether a host needs to apply the visible parts to
// the full face. A disjoint clip can span the entire bounding rectangle.
func (b Button) Clipped() bool {
    return b.region != nil || !b.Clip.Empty()
}

// VisibleParts returns the visible parts of the button in logical pels
// from the upper left of its complete face. A covered button retained for
// a captured release has an empty slice. The caller may edit the slice.
func (b Button) VisibleParts() []image.Rectangle {
    if b.region != nil {
        return slices.Clone(b.region.parts)
    }

    return []image.Rectangle{b.visibleFace()}
}

// visibleFace returns the rectangular envelope in local top-left
// coordinates. The original bounds continue to govern text and bitmap layout.
func (b Button) visibleFace() image.Rectangle {
    if b.Clip.Empty() {
        return image.Rectangle{Max: image.Pt(b.W, b.H)}
    }

    return b.Clip
}

// covered identifies a control retained only to complete an active press.
func (b Button) covered() bool {
    return b.region != nil && len(b.region.parts) == 0
}

// contains tests the actual region after sibling and ancestor clipping.
func (b Button) contains(at image.Point) bool {
    if b.region == nil {
        return at.In(b.visibleFace())
    }

    for _, part := range b.region.parts {
        if at.In(part) {
            return true
        }
    }

    return false
}

// projectToolbarButton keeps the full button coordinates and converts
// the control's disjoint parts to local pels. Adjacent parts covering the
// entire envelope collapse into the inexpensive rectangular case.
func (p *Presentation) projectToolbarButton(item dialogItem, parts []image.Rectangle, height int) (Button, bool) {
    h := item.Handle
    held := p.trackingButton && p.buttonOrigin == h

    if !item.pushButton() || item.X > maxSurfaceAxis || item.Y > maxButtonBottom ||
        item.W > maxButtonWidth || item.H > maxButtonHeight ||
        parts != nil && len(parts) == 0 && (!held || p.controlArea(item).Empty()) {
        return Button{}, false
    }

    b := Button{Handle: h, X: item.X, Y: item.Y, W: item.W, H: item.H}

    if parts != nil {
        top := image.Pt(item.X, height - item.Y - item.H)

        for i, part := range parts {
            parts[i] = part.Sub(top)
        }

        b.Clip = regionBounds(parts)

        if b.Clip == image.Rect(0, 0, b.W, b.H) {
            b.Clip = image.Rectangle{}
        }

        if visible := controlRegion(b.visibleFace(), parts); visible != nil {
            previous, _ := p.toolbarControl(h)
            b.region = previous.region

            if b.region == nil || !slices.Equal(b.region.parts, visible) {
                b.region = &buttonRegion{parts: visible}
            }
        }
    }

    if held {
        //the pointer stays in desktop pels when siblings move beneath it
        origin := p.origin(h)
        point := image.Pt(p.pointer[0] - origin[0], b.H - 1 - (p.pointer[1] - origin[1]))
        before := p.pressed
        p.pressed = nullHandle

        if b.contains(point) && p.toolbarEnabled(h) {
            p.pressed = h
        }

        if before != p.pressed && p.userButton(h) {
            p.post(event{h, paint})
        }
    }

    return b, true
}
