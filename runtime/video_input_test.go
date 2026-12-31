package pm

import (
    "image"
    "slices"
    "testing"
    "time"
)

// TestPeekQuit checks the PM distinction between WinGetMsg and WinPeekMsg.
// A polling application tests QMSG.msg itself, even when removing WM_QUIT.
func TestPeekQuit(t *testing.T) {
    const (
        post       = "PMWIN.902" // WinPostQueueMsg
        get        = "PMWIN.915" // WinGetMsg
        peek       = "PMWIN.918" // WinPeekMsg
        qmsg       = rasterPage
        message    = qmsg + dwordBytes
        unfiltered = 0 // No HWND or message range filter.
        keep       = 0 // PM_NOREMOVE
    )

    m := newAPIMachine(t)

    poll := func(flags int) int {
        t.Helper()

        return callOrdinal(t, m, peek, pmAnchor, qmsg, unfiltered, unfiltered, unfiltered, flags)
    }

    if callOrdinal(t, m, post, pmQueue, quit) != pmTrue ||
        poll(keep) != pmTrue ||
        m.word(message) != quit || len(m.queue) != 1 {
        t.Fatal("peeking at WM_QUIT hid or consumed the message")
    }

    if poll(pmRemove) != pmTrue ||
        m.word(message) != quit || callOrdinal(t, m, peek, pmAnchor, qmsg) != pmFalse {
        t.Fatal("polling did not receive WM_QUIT exactly once")
    }

    if callOrdinal(t, m, post, pmQueue, quit) != pmTrue ||
        callOrdinal(t, m, get, pmAnchor, qmsg) != pmFalse ||
        m.word(message) != quit || len(m.queue) != 0 {
        t.Fatal("WinGetMsg must consume WM_QUIT and return FALSE")
    }
}

// TestVisibleRegionLifecycle verifies initial notification, invalidation
// before a move, desktop clipping, hiding a client and unsubscribing.
func TestVisibleRegionLifecycle(t *testing.T) {
    const (
        subscribe = "PMWIN.1001"         // WinSetVisibleRegionNotify
        query     = "PMWIN.1000"         // WinQueryVisibleRegion
        overhang  = apiSurfaceExtent / 4 // Part of the frame is left of the desktop.
    )

    m := newAPIMachine(t)
    h, frame := m.clientHWND, m.frameHWND
    region := m.next()
    m.regions[region] = image.Rectangle{}
    m.parents[h] = frame
    m.parents[frame] = hwndDesktop
    m.sizes[frame] = m.sizes[h]
    m.values[pair{frame, qwlStyle}] = wsVisible
    m.values[pair{h, qwlStyle}] = wsVisible

    enabled := event{h, wmVRNEnabled}
    disabled := event{h, wmVRNDisabled}

    if callOrdinal(t, m, subscribe, h, pmTrue) != pmTrue ||
        callOrdinal(t, m, subscribe, h, pmTrue) != pmTrue ||
        !slices.Equal(queuedEvents(m.queue), []event{enabled}) {
        t.Fatalf("unexpected initial notifications %v", m.queue)
    }

    m.queue = nil

    m.setWindowPosition(params{
        frame,
        nullHandle,
        -overhang,
        unusedParam,
        unusedParam,
        unusedParam,
        swpMove,
    })

    if !slices.Equal(queuedEvents(m.queue), []event{disabled, enabled}) ||
        callOrdinal(t, m, query, h, region) != regionRectangle ||
        m.regions[region] != image.Rect(overhang, 0, apiSurfaceExtent, apiSurfaceExtent) {
        t.Fatalf("move produced notifications %v and region %v", m.queue, m.regions[region])
    }

    m.queue = nil

    m.showWindow(h, false)

    if !slices.Equal(queuedEvents(m.queue), []event{disabled}) ||
        callOrdinal(t, m, query, h, region) != regionEmpty {
        t.Fatal("hidden client still has a visible region")
    }

    m.queue = nil

    if callOrdinal(t, m, subscribe, h, pmFalse) != pmTrue ||
        m.showWindow(h, true) != pmTrue || len(m.queue) != 0 {
        t.Fatal("notification after unsubscribe")
    }
}

// TestVideoKeyTransitions verifies one make code, typematic repeat and one
// matching break. OS/2 scan codes occupy the top byte of mp1.
func TestVideoKeyTransitions(t *testing.T) {
    const (
        letter = 'a'
        scanA  = 0x1e // PC set 1 make code for the A key.
    )

    m := newVideoMachine(t)
    key := event{m.clientHWND, wmChar, singleKey | kcChar, letter}

    down := m.videoPress(key, scanCode(letter, noVirtualKey))
    repeat := m.videoPress(key, scanA)

    if down[2] != singleKey | kcChar | kcScanCode | scanA << scanShift ||
        repeat[2] != down[2] | kcPrevDown {
        t.Fatalf("bad make or repeat %#v %#v", down, repeat)
    }

    release := event{
        m.clientHWND,
        wmChar,
        singleKey | kcChar | kcScanCode | kcKeyUp | kcPrevDown | scanA << scanShift,
        letter,
    }

    if !m.releaseScan(scanA, noModifiers) || m.releaseScan(scanA, noModifiers) ||
        !slices.Equal(queuedEvents(m.queue), []event{release}) {
        t.Fatalf("bad key release %v", m.queue)
    }
}

