package pm

// desktopIcon matches the most recent WM_QUERYICON result for one foreign
// window to the receiving process's own private HPOINTER.
type desktopIcon struct {
    source, local int
}

// desktopFrameIcon resolves WM_QUERYICON against the owning PM frame.
// Transfer the artwork, never a guest memory address or module identifier.
func (m *Machine) desktopFrameIcon(hwnd int) int {
    owner, view, local := m.observedWindow(hwnd)

    if owner == nil || owner == m {
        return nullHandle
    }

    source := owner.queryFrameIcon(view, local)
    cached := m.services.desktopIcons[hwnd]

    if cached.source == source && m.services.fileIcons[cached.local] != nil {
        return cached.local
    }

    delete(m.services.fileIcons, cached.local)
    delete(m.services.desktopIcons, hwnd)

    if source == nullHandle {
        return nullHandle
    }

    var handle int

    switch {
        case owner.services.fileIcons[source] != nil:
            handle = m.keepShellIcon(owner.services.fileIcons[source])

        case view.pointers[source].artwork.pixels != nil:
            handle = m.keepShellIcon(shellIconPixels(view.pointers[source].artwork.pixels))

        case pointerTag(source) == resourcePointerTag:
            if key, ok := view.pointerKey(source); ok {
                handle = m.keepShellIcon(shellIconPixels(owner.Image.colorIcon(key, true)))
            }
    }

    if handle == nullHandle {
        return nullHandle
    }

    if m.services.desktopIcons == nil {
        m.services.desktopIcons = make(map[int]desktopIcon)
    }

    m.services.desktopIcons[hwnd] = desktopIcon{source: source, local: handle}

    return handle
}

// detachDesktopIcons retires the local handle copies held by other
// programs. Already painted icon runs retain their own pixel references.
func (m *Machine) detachDesktopIcons() {
    for _, peer := range m.desktop.members {
        for hwnd, icon := range peer.services.desktopIcons {
            if hwnd >> wordBits == m.desktopPID {
                delete(peer.services.fileIcons, icon.local)
                delete(peer.services.desktopIcons, hwnd)
            }
        }
    }
}
