package pm

import (
    "bytes"
    "fmt"
    "image"
    "sort"
    "strings"
    "time"
    "unicode/utf8"
)

// pmAPI dispatches presentation calls without allocating an argument slice.
// Help Manager calls use private, process-local instances.
// Graphics operations and window layout have separate implementations.
// The first window creation can draw an entire page of new controls.
func (m *Machine) pmAPI(api string, p params) int {
    if strings.HasPrefix(api, "Gpi") || strings.HasPrefix(api, "Dev") {
        return m.graphicsAPI(api, p)
    }

    switch api {
        case "WinAlarm":
            if p[0] != 1 || p[1] < 0 || p[1] >= 13 {
                return 0
            }

            m.alarm = p[1] + 1

            return 1

        case "WinCompareStrings":
            return m.compareStrings(p)

        case "WinLoadMessage":
            return m.loadMessage(p)

        case "WinGetMinPosition", "WinEnablePhysInput", "WinGetPhysKeyState",
            "WinIsWindowShowing", "WinFlashWindow", "WinLockVisRegions",
            "WinWindowFromPoint", "WinBroadcastMsg", "WinPostQueueMsg", "WinQueryPointer":
            return m.windowAPI(api, p)

        case "WinTrackRect":
            return m.trackRectangle(p[0], p[2])

        case "WinSetSysColors":
            return m.setSystemColors(p)

        case "WinAddAtom", "WinFindAtom", "WinDeleteAtom",
            "WinQueryAtomName", "WinQuerySystemAtomTable":
            return m.systemAtom(api, p)

        case "WinEnumDlgItem":
            return m.enumDialogItem(p[0], p[1], p[2])

        case "WinIsWindow":
            h := p[1]

            if h == 0 || m.destroying[h] {
                return 0
            }

            if _, ok := m.loadedMenus[h]; ok ||
                h == 1 ||
                h == m.frameHWND ||
                h == m.clientHWND ||
                m.parents[h] != 0 {
                return 1
            }

            return 0

        case "WinQueryAccelTable":
            return m.messageFrame(p[1]).accels[p[1]]

        case "WinSetAccelTable":
            if p[1] != 0 && m.tables[p[1]] == nil {
                return 0
            }

            view := m.messageFrame(p[2])
            view.accels[p[2]] = p[1]

            if _, local := view.frameTables[p[1]]; local && p[2] == view.frameHWND {
                view.frameTables[p[1]] = true
            }

        case "WinCreateAccelTable":
            return m.createAccelerators(p)

        case "WinDestroyAccelTable":
            return m.destroyAccelerators(p)

        case "WinCopyAccelTable":
            return m.copyAccelerators(p)

        case "WinLoadDlg":
            return m.loadDialog(p)

        case "WinCreateSwitchEntry", "WinRemoveSwitchEntry", "WinQuerySwitchEntry", "WinChangeSwitchEntry",
            "WinQuerySwitchHandle", "WinQuerySwitchList", "WinSwitchToProgram":
            return m.switchAPI(api, p)

        case "WinDdeInitiate", "WinDdeRespond", "WinDdePostMsg":
            return m.ddeAPI(api, p)

        case "WinDismissDlg":
            if p[0] != m.clientHWND || m.modal == nil && len(m.dialogItems) == 0 {
                return 0
            }

            if m.modal != nil {
                m.modal.done = true
                m.modal.result = p[1]
            } else if m.previous != nil {
                m.destroyWindow(p[0])
            } else {
                m.post(event{0, quit})
            }

        case "WinSendDlgItemMsg":
            return m.send(m.children[pair{p[0], p[1]}], p[2], p[3], p[4])

        case "WinQueryDlgItemText":
            h := m.children[pair{p[0], p[1]}]

            if h == 0 || m.destroying[h] || int32(p[2]) <= 0 || p[3] == 0 {
                return 0
            }

            return m.putText(p[3], m.titles[h], p[2])

        case "WinSetDlgItemText":
            h := m.children[pair{p[0], p[1]}]

            if h == 0 {
                return 0
            }

            m.titles[h] = m.text(p[2])

        case "WinProcessDlg":
            //a worker-owned splash screen has no independent host input queue
            if m.workerID != 0 {
                return 0
            }

            if m.manualFrame &&
                m.yieldUI != nil &&
                m.systemClasses[p[0]] == wcFrame &&
                p[0] != m.frameHWND {
                return m.processFrame(p[0], false)
            }

            if m.previous == nil || m.yieldUI == nil || p[0] != m.clientHWND {
                return 0xffff
            }

            m.modal = &modalDialog{result: 2}

            return m.processDialog(p[0], m.modal)

        case "WinDlgBox":
            return m.dialogBox(p)

        case "WinStartApp":
            // A guest cannot start a host process or create a second session.
            return 0

        case "WinDrawText":
            return m.windowText(p)

        case "WinBeginEnumWindows":
            return m.beginEnumeration(p)

        case "WinGetNextWindow":
            handles := m.enumerations[p[0]]

            if len(handles) == 0 {
                return 0
            }

            m.enumerations[p[0]] = handles[1:]

            return handles[0]

        case "WinEndEnumWindows":
            delete(m.enumerations, p[0])

        case "WinQueryPresParam", "WinRemovePresParam", "WinSetPresParam":
            return m.presentationParameter(api, p)

        case "WinRealizePalette":
            //the virtual display is true color and never remaps palette entries
            if p[2] != 0 {
                m.words(p[2], 0)
            }

            return 0

        case "WinQueryCp":
            return 850

        case "WinQueryObjectWindow":
            return 2

        case "WinQueryQueueInfo":
            if p[2] < 20 || p[0] != 17 {
                return 0
            }

            m.words(p[1], 1, 1, 0, 0, 0)

        case "WinQueryTaskSizePos":
            m.writeInitialPosition(p[2], 0, defaultClientWidth, defaultClientHeight)

            return 0

        case "WinGetMaxPosition":
            width := systemValue(svCxScreen)
            height := systemValue(svCyScreen)

            m.writeInitialPosition(p[1], p[0], width, height)

        case "WinCalcFrameRect", "WinCancelShutdown", "WinSetPointerOwner":
            //seamless hosts reserve the chrome outside the guest rectangle

        case "WinIsChild":
            if !m.isDescendant(p[0], p[1]) {
                return 0
            }

        case "WinQuerySysColor":
            return m.systemColor(int(int32(p[1])))

        case "WinSetPointerPos":
            m.pointer = pair{int(int32(p[1])), int(int32(p[2]))}

        case "WinCreatePointerIndirect":
            if len(m.pointers) >= maxWindowPointers || p[1] == 0 {
                return 0
            }

            handle := m.next()
            m.pointers[handle] = m.read(p[1], 28)

            return handle

        case "WinQuerySysPointer":
            return systemPointerBase + p[1]

        case "WinShutdownSystem":
            if p[0] != 16 || p[1] != 17 {
                return 0
            }

            //only the originating virtual PM session can receive this request
            m.post(event{0, quit})

        case "WinLoadFileIcon", "WinFreeFileIcon":
            return m.fileIconAPI(api, p)

        case "WinLoadPointer":
            if m.Image.Resource(rtPointer, p[2]) == nil {
                return 0
            }

            return resourcePointerBase + p[2]

        case "WinDrawPointer":
            return m.drawPointer(p)

        case "WinQueryPointerInfo":
            if m.services.fileIcons[p[0]] != nil {
                m.words(p[1], 1, 0, 0, p[0] + maskPlaneOffset, p[0] + colorPlaneOffset, 0, 0)

                return 1
            }

            if data := m.pointers[p[0]]; data != nil {
                m.write(p[1], data)

                return 1
            }

            raw := m.Image.Resource(rtPointer, p[0] - resourcePointerBase)

            if len(raw) < 26 {
                return 0
            }

            // Pointer plane handles refer to the mask and colour bitmap headers.
            m.words(
                p[1],
                1,
                int(le.Uint16(raw[6:])),
                int(le.Uint16(raw[8:])),
                p[0] + maskPlaneOffset,
                p[0] + colorPlaneOffset,
                0,
                0,
            )

        case "WinQuerySysValue":
            if value, ok := m.services.systemValues[p[1]]; ok {
                return value
            }

            return systemValue(p[1])

        case "WinSetSysValue":
            return m.services.setSystemValue(p)

        case "WinShowPointer":
            m.pointerHidden = p[1] == 0

        case "WinSetPointer":
            m.pointerShape = p[1]

        case "WinDestroyPointer":
            delete(m.pointers, p[0])

            if p[0] == m.pointerShape {
                m.pointerShape = 0
            }

        case "WinQueryDesktopWindow":
            return 1

        case "WinGetScreenPS":
            return 2

        case "WinQueryPointerPos":
            m.words(p[1], m.pointer[0], m.pointer[1])

        case "WinQueryMsgPos":
            origin := m.origins[m.frameHWND]

            m.words(p[1], m.pointer[0] + origin[0], m.pointer[1] + origin[1])

        case "WinSetRectEmpty":
            m.words(p[1], 0, 0, 0, 0)

        case "WinSetCapture":
            m.capture = p[1]

        case "WinQueryCapture":
            return m.capture

        case "WinGetKeyState":
            if p[1] >= vkShift && p[1] <= vkAlt &&
                m.dragModifiers & (kcShift << (p[1] - vkShift)) != 0 {
                return keyPressed
            }

            return 0

        case "WinInvertRect":
            m.invertRect(p[0], p[1])

        case "WinDrawBorder":
            m.drawBorder(p)

        case "WinFillRect":
            if p[1] != 0 {
                coord := func(n int) int { return int(int32(m.word(p[1] + 4 * n))) }
                rect := image.Rect(coord(0), coord(1), coord(2), coord(3))

                // Preserve previous strokes for a complex clipped background.
                if region := m.values[pair{p[0], psClipRegion}]; region != 0 {
                    rect = rect.Intersect(m.regions[region])
                }

                m.paintDevice(p[0], rect, int(int32(p[2])), false)
            }

        case "WinQueryWindow":
            if p[1] == 4 && m.owners[p[0]] != 0 {
                return m.owners[p[0]]
            }

            return m.relativeWindow(p[0], p[1])

        case "WinQueryWindowProcess":
            if p[1] != 0 {
                m.words(p[1], 1)
            }

            if p[2] != 0 {
                m.words(p[2], 1)
            }

        case "WinEnableWindowUpdate", "WinLockWindowUpdate", "WinSetVisibleRegionNotify":
            return 1

        case "WinStartTimer":
            id := p[2]

            if id == 0 {
                id = m.next()
            }

            if m.parents[p[1]] == 1 && p[1] != m.frameHWND ||
                p[1] != 0 && p[1] == m.hotWindow && m.procs[p[1]] != 0 {
                m.timerSerial++

                m.popupTimers[p[1]] = popupTimer{id, max(1, p[3]), m.timerSerial}
            }

            return id

        case "WinStopTimer":
            if m.popupTimers[p[1]].id == p[2] {
                delete(m.popupTimers, p[1])
            }

            return 1

        case "WinLoadAccelTable":
            return m.resourceAccelerator(p[2], false)

        case "WinLoadMenu":
            h := m.loadMenu(m.Image.Resource(rtMenu, p[2]))

            if h != 0 && m.manualFrame {
                m.parents[h] = p[0]
            }

            if h != 0 && m.manualFrame && p[0] == m.frameHWND {
                m.menuHWND = h
                m.Menu = m.loadedMenus[h]
                m.children[pair{p[0], fidMenu}] = h
            }

            return h

        case "WinMapWindowPoints":
            return m.mapPoints(p)

        case "WinPtInRect":
            x, y := int32(m.word(p[2])), int32(m.word(p[2] + 4))

            if x < int32(m.word(p[1])) ||
                y < int32(m.word(p[1] + 4)) ||
                x >= int32(m.word(p[1] + 8)) ||
                y >= int32(m.word(p[1] + 12)) {
                return 0
            }

        case "WinSetParent":
            if p[1] == 2 && m.parents[p[0]] == 1 {
                delete(m.popupTimers, p[0])
                m.clearText(p[0])
            }

            if parent := m.parents[p[0]]; parent != p[1] {
                for key, child := range m.children {
                    if key[0] == parent && child == p[0] {
                        delete(m.children, key)

                        m.children[pair{p[1], key[1]}] = child

                        break
                    }
                }

                m.parents[p[0]] = p[1]
            }

        case "WinFocusChange":
            old := m.popupWindow()
            m.focus = p[1]

            if old != 0 && old != p[1] {
                m.post(event{old, wmFocusChange, p[1], 0})
            }

            if h := m.popupWindow(); h != 0 && h != old {
                m.post(event{h, paint})
            }

        case "WinGetCurrentTime":
            return m.Calls

        case "WinQueryClassName":
            if atom := m.systemClasses[p[0]]; atom != 0 {
                return m.putText(p[2], fmt.Sprintf("#%d", atom), p[1])
            }

            for name, proc := range m.classes {
                if proc == m.procs[p[0]] {
                    return m.putText(p[2], name, p[1])
                }
            }

            return 0

        case "WinGetSysBitmap":
            switch p[1] {
                case sbmpTreePlus:
                    return treePlus

                case sbmpTreeMinus:
                    return treeMinus

                case sbmpComboDown:
                    return comboDown

                case sbmpCheckBoxes:
                    return checkBoxes
            }

            return 0

        case "DrgAllocDragtransfer", "DrgFreeDragtransfer", "DrgAllocDraginfo",
            "DrgFreeDraginfo", "DrgAccessDraginfo", "DrgQueryDragitem",
            "DrgQueryDragitemPtr", "DrgQueryDragitemCount", "DrgSetDragitem",
            "DrgAddStrHandle", "DrgDeleteStrHandle", "DrgDeleteDraginfoStrHandles",
            "DrgQueryStrName", "DrgQueryStrNameLen", "DrgVerifyRMF", "DrgVerifyType",
            "DrgSendTransferMsg", "DrgPostTransferMsg":
            return m.dragAPI(api, p)

        case "WinQueryObject", "WinDestroyObject", "WinSetObjectData",
            "WinMoveObject", "WinCopyObject", "WinOpenObject":
            return m.workplaceAPI(api, p)

        case "DrgQueryDragStatus", "DrgDrag":
            //no external drag source or host drop target in the sandbox
            return 0

        case "DrgReleasePS":
            return 1

        case "WinPopupMenu":
            return m.postMenu(p)

        case "WinQueryClipbrdData", "WinSetClipbrdData", "WinEnumClipbrdFmts",
            "WinOpenClipbrd", "WinCloseClipbrd", "WinEmptyClipbrd",
            "WinQueryClipbrdFmtInfo", "WinQueryClipbrdOwner", "WinSetClipbrdOwner":
            return m.clipboardAPI(api, p)

        case "WinScrollWindow":
            // Repaint from the new logical scroll origin instead of blitting the
            // previous host canvas. Smooth-scroll steps coalesce into one paint.
            m.post(event{p[0], paint})

        case "WinInvalidateRegion", "WinValidateRect":
            return 1

        case "WinMapDlgPoints":
            return p[2]

        case "WinCreateHelpInstance":
            return m.createHelp(p[1])

        case "WinCreateCursor":
            return m.createCaret(p)

        case "WinDestroyCursor", "WinShowCursor":
            if m.caret.window != p[0] {
                return 0
            }

            if api == "WinDestroyCursor" {
                m.caret = cursor{}
            } else {
                m.caret.visible = p[1] != 0
            }

        case "WinSetHook", "WinReleaseHook":
            //only guest-local help hooks can be registered
            if p[1] == 0 || p[2] != hkHelp || p[3] == 0 || p[4] != 0 {
                return 0
            }

            key := pair{p[1], helpHookProc}

            if api == "WinReleaseHook" {
                if m.values[key] != p[3] {
                    return 0
                }

                delete(m.values, key)
            } else {
                m.values[key] = p[3]
            }

            return 1

        case "WinAssociateHelpInstance":
            return m.associateHelp(p[0], p[1])

        case "WinQueryHelpInstance":
            return m.queryHelp(p[0])

        case "WinDestroyHelpInstance":
            return m.destroyHelp(p[0])

        case "WinGetErrorInfo", "WinGetLastError":
            return m.takePMError(api == "WinGetErrorInfo")

        case "WinFreeErrorInfo":
            if !m.pmErrors.blocks[p[0]] || m.memoryAPI("DosFreeMem", p[0], 0, 0) != 0 {
                return 0
            }

            return 1

        case "WinInitialize", "WinQueryAnchorBlock":
            return 16

        case "WinCreateMsgQueue":
            return 17

        case "WinRegisterClass":
            m.classes[m.text(p[1])] = p[2]

        case "WinQueryClassInfo":
            proc := m.classes[m.text(p[1])]

            if proc == 0 {
                return 0
            }

            m.words(p[2], 0, proc, 4)

        case "WinCreateStdWindow", "WinCreateWindow":
            if m.windowAllowance > 0 {
                m.useAllowance(time.Now(), &m.windowAllowance)
            }

            if api == "WinCreateStdWindow" {
                return m.standardWindow(p)
            }

            return m.childWindow(p)

        case "WinEnableWindow":
            m.Disabled[p[0]] = p[1] == 0

        case "WinIsWindowEnabled":
            if m.Disabled[p[0]] {
                return 0
            }

        case "WinWindowFromID":
            return m.controlChild(p[0], p[1])

        case "WinSubclassWindow":
            old := m.procs[p[0]]
            m.procs[p[0]] = p[1]

            if old == 0 {
                for index, name := range m.Image.Imports {
                    if name == "PMWIN.911" {
                        return traps + 2 * (index + 1)
                    }
                }
            }

            return old

        case "WinSetWindowBits":
            if m.pmAPI("WinIsWindow", params{0, p[0]}) == 0 {
                return 0
            }

            key := pair{p[0], p[1]}
            m.values[key] = m.values[key] &^ p[3] | p[2] & p[3]

        case "WinSetWindowULong", "WinSetWindowUShort":
            m.values[pair{p[0], p[1]}] = p[2]

        case "WinQueryWindowPtr", "WinQueryWindowULong", "WinQueryWindowUShort":
            if int32(p[1]) == -3 {
                return m.procs[p[0]]
            }

            if api == "WinQueryWindowUShort" && int32(p[1]) == -1 {
                for k, h := range m.children {
                    if h == p[0] {
                        return k[1] & wordMask
                    }
                }
            }

            return m.values[pair{p[0], p[1]}]

        case "WinSetWindowText":
            p[0] = m.controlTarget(p[0])
            m.titles[p[0]] = m.text(p[1])

            if p[0] == m.children[pair{m.frameHWND, fidTitleBar}] && p[0] != 0 {
                m.titles[m.frameHWND] = m.titles[p[0]]
            }

            if p[0] == m.clientHWND && len(m.dialogItems) > 0 {
                m.titles[m.frameHWND] = m.titles[m.clientHWND]
            }

            for i, b := range m.Buttons {
                if b.Handle == p[0] && b.Resource == 0 {
                    m.Buttons[i].Label = m.titles[p[0]]

                    break
                }
            }

        case "WinQueryWindowText":
            return m.putText(p[2], m.titles[m.controlTarget(p[0])], p[1])

        case "WinQueryWindowTextLength":
            return utf8.RuneCountInString(m.titles[m.controlTarget(p[0])])

        case "WinSetOwner":
            if p[0] == m.clientHWND {
                m.clientOwner = p[1]
            }

        case "WinSetFocus":
            old := m.focus
            m.focus = p[1]

            if p[1] == m.clientHWND && m.procs[m.clientHWND] != 0 && !m.hasCaret {
                m.post(event{m.clientHWND, wmSetFocus, old, 1})
            }

        case "WinSetActiveWindow":
            if p[1] != 0 && m.pmAPI("WinIsWindow", params{0, p[1]}) == 0 {
                return m.pmFailure(pmerrInvalidHWND) // PMERR_INVALID_HWND
            }

            m.activeWindow = p[1]

        case "WinQueryActiveWindow":
            if h := m.activeWindow; h != 0 && !m.destroying[h] {
                return h
            }

            if m.modal != nil && m.modal.frame != 0 {
                return m.modal.frame
            }

            return m.frameHWND

        case "WinQueryFocus":
            return m.focus

        case "WinQueryUpdateRegion":
            size := m.sizes[p[0]]

            delete(m.bands, p[1])

            if size[0] <= 0 || size[1] <= 0 {
                m.regions[p[1]] = image.Rectangle{}

                return 1 // RGN_NULL
            }

            if len(m.regions) >= 1024 {
                return 0
            }

            m.regions[p[1]] = image.Rect(0, 0, size[0], size[1])

            return 2 // RGN_RECT

        case "WinQueryWindowRect", "WinQueryUpdateRect":
            s := m.sizes[p[0]]

            if p[0] == 1 {
                s = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
            }

            m.words(p[1], 0, 0, s[0], s[1])

        case "WinQueryWindowPos":
            view := m.messageFrame(p[0])
            s := view.sizes[p[0]]
            pos := view.origins[p[0]]

            if p[0] == 1 {
                s = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
            } else if p[0] == view.frameHWND {
                s, pos = view.frameBounds()
            }

            m.words(p[1], 0, s[1], s[0], pos[1], pos[0], 0, p[0], 0, 0)

        case "WinShowWindow":
            return m.showWindow(p[0], p[1] != 0)

        case "WinSetMultWindowPos":
            return m.positionWindows(p)

        case "WinSetWindowPos":
            m.setWindowPosition(p)

        case "WinPostMsg":
            m.post(event{p[0], p[1], p[2], p[3]})

        case "WinSendMsg":
            return m.sendWindowMessage(p)

        case "WinGetMsg", "WinPeekMsg":
            return m.nextMessage(api, p)

        case "WinDispatchMsg":
            // QMSG starts with four contiguous ULONGs. Read them in one transfer.
            msg := m.read(p[1], 16)

            return m.send(
                int(le.Uint32(msg)),
                int(le.Uint32(msg[4:])),
                int(le.Uint32(msg[8:])),
                int(le.Uint32(msg[12:])),
            )

        case "WinBeginPaint":
            if !m.beginPaintClip(p[0], p[1]) {
                return 0
            }

            m.clearText(p[0])

            if m.modal != nil && m.modal.pictures[p[0]] != nil {
                delete(m.modal.pictures, p[0])

                m.modal.picture = nil

                if m.bandTarget == p[0] {
                    m.bandSurface = nil
                }
            }

            s := m.sizes[p[0]]

            if p[2] != 0 {
                m.words(p[2], 0, 0, s[0], s[1])
            }

            if p[0] == m.clientHWND && m.bandTarget == 0 {
                m.Drawing = nil
            }

            return p[0]

        case "WinGetClipPS":
            return m.clipWindow(p)

        case "WinGetPS", "DrgGetPS":
            h := max(p[0], 1)

            if active := m.clipSessions[h]; len(active) > 0 {
                if len(active) >= 64 {
                    return 0
                }

                m.clipSessions[h] = append(active, clipSession{})
            }

            return h

        case "WinReleasePS":
            m.releaseClip(p[0])

            //a worker can redraw part of a line after the main thread's last paint
            if m.workerID != 0 && m.hasCaret && p[0] == m.clientHWND {
                m.repaintClient()
            }

        case "WinUpdateWindow":
            for i, msg := range m.queue {
                if msg[0] == p[0] && msg[1] == paint {
                    m.queue = append(m.queue[:i], m.queue[i + 1:]...)

                    m.send(p[0], paint, 0, 0)

                    break
                }
            }

        case "WinInvalidateRect":
            if p[1] != 0 && (int32(m.word(p[1] + 8)) <= int32(m.word(p[1])) ||
                int32(m.word(p[1] + 12)) <= int32(m.word(p[1] + 4))) {
                return 1
            }

            m.post(event{p[0], paint})

        case "WinDestroyWindow":
            m.destroyWindow(p[0])

        case "WinMessageBox":
            check(len(m.dialogs) < 8, "dialog limit")

            m.dialogs = append(m.dialogs, Dialog{m.text(p[3]), m.text(p[2])})

            //the asynchronous host notification cannot authorize a destructive choice
            switch p[5] & 15 {
                case 1, 5:
                    return 2

                case 4:
                    return 7
            }

        case "WinDefFileDlgProc":
            return m.pmAPI("WinDefDlgProc", p)

        case "WinFontDlg":
            return m.fontDialog(p[2])

        case "WinFileDlg":
            // FILEDLG.lReturn is at offset 12 and szFullFile begins at offset 52.
            path := m.pick(m.word(p[2] + 4) & 0x200 != 0) // FDS_SAVEAS_DIALOG

            if path != "" {
                m.words(p[2] + 12, 1)
                m.putText(p[2] + 52, path, 260)
            } else {
                m.words(p[2] + 12, 2)
            }

        case "WinLoadString":
            return m.loadString(p[2], p[3], p[4])

        case "WinDrawBitmap":
            return m.drawBitmap(p)

        case "WinDefWindowProc", "WinDefDlgProc":
            if p[1] == 0x70 {
                m.controlPointer(p[0])

                return 0
            }

            if p[1] == wmHelp {
                return m.contextHelp(p[0], p[2] & wordMask)
            }

            if m.systemClasses[p[0]] == wcMLE &&
                p[1] >= mlmSetTextLimit && p[1] <= mlmQueryImportExport {
                return m.multilineMessage(p[0], p[1], p[2], p[3])
            }

            if m.systemClasses[p[0]] == wcButton {
                switch p[1] {
                    case bmQueryCheck:
                        return m.checks[p[0]]

                    case bmSetCheck:
                        m.checks[p[0]] = p[2] & 3

                        return 1
                }
            }

            if m.systemClasses[p[0]] == wcSlider {
                key := pair{p[0], sliderShaft - (p[2] & 3)}

                switch p[1] {
                    case wmQueryWindowParams:
                        return m.sliderParams(p[0], p[2])

                    case slmAddDetent:
                        return m.next()

                    case slmQuerySliderInfo:
                        return m.values[key]

                    case slmSetSliderInfo:
                        m.values[key] = p[3]

                        return 1

                    case slmSetScaleText:
                        m.sliderLabels[pair{p[0], p[2] & wordMask}] = m.text(p[3])

                        return 1

                    case slmSetTickSize:
                        return 1
                }
            }

            if p[1] == paint && m.userButton(p[0]) {
                return m.paintUserButton(p[0])
            }

            if p[0] == m.frameHWND || api == "WinDefDlgProc" && p[0] == m.clientHWND {
                switch p[1] {
                    case wmSetAccelTable:
                        return m.pmAPI("WinSetAccelTable", params{0, p[2], m.frameHWND})

                    case wmQueryAccelTable:
                        return m.accels[m.frameHWND]
                }
            }

            if p[1] == wmSetIcon || p[1] == wmQueryIcon {
                hwnd := p[0]

                if api == "WinDefDlgProc" && hwnd == m.clientHWND {
                    hwnd = m.iconWindow()
                }

                if hwnd == m.frameHWND || hwnd == m.iconWindow() {
                    return m.frameIconMessage(hwnd, p[1], p[2])
                }
            }

            if api == "WinDefDlgProc" && m.modal != nil && p[0] == m.clientHWND {
                if p[1] == closeMsg {
                    return m.send(p[0], command, 2, 1)
                }

                if p[1] == command && (p[2] == 1 || p[2] == 2 || p[3] & wordMask == 1) {
                    m.modal.done = true
                    m.modal.result = p[2]

                    return 1
                }
            }

            if p[0] == m.frameHWND {
                return m.defaultFrame(p[1], p[2], p[3])
            }

            if m.modal != nil && m.modal.frame == p[0] &&
                p[1] == wmSysCommand && p[2] & wordMask == scClose {
                m.post(event{p[0], closeMsg})

                return 1
            }

            if api == "WinDefWindowProc" && p[0] == m.clientHWND && p[1] == closeMsg {
                if m.modal != nil && m.modal.frame == p[0] {
                    m.showWindow(p[0], false)

                    return 1
                }

                //the client has completed its close handling and delegated termination
                m.post(event{0, quit})
            }

            return 0

        case "WinIsWindowVisible":
            for h, i := p[0], 0; h != 0 && i < 64; h, i = m.parents[h], i + 1 {
                if m.destroying[h] || h == 2 {
                    return 0
                }

                if h == 1 || h == m.frameHWND {
                    return 1
                }

                if style, ok := m.values[pair{h, qwlStyle}]; ok && style & wsVisible == 0 {
                    return 0
                }
            }

            return 0

        case "WinEndPaint":
            m.endPaintClip(p[0])

        case "WinTerminate", "WinDestroyMsgQueue":

        default:
            panic(fmt.Errorf("unsupported OS/2 API: %s", api))
    }

    return 1
}

