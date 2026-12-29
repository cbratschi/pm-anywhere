package pm

// maxStripHeight bounds the frame space reserved for a custom upper strip,
// including both margins around the tallest supported button.
const maxStripHeight = maxButtonHeight + 2 * maxButtonBottom

// stripContainer accepts application panels and WC_STATIC containers. The
// standard action bar, title, system menu and scrollbars own separate bands.
func (p *Presentation) stripContainer(h int) bool {
    class := p.systemClasses[h]

    return h != nullHandle && h != p.clientHWND && p.parents[h] == p.frameHWND &&
        (class == registeredClass || class == wcStatic) && !p.destroying[h] && !p.hiddenWindow(h)
}

// attachedFrameClient distinguishes a WM_FORMATFRAME client from a dialog
// whose SWP stores a desktop position even while its owner is active.
func (p *Presentation) attachedFrameClient() bool {
    h := p.clientHWND

    return h != nullHandle && p.parents[h] == p.frameHWND && !p.destroying[h] &&
        p.children[pair{p.frameHWND, fidClient}] == h
}

// toolbarHandle returns the frontmost upper frame strip. The client and the
// strip share a parent, even when a left sibling reduces the client width.
// The strip can contain only painted text or edit fields.
func (p *Presentation) toolbarHandle() int {
    client := p.clientHWND

    if !p.attachedFrameClient() {
        return nullHandle
    }

    pos, size := p.origins[client], p.sizes[client]
    top := pair{0, pos[1] + size[1]}
    width := pos[0] + size[0]
    selected := nullHandle

    for h, parent := range p.parents {
        if parent != p.frameHWND || p.origins[h] != top || !p.stripContainer(h) {
            continue
        }

        strip := p.sizes[h]

        if strip[0] <= 0 || strip[0] > maxSurfaceAxis || strip[1] <= 0 || strip[1] > maxStripHeight ||
            strip[0] != width && strip[0] != p.sizes[parent][0] {
            continue
        }

        if selected == nullHandle || p.windowOrder(h) > p.windowOrder(selected) {
            selected = h
        }
    }

    return selected
}

// clientInset returns the space to the left of FID_CLIENT in an attached
// frame. A desktop-owned dialog has screen coordinates in its SWP instead.
func (p *Presentation) clientInset() int {
    h := p.clientHWND

    if !p.attachedFrameClient() {
        return 0
    }

    inset := p.origins[h][0]

    if inset <= 0 || inset > maxSurfaceAxis - p.sizes[h][0] {
        return 0
    }

    return inset
}

// childArea returns the visible rectangle's area in logical square pels.
// Reject empty layouts before adding their signed guest coordinates.
func (p *Presentation) childArea(h int) int {
    if h == nullHandle || p.destroying[h] || p.hiddenWindow(h) {
        return 0
    }

    size := p.sizes[h]
    origin := p.origins[h]
    parent := p.sizes[p.parents[h]]
    area := 1

    for i, length := range size {
        if length <= 0 || length > maxSurfaceAxis || origin[i] <= -length ||
            parent[i] <= 0 || parent[i] > maxSurfaceAxis || origin[i] >= parent[i] {
            return 0
        }

        area *= min(parent[i], origin[i] + length) - max(0, origin[i])
    }

    return area
}

// customPane returns the largest visible, application-painted child. An
// ordinary WC_* control, including a subclassed one, keeps its PM role.
func (p *Presentation) customPane(parent int) int {
    if parent == nullHandle {
        return nullHandle
    }

    selected, area := nullHandle, 0

    for h, owner := range p.parents {
        if owner != parent || p.systemClasses[h] != 0 || p.procs[h] == nullPointer {
            continue
        }

        pixels := p.childArea(h)

        if pixels > area || pixels > 0 && pixels == area && h > selected {
            selected, area = h, pixels
        }
    }

    return selected
}

// navigation resolves one visible compound entry in a frame toolbar. The
// adjacent owner-drawn caption can precede the edit surface. Multiple edits
// stay independent controls because PM assigns no navigation role to either.
func (p *Presentation) navigation() (caption, field, entry int) {
    bar := p.toolbarHandle()

    if bar == nullHandle {
        return
    }

    for h, class := range p.systemClasses {
        control := p.parents[h]

        if class != wcEntryField || p.parents[control] != bar ||
            p.procs[control] == nullPointer || p.systemClasses[control] != 0 ||
            p.childArea(h) == 0 || p.childArea(control) == 0 {
            continue
        }

        if entry != nullHandle {
            return nullHandle, nullHandle, nullHandle
        }

        field, entry = control, h
    }

    if entry == nullHandle {
        return
    }

    left := p.origins[field][0]
    closest := 0

    for h, parent := range p.parents {
        if parent != bar || h == field || p.titles[h] == "" || p.systemClasses[h] != 0 ||
            p.procs[h] == nullPointer || p.childArea(h) == 0 {
            continue
        }

        right := p.origins[h][0] + p.sizes[h][0]

        if right > 0 && right <= left && (right > closest || right == closest && h > caption) {
            caption, closest = h, right
        }
    }

    return
}
