package pm

import "sort"

// modalDialog holds a suspended dialog's return value and input routing.
type modalDialog struct {
    owner      *Presentation    // Original frame state while WinProcessDlg reuses its presentation.
    picture    *Drawing         // Cached composite of the visible child bitmaps.
    pictures   map[int]*Drawing // One retained surface per guest control.
    done       bool
    result     int
    frame      int         // Program-built WC_FRAME, if any.
    layout     bool        // WM_UPDATEFRAME requested a fresh client and frame control layout.
    modeless   bool        // The main message loop owns this secondary frame.
    font       *fontPicker // Supplies the selected face and preview decorations.
    files      *filePicker // Active virtual file selector, including explicit host imports.
    system     func(event) // Message procedure for a runtime-supplied standard dialog.
    scrollable bool        // This system dialog accepts WM_VSCROLL directly.
    handlesTab bool        // Its client uses WM_CHAR for navigation within the content.
}

// ScrollableDialog reports whether a reader or active dialog accepts wheel input.
func (p *Presentation) ScrollableDialog() bool {
    return p.viewer != nil || p.modal != nil && p.modal.scrollable
}

// HostFrame identifies the frame that owns the active modal dialog.
func (p *Presentation) HostFrame() int {
    for (p.workerFrame || p.modal != nil && p.modal.frame == 0) && p.previous != nil {
        p = p.previous
    }

    return p.frameHWND
}

// ModalOwner returns the read-only owner of a suspended dialog, including
// frames that run WinProcessDlg in their existing presentation.
func (p *Presentation) ModalOwner() *Presentation {
    if p.modal == nil {
        return nil
    }

    if p.modal.frame != 0 {
        return p.modal.owner
    }

    return p.previous
}

// DialogOwner also includes modeless resource windows for single-window
// hosts. Multi-window adapters can continue to activate them independently.
func (p *Presentation) DialogOwner() *Presentation {
    if p.modal == nil && p.FixedDialog() {
        return p.previous
    }

    return p.ModalOwner()
}

// ModalDepth counts suspended owners, including program-built secondary
// frames that share the current host window. Hosts use it to restore each
// dialog's bounds and snapshots independently of the task handle.
func (p *Presentation) ModalDepth() int {
    depth := 0

    for p != nil && p.modal != nil {
        depth++

        p = p.ModalOwner()
    }

    return depth
}

// DialogHandle identifies the current fixed-size client. It changes on a
// nested dialog even if the application keeps its original frame handle.
func (p *Presentation) DialogHandle() int {
    if p.modal != nil || p.FixedDialog() {
        return p.clientHWND
    }

    return 0
}

// Modal reports whether the active frame is processing a WinDlgBox call.
func (p *Presentation) Modal() bool {
    return p.modal != nil
}

// dialogBox dispatches input to a modal dialog until WinDismissDlg returns
// control to the guest. The owner stays suspended, including its PM queue.
func (m *Machine) dialogBox(p params) int {
    if m.yieldUI == nil {
        return dialogError
    }

    m.pushFrame()

    d := &modalDialog{result: didCancel}
    m.modal = d
    hwnd := m.loadDialog(p)

    if hwnd == nullHandle {
        m.Presentation = m.previous

        return dialogError
    }

    return m.processDialog(hwnd, d)
}

// processDialog owns its window. It disposes of the entire dialog after
// its PM message loop, then restores the suspended presentation.
func (m *Machine) processDialog(hwnd int, d *modalDialog) int {
    if m.templateWindow {
        d.result = m.processTemplate(hwnd, d)
    } else {
        m.dialogLoop(hwnd, d)
    }

    m.destroyWindow(hwnd)

    m.previous.serial = m.serial
    m.previous.timerSerial = m.timerSerial
    m.previous.dialogs = append(m.previous.dialogs, m.dialogs...)
    m.Presentation = m.previous

    return d.result
}