// resourceAccelerator loads an RT_ACCELTABLE and records whether the
// frame owns it. WinLoadAccelTable alone leaves ownership with the caller.
func (m *Machine) resourceAccelerator(id int, attached bool) int {
    handle := m.newAccel(m.Image.Resource(rtAccelTable, id))

    if handle != 0 {
        m.frameTables[handle] = attached
    }

    return handle
}

// createAccelerators reads a bounded ACCELTABLE from guest memory.
func (m *Machine) createAccelerators(p params) int {
    if p[1] == 0 {
        return 0
    }

    n := m.word(p[1]) & wordMask

    if n > 4096 {
        return 0
    }

    return m.newAccel(m.read(p[1], 4 + 6 * n))
}

// destroyAccelerators releases a table and its frame bindings.
func (m *Machine) destroyAccelerators(p params) int {
    if m.tables[p[0]] == nil {
        return 0
    }

    delete(m.tables, p[0])

    for view := m.messageSource(); view != nil; view = view.previous {
        delete(view.frameTables, p[0])

        for window, table := range view.accels {
            if table == p[0] {
                delete(view.accels, window)
            }
        }
    }

    return 1
}

// copyAccelerators reports the required size or copies a packed accelerator table.
func (m *Machine) copyAccelerators(p params) int {
    b := m.tables[p[0]]

    if p[1] == 0 {
        return len(b)
    }

    n := min(len(b), p[2])

    if n > 0 {
        m.write(p[1], b[:n])
    }

    return n
}

