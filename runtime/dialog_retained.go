package pm

import "slices"

// dismissedWindows keeps the guest's live, hidden templates separate from
// the visible document stack. All presentations of one process share it.
type dismissedWindows struct {
    windows []*Presentation
}

// messageFrames searches the current message chain before hidden dialogs.
// A nested WM_DESTROY may remove another window from the registry. Remove
// and restore operations publish fresh slices so the current walk is stable.
func (p *Presentation) messageFrames(yield func(*Presentation) bool) {
    active := p.messageSource()

    for view := active; view != nil; view = view.previous {
        if !yield(view) {
            return
        }
    }

    if active.dismissed != nil {
        for _, hidden := range active.dismissed.windows {
            if !yield(hidden) {
                return
            }
        }
    }
}

// forget removes a destroyed or reactivated presentation, if registered.
func (list *dismissedWindows) forget(view *Presentation) {
    if list == nil {
        return
    }

    if i := slices.Index(list.windows, view); i >= 0 {
        list.windows = slices.Concat(list.windows[:i], list.windows[i + 1:])
    }
}

// retainDialog returns input to the owner without invalidating the dialog,
// its child handles or their private state. WinDlgBox does its own cleanup.
func (m *Machine) retainDialog() {
    current := m.Presentation

    if !current.templateWindow || current.previous == nil || current.modal != nil ||
        current.sender != nil || !current.liveWindow(current.clientHWND) ||
        !current.hiddenWindow(current.clientHWND) {
        return
    }

    //drain the messages of a hidden, modeless dialog before parking it
    if !m.dismissedDialog(current.clientHWND) && len(current.queue) != 0 {
        return
    }

    m.Presentation = current.previous
    current.previous = nil
    m.serial = current.serial
    m.timerSerial = current.timerSerial
    m.dialogs = append(m.dialogs, current.dialogs...)
    current.dialogs = nil
    m.dismissed.windows = append(m.dismissed.windows, current)
}

// resumeDialog restores the original HWND and any fields the guest edited
// while the dialog was hidden. No template is read or initialized again.
func (m *Machine) resumeDialog(hwnd int) {
    if m.dismissed == nil {
        return
    }

    for _, view := range m.dismissed.windows {
        if view.clientHWND != hwnd || !view.liveWindow(hwnd) {
            continue
        }

        m.dismissed.forget(view)

        view.previous = m.Presentation
        view.serial = m.serial
        view.timerSerial = m.timerSerial
        m.Presentation = view

        return
    }
}