// TestVideoDigitRelease checks consecutive number-row selections. A
// client indexing its pressed keys by CHARMSG.ch must see each release.
func TestVideoDigitRelease(t *testing.T) {
    const (
        firstDigit       = '1'
        nextDigit        = '2'
        firstScan        = 0x02 // PC set 1 starts the number row just after Esc.
        expectedReleases = 2
    )

    m := newVideoMachine(t)

    for i, digit := range []rune{firstDigit, nextDigit} {
        key := event{m.clientHWND, wmChar, singleKey | kcChar, int(digit)}
        scan := scanCode(digit, noVirtualKey)

        m.videoPress(key, scan)

        if scan != firstScan + i || !m.releaseScan(scan, noModifiers) {
            t.Fatalf("missing number-row transition for %q", digit)
        }
    }

    if len(m.queue) != expectedReleases || len(m.display.held) != 0 {
        t.Fatal("number-row keys remain pressed", m.queue, m.display.held)
    }

    for i, release := range queuedEvents(m.queue) {
        if release[2] & (kcChar | kcKeyUp) != kcChar | kcKeyUp || release[3] != firstDigit + i {
            t.Fatalf("unidentifiable number-row release: %#v", release)
        }
    }
}

// TestVideoFunctionKeys checks the noncontiguous enhanced keyboard keys
// following the first ten function keys sent by both desktop adapters.
func TestVideoFunctionKeys(t *testing.T) {
    const (
        f10 = 0x44 // PC set 1 make codes.
        f11 = 0x57
        f12 = 0x58
    )

    if scanCode(noCharacter, vkF10) != f10 ||
        scanCode(noCharacter, vkF11) != f11 ||
        scanCode(noCharacter, vkF12) != f12 {
        t.Fatal("last function keys have incorrect scan codes")
    }
}

// Video pointer tests use a low-resolution VGA client in logical pixels
// and the first physical button in OS/2 message order.
const (
    videoClientWidth   = 320
    videoClientHeight  = 200
    videoPrimaryButton = 1
)

// TestVideoMotion samples a full drag while the renderer is busy. A peek
// freezes the previous sample. Guest posts and button edges retain order.
func TestVideoMotion(t *testing.T) {
    const (
        y         = videoClientHeight / 2
        left      = 0 // First client column.
        right     = videoClientWidth - 1
        center    = videoClientWidth / 2
        row       = (videoClientHeight - 1 - y) << wordBits
        firstPair = 2 // WM_MOUSEENTER and a single coalesced WM_MOUSEMOVE.
        qmsg      = clientDiveClock
    )

    m := newVideoMachine(t)
    m.display.pending = true
    h := m.clientHWND

    if !m.TracksClientPointer() {
        t.Fatal("visible DIVE client did not request mouse motion")
    }

    move := func(x int) {
        t.Helper()

        if paint, err := m.MovePointer(x, y); err != nil || paint {
            t.Fatal("motion re-entered the renderer", paint, err)
        }
    }

    for x := range videoClientWidth {
        move(x)
    }

    if len(m.queue) != firstPair || m.retrieveMessage(true)[1] != wmMouseEnter ||
        callOrdinal(t, m, queuePeek, pmAnchor, qmsg, nullHandle, queueAny, queueAny, queueKeep) != pmTrue {
        t.Fatal("motion flood or missing enter", queuedEvents(m.queue))
    }

    first := m.queue[0]

    move(center)

    if !m.postVideoButton(videoPrimaryButton, center, y, noModifiers, true) {
        t.Fatal("button press rejected")
    }

    move(left)
    m.post(event{h, wmMouseMove, right | row, htNormal})
    move(center)

    if !m.postVideoButton(videoPrimaryButton, center, y, noModifiers, false) {
        t.Fatal("button release rejected")
    }

    want := []event{
        {h, wmMouseMove, right | row, htNormal},
        {h, wmMouseMove, center | row, htNormal},
        {h, wmButton1Down, center | row, noModifiers},
        {h, wmMouseMove, left | row, htNormal},
        {h, wmMouseMove, right | row, htNormal},
        {h, wmMouseMove, center | row, htNormal},
        {h, wmButton1Up, center | row, noModifiers},
    }

    if !slices.Equal(queuedEvents(m.queue), want) || m.queue[0] != first {
        t.Fatal("video input changed a peeked sample or crossed an edge", queuedEvents(m.queue))
    }
}