// beginEnumeration takes a stable snapshot of the current child windows.
func (m *Machine) beginEnumeration(p params) int {
    if m.enumerations == nil {
        m.enumerations = make(map[int][]int)
    }

    id := m.next()

    var handles []int

    if p[0] == 1 && m.procs[m.clientHWND] != 0 {
        handles = append(handles, m.frameHWND)
    }

    for key, child := range m.children {
        if key[0] == p[0] && !m.destroying[child] {
            handles = append(handles, child)
        }
    }

    sort.Ints(handles)

    m.enumerations[id] = handles

    return id
}

// mapPoints converts an array of points between two PM windows.
func (m *Machine) mapPoints(p params) int {
    a, b := m.origin(p[0]), m.origin(p[1])
    dx, dy := a[0] - b[0], a[1] - b[1]

    check(p[3] <= 4096, "oversized point array")

    for i := range p[3] {
        at := p[2] + i * 8

        m.words(at, m.word(at) + dx, m.word(at + 4) + dy)
    }

    return 1
}

// createCaret updates a text insertion cursor owned by the given window.
func (m *Machine) createCaret(p params) int {
    if p[0] == m.clientHWND {
        m.hasCaret = true
    }

    if p[5] & 0x8000 == 0 {
        m.caret = cursor{window: p[0], width: p[3], height: p[4], style: p[5]}
    }

    if m.caret.window != p[0] {
        return 0
    }

    m.caret.x, m.caret.y = int(int32(p[1])), int(int32(p[2]))

    return 1
}

