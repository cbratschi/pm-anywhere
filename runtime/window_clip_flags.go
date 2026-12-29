package pm

import "image"

// Class styles in this group force the matching WS_* bits during window
// creation. CS_CLIPCHILDREN and WS_CLIPCHILDREN share the PMWIN.H value.
const (
    wsClipSiblings = 0x10000000 // WS_CLIPSIBLINGS
    wsParentClip   = 0x08000000 // WS_PARENTCLIP
    wsSaveBits     = 0x04000000 // WS_SAVEBITS
    wsSyncPaint    = 0x02000000 // WS_SYNCPAINT

    classWindowFlags = wsClipChildren | wsClipSiblings | wsParentClip | wsSaveBits | wsSyncPaint
)

// WinGetClipPS accepts explicit PSF_* flags instead of the default WS_*
// exclusions. Window update locks are independent of application regions.
const (
    psfLockWindowUpdate = 0x01 // PSF_LOCKWINDOWUPDATE
    psfClipUpwards      = 0x02 // PSF_CLIPUPWARDS
    psfClipDownwards    = 0x04 // PSF_CLIPDOWNWARDS
    psfClipSiblings     = 0x08 // PSF_CLIPSIBLINGS
    psfClipChildren     = 0x10 // PSF_CLIPCHILDREN
    psfParentClip       = 0x20 // PSF_PARENTCLIP

    psfDirections = psfClipUpwards | psfClipDownwards
    psfSupported  = psfLockWindowUpdate | psfDirections | psfClipSiblings | psfClipChildren | psfParentClip
)

// windowClipFlags maps the target's effective window styles to the system
// clip used by WinGetPS and WinBeginPaint.
func (p *Presentation) windowClipFlags(h int) int {
    var flags int

    style := p.values[pair{h, qwlStyle}]

    if style & wsClipChildren != 0 {
        flags |= psfClipChildren
    }

    if style & wsClipSiblings != 0 {
        flags |= psfClipSiblings
    }

    if style & wsParentClip != 0 {
        flags |= psfParentClip
    }

    return flags
}

// validClipReference accepts PM's chain markers or a live sibling. A
// reference window identifies a position in z-order, never a clip rectangle.
func (p *Presentation) validClipReference(h, relative int) bool {
    switch relative {
        case nullHandle, hwndTop, hwndBottom:
            return true
    }

    return p.liveWindow(relative) && p.windowParent(relative) == p.windowParent(h)
}

// clipSibling interprets the PM sibling chain from top to bottom. HWND_TOP
// and HWND_BOTTOM start at the indicated end and stop at the target.
// A real reference selects siblings before or after it in that chain.
func (p *Presentation) clipSibling(h, other, relative, flags int) bool {
    if other == h || flags & (psfClipSiblings | psfDirections) == 0 {
        return false
    }

    order := p.windowOrder(other)

    switch relative {
        case nullHandle:
            return true

        case hwndTop:
            return order > p.windowOrder(h)

        case hwndBottom:
            return order < p.windowOrder(h)
    }

    if flags & psfClipUpwards != 0 {
        return order > p.windowOrder(relative)
    }

    if flags & psfClipDownwards != 0 {
        return order < p.windowOrder(relative)
    }

    return flags & psfClipSiblings != 0
}

// windowMask calculates the visible device region without allocating a
// guest HRGN. A nil result means full coverage. An empty, non-nil result
// means that no pel may be changed. Invalid flags or excessive complexity
// fail the request before the caller can acquire a partially clipped PS.
func (p *Presentation) windowMask(h, relative, flags int) ([]image.Rectangle, bool) {
    if flags &^ psfSupported != 0 || flags & psfDirections == psfDirections {
        return nil, false
    }

    bounds := p.clientRect(h)
    parent := p.windowParent(h)
    base := p.origin(h)

    if flags & psfParentClip != 0 && parent != nullHandle && !p.hiddenWindow(h) {
        origin := p.origin(parent)
        bounds = p.visibleExtent(parent).Add(image.Pt(origin[0] - base[0], origin[1] - base[1]))
    }

    if bounds.Empty() {
        return []image.Rectangle{}, true
    }

    var cuts []image.Rectangle

    if flags & (psfClipSiblings | psfDirections | psfClipChildren) != 0 {
        for other, owner := range p.parents {
            child := owner == h && flags & psfClipChildren != 0
            sibling := owner == parent && p.clipSibling(h, other, relative, flags)

            if !child && !sibling || p.destroying[other] ||
                p.values[pair{other, qwlStyle}] & wsVisible == 0 {
                continue
            }

            if r := bounds.Intersect(p.clipWindowRect(other, base)); !r.Empty() {
                if len(cuts) == maxRegionParts {
                    return nil, false
                }

                cuts = append(cuts, r)
            }
        }
    }

    if len(cuts) == 0 && bounds == p.clientRect(h) {
        return nil, true
    }

    parts, ok := subtractRegion([]image.Rectangle{bounds}, cuts)

    if parts == nil && ok {
        parts = []image.Rectangle{}
    }

    return parts, ok
}

// refreshWindowPS calculates a system clip using the current geometry.
// A program can keep a PS while the window grows from its original zero
// size or a sibling moves, without resetting any application attributes.
func (p *Presentation) refreshWindowPS(ps *windowPS) bool {
    ps.size = p.sizes[ps.target]
    ps.revision = p.clipRevision

    if ps.screen {
        return true
    }

    if ps.standard {
        ps.flags = p.windowClipFlags(ps.target)
    }

    limit, ok := p.windowMask(ps.target, ps.relative, ps.flags)
    ps.limit = limit

    return ok
}
