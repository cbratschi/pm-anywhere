package pm

// ownedWindow returns a live owned window with the requested ID. A
// reparented desktop child retains its separate owner. The current window
// order breaks ties when several controls report the same ID.
func (p *Presentation) ownedWindow(owner, id int) int {
    for view := range p.messageFrames {
        found := nullHandle

        for h, current := range view.owners {
            if current != owner || !view.liveWindow(h) || view.windowID(h) != id {
                continue
            }

            if found == nullHandle || view.windowOrder(h) > view.windowOrder(found) {
                found = h
            }
        }

        if found != nullHandle {
            return found
        }
    }

    return nullHandle
}

// controlOwner resolves an implicit parent only when no explicit binding
// exists. WinSetOwner with NULLHANDLE deliberately disowns the control.
func (p *Presentation) controlOwner(h int) int {
    if owner, bound := p.owners[h]; bound {
        return owner
    }

    return p.parents[h]
}

// postControl queues a generated control notification only if the control
// has an owner. WinPostMsg and keyboard queue messages allow a null target
// independently of the notification rules.
func (p *Presentation) postControl(msg event) {
    if msg[0] != nullHandle {
        p.post(msg)
    }
}

// frameOwner implements QW_FRAMEOWNER. Walk up the owner's parent chain
// until it shares the given window's parent. Ownership can cross frames.
// Unrelated or malformed chains have no normalized owner.
func (p *Presentation) frameOwner(hwnd int) int {
    return p.siblingOwner(hwnd, p.windowParent(hwnd), p.owners[hwnd])
}

// siblingOwner normalizes the requested owner of a frame or a new dialog.
// PM walks up to a child of the specified parent, even across presentations.
func (p *Presentation) siblingOwner(hwnd, parent, owner int) int {
    for range maxWindowDepth {
        if owner == nullHandle || owner == hwnd || owner == parent ||
            owner == hwndDesktop || owner == hwndObject {
            break
        }

        view := p.messageFrame(owner)

        if !view.liveWindow(owner) {
            break
        }

        if view.windowParent(owner) == parent {
            return owner
        }

        owner = view.windowParent(owner)
    }

    return nullHandle
}