// pushFrame isolates window procedures and drawing state while keeping the
// guest's registered classes, resources and handle sequence process-wide.
func (m *Machine) pushFrame() {
    old := m.Presentation
    m.Presentation = newPresentation()
    m.previous = old
    m.warp3 = old.warp3
    m.ecs = old.ecs
    m.classes = old.classes
    m.serial = old.serial
    m.bitmaps = old.bitmaps
    m.bitmapDepths = old.bitmapDepths
    m.tables = old.tables
    m.timerSerial = old.timerSerial
    m.frameHWND, m.clientHWND, m.menuHWND = m.next(), m.next(), m.next()
    m.focus = m.clientHWND
    m.sizes = map[int]pair{
        m.frameHWND:  old.sizes[old.frameHWND],
        m.clientHWND: old.sizes[old.clientHWND],
    }
}

// writeInitialPosition fills the guest SWP for a task or maximized frame at
// the screen origin. PM stores height before width in this structure.
func (m *Machine) writeInitialPosition(address, handle, width, height int) {
    m.words(address, swpMove | swpSize, height, width, 0, 0, hwndTop, handle, 0, 0)
}

// standardWindow binds the registered client procedure, loads its menu and
// delivers WM_CREATE before the initial size and paint events. It inherits
// the nearest document frame's dimensions across temporary dialogs.
func (m *Machine) standardWindow(p params) int {
    className, caption, resourceID, clientOut := p[3], p[4], p[7], p[8]

    if m.previous != nil && m.destroying[m.frameHWND] {
        m.previous.serial = m.serial
        m.previous.timerSerial = m.timerSerial
        m.Presentation = m.previous
    }

    //a worker's startup dialog may still cover the application's first frame
    base := m.Presentation

    for base.FixedDialog() && base.previous != nil {
        base = base.previous
    }

    bounds := base.sizes[base.frameHWND]

    if m.procs[m.clientHWND] != 0 {
        m.pushFrame()

        m.workerFrame = m.workerID != 0
        m.sizes[m.frameHWND] = bounds
        m.sizes[m.clientHWND] = base.sizes[base.clientHWND]
    }

    m.parents = map[int]int{
        m.frameHWND:  hwndDesktop,
        m.clientHWND: m.frameHWND,
        m.menuHWND:   m.frameHWND,
    }
    m.ResourceID = resourceID

    if p[2] != 0 {
        m.frameFlags = m.word(p[2])
    }

    //FCF_VERTSCROLL installs the standard vertical frame control
    if p[2] != 0 && m.frameFlags & fcfVertScroll != 0 {
        handle := m.next()
        m.children[pair{m.frameHWND, fidVertScroll}] = handle
        m.systemClasses[handle] = wcScrollbar
        m.owners[handle] = m.frameHWND
        m.parents[handle] = m.frameHWND
        m.scrollbars[handle] = scrollbar{}
    }

    if p[2] != 0 && m.frameFlags & fcfAccelTable != 0 {
        m.accels[m.frameHWND] = m.resourceAccelerator(resourceID, true)
    }

    m.titles[m.frameHWND] = m.text(caption)
    m.procs[m.clientHWND] = m.classes[m.text(className)]

    check(m.procs[m.clientHWND] != 0, "unknown PM client class")

    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND

    if res := m.Image.Resource(rtMenu, resourceID); res != nil {
        m.Menu = parseMenu(&reader{res, 0}, 0)
        m.children[pair{m.frameHWND, fidMenu}] = m.menuHWND
    }

    m.words(clientOut, m.clientHWND)
    m.send(m.clientHWND, create, 0, 0)
    m.resize(bounds[0], bounds[1])

    return m.frameHWND
}

