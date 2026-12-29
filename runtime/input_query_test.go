package pm

import (
    "image"
    "strings"
    "testing"
    "time"
)

// hitTestMachine installs a subclassed client with a single synthetic import.
// Its main thread stays suspended so that queued events are observable.
func hitTestMachine(t *testing.T, handler importHandler) *Machine {
    t.Helper()

    const callback = 0 // Only import in this test image.

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.sizes[m.clientHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}
    m.systemClasses[m.clientHWND] = wcStatic
    m.procs[m.clientHWND] = trapAddress(callback)
    m.imports = []boundImport{{flatExport: &flatExport{name: "TestHit", call: handler}}}

    return m
}

// TestIdleHitTest checks a real guest callback after a previous input turn
// expired. Hit testing must not consume a queued event or a pending focus.
func TestIdleHitTest(t *testing.T) {
    const (
        sampleX = 4 // PM coordinates within the test client.
        sampleY = 9
        hitCode = 0x73 // A private application-defined hit code.
    )

    var calls int

    record := func(m *Machine, p params) int {
        calls++

        if p[0] != m.clientHWND || p[1] != wmHitTest ||
            p[2] != sampleX | sampleY << wordBits || p[3] != unusedParam {
            t.Errorf("unexpected callback %v", p)
        }

        return hitCode
    }

    m := hitTestMachine(t, record)
    m.deadline = time.Time{}
    m.inputFocus = m.clientHWND
    m.pointer = pair{sampleX, sampleY}

    m.post(event{m.clientHWND, paint})

    window, hit, err := m.inputPointer(m.clientHWND, image.Pt(sampleX, sampleY))

    if err != nil || window != m.clientHWND || hit != hitCode || calls != 1 {
        t.Fatalf("received %d callbacks, window %#x and hit %#x: %v", calls, window, hit, err)
    }

    if m.pendingWindow != nil || m.inputFocus != m.clientHWND || len(m.queue) != 1 {
        t.Fatal("a synchronous query dispatched unrelated input")
    }
}

// TestWaitingHitTest services a nested pointer request without resuming the
// interrupted focus callback or replacing its saved guest register context.
func TestWaitingHitTest(t *testing.T) {
    var entered, resumed bool

    record := func(m *Machine, p params) int {
        switch p[1] {
            case wmFocusChange:
                entered = true
                resumed = m.yieldUI(nil)

            case wmHitTest:
                return htNormal
        }

        return unhandledMessage
    }

    m := hitTestMachine(t, record)
    m.canOpenModal = true
    m.focus = nullHandle
    m.inputFocus = m.clientHWND

    if err := m.Run(); err != nil || !entered || resumed {
        t.Fatalf("expected a suspended guest: %v", err)
    }

    m.deadline = time.Time{}
    depth := m.depth
    target, hit, err := m.inputPointer(m.clientHWND, image.Point{})

    if err != nil || target != m.clientHWND || hit != htNormal || resumed || m.depth != depth {
        t.Fatalf("guest wait changed during a query for %#x: %v", target, err)
    }

    if err := m.Run(); err != nil || !resumed || m.resume != nil {
        t.Fatalf("did not resume the original callback: %v", err)
    }
}

// TestHitTestFault checks that the host receives an error for a failing
// WM_HITTEST handler, with no further mouse input posted to that window.
func TestHitTestFault(t *testing.T) {
    const reason = "test hit callback failed"

    fail := func(_ *Machine, _ params) int {
        panic(reason)
    }

    m := hitTestMachine(t, fail)
    size := m.sizes[m.clientHWND]
    m.floating = testPalette(m, m.frameHWND, pair{}, size)
    client := m.children[pair{m.floating, fidClient}]
    m.procs[client] = m.procs[m.clientHWND]

    _, err := m.MoveToolPointer(m.floating, 0, 0, false)

    if err == nil || !strings.Contains(err.Error(), reason) ||
        m.pendingWindow != nil || !m.Stopped() || len(m.queue) != 0 {
        t.Fatalf("unexpected input state after a guest fault: %v", err)
    }
}

// TestTransparentHitBudget checks that a transparent sibling cannot give
// the next callback a fresh execution budget within the same hit test.
func TestTransparentHitBudget(t *testing.T) {
    var cover int

    limit := func(m *Machine, p params) int {
        if p[0] == cover {
            //exhaust this turn before the next sibling is queried
            m.deadline = time.Time{}

            return htTransparent
        }

        return htNormal
    }

    m := hitTestMachine(t, limit)
    parent := m.clientHWND
    size := m.sizes[parent]
    below := routingChild(m, parent, pair{}, size)
    cover = routingChild(m, parent, pair{}, size)

    for _, window := range []int{below, cover} {
        m.systemClasses[window] = wcStatic
        m.procs[window] = m.procs[parent]
    }

    _, _, err := m.inputPointer(parent, image.Point{})

    if err == nil || !strings.Contains(err.Error(), "execution budget exceeded") {
        t.Fatalf("transparent hit renewed a guest deadline: %v", err)
    }
}
