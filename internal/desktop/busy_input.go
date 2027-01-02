package desktop

import pm "pmanywhere/runtime"

// inputLimit bounds retained events during long-running jobs. Keep room for
// a burst of text and wheel input without letting a stalled guest accumulate
// an unlimited history of edits. Consecutive motion samples share a slot.
const (
    inputLimit  = 128
    releaseSlot = 1 // A final pointer-up must not strand a queued down event.
)

// busyInput belongs to one presented PM client. A nested dialog can reuse
// a frame handle while replacing its owner or presentation.
type busyInput struct {
    view, owner   *pm.Presentation
    frame, dialog int
    modal         bool // WinProcessDlg can start or finish in an existing resource window.
    events        [][]string
}

// releaseDraft frees the Tcl snapshot of a canceled edit in its original
// interpreter, before replacing an active document or opening a dialog.
func releaseDraft(event []string) {
    switch event[0] {
        case "entryEdit", "field":
            call("pmEditor::cancelInput", event[0], event[1], event[2])
    }
}

// discardInput abandons outstanding work when the input target disappears.
func (s *nativeSession) discardInput() {
    for _, event := range s.input.events {
        releaseDraft(event)
    }

    s.input = busyInput{}
}

// checkInput runs before the old interpreter can be retired. Never replay
// a key, command or release into a different PM client or video surface.
func (s *nativeSession) checkInput() {
    if len(s.input.events) == 0 {
        return
    }

    w := s.window
    m := w.guest

    if m.Stopped() || s.input.view != m.Presentation || s.input.owner != m.DialogOwner() ||
        s.input.frame != m.FrameHandle() || s.input.dialog != m.DialogHandle() ||
        s.input.modal != m.Modal() || m.VideoInput() {
        s.discardInput()
    }
}

// cancelPress recognizes the negative point used on loss of pointer capture.
func cancelPress(event []string) bool {
    return event[0] == "press" && (number(event[1]) < 0 || number(event[2]) < 0)
}

// pendingPress reports whether the corresponding down event is still in
// this queue. A guest that already accepted a press owns its release.
func (q *busyInput) pendingPress(press string) bool {
    for i := len(q.events) - 1; i >= 0; i-- {
        switch event := q.events[i]; event[0] {
            case "press":
                return press == "press" && !cancelPress(event)

            case "beginDrag":
                //toolbar drags can start above the client origin
                return press == "beginDrag"

            case "click", "doubleClick":
                return false

            case "drag":
                if number(event[3]) != 0 {
                    return false
                }
        }
    }

    return false
}

// deferInput retains input in arrival order until the CPU yields to PM.
// Return false for host notifications and releases owned by the runtime.
func (s *nativeSession) deferInput(event []string) bool {
    m := s.window.guest
    q := &s.input

    if m.VideoInput() {
        return false
    }

    var last []string

    if count := len(q.events); count > 0 {
        last = q.events[count - 1]
    }

    same := last != nil && last[0] == event[0]
    replace := false
    release := false

    switch event[0] {
        case "move", "trackButton":
            replace = same

        case "toolPointer":
            replace = same && event[1] == last[1] && event[4] == "move" && last[4] == "move"

        case "press":
            release = cancelPress(event)

            if release && !q.pendingPress("press") {
                return false
            }

        case "click", "doubleClick":
            if !q.pendingPress("press") {
                return false
            }

            release = true

        case "drag":
            if !q.pendingPress("beginDrag") {
                return false
            }

            release = number(event[3]) != 0
            replace = same && !release && number(last[3]) == 0

        case "choiceBar":
            release = event[2] == "release"
            replace = same && event[1] == last[1] && event[2] == "paint" && last[2] == "paint"

        case "editor":
            replace = same && event[2] == last[2] && event[3] == last[3] &&
                (event[3] == "type" || event[3] == "drag")

        case "toolbarPointer":
            release = event[2] == "up"
            replace = same && event[1] == last[1] && event[2] == "move" && last[2] == "move"

        case "toolClick":
            release = true

        case "key", "focusField", "entryEdit", "entryKey", "field", "editDone", "dialogTab",
            "listRow", "listPan", "scroll", "beginDrag", "toolPress", "toolPlace", "toolClose",
            "command", "toolbarButton", "toolbarKey":
            //keep discrete actions distinct, including consecutive wheel steps

        default:
            return false
    }

    if replace {
        q.events[len(q.events) - 1] = event

        return true
    }

    //allow the final release of an already queued press at the capacity limit
    capacity := inputLimit

    if release {
        capacity += releaseSlot
    }

    if len(q.events) >= capacity {
        releaseDraft(event)

        return true
    }

    if len(q.events) == 0 {
        q.view = m.Presentation
        q.owner = m.DialogOwner()
        q.frame = s.window.frameID
        q.dialog = s.window.dialogID
        q.modal = m.Modal()
    }

    q.events = append(q.events, event)

    return true
}

// nextInput releases one event per turn. A peer's pending notification
// wakes an idle PM queue even if Tk has no active timer for its window.
func (s *nativeSession) nextInput() []string {
    if s.terminal != nil {
        return nil
    }

    if s.window.guest.DesktopWakePending() {
        selectInterpreter(s.interp)

        return []string{"workerWake"}
    }

    if len(s.input.events) == 0 || s.window.guest.Busy() {
        return nil
    }

    selectInterpreter(s.interp)
    s.checkInput()

    if len(s.input.events) == 0 {
        return nil
    }

    event := s.input.events[0]
    s.input.events[0] = nil
    s.input.events = s.input.events[1:]

    if len(s.input.events) == 0 {
        s.input = busyInput{}
    }

    return event
}
