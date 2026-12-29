package pm

import (
    "image"
    "testing"
)

// TestAlarm coalesces requests until the host consumes a valid desktop
// alarm. Invalid types and windows leave the pending signal unchanged.
func TestAlarm(t *testing.T) {
    m := newAPIMachine(t)

    if m.TakeAlarm() != -1 ||
        callOrdinal(t, m, "PMWIN.701", 1, 0) != 1 ||
        callOrdinal(t, m, "PMWIN.701", 1, 2) != 1 ||
        callOrdinal(t, m, "PMWIN.701", 1, 13) != 0 ||
        callOrdinal(t, m, "PMWIN.701", m.clientHWND, 1) != 0 ||
        m.TakeAlarm() != 2 || m.TakeAlarm() != -1 {
        t.Fatal("incorrect pending desktop alarm")
    }
}

// TestWindowVisibility checks nested hit testing, parent clipping, lock
// lifetime and the virtual minimized-position grid.
func TestWindowVisibility(t *testing.T) {
    const (
        outer = 701
        inner = 702
    )

    m := newAPIMachine(t)
    m.parents[outer], m.parents[inner] = m.clientHWND, outer
    m.origins[outer], m.origins[inner] = pair{5, 6}, pair{3, 4}
    m.sizes[outer], m.sizes[inner] = pair{30, 30}, pair{12, 14}

    m.words(rasterPage, 9, 11)

    if callOrdinal(t, m, "PMWIN.900", m.clientHWND, rasterPage, 0) != outer ||
        callOrdinal(t, m, "PMWIN.900", m.clientHWND, rasterPage, 1) != inner {
        t.Fatal("wrong child under the pointer")
    }

    if callOrdinal(t, m, "PMWIN.782", 1, 1) != 1 {
        t.Fatal("could not lock the visible regions")
    }

    m.origins[inner] = pair{31, 0}

    if callOrdinal(t, m, "PMWIN.774", inner) != 1 ||
        callOrdinal(t, m, "PMWIN.782", 1, 0) != 1 ||
        callOrdinal(t, m, "PMWIN.774", inner) != 0 {
        t.Fatal("locked snapshot or ancestor clipping failed")
    }

    if callOrdinal(t, m, "PMWIN.755", m.frameHWND, rasterPage + 32, rasterPage) != 1 ||
        m.word(rasterPage + 32) != 3 || m.word(rasterPage + 56) != m.frameHWND ||
        m.word(rasterPage + 40) <= 0 || m.word(rasterPage + 36) <= 0 {
        t.Fatal("invalid minimized SWP")
    }
}

// TestWindowInputAndDispatch covers current keyboard, pointer and physical
// input state, as well as queue-only messages and descendant broadcasts.
func TestWindowInputAndDispatch(t *testing.T) {
    m := newAPIMachine(t)
    m.windows.scan = scanCode('A', 0)
    m.windows.keyModifiers = 16

    if callOrdinal(t, m, "PMWIN.758", 1, 30) != 0x8000 ||
        callOrdinal(t, m, "PMWIN.758", 1, 29) != 0x8000 ||
        callOrdinal(t, m, "PMWIN.758", 1, 56) != 0 {
        t.Fatal("incorrect PC keyboard scan state")
    }

    if callOrdinal(t, m, "PMWIN.734", 1, 0) != 1 {
        t.Fatal("could not suspend guest input")
    }

    if err := m.Key('a', 0, 0); err != nil {
        t.Fatal(err)
    }

    if len(m.queue) != 0 || callOrdinal(t, m, "PMWIN.734", 1, 1) != 1 ||
        m.windows.inputDisabled {
        t.Fatal("physical input lock leaked or failed to resume")
    }

    if callOrdinal(t, m, "PMWIN.866", 1, 42) != 1 ||
        callOrdinal(t, m, "PMWIN.821", 1) != 42 ||
        callOrdinal(t, m, "PMWIN.745", 0x1234, 1) != 0 ||
        callOrdinal(t, m, "PMWIN.745", m.frameHWND, 1) != 1 {
        t.Fatal("pointer query or frame notification failed")
    }

    if callOrdinal(t, m, "PMWIN.902", 17, 0x1100, 42, 1) != 1 ||
        callOrdinal(t, m, "PMWIN.901", 1, 0x1101, 18, 2, 4) != 1 ||
        len(m.queue) != 3 || m.queue[0].event != (event{0, 0x1100, 42, 1}) ||
        m.queue[2].event != (event{m.clientHWND, 0x1101, 18, 2}) {
        t.Fatal("queue dispatch or broadcast order failed")
    }
}