// childWindow creates a PM control or a registered child window. PMApp's
// bitmap buttons encode their command ID as the control ID minus 0x2000.
func (m *Machine) childWindow(p params) int {
    const (
        buttonCommandOffset = 0x2000 // Added to command IDs by PMApp.
        frameDataSize       = 10     // Size of the packed FRAMECDATA in bytes.
        sliderDataSize      = 12     // The two scales must fit in SLDCDATA.
        valueSetDataSize    = 8      // Header followed by the grid dimensions.
    )

    parent, class, caption := p[0], p[1], p[2]
    left, width, height, id := p[4], p[6], p[7], p[10]
    handle := m.next()
    classID := 0

    if class >= systemClassPrefix {
        classID = class & wordMask
    }

    if m.parents == nil {
        m.parents = make(map[int]int)
    }

    m.parents[handle] = parent
    m.children[pair{parent, id}] = handle
    m.sizes[handle] = pair{width, height}
    m.origins[handle] = pair{int(int32(left)), int(int32(p[5]))}
    title := m.text(caption)
    m.titles[handle] = title

    if classID == wcFrame && parent == hwndDesktop &&
        !m.manualFrame && m.procs[m.clientHWND] == 0 {
        m.attachFrame(handle, p[11])
    } else if m.manualFrame && classID == wcFrame &&
        p[11] != 0 && m.word(p[11]) & wordMask >= frameDataSize {
        m.createFrameControls(handle, m.word(p[11] + 2))
    }

    if m.manualFrame {
        m.owners[handle] = p[8]
        m.values[pair{handle, qwlStyle}] = p[3]

        if classID == wcSlider && p[11] != 0 && m.word(p[11]) >= sliderDataSize {
            m.values[pair{handle, sliderScale1}] = m.word(p[11] + 4)
            m.values[pair{handle, sliderScale2}] = m.word(p[11] + 8)
        }

        if class >= systemClassPrefix {
            m.systemClasses[handle] = classID
        }

        if classID == wcSpinButton {
            if m.spins == nil {
                m.spins = make(map[int]*spinControl)
            }

            m.spins[handle] = &spinControl{}

            //the spin button owns an entry field with ID 1
            entry := m.next()

            m.children[pair{handle, 1}] = entry
            m.parents[entry] = handle
            m.owners[entry] = handle
            m.systemClasses[entry] = wcEntryField
            m.controls[entry] = &standardControl{
                owner:     handle,
                selection: -1,
                dialogItem: dialogItem{
                    Handle: entry,
                    ID:     1,
                    Class:  wcEntryField,
                },
            }
        }

        if classID == wcNotebook {
            if m.books == nil {
                m.books = make(map[int]*notebook)
            }

            m.books[handle] = &notebook{handle: handle, id: id}
        }

        if parent == m.frameHWND && id == fidClient {
            m.clientHWND = handle
            m.focus = handle
            m.sizes[handle] = m.sizes[parent]
        }
    }

    field := isFieldClass(classID)
    paneControl := field || classID == wcButton || classID == wcStatic || classID == wcValueSet

    if paneControl && m.inFilePane(parent) || m.manualFrame && field {
        owner := p[8]

        if owner == 0 {
            owner = parent
        }

        m.controls[handle] = &standardControl{
            owner:     owner,
            selection: -1,
            dialogItem: dialogItem{
                ID:     id,
                Handle: handle,
                Class:  classID,
                Style:  p[3],
            },
        }

        if classID == wcValueSet && p[11] != 0 && m.word(p[11]) & wordMask >= valueSetDataSize {
            m.controls[handle].initCells(m.word(p[11] + 4))
        }

        m.Disabled[handle] = p[3] & wsDisabled != 0

        return handle
    }

    if classID == wcScrollbar {
        m.scrollbars[handle] = scrollbar{}
    }

    if classID == wcButton {
        var rid int

        _, bitmapErr := fmt.Sscanf(title, "#%d", &rid)

        // PMApp also puts ordinary WC_BUTTON text controls in the toolbar.
        // Keep their PM IDs, positions and original captions.
        if bitmapErr == nil ||
            parent == m.children[pair{m.frameHWND, toolbarID}] && parent != 0 && title != "" {
            label := ""

            if bitmapErr != nil {
                label = title
            }

            check(len(m.Buttons) < maxFrameButtons, "toolbar limit")

            commandID := id

            if id >= buttonCommandOffset {
                commandID -= buttonCommandOffset
            }

            if len(m.Buttons) > 0 && left == 0 {
                left = m.Buttons[len(m.Buttons) - 1].X + max(width, 24)
            }

            // PM coordinates are signed. Keep unreasonable guest geometry out of
            // native window managers, including unsigned "default size" sentinels.
            // Some toolbars park controls below the window until WinSetWindowPos.
            bottom := max(0, int(int32(p[5])))

            if left < 0 ||
                left > maxSurfaceAxis ||
                bottom > maxButtonBottom ||
                width < 1 ||
                width > maxButtonWidth ||
                height < 1 ||
                height > maxButtonHeight {
                return handle
            }

            m.Buttons = append(m.Buttons, Button{
                OwnerDraw: p[3] & buttonKindMask == bsUserButton,
                Handle:    handle,
                Resource:  rid,
                Label:     label,
                Command:   commandID,
                X:         left,
                Y:         bottom,
                W:         width,
                H:         height,
            })
        }
    } else if class < systemClassPrefix {
        m.procs[handle] = m.classes[m.text(class)]

        m.send(handle, create, p[11], 0)
    }

    return handle
}

