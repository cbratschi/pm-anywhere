package pm

// activateChildFrame raises the child, preserving focus inside an already
// active frame. The guest receives both WM_ACTIVATE notifications in order.
func (m *Machine) activateChildFrame(frame int) {
    client := m.children[pair{frame, fidClient}]
    old := m.containingFrame(m.focus)

    cover := m.windowCover(frame)

    m.stackWindow(frame, hwndTop)
    m.uncoverWindow(frame, cover)

    if old != frame {
        if old != nullHandle {
            m.post(event{old, wmActivate, pmFalse, frame})
        }

        m.focus = frame

        if client != nullHandle {
            m.focus = client
        }

        m.post(event{frame, wmActivate, pmTrue, old})
    }
}

// clickChildFrame raises a child frame and dispatches its caption controls.
// A click in FID_CLIENT goes directly to the selected child in clickControls.
func (m *Machine) clickChildFrame(item dialogItem, x, y int) {
    frame := item.Handle

    m.activateChildFrame(frame)

    if item.Style & wsMinimized != 0 {
        m.post(event{frame, wmSysCommand, scRestore})

        return
    }

    hit := func(id int) bool {
        h := m.children[pair{frame, id}]
        origin, size := m.origins[h], m.sizes[h]

        return h != nullHandle && x >= origin[0] && x < origin[0] + size[0] &&
            y >= origin[1] && y < origin[1] + size[1]
    }

    if hit(fidSysMenu) {
        handle := m.children[pair{frame, fidSysMenu}]
        items := m.loadedMenus[handle]

        if _, i := findMenuItem(&items, scSysMenu, false); i >= 0 {
            menu := m.submenuHandle(handle, &items[i])
            pos := m.origins[handle]

            m.postMenu(params{frame, frame, menu, pos[0], pos[1] - 1})
        }
    } else if hit(fidMinMax) {
        buttons := m.children[pair{frame, fidMinMax}]
        state := m.childFrame(frame)
        action := scMaximize

        if state.flags & fcfMinButton != 0 && x - m.origins[buttons][0] < systemValue(svCxMinMaxButton) {
            action = scMinimize
        } else if item.Style & wsMaximized != 0 {
            action = scRestore
        }

        m.post(event{frame, wmSysCommand, action})
    }
}

// childFrameMessage handles standard frame requests after a guest subclass
// delegates them. Close goes back through WM_CLOSE for guest confirmation.
func (m *Machine) childFrameMessage(frame, msg, a, b int) int {
    switch msg {
        case wmSetIcon, wmQueryIcon:
            result := m.frameIconMessage(frame, msg, a)

            if msg == wmSetIcon {
                m.refreshChildIcon(frame)
            }

            return result

        case wmSysCommand:
            var action int

            switch a & wordMask {
                case scMove:
                    return m.trackChildFrame(frame, tfMove)

                case scSize:
                    return m.trackChildFrame(frame, tfBottom | tfRight)

                case scRestore:
                    action = swpRestore

                case scMinimize:
                    action = swpMinimize

                case scMaximize:
                    action = swpMaximize

                case scClose:
                    m.post(event{frame, closeMsg})

                    return pmTrue

                default:
                    return m.frameHelp(frame, msg, a, b)
            }

            m.setWindowPosition(params{frame, hwndTop, 0, 0, 0, 0, action | swpZOrder})

            return pmTrue

        case wmTrackFrame:
            return m.trackChildFrame(frame, a)

        case wmQueryTrackInfo:
            return m.childTrackInfo(frame, a, b)

        case closeMsg:
            //a guest FID_CLIENT may cancel the close or wait for its object window
            client := m.children[pair{frame, fidClient}]

            if client != nullHandle && client != frame && m.parents[client] == frame &&
                m.procs[client] != nullPointer && !m.destroying[client] {
                return m.send(client, msg, a, b)
            }

            m.destroyWindow(frame)

            return pmTrue

        case command, hmQueryKeys, updateFrame, queryFrameCtlCount, formatFrame:
            return m.defaultFrame(frame, msg, a, b)
    }

    return unhandledMessage
}
