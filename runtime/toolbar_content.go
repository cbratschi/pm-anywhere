package pm

import (
    "image"
    "slices"
)

// ToolbarContent projects the visible upper strip and its child windows
// through the client painter. Stock controls keep their actual HWND and
// clipping bounds. Push buttons retain a separate surface for capture,
// owner drawing and immediate press feedback in both hosts.
func (m *Machine) ToolbarContent() *ClientView {
    strip := m.toolbarHandle()

    if strip == nullHandle {
        return nil
    }

    bounds := m.clientRect(strip)
    v := &ClientView{
        Width:           bounds.Dx(),
        Height:          bounds.Dy(),
        Focus:           m.fieldFocus(),
        face:            m.controlFace(),
        iconSource:      m.Image,
        separateButtons: true,
    }

    m.drawClientItems(v, m.stripItems(strip), m.stripPanes(strip))

    return v
}

// stripPanel identifies a guest-painted layer rather than a stock label.
// Register it just once even if PM also recorded a WC_STATIC control.
func (p *Presentation) stripPanel(h int) bool {
    class := p.systemClasses[h]
    control := p.controls[h]

    return class == registeredClass || class == wcStatic && (control == nil ||
        p.paintsSurface(control.dialogItem) || len(p.marks[h]) != 0)
}

// stripItems uses the same class handling and parent bounds as client
// controls. A strip starts at the left edge of its own surface.
func (p *Presentation) stripItems(strip int) []dialogItem {
    if strip == nullHandle {
        return nil
    }

    const leftEdge = 0 // No sibling inset within the upper strip.

    items := p.surfaceItems(strip, leftEdge)

    return slices.DeleteFunc(items, func(item dialogItem) bool {
        return item.Handle == strip || p.stripPanel(item.Handle)
    })
}

// stripPanes projects the upper strip's retained GPI layers with ancestor
// clipping, preserving the PM order among panels and stock controls.
func (p *Presentation) stripPanes(strip int) []clientPane {
    bounds := p.clientRect(strip)
    panels := []clientPane{{handle: strip, box: bounds, clip: bounds}}
    children := make(map[int][]int)

    for h, parent := range p.parents {
        if h == strip || h == p.clientHWND || parent == p.clientHWND ||
            p.destroying[h] || p.hiddenWindow(h) {
            continue
        }

        if p.stripPanel(h) {
            children[parent] = append(children[parent], h)
        }
    }

    return p.appendPanes(panels, children, strip, image.Pt(0, bounds.Max.Y), bounds, maxWindowDepth)
}