// messageSource returns the head of the live frame list, including while
// a synchronous message is being dispatched to an inactive frame.
func (p *Presentation) messageSource() *Presentation {
    if p.sender != nil {
        return p.sender
    }

    return p
}

// messageFrame finds a guest window in a suspended presentation. A nested
// WinSendMsg can also query the original sender while its callback runs.
func (p *Presentation) messageFrame(hwnd int) *Presentation {
    for view := p.messageSource(); view != nil; view = view.previous {
        if hwnd == view.frameHWND || hwnd == view.clientHWND || view.parents[hwnd] != 0 {
            return view
        }
    }

    return p
}

// sendWindowMessage delivers WinSendMsg in the receiving frame's context.
// A modeless dialog can notify an inactive document before it is destroyed.
// Both frames allocate window handles and timers from the same sequences.
func (m *Machine) sendWindowMessage(p params) int {
    active := m.Presentation
    target := active.messageFrame(p[0])

    if target == active || target.destroying[p[0]] {
        return m.sendToOwner(p)
    }

    sender := target.sender
    target.sender = active.messageSource()
    target.serial, target.timerSerial = active.serial, active.timerSerial
    m.Presentation = target

    defer func() {
        active.serial, active.timerSerial = target.serial, target.timerSerial
        target.sender = sender
        m.Presentation = active
    }()

    return m.sendToOwner(p)
}