// TestGuestClipboard checks explicit ownership, retrieval, cleanup and
// separation between the clipboards of two independent applications.
func TestGuestClipboard(t *testing.T) {
    m := newAPIMachine(t)
    other := newAPIMachine(t)
    data := m.allocatePMBlock(32)

    m.putText(data, "Hello", 32)

    if callOrdinal(t, m, "PMWIN.793", 16) != 1 ||
        callOrdinal(t, m, "PMWIN.855", 16, m.clientHWND) != 1 ||
        callOrdinal(t, m, "PMWIN.854", 16, data, 1, 0x400) != 1 ||
        callOrdinal(t, m, "PMWIN.808", 16) != m.clientHWND ||
        callOrdinal(t, m, "PMWIN.806", 16, 1) != data ||
        callOrdinal(t, other, "PMWIN.808", 16) != 0 {
        t.Fatal("clipboard ownership or isolation failed")
    }

    if callOrdinal(t, m, "PMWIN.733", 16) != 1 ||
        callOrdinal(t, m, "PMWIN.808", 16) != 0 || len(m.alloc) != 0 ||
        callOrdinal(t, m, "PMWIN.707", 16) != 1 {
        t.Fatal("clipboard data or ownership survived emptying")
    }
}

// TestWindowParameters checks guest-local system colors, inherited
// presentation parameters, message resources and atom spelling.
func TestWindowParameters(t *testing.T) {
    const out = rasterPage + 256

    m := newAPIMachine(t)
    m.parents[m.clientHWND] = m.frameHWND
    m.Image.resources = map[resourceID][]byte{
        {10, 2}: {0x52, 3, 0, 4, 'Y', 'e', 's', 0},
    }

    m.putText(rasterPage, "Picture", 64)
    m.putText(rasterPage + 64, "Zoom", 64)

    atomID := callOrdinal(t, m, "PMWIN.700", 1, rasterPage)

    if callOrdinal(t, m, "PMWIN.802", 1, atomID, out, 32) != 7 ||
        m.text(out) != "Picture" ||
        callOrdinal(t, m, "PMWIN.708", 16, 850, 1, rasterPage, rasterPage + 64, 0) != 2 ||
        callOrdinal(t, m, "PMWIN.779", 16, 0, 17, 4, out) != 3 ||
        m.text(out) != "Yes" {
        t.Fatal("comparison, atom or message table lookup failed")
    }

    m.words(rasterPage, -20, 0x224466)

    if callOrdinal(t, m, "PMWIN.871", 1, 0, 1, 0, 2, rasterPage) != 1 ||
        callOrdinal(t, m, "PMWIN.826", 1, -20, 0) != 0x224466 {
        t.Fatal("guest system colors did not change")
    }

    if callOrdinal(t, m, "PMWIN.938", m.frameHWND, 2, 4, rasterPage) != 1 ||
        callOrdinal(t, m, "PMWIN.939", m.clientHWND, 2, 0, out, 4, out + 4, 2) != 4 ||
        m.word(out + 4) != 0x224466 ||
        callOrdinal(t, m, "PMWIN.940", m.frameHWND, 2) != 1 ||
        callOrdinal(t, m, "PMWIN.939", m.clientHWND, 2, 0, out, 4, out + 4, 2) != 0 {
        t.Fatal("presentation inheritance or removal failed")
    }
}

// TestTrackRectangle checks cooperative tracking with grid, boundary,
// size and cancellation rules, including restoration of mouse capture.
func TestTrackRectangle(t *testing.T) {
    m := newAPIMachine(t)
    m.pointer = pair{10, 10}
    m.capture = 999

    m.words(rasterPage, 1, 1, 4, 4, 1, 1, 10, 10, 30, 30, 0, 0, 64, 64, 3, 3, 32, 32, 0xaf)

    m.yieldUI = func(error) bool {
        track := m.windows.tracking

        track.update(image.Pt(17, 60))

        track.done = true

        return true
    }

    if callOrdinal(t, m, "PMWIN.890", m.clientHWND, 0, rasterPage) != 1 ||
        m.word(rasterPage + 24) != 14 || m.word(rasterPage + 28) != 44 ||
        m.word(rasterPage + 36) != 64 || m.capture != 999 {
        t.Fatal("tracked rectangle did not snap to grid and boundary")
    }

    m.yieldUI = func(error) bool {
        m.windows.tracking.trackKey(15)

        return true
    }

    if callOrdinal(t, m, "PMWIN.890", m.clientHWND, 0, rasterPage) != 0 ||
        m.windows.tracking != nil || len(m.dragBorder) != 0 || m.capture != 999 {
        t.Fatal("cancel left tracking data behind")
    }
}
