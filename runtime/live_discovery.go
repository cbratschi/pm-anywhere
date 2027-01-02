package pm

import "slices"

// maxDesktopPID keeps guest HWNDs and HSWITCH values positive even in
// signed LONG arguments. Each local handle already fits in a USHORT.
// A remote handle combines the owning process and its local number.
const maxDesktopPID = wordMask >> 1

// desktopHandle preserves the caller's own handles. Other processes have
// independent handle allocators, so their low words alone are ambiguous.
func (m *Machine) desktopHandle(owner *Machine, local int) int {
    if m == owner || local == nullHandle {
        return local
    }

    if owner == nil || owner.desktop == nil || m.desktop != owner.desktop ||
        local < nullHandle || local > wordMask {
        return nullHandle
    }

    return owner.desktopPID << wordBits | local
}

// handleSource resolves an opaque PM handle inside this one desktop. A
// stale tag cannot address a later process or a different boot volume.
func (m *Machine) handleSource(handle int) (*Machine, int) {
    if m.desktop == nil || handle <= wordMask {
        return m, handle
    }

    pid := handle >> wordBits

    for _, peer := range m.desktop.members {
        if peer != m && peer.desktopPID == pid && !peer.Stopped() {
            return peer, handle & wordMask
        }
    }

    return nil, nullHandle
}

// observedWindow resolves read-only PM queries. Message delivery, instance
// memory, callbacks, the host desktop and object windows stay process-local.
func (m *Machine) observedWindow(hwnd int) (*Machine, *Presentation, int) {
    owner, local := m.handleSource(hwnd)

    if owner == m {
        return m, m.messageFrame(hwnd), hwnd
    }

    if owner != nil {
        view := owner.messageFrame(local)

        if view.liveWindow(local) && view.windowParent(local) == hwndDesktop {
            return owner, view, local
        }
    }

    return nil, nil, nullHandle
}

// desktopChildren snapshots desktop windows from front to back. Enumeration
// sees all frames on the common drive, including an unframed desktop client.
func (m *Machine) desktopChildren() []int {
    var result []int

    for _, owner := range slices.Backward(m.desktop.members) {
        if owner.Stopped() {
            continue
        }

        for view := owner.Presentation; view != nil; view = view.previous {
            for _, hwnd := range view.childChain(hwndDesktop) {
                result = append(result, m.desktopHandle(owner, hwnd))
            }
        }
    }

    return result
}

// desktopRelative applies QW_TOP, QW_BOTTOM and sibling queries to the
// same top-level order that WinBeginEnumWindows snapshots.
func (m *Machine) desktopRelative(hwnd, relation int) (int, bool) {
    if hwnd == hwndDesktop {
        if relation != qwTop && relation != qwBottom {
            return nullHandle, false
        }

        windows := m.desktopChildren()

        if len(windows) == 0 {
            return nullHandle, true
        }

        if relation == qwBottom {
            return windows[len(windows) - 1], true
        }

        return windows[0], true
    }

    owner, view, local := m.observedWindow(hwnd)

    if owner == nil {
        return nullHandle, true
    }

    if view.windowParent(local) != hwndDesktop {
        return nullHandle, false
    }

    switch relation {
        case qwParent:
            return hwndDesktop, true

        case qwFrameOwner:
            return m.desktopHandle(owner, view.frameOwner(local)), true

        case qwNext, qwNextTop, qwPrev, qwPrevTop:
            windows := m.desktopChildren()
            pos := slices.Index(windows, hwnd)

            if pos < 0 {
                return nullHandle, true
            }

            if relation == qwNext || relation == qwNextTop {
                pos++
            } else {
                pos--
            }

            if pos >= 0 && pos < len(windows) {
                return windows[pos], true
            }

            return nullHandle, true
    }

    return nullHandle, owner != m
}