// nextMessage fills a guest QMSG. WinPeekMsg can inspect without removing
// the event. An empty blocking queue yields to the host without spinning.
func (m *Machine) nextMessage(api string, p params) int {
    qmsg, flags := p[1], p[5]

    //resume only after WM_DESTROY and all nested guest callbacks return
    if api == "WinGetMsg" && m.previous != nil && m.destroying[m.frameHWND] {
        m.previous.serial = m.serial
        m.previous.timerSerial = m.timerSerial
        m.Presentation = m.previous

        m.post(event{m.clientHWND, paint})
    }

    if api == "WinGetMsg" && len(m.queue) == 0 && len(m.workers) == 0 && m.manualFrame &&
        m.modal == nil && m.depth == 0 && m.workerID == 0 && m.yieldUI != nil {
        if hwnd := m.secondaryFrame(); hwnd != 0 {
            m.processFrame(hwnd, true)
        }
    }

    if len(m.queue) == 0 {
        if api == "WinPeekMsg" {
            return 0
        }

        return wait
    }

    msg := m.frontEvent()

    if api == "WinGetMsg" || flags & pmRemove != 0 {
        m.queue = m.queue[1:]
    }

    m.words(qmsg, msg[0], msg[1], msg[2], msg[3], 0, 0, 0, 0)

    if msg[1] == quit {
        return 0
    }

    return 1
}

