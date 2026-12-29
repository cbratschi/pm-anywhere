package pm

// destroyDependents releases the remaining children, including the
// implicit windows of combo boxes and spin buttons. Owned windows may be
// parented to the desktop and can belong to another live presentation.
// Take each snapshot after WM_DESTROY, then recheck each relationship in
// case another callback reparented, disowned or destroyed a window.
func (m *Machine) destroyDependents(hwnd int) {
    for view := range m.messageFrames {
        for _, child := range view.childChain(hwnd) {
            if view.windowParent(child) == hwnd && view.liveWindow(child) {
                m.destroyWindow(child)
            }
        }

        var owned []int

        for h, owner := range view.owners {
            if owner == hwnd && view.liveWindow(h) {
                owned = append(owned, h)
            }
        }

        view.sortWindows(owned)

        for _, h := range owned {
            if view.owners[h] == hwnd && view.liveWindow(h) {
                m.destroyWindow(h)
            }
        }
    }
}

// survivingFocus returns the live document parent of a closing embedded
// frame. The guest can explicitly destroy FID_CLIENT inside WM_DESTROY.
// Unrelated child destruction does not choose a new focus target.
func (p *Presentation) survivingFocus(hwnd int) int {
    for range maxWindowDepth {
        if !p.destroying[hwnd] {
            break
        }

        parent := p.windowParent(hwnd)

        if p.childFrame(hwnd) != nil && p.liveWindow(parent) {
            return parent
        }

        hwnd = parent
    }

    return nullHandle
}

// clearWindowInput releases input references to a destroyed window,
// preserving any focus assignments made by its final callback.
func (p *Presentation) clearWindowInput(hwnd int) {
    if p.focus == hwnd {
        p.focus = p.survivingFocus(hwnd)
    }

    for _, target := range []*int{&p.inputFocus, &p.pendingFocus, &p.popupFocus, &p.activeWindow} {
        if *target == hwnd {
            *target = nullHandle
        }
    }

    if p.buttonOrigin == hwnd || p.buttonTool == hwnd || p.sliderDrag == hwnd {
        p.clearPress()
    }
}

// unlinkWindow removes the child index and geometry of a retired HWND.
// Several open documents or static labels can have the same application-
// supplied ID. Promote the frontmost surviving sibling for WinWindowFromID.
func (p *Presentation) unlinkWindow(hwnd int) {
    for key, child := range p.children {
        if key[0] == hwnd {
            delete(p.children, key)

            continue
        }

        if child == hwnd {
            p.releaseChildID(key, hwnd)
        }
    }

    delete(p.values, pair{hwnd, qwsID})
    p.detachDesktopClient(hwnd)

    if hwnd != p.frameHWND && hwnd != p.clientHWND {
        delete(p.sizes, hwnd)
        delete(p.origins, hwnd)
    }
}