// dialogLoop runs a nested PM queue until dismissal, destruction or shutdown.
func (m *Machine) dialogLoop(hwnd int, d *modalDialog) int {
    reveal := m.templateWindow && hwnd == m.clientHWND && m.hiddenWindow(hwnd)

    for !d.done && !m.destroying[hwnd] {
        //a newly imported file can trigger guest directory and filter callbacks
        if d.files != nil && d.files.imported != "" {
            d.files.selectImport()

            continue
        }

        if len(m.queue) == 0 && !d.layout && m.selectTimer(messageFilter{}) {
            msg := m.readTimer(true)

            m.send(msg[0], msg[1], msg[2], msg[3])

            continue
        }

        if len(m.queue) == 0 {
            //a posted dismissal can complete before the first visible frame
            if reveal {
                reveal = false

                m.showWindow(hwnd, true)

                continue
            }

            if d.layout {
                m.formatDialogFrame(d)

                continue
            }

            if m.workerTIB == nullPointer && len(m.workers) > 0 && !m.frameTurnDone() {
                //a resource dialog can start workers during WM_INITDLG just
                //as a program-built frame can start a new directory scan
                if m.pump.driving {
                    m.pump.work = activeFrame
                }

                m.runFrameWorker()

                continue
            }

            if d.frame != 0 {
                //a command in a modeless frame can show another WC_FRAME
                //before control returns to the application's main message loop
                if d.modeless && len(m.workers) == 0 {
                    if child := m.secondaryFrame(); child != nullHandle {
                        m.processFrame(child, true)

                        continue
                    }
                }

                m.positionDialogItems(hwnd)
            }

            m.prepareContainers()
            m.prepareSliders()
            m.prepareOwnerLists()

            if m.pump.work == activeFrame {
                if len(m.workers) > 0 {
                    m.pump.work = waitingFrame
                } else {
                    m.pump.work = noFrameWork
                }
            }

            if !m.yieldUI(nil) {
                panic(exited{})
            }

            continue
        }

        msg := m.retrieveMessage(true)

        if msg[1] == quit {
            if m.templateWindow {
                m.dismissTemplate(hwnd, didCancel)

                if m.previous != nil {
                    m.previous.post(msg)
                } else {
                    m.post(msg)
                }
            }

            break
        }

        if d.system != nil && msg[0] == hwnd {
            d.system(msg)

            continue
        }

        m.send(msg[0], msg[1], msg[2], msg[3])
    }

    return d.result
}

// secondaryFrame locates the top visible desktop frame at a message wait.
// A nested loop can surface a window owned by its active frame or a child,
// but must never suspend the frame in favor of one of its own ancestors.
// Hosts currently expose one palette. Choose it once in desktop stacking
// order, so a sibling cannot replace it between unrelated PM messages.
func (m *Machine) secondaryFrame() int {
    var top, tool int

    for hwnd, class := range m.systemClasses {
        if class != wcFrame || hwnd == m.frameHWND ||
            m.parents[hwnd] != hwndDesktop || m.destroying[hwnd] ||
            m.values[pair{hwnd, qwlStyle}] & wsVisible == 0 ||
            m.children[pair{hwnd, fidClient}] == nullHandle ||
            m.sizes[hwnd][0] <= 0 || m.sizes[hwnd][1] <= 0 {
            continue
        }

        if m.modal != nil {
            owner := m.owners[hwnd]

            if owner != m.modal.frame && !m.isDescendant(owner, m.modal.frame) ||
                m.activeFrameAncestor(hwnd) {
                continue
            }
        }

        if m.toolFrame(hwnd) {
            if tool == nullHandle || m.windowOrder(hwnd) > m.windowOrder(tool) {
                tool = hwnd
            }

            continue
        }

        if m.titles[hwnd] != "" && (top == nullHandle || m.windowOrder(hwnd) > m.windowOrder(top)) {
            top = hwnd
        }
    }

    if tool != m.floating && !m.Modal() {
        m.floating = tool

        if tool != nullHandle {
            for _, item := range m.frameItems(tool) {
                if m.paintsSurface(item) || m.userButton(item.Handle) {
                    m.send(item.Handle, paint, unusedParam, unusedParam)
                }
            }
        }
    }

    return top
}

