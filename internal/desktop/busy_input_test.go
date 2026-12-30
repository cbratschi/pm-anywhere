package desktop

import (
    "reflect"
    "testing"

    pm "pmanywhere/runtime"
)

// TestDeferredInputOrder verifies that wheel steps, draft tokens, owner
// commands and gestures keep their positions across CPU slices.
func TestDeferredInputOrder(t *testing.T) {
    m := &pm.Machine{Presentation: &pm.Presentation{}}
    s := &nativeSession{documentWindow: documentWindow{window: &window{guest: m}}}

    events := [][]string{
        {"entryEdit", "520", "4"},
        {"entryEdit", "520", "5"},
        {"choiceBar", "7", "wheel", "1", "0"},
        {"listPan", "520", "8"},
        {"listPan", "520", "-8"},
        {"choiceBar", "7", "wheel", "-1", "0"},
        {"command", "51"},
        {"press", "12", "25", "0"},
        {"trackButton", "14", "29"},
        {"click", "15", "30", "0"},
        {"beginDrag", "25", "40", "0"},
        {"drag", "31", "40", "0"},
        {"drag", "31", "40", "1"},
    }

    for _, event := range events {
        if event[0] == "trackButton" || event[0] == "drag" && event[3] == "0" {
            sample := append([]string(nil), event...)
            sample[1] = "10"

            s.deferInput(sample)
        }

        if !s.deferInput(event) {
            t.Fatalf("dropped %v", event)
        }
    }

    if !reflect.DeepEqual(s.input.events, events) {
        t.Fatalf("retained %v, want %v", s.input.events, events)
    }
}

// TestDeferredInputBoundary keeps already-accepted releases and session
// management out of the FIFO. A replacement surface loses the old queue.
func TestDeferredInputBoundary(t *testing.T) {
    m := &pm.Machine{Presentation: &pm.Presentation{}}
    s := &nativeSession{documentWindow: documentWindow{window: &window{guest: m}}}

    for _, event := range [][]string{
        {"resume"},
        {"close"},
        {"click", "7", "8"},
        {"doubleClick", "7", "8"},
        {"press", "-1", "-1"},
        {"drag", "7", "8", "1"},
        {"keyUp", "65", "0", "0"},
        {"releaseKeys"},
        {"videoButton", "0", "7", "8", "0", "up"},
    } {
        if s.deferInput(event) {
            t.Fatalf("held runtime event %v", event)
        }
    }

    for range inputLimit {
        s.deferInput([]string{"key", "65", "0", "0"})
    }

    s.deferInput([]string{"command", "57"})

    if len(s.input.events) != inputLimit {
        t.Fatalf("stalled guest retained %d actions", len(s.input.events))
    }

    m.Presentation = &pm.Presentation{}

    s.checkInput()

    if len(s.input.events) != 0 {
        t.Fatal("stale actions survived a change of PM presentation")
    }
}

// TestDeferredGestureCapacity preserves the release of a pending drag even
// when intervening keys fill the queue. Another release belongs to PM.
func TestDeferredGestureCapacity(t *testing.T) {
    m := &pm.Machine{Presentation: &pm.Presentation{}}
    s := &nativeSession{documentWindow: documentWindow{window: &window{guest: m}}}
    release := []string{"drag", "25", "-3", "1"}

    s.deferInput([]string{"beginDrag", "25", "-4", "0"})

    for range inputLimit {
        s.deferInput([]string{"key", "65", "0", "0"})
    }

    if !s.deferInput(release) || s.deferInput(release) ||
        len(s.input.events) != inputLimit + releaseSlot {
        t.Fatalf("incorrect release handling at capacity, kept %d events", len(s.input.events))
    }

    //WinProcessDlg can end without changing the client handle
    s.input.modal = true

    s.checkInput()

    if len(s.input.events) != 0 {
        t.Fatal("a queued drag escaped its dialog")
    }
}
