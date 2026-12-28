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
    modeless   bool        // The main message loop owns this secondary frame.
    font       *fontPicker // Supplies the selected face and preview decorations.
    files      *filePicker // Active virtual file selector, including explicit host imports.
    system     func(event) // Message procedure for a runtime-supplied standard dialog.
    scrollable bool        // This system dialog accepts WM_VSCROLL directly.
    handlesTab bool        // Its client uses WM_CHAR for navigation within the content.
}

// ScrollableDialog reports whether wheel input belongs to the active dialog.
func (p *Presentation) ScrollableDialog() bool {
    return p.modal != nil && p.modal.scrollable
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
    if m.yieldUI == nil || len(m.Image.Resource(rtDialog, p[4])) < 14 {
        return 0xffff
    }

    m.pushFrame()

    d := &modalDialog{result: 2}
    m.modal = d
    hwnd := m.loadDialog(p)

    return m.processDialog(hwnd, d)
}

// processDialog dispatches input on a loaded dialog until the guest dismisses it.
func (m *Machine) processDialog(hwnd int, d *modalDialog) int {
    m.dialogLoop(hwnd, d)

    m.destroyWindow(hwnd)

    m.previous.serial = m.serial
    m.previous.timerSerial = m.timerSerial
    m.previous.dialogs = append(m.previous.dialogs, m.dialogs...)
    m.Presentation = m.previous

    return d.result
}

// dialogLoop runs a nested PM queue until dismissal, destruction or shutdown.
func (m *Machine) dialogLoop(hwnd int, d *modalDialog) int {
    for !d.done && !m.destroying[hwnd] {
        if len(m.queue) == 0 {
            if d.frame != nullHandle && m.workerTIB == nullPointer &&
                len(m.workers) > 0 && !m.frameTurnDone() {
                //a reused file dialog can request a fresh directory scan
                if m.pump.driving {
                    m.pump.work = activeFrame
                }

                m.runFrameWorker()

                continue
            }

            if d.frame != 0 {
                m.positionDialogItems(hwnd)
            }

            m.prepareContainers()
            m.prepareSliders()

            if d.frame != nullHandle && m.pump.work == activeFrame {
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

        msg := m.frontEvent()
        m.queue = m.queue[1:]

        if msg[1] == quit {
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

// secondaryFrame locates the newest visible desktop frame while the main
// queue is idle. Modeless tools must leave their document interactive even
// if the user reopens a tool after releasing the mouse.
func (m *Machine) secondaryFrame() int {
    var top int

    for hwnd, class := range m.systemClasses {
        if class == wcFrame && hwnd != m.frameHWND && hwnd > top &&
            m.parents[hwnd] == hwndDesktop && !m.destroying[hwnd] &&
            m.titles[hwnd] != "" && m.values[pair{hwnd, qwlStyle}] & wsVisible != 0 &&
            m.children[pair{hwnd, fidClient}] != 0 &&
            m.sizes[hwnd][0] > 0 && m.sizes[hwnd][1] > 0 {
            if hwnd == m.floating {
                continue
            }

            if m.toolFrame(hwnd) {
                m.floating = hwnd

                for _, item := range m.frameItems(hwnd) {
                    if item.Class == wcStatic && item.Style & staticKindMask == ssBkgndRect &&
                        m.procs[item.Handle] != 0 {
                        m.send(item.Handle, paint, 0, 0)
                    }
                }

                continue
            }

            top = hwnd
        }
    }

    return top
}

// positionDialogItems maps each live child into client coordinates. A PM
// control can move or resize an ancestor during painting or a list change.
// Keep input, text and bitmap coordinates relative to the same frame.
func (m *Machine) positionDialogItems(frame int) {
    m.locateItems(frame, m.dialogItems)
}

// frameItems returns the visible descendants in creation order. Both modal
// dialogs and modeless tools use the same guest IDs, classes and styles.
func (m *Machine) frameItems(hwnd int) []dialogItem {
    var items []dialogItem

    for key, handle := range m.children {
        class, style := m.systemClasses[handle], m.values[pair{handle, qwlStyle}]

        if !m.isDescendant(handle, hwnd) || style & wsVisible == 0 ||
            class == 0 && m.procs[handle] == 0 {
            continue
        }

        items = append(items, dialogItem{
            ID:     key[1],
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

// processFrame dispatches a program-built dialog without destroying it.
// The guest owns the frame and its child controls after WinProcessDlg returns.
func (m *Machine) processFrame(hwnd int, modeless bool) int {
    owner, focus := m.clientHWND, m.focus
    menu, buttons := m.Menu, m.Buttons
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

    m.positionDialogItems(hwnd)

    for _, item := range m.dialogItems {
        if item.Class == wcEntryField && m.controls[item.Handle] == nil {
            m.controls[item.Handle] = &standardControl{
                dialogItem: item,
                owner:      m.owners[item.Handle],
                selection:  -1,
            }
        }
    }

    //owner-drawn static controls need their initial paint before the first yield
    for _, item := range m.dialogItems {
        if (item.Class == 0 || item.Class == wcStatic && item.Style & staticKindMask == ssBkgndRect) &&
            item.W > 0 && item.H > 0 &&
            m.procs[item.Handle] != 0 {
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
    m.Menu, m.Buttons, m.Drawing = menu, buttons, snapshot.Drawing
    m.bandSurface, m.bandTarget = nil, snapshot.bandTarget
    m.queue, m.dialogItems = append(queue, m.queue...), items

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