// activeFrameAncestor rejects cyclic owner chains and limits nested dispatch
// to the same depth as a PM window hierarchy.
func (p *Presentation) activeFrameAncestor(hwnd int) bool {
    for range maxWindowDepth {
        if p == nil || p.modal == nil {
            return false
        }

        if p.modal.frame == hwnd {
            return true
        }

        p = p.ModalOwner()
    }

    return true
}

// positionDialogItems maps each live child into client coordinates. A PM
// control can move or resize an ancestor during painting or a list change.
// Keep input, text and bitmap coordinates relative to the same frame.
func (m *Machine) positionDialogItems(frame int) {
    m.locateItems(frame, m.dialogItems)
}

// frameItems returns the visible descendants in creation order. WinWindowFromID
// indexes a single child per ID, while several labels can share an ID.
// Keep the other labels by their handles in modal and modeless frames.
func (m *Machine) frameItems(hwnd int) []dialogItem {
    ids := make(map[int]int, len(m.children))

    for key, handle := range m.children {
        ids[handle] = key[1]
    }

    for handle, c := range m.controls {
        ids[handle] = c.ID
    }

    var items []dialogItem

    for handle, id := range ids {
        class, style := m.systemClasses[handle], m.values[pair{handle, qwlStyle}]

        if m.destroying[handle] || style & wsVisible == 0 || !m.isDescendant(handle, hwnd) ||
            class == registeredClass && m.procs[handle] == nullPointer {
            continue
        }

        //the combo paints its own entry and list as one compound control
        if m.controlTarget(handle) != handle {
            continue
        }

        items = append(items, dialogItem{
            ID:     id,
            Class:  class,
            Handle: handle,
            Style:  style,
        })
    }

    sort.Slice(items, func(i, j int) bool { return items[i].Handle < items[j].Handle })

    return items
}

// locateItems maps each control to the client origin after guest layout.
func (m *Machine) locateItems(frame int, items []dialogItem) {
    base := m.origin(frame)

    for i := range items {
        item := &items[i]
        pos := m.origin(item.Handle)
        size := m.sizes[item.Handle]

        item.X, item.Y = pos[0] - base[0], pos[1] - base[1]
        item.W, item.H = size[0], size[1]

        //an in-place editor can be hidden without destroying or resizing it
        if style, ok := m.values[pair{item.Handle, qwlStyle}]; ok {
            item.Style = style
        }
    }
}

// standardDialogFrame recognizes a WinCreateStdWindow with a dialog
// border. It has a separate client, unlike a WinLoadDlg template or WC_FRAME
// created directly with WinCreateWindow.
func (p *Presentation) standardDialogFrame() bool {
    return !p.manualFrame && !p.workerFrame &&
        p.frameFlags & fcfDlgBorder != 0
}

// processStandardDialog runs WinProcessDlg on the frame while controls send
// WM_COMMAND to their client. The caller destroys the frame after dismissal.
func (m *Machine) processStandardDialog() int {
    m.positionDialogItems(m.clientHWND)

    dialog := &modalDialog{result: didCancel}
    m.modal = dialog

    result := m.dialogLoop(m.frameHWND, dialog)

    m.modal = nil

    return result
}

