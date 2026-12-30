package pm

import (
    "slices"
    "testing"
)

// TestFramePointer checks overlapping children with equal IDs in different
// parents. Frame controls may lie above the reported client dimensions.
// The client uses its implicit frame relationship on this path.
func TestFramePointer(t *testing.T) {
    const (
        sharedID = 17 // Local ID reused by both owners.
        hostX    = 36 // Top-left drawing coordinates, eleven pels above the client.
        hostY    = -11
        localX   = 4
        localY   = 7
        size     = 20  // Square children inside the toolbar and the document.
        desktopX = 147 // Expected PM coordinates in the desktop.
        desktopY = 233
    )

    m := newAPIMachine(t)
    frame, client := m.frameHWND, m.clientHWND
    bar, underneath, top, item := m.next(), m.next(), m.next(), m.next()
    m.origins[frame] = pair{111, 83}
    m.sizes[frame] = pair{200, 140}
    m.origins[client] = pair{27, 8}
    m.sizes[client] = pair{173, 132}
    m.parents[bar], m.parents[underneath] = frame, bar
    m.parents[top], m.parents[item] = bar, client
    m.origins[bar], m.sizes[bar] = pair{0, 140}, pair{200, 26}
    m.origins[underneath], m.origins[top] = pair{30, 1}, pair{32, 3}
    m.origins[item] = pair{4, 12}

    for _, h := range []int{top, underneath, item} {
        m.sizes[h] = pair{size, size}
        m.values[pair{h, qwlStyle}] = wsVisible
    }

    m.setWindowID(top, sharedID)
    m.setWindowID(item, sharedID)

    h, point, hit, err := m.framePointer(hostX, hostY)

    if err != nil {
        t.Fatal(err)
    }

    if h != top || hit != htNormal || point != localX | localY << wordBits ||
        m.pointer != (pair{desktopX, desktopY}) {
        t.Fatalf("wrong toolbar hit %d at %#x, desktop %v", h, point, m.pointer)
    }

    m.Disabled[bar] = true

    if h, _, _, err := m.framePointer(hostX, hostY); err != nil || h != nullHandle {
        t.Fatalf("disabled parent leaked a click to %d: %v", h, err)
    }

    m.Disabled[bar] = false
    m.values[pair{top, qwlStyle}] &^= wsVisible

    if h, _, _, err := m.framePointer(hostX, hostY); err != nil || h != underneath {
        t.Fatal("hidden sibling intercepted the click", h, err)
    }

    if origin := m.origin(item); origin != (pair{142, 103}) {
        t.Fatal("missing implicit parent offset", origin)
    }
}

// TestPrimaryGesture distinguishes the original press, first displaced
// sample and final release. Capture can also change between these samples.
func TestPrimaryGesture(t *testing.T) {
    const (
        start = 3 | 7 << wordBits // Original press in PM child coordinates.
        moved = 44 | 33 << wordBits
        end   = 50 | 36 << wordBits
        flags = kcShift << wordBits
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    m.origins[m.frameHWND] = pair{40, 11}
    m.origins[h] = pair{10, 22}
    m.dragModifiers = kcShift
    m.gesture = primaryGesture{target: h, at: pair{53, 40}}
    m.pointer = pair{94, 66}

    m.postGesture(h, moved, htNormal, true, false)

    m.pointer = pair{100, 69}

    m.postGesture(h, end, htNormal, true, false)
    m.postGesture(h, end, htNormal, false, true)

    expected := []event{
        {h, wmButton1MotionStart, start},
        {h, wmMouseMove, moved, flags},
        {h, wmMouseMove, end, flags},
        {h, wmButton1Up, end, flags},
        {h, wmButton1MotionEnd, end},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, expected) || m.queue[0].at != (pair{94, 66}) {
        t.Fatalf("drag got %v, want %v", got, expected)
    }

    m.queue = nil
    m.gesture = primaryGesture{target: h, at: m.pointer}

    m.postGesture(h, end, htNormal, false, true)

    expected = []event{{h, wmButton1Up, end, flags}, {h, wmButton1Click, end, flags}}

    if got := queuedEvents(m.queue); !slices.Equal(got, expected) {
        t.Fatalf("click got %v, want %v", got, expected)
    }

    m.queue = nil

    m.postGesture(m.frameHWND, m.localPointer(m.frameHWND), htNormal, false, true)

    if len(m.queue) != 1 || m.queue[0].event[1] != wmButton1Up {
        t.Fatal("transferred release also clicked the new target", queuedEvents(m.queue))
    }
}
