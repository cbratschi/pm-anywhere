package pm

import "testing"

// TestStripQueuedRelease exercises the real OS/2 queue API and class
// procedure behind an interrupted contact at the same physical location.
func TestStripQueuedRelease(t *testing.T) {
    const (
        qmsgBuffer = rasterPage
        sample     = cutCenter - cutLeft
    )

    m, back, front := overlappingToolbar(t, bsPushButton)
    dispatch := func(phase string, id int) {
        t.Helper()

        if err := m.ToolbarPointer(front, phase, sample, cutMiddle); err != nil {
            t.Fatal(err)
        }

        if m.nextMessage(params{pmAnchor, qmsgBuffer, front, id, id, pmRemove}, false) != pmTrue {
            t.Fatal("lost physical edge", phase, queuedEvents(m.queue))
        }

        m.winDispatchMsg(params{pmAnchor, qmsgBuffer})
    }

    dispatch("down", wmButton1Down)

    if m.pressed != front || m.buttonOrigin != front {
        t.Fatal("failed to acquire")
    }

    m.winSetWindowPos(params{back, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

    if m.pressed != nullHandle || m.buttonOrigin != front {
        t.Fatal("lost capture to the sibling")
    }

    dispatch("up", wmButton1Up)

    if m.trackingButton || m.pressed != nullHandle || m.buttonOrigin != nullHandle {
        t.Fatal("stuck capture")
    }

    for _, queued := range m.queue {
        if queued.event[1] == command {
            t.Fatal("covered release generated a command")
        }
    }
}

// TestStripStaticHit checks that a visually transparent static which
// participates in WM_HITTEST can block a covered button. The stock frame
// passes the same sample to the underlying child.
func TestStripStaticHit(t *testing.T) {
    const (
        captionID  = 0x5632
        qmsgBuffer = rasterPage
    )

    m, back, front := overlappingToolbar(t, bsPushButton)
    holder := m.parents[back]

    m.showWindow(front, false)

    overlay := m.winCreateWindow(params{
        holder, systemClassPrefix | wcStatic, nullPointer, wsVisible | ssText,
        cutLeft, stripStart, cutWidth, clipButtonHeight, holder, hwndTop, captionID,
    })

    for _, kind := range []int{ssText, ssGroupBox} {
        m.setWindowStyle(overlay, kind, staticKindMask)

        if err := m.ToolbarPointer(back, "down", cutCenter, cutMiddle); err != nil {
            t.Fatal(err)
        }

        result := m.nextMessage(params{pmAnchor, qmsgBuffer, back, wmButton1Down, wmButton1Down, pmRemove}, false)

        if (result == pmTrue) != (kind == ssGroupBox) {
            t.Fatal("different WM_HITTEST selection", kind, result, queuedEvents(m.queue))
        }
    }
}