// TestVideoButton checks one physical press and release, including a
// captured pointer leaving the client before the button is released.
func TestVideoButton(t *testing.T) {
    const (
        x        = 40
        y        = 20
        outside  = -3
        pressed  = x | (videoClientHeight - 1 - y) << wordBits
        released = outside & wordMask | (videoClientHeight - 1 - y) << wordBits
    )

    m := newVideoMachine(t)

    if m.postVideoButton(videoPrimaryButton, outside, y, noModifiers, true) ||
        !m.postVideoButton(videoPrimaryButton, x, y, kcCtrl, true) ||
        m.postVideoButton(videoPrimaryButton, x, y, kcCtrl, true) ||
        !m.postVideoButton(videoPrimaryButton, outside, y, noModifiers, false) ||
        m.postVideoButton(videoPrimaryButton, x, y, noModifiers, false) {
        t.Fatal("incorrect pointer transitions")
    }

    want := []event{
        {m.clientHWND, wmButton1Down, pressed, kcCtrl << wordBits},
        {m.clientHWND, wmButton1Up, released, noModifiers},
    }

    if !slices.Equal(queuedEvents(m.queue), want) {
        t.Fatalf("button events %#v, want %#v", m.queue, want)
    }
}

// TestVideoDialogRelease verifies that a dialog opened mid-click cannot
// inherit a pressed button or leave the underlying client firing.
func TestVideoDialogRelease(t *testing.T) {
    const (
        x      = videoClientWidth / 2
        y      = videoClientHeight / 2
        center = x | (videoClientHeight - 1 - y) << wordBits
    )

    m := newVideoMachine(t)
    owner := m.Presentation

    if !m.postVideoButton(videoPrimaryButton, x, y, noModifiers, true) {
        t.Fatal("initial button down rejected")
    }

    m.pushFrame()

    want := []event{
        {owner.clientHWND, wmButton1Down, center, noModifiers},
        {owner.clientHWND, wmButton1Up, center, noModifiers},
    }

    if !slices.Equal(queuedEvents(owner.queue), want) || len(m.queue) != 0 || m.releaseVideoInput() {
        t.Fatalf("incorrect release target: owner %#v, dialog %#v", owner.queue, m.queue)
    }
}

// TestVideoRunLimits bounds guest code across display turns and checks
// that a clock-polling client still wakes in time for a sound callback.
func TestVideoRunLimits(t *testing.T) {
    const (
        slicesPerBudget = 2 // Split one batch into two equal uninterrupted turns.
        allowance       = batchInstructions / slicesPerBudget
        nextTurnMS      = 1           // Earliest host wake in milliseconds.
        distant         = time.Second // Later than the pending audio event.
    )

    m := newVideoMachine(t)

    const sceneSlice = sceneInstructions / slicesPerBudget

    if !m.extendVideo(sceneSlice) || m.extendVideo(sceneSlice) {
        t.Fatal("direct-color DIVE loop escaped the scene limit")
    }

    m.display.uninterrupted = 0
    m.display.images[m.display.videoID].format = diveLUT8

    if !m.extendVideo(allowance) || m.extendVideo(allowance) || m.extendVideo(sceneInstructions) {
        t.Fatal("indexed DIVE loop escaped the batch limit")
    }

    m.display.uninterrupted = 0

    m.depth++

    if m.extendVideo(allowance) {
        t.Fatal("DIVE extended a nested callback")
    }

    m.depth--

    m.display.pending = true

    if !m.VideoPending() {
        t.Fatal("a runnable client waited for a host timer after its frame")
    }

    m.display.clockWake = time.Now().Add(distant)
    m.audio.waiting = []mixCompletion{{due: time.Now()}}

    if m.VideoPending() || m.WakeDelay() != nextTurnMS {
        t.Fatal("clock polling spun or delayed queued audio")
    }
}

// TestSubscribedFrameSize consumes a guest resize only once and verifies
// that a subsequent host resize cannot reissue the same request.
func TestSubscribedFrameSize(t *testing.T) {
    const (
        subscribe = "PMWIN.1001" // WinSetVisibleRegionNotify
        width     = 320          // Small PM drawing area requested by a DIVE client.
        height    = 200
        noRequest = 0
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.manualFrame = false
    m.parents[m.clientHWND] = m.frameHWND

    if callOrdinal(t, m, subscribe, m.clientHWND, pmTrue) != pmTrue {
        t.Fatal("could not track the client")
    }

    m.setWindowPosition(params{
        m.frameHWND,
        nullHandle,
        unusedParam,
        unusedParam,
        width,
        height,
        swpSize,
    })

    if w, h := m.TakeClientSize(); w != width || h != height {
        t.Fatalf("requested %dx%d, got %dx%d", width, height, w, h)
    }

    m.resize(apiSurfaceExtent, apiSurfaceExtent)

    if w, h := m.TakeClientSize(); w != noRequest || h != noRequest {
        t.Fatalf("host resize echoed %dx%d", w, h)
    }
}

// TestAddSwitchEntry checks the one-pointer WinAddSwitchEntry ABI and the
// corresponding lookup by PM window, without a leading anchor block.
func TestAddSwitchEntry(t *testing.T) {
    const (
        add    = "PMSHAPI.120"
        query  = "PMSHAPI.125"
        record = rasterPage
    )

    m := newAPIMachine(t)
    m.workerFrame = false

    m.words(record, m.frameHWND)

    handle := callOrdinal(t, m, add, record)

    if handle == nullHandle || callOrdinal(t, m, query, m.frameHWND, nullHandle) != handle {
        t.Fatal("private switch entry not found by frame")
    }
}