// formatDialogFrame applies the frame subclass's SWPs to live children.
// A menu can add or remove a status bar while the owner is suspended.
func (m *Machine) formatDialogFrame(d *modalDialog) {
    d.layout = false

    if m.children[pair{d.frame, fidClient}] == nullHandle {
        return
    }

    count := m.framePositions(d.frame)

    if count == 0 {
        return
    }

    records := m.read(frameSWP, swpBytes * count)

    for i := range count {
        request := swpRequest(records[i * swpBytes:])
        child := request[0]

        if m.parents[child] == d.frame && !m.destroying[child] &&
            request[4] <= maxSurfaceAxis && request[5] <= maxSurfaceAxis {
            m.setWindowPosition(request)
        }
    }

    m.dialogItems = m.frameItems(d.frame)

    m.positionDialogItems(d.frame)
}

// paintsSurface reports whether a guest procedure paints this child directly.
// Subclassed background rectangles can frame a pane or draw a splitter.
func (p *Presentation) paintsSurface(item dialogItem) bool {
    return item.Class == registeredClass ||
        item.Class == wcStatic && p.procs[item.Handle] != nullPointer &&
            (item.Style & staticKindMask == ssBkgndRect || len(p.marks[item.Handle]) != 0)
}

// processFrame dispatches a program-built dialog without destroying it.
// The guest owns the frame and its child controls after WinProcessDlg returns.
func (m *Machine) processFrame(hwnd int, modeless bool) int {
    owner, focus := m.clientHWND, m.focus
    buttons := m.Buttons
    items, modal, queue := m.dialogItems, m.modal, m.queue
    snapshot := *m.Presentation
    snapshot.bandSurface = nil
    d := &modalDialog{
        owner:    &snapshot,
        frame:    hwnd,
        modeless: modeless,
        result:   2,
    }

    m.modal, m.clientHWND, m.focus = d, hwnd, hwnd
    m.Menu, m.Buttons, m.Drawing = nil, nil, nil
    m.bandSurface, m.bandTarget = nil, 0
    m.queue = nil
    m.dialogItems = m.frameItems(hwnd)

    m.formatDialogFrame(d)
    m.positionDialogItems(hwnd)

    for _, item := range m.dialogItems {
        if (item.Class == wcEntryField || item.Class == wcMLE) && m.controls[item.Handle] == nil {
            m.controls[item.Handle] = &standardControl{
                dialogItem: item,
                owner:      m.owners[item.Handle],
                selection:  -1,
            }
        }
    }

    //owner-drawn static controls need their initial paint before the first yield
    for _, item := range m.dialogItems {
        if item.W > 0 && item.H > 0 &&
            (m.paintsSurface(item) || m.userButton(item.Handle) ||
                item.Class == wcStatic && m.procs[item.Handle] != nullPointer) {
            m.send(item.Handle, paint, 0, 0)
        }
    }

    m.positionDialogItems(hwnd)
    m.collectBookPages()

    result := m.dialogLoop(hwnd, d)

    //a dismissed preview may still have a worker committing the document
    //only the live dialog can accept input before that worker returns
    m.pump.work = noFrameWork

    m.modal, m.clientHWND, m.focus = modal, owner, focus
    m.Menu, m.Buttons, m.Drawing = snapshot.Menu, buttons, snapshot.Drawing
    m.bandSurface, m.bandTarget = nil, snapshot.bandTarget
    m.queue, m.dialogItems = append(queue, m.queue...), items

    m.syncFrameClient()

    return result
}

// sliderParams writes WNDPARAMS.cbCtlData and copies SLDCDATA if requested.
// It returns PM success or failure for an absent or undersized buffer.
func (m *Machine) sliderParams(h, ptr int) int {
    if ptr == nullPointer {
        return pmFalse
    }

    if m.word(ptr) & wpmCtlData != 0 {
        data := m.word(ptr + wndCtlData)

        if data == nullPointer || m.word(ptr + wndCbCtlData) < sliderDataSize {
            return pmFalse
        }

        m.words(data, sliderDataSize, m.values[pair{h, sliderScale1}], m.values[pair{h, sliderScale2}])
    }

    m.words(ptr + wndCbCtlData, sliderDataSize)

    return pmTrue
}