// releaseWindowBindings removes switch entries after the guest's last
// callback. Resource dialogs expose their client as the guest window, so
// closing that client also retires the synthetic frame and its shortcuts.
func (m *Machine) releaseWindowBindings(hwnd int) {
    closedFrame := hwnd == m.frameHWND || hwnd == m.clientHWND && m.destroying[m.frameHWND]

    for handle, entry := range m.services.switches {
        window := int(le.Uint32(entry))
        belongsToFrame := window == m.frameHWND ||
            window == m.clientHWND ||
            m.parents[window] != 0

        if window == hwnd || closedFrame && belongsToFrame {
            delete(m.services.switches, handle)
        }
    }

    delete(m.accels, hwnd)

    if !closedFrame {
        return
    }

    delete(m.accels, m.frameHWND)
    delete(m.accels, m.clientHWND)

    for table, attached := range m.frameTables {
        if attached {
            m.releaseFrameTable(table)
        }
    }

    clear(m.frameTables)
}

// releaseFrameTable transfers a shared resource to another bound frame.
// Only the last frame using the table drops the process-wide handle.
func (p *Presentation) releaseFrameTable(table int) {
    for view := p.messageSource(); view != nil; view = view.previous {
        if view == p || view.destroying[view.frameHWND] {
            continue
        }

        for _, handle := range view.accels {
            if handle == table {
                view.frameTables[table] = true

                return
            }
        }
    }

    delete(p.tables, table)
}

// destroyWindow notifies the client before its parent. A callback may try to
// destroy the same handle again, so mark it before dispatching WM_DESTROY.
func (m *Machine) destroyWindow(hwnd int) {
    if hwnd == 0 || m.destroying[hwnd] {
        return
    }

    m.destroying[hwnd] = true

    //a modeless desktop dialog saves its state while its guest object is still live
    if hwnd == m.clientHWND && m.FixedDialog() && m.modal == nil &&
        m.previous != nil && m.parents[m.frameHWND] == hwndDesktop {
        m.send(hwnd, wmSaveApplication, 0, 0)
    }

    if c := m.controls[hwnd]; c != nil && c.Class == wcComboBox {
        for _, id := range []int{comboListID, comboEditID} {
            key := pair{hwnd, id}
            child := m.children[key]

            if child != 0 {
                m.destroyWindow(child)
                delete(m.children, key)
                delete(m.parents, child)
                delete(m.sizes, child)
                delete(m.origins, child)
            }
        }
    }

    m.releaseWindowState(hwnd)

    if hwnd == m.clientHWND && len(m.dialogItems) > 0 &&
        (m.modal == nil || m.modal.frame == 0) {
        m.destroying[m.frameHWND] = true
    }

    if hwnd == m.frameHWND {
        m.send(m.clientHWND, destroy, 0, 0)
    }

    m.send(hwnd, destroy, 0, 0)
    m.releaseWindowBindings(hwnd)

    delete(m.entries, hwnd)
    delete(m.values, pair{hwnd, framePointer})

    for i, b := range m.Buttons {
        if b.Handle == hwnd {
            m.Buttons = append(m.Buttons[:i], m.Buttons[i + 1:]...)

            break
        }
    }

    m.clearText(hwnd)
    delete(m.spaces, hwnd)
    delete(m.owners, hwnd)
    delete(m.systemClasses, hwnd)
    delete(m.inks, hwnd)
    delete(m.scrollbars, hwnd)
    delete(m.popupTimers, hwnd)
    delete(m.controls, hwnd)
    delete(m.books, hwnd)
    delete(m.spins, hwnd)

    if view := m.containers[hwnd]; view != nil {
        for address := range view.blocks {
            m.memoryAPI("DosFreeMem", address, 0, 0)
        }

        delete(m.containers, hwnd)
    }

    if m.manualFrame {
        //system menus and notebook context menus can outlive a guest callback
        for menu := range m.loadedMenus {
            if m.parents[menu] == hwnd {
                m.releaseMenu(menu)
            }
        }

        for key, child := range m.children {
            if child == hwnd {
                delete(m.children, key)
            }
        }

        delete(m.pages, hwnd)
    }

    m.releaseMenu(hwnd)
    delete(m.checks, hwnd)

    delete(m.procs, hwnd)

    if hwnd == m.frameHWND && m.previous == nil {
        m.post(event{0, quit})
    }
}

// loadString selects one of sixteen length-prefixed strings after the code page
// field in an RT_STRING resource. The return value excludes the trailing NUL.
func (m *Machine) loadString(id, capacity, destination int) int {
    raw := m.Image.Resource(rtString, id / 16 + 1)

    if raw == nil {
        return 0
    }

    r := reader{raw, 2}

    for range id % 16 {
        r.take(r.u8())
    }

    text := bytes.TrimRight(r.take(r.u8()), "\x00")

    return m.putText(destination, decode(text), capacity)
}

// origin accumulates parent coordinates, bounding guest-created cycles.
func (m *Machine) origin(hwnd int) pair {
    var point pair

    for range 64 {
        if hwnd == 0 || hwnd == 1 {
            return point
        }

        point[0] += m.origins[hwnd][0]
        point[1] += m.origins[hwnd][1]
        hwnd = m.parents[hwnd]
    }

    panic("invalid PM parent chain")
}

// newAccel validates and retains a CP-specific table of six-byte ACCEL entries.
func (p *Presentation) newAccel(b []byte) int {
    if len(b) < 4 {
        return 0
    }

    n := int(le.Uint16(b))

    if n > 4096 || len(b) < 4 + 6 * n {
        return 0
    }

    h := p.next()
    p.tables[h] = bytes.Clone(b[:4 + 6 * n])

    return h
}
