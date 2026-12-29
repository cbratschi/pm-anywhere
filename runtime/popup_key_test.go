package pm

import "testing"

// TestUnfocusedCharacter checks that a focusless key is queued for the
// active frame. Its QMSG keeps the original point and no control target.
func TestUnfocusedCharacter(t *testing.T) {
    m := &Machine{Presentation: newPresentation()}
    other := newPresentation()
    other.frameHWND, other.clientHWND = m.next(), m.next()
    m.previous = other
    m.activeWindow = other.frameHWND
    m.focus = nullHandle
    m.pointer = pair{45, 18}
    msg := event{nullHandle, wmChar, kcChar | singleKey, 'X'}

    m.postCharacter(msg)

    if m.focus != nullHandle || len(m.queue) != 0 || len(other.queue) != 1 ||
        other.queue[0].event != msg || other.queue[0].at != m.pointer {
        t.Fatal("focusless WM_CHAR did not reach the active window's queue")
    }

    m.focus = m.clientHWND
    msg[0] = m.focus

    m.postCharacter(msg)

    if len(other.queue) != 1 || len(m.queue) != 1 || m.queue[0].event != msg {
        t.Fatal("a focused key was diverted from its target")
    }
}
