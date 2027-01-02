package pm

import (
    "bytes"
    "slices"
    "testing"
)

// Independent PMWIN.H message and flag values exercise the guest ABI.
// The high bits in the adjustment result are reserved for the application.
const (
    positionAdjust     = 0x0008
    positionChanged    = 0x0055
    positionSkip       = 0x0040
    positionTag        = 0x71350000
    positionObserver   = 0 // First import of each test executable.
    positionQuery      = rasterPage
    positionSet        = "PMWIN.875"
    positionMultiple   = "PMWIN.863"
    positionPropose    = swpMove | swpSize
    positionRecordPair = 2 * swpBytes
)

// queryPositionState obtains the same complete SWP an application can query before
// repositioning. Keep it well away from the callback's guest scratch page.
func queryPositionState(t *testing.T, m *Machine, h int) params {
    t.Helper()

    if callOrdinal(t, m, "PMWIN.837", h, positionQuery) != pmTrue {
        t.Fatalf("WinQueryWindowPos failed for %#x", h)
    }

    return swpRequest(m.read(positionQuery, swpBytes))
}

// requestPosition exercises the WinSetWindowPos import with a complete
// rectangle and an ignored z-order hint.
func requestPosition(t *testing.T, m *Machine, h, x, y, width, height, flags int) {
    t.Helper()

    if callOrdinal(t, m, positionSet, h, hwndTop, x, y, width, height, flags) != pmTrue {
        t.Errorf("WinSetWindowPos failed for %#x", h)
    }
}

// checkPositionPair checks SWP order, the flags changed in the new record,
// both reserved fields and the adjustment result in the second MPARAM.
func checkPositionPair(t *testing.T, m *Machine, p, before params, flags, result int) {
    t.Helper()

    const (
        reserved = 0
        trailing = 2 * dwordBytes // Two reserved DWORDs at the end of each SWP.
    )

    after := queryPositionState(t, m, p[0])
    after[6] = flags
    current := swpRequest(m.read(p[2], swpBytes))
    previous := swpRequest(m.read(p[2] + swpBytes, swpBytes))

    if current != after || previous != before || p[3] != result {
        t.Errorf(
            "position %#x got %v after %v result %#x, want %v after %v result %#x",
            p[0],
            current,
            previous,
            p[3],
            after,
            before,
            result,
        )
    }

    for _, ptr := range []int{p[2], p[2] + swpBytes} {
        if m.word(ptr + swpBytes - trailing) != reserved || m.word(ptr + swpBytes - dwordBytes) != reserved {
            t.Error("nonzero reserved SWP words")
        }
    }
}

// TestWindowPositionMissing rejects an absent control before a layout
// request can give all missing frame strips a shared width and height.
func TestWindowPositionMissing(t *testing.T) {
    const (
        queryRect = "PMWIN.840" // WinQueryWindowRect.
        queryPos  = "PMWIN.837" // WinQueryWindowPos.
        records   = 1           // One invalid SWP in the batch.
        sentinel  = 0x3521      // Unchanged output on failed geometry queries.
    )

    m := newAPIMachine(t)

    m.words(positionQuery, sentinel)

    for _, api := range []string{queryRect, queryPos} {
        if callOrdinal(t, m, api, nullHandle, positionQuery) != pmFalse || m.word(positionQuery) != sentinel {
            t.Error("queried a missing window", api)
        }
    }

    request := params{nullHandle, hwndTop, unusedParam, unusedParam, registryWidth, registryHeight, swpSize}

    m.writeSWP(positionQuery, request)

    if m.winSetWindowPos(request) != pmFalse ||
        callOrdinal(t, m, positionMultiple, unusedParam, positionQuery, records) != pmFalse {
        t.Error("resized a missing control")
    }

    if _, exists := m.sizes[nullHandle]; exists || m.ToolbarHeight() != 0 {
        t.Error("a missing control changed frame geometry")
    }
}

// TestWindowPositionPair moves a second window while the first proposal
// and then its result are in use. Neither nested call may reuse the outer
// records. The outer procedure changes both coordinates and dimensions.
func TestWindowPositionPair(t *testing.T) {
    const (
        requestedX     = 27 // All coordinates and dimensions are PM pels.
        requestedY     = 32
        requestedWidth = 87
        firstX         = 8
        firstY         = 5
        changedX       = -19
        changedY       = 26
        changedWidth   = 71
        changedHeight  = 25
        cy             = dwordBytes // First field after fl in SWP.
    )

    m := newCallbackMachine(t, nil)
    initial := pair{firstX, firstY}
    dimensions := pair{registryWidth, registryHeight}
    outer := routingChild(m, hwndDesktop, initial, dimensions)
    inner := routingChild(m, hwndDesktop, initial, dimensions)
    old := queryPositionState(t, m, outer)
    previous := queryPositionState(t, m, inner)

    var received []pair

    observe := func(m *Machine, p params) int {
        if p[1] != positionAdjust && p[1] != positionChanged {
            return unhandledMessage
        }

        received = append(received, pair{p[0], p[1]})

        if p[0] == inner {
            if p[1] == positionChanged {
                checkPositionPair(t, m, p, previous, swpMove, unhandledMessage)
            }

            return unhandledMessage
        }

        if p[1] == positionAdjust {
            request := swpRequest(m.read(p[2], swpBytes))

            expected := params{outer, hwndTop, requestedX, requestedY, requestedWidth, registryHeight, positionPropose}

            if request != expected || p[3] != unusedParam || m.origins[outer] != initial || m.sizes[outer] != dimensions {
                t.Fatalf("invalid WM_ADJUSTWINDOWPOS proposal %v", request)
            }

            m.words(p[2] + cy, changedHeight, changedWidth, changedY, changedX)

            proposal := m.read(p[2], swpBytes)

            requestPosition(t, m, inner, requestedX, requestedY, unusedParam, unusedParam, swpMove)

            if !bytes.Equal(proposal, m.read(p[2], swpBytes)) {
                t.Fatal("nested positioning overwrote the outer proposal")
            }

            return positionTag
        }

        checkPositionPair(t, m, p, old, positionPropose, positionTag)

        records := m.read(p[2], positionRecordPair)
        previous = queryPositionState(t, m, inner)

        requestPosition(t, m, inner, firstX, firstY, unusedParam, unusedParam, swpMove | positionSkip)

        if !bytes.Equal(records, m.read(p[2], positionRecordPair)) {
            t.Fatal("nested positioning overwrote the outer new and old records")
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "PositionObserver", call: observe}}}

    requestPosition(t, m, outer, requestedX, requestedY, requestedWidth, registryHeight, positionPropose)

    want := []pair{
        {outer, positionAdjust},
        {inner, positionAdjust},
        {inner, positionChanged},
        {outer, positionChanged},
        {inner, positionChanged},
    }

    if !slices.Equal(received, want) || m.origins[outer] != (pair{changedX, changedY}) ||
        m.sizes[outer] != (pair{changedWidth, changedHeight}) || m.origins[inner] != initial {
        t.Errorf("messages %v, outer %v %v, inner %v", received, m.origins[outer], m.sizes[outer], m.origins[inner])
    }
}

// TestWindowPositionResult checks a move without a size change, a repeated
// request, a nonzero result without a change and a bypassed adjustment.
func TestWindowPositionResult(t *testing.T) {
    const (
        x         = 11 // Coordinates in PM pels.
        y         = 29
        newX      = 49
        unchanged = 0 // No actual SWP state changes.
    )

    m := newCallbackMachine(t, nil)
    h := routingChild(m, hwndDesktop, pair{x, y}, pair{registryWidth, registryHeight})
    before := queryPositionState(t, m, h)
    result := unhandledMessage
    flags := swpMove

    var messages []int

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case positionAdjust:
                const xField = 4 * dwordBytes // SWP.x follows fl, cy, cx and y.

                messages = append(messages, p[1])

                if m.word(p[2]) != swpMove {
                    t.Fatal("the unchanged size or visibility reached WM_ADJUSTWINDOWPOS")
                }

                if result == positionTag {
                    //reject the move but ask for WM_WINDOWPOSCHANGED
                    m.words(p[2] + xField, newX)
                }

                return result

            case positionChanged:
                messages = append(messages, p[1])

                checkPositionPair(t, m, p, before, flags, result)
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "ResultObserver", call: observe}}}

    requestPosition(t, m, h, newX, y, registryWidth, registryHeight, positionPropose)

    flags = unchanged
    before = queryPositionState(t, m, h)

    requestPosition(t, m, h, newX, y, registryWidth, registryHeight, positionPropose)

    result = positionTag

    requestPosition(t, m, h, x, y, registryWidth, registryHeight, positionPropose | swpShow)

    flags = swpMove
    result = unhandledMessage

    requestPosition(t, m, h, x, y, registryWidth, registryHeight, positionPropose | positionSkip)

    want := []int{positionAdjust, positionChanged, positionAdjust, positionChanged, positionChanged}

    if !slices.Equal(messages, want) {
        t.Fatalf("position callbacks %v, want %v", messages, want)
    }
}

// TestWindowPositionDestroy ensures a callback can destroy the target
// during adjustment without leaving an orphan origin or a later callback.
func TestWindowPositionDestroy(t *testing.T) {
    const (
        x = 32 // Coordinates in PM pels.
        y = 15
    )

    m := newCallbackMachine(t, nil)
    h := routingChild(m, hwndDesktop, pair{}, pair{registryWidth, registryHeight})

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case positionAdjust:
                if m.winDestroyWindow(params{h}) != pmTrue {
                    t.Fatal("adjustment could not remove the window")
                }

            case size, positionChanged:
                t.Error("window received geometry after it was destroyed")
        }

        return positionTag
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "DestroyOnAdjustment", call: observe}}}

    requestPosition(t, m, h, x, y, registryHeight, registryWidth, positionPropose)

    _, hasSize := m.sizes[h]
    _, hasOrigin := m.origins[h]

    if m.liveWindow(h) || hasSize || hasOrigin {
        t.Fatal("lost destruction during positioning")
    }
}

// TestWindowPositionBatch redirects a z-order request and then changes
// the guest array while the first of two SWPs is being adjusted. PM must
// continue from the captured second record for this request.
func TestWindowPositionBatch(t *testing.T) {
    const (
        records  = 2
        request  = positionQuery + swpBytes
        after    = 5 * dwordBytes // SWP.hwndInsertBehind.
        x        = 47             // Distinct PM positions for the two siblings.
        y        = 21
        reserved = 0
    )

    m := newCallbackMachine(t, nil)
    dimensions := pair{registryWidth, registryHeight}
    a := routingChild(m, hwndDesktop, pair{}, dimensions)
    b := routingChild(m, hwndDesktop, pair{}, dimensions)
    c := routingChild(m, hwndDesktop, pair{}, dimensions)
    old := queryPositionState(t, m, a)

    var changed []int

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case positionAdjust:
                if p[0] == a {
                    //replace the proposed sibling, never the message target
                    m.words(p[2] + after, c, b)
                    m.write(request + swpBytes, make([]byte, swpBytes))
                }

            case positionChanged:
                changed = append(changed, p[0])

                if p[0] == a {
                    checkPositionPair(t, m, p, old, swpMove | swpZOrder, unhandledMessage)
                }
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "BatchObserver", call: observe}}}

    m.words(request, swpMove | swpZOrder, unusedParam, unusedParam, y, x, hwndTop, a, reserved, reserved)
    m.words(request + swpBytes, swpMove, unusedParam, unusedParam, y, x, hwndTop, b, reserved, reserved)

    if callOrdinal(t, m, positionMultiple, unusedParam, request, records) != pmTrue ||
        m.relativeWindow(a, qwPrev) != c || m.origins[b] != (pair{x, y}) || !slices.Equal(changed, []int{a, b}) {
        t.Fatalf(
            "batch previous %#x, second origin %v, notifications %v",
            m.relativeWindow(a, qwPrev),
            m.origins[b],
            changed,
        )
    }
}

// TestWindowPositionListSubclass ensures a subclass can handle adjustment
// itself, delegate to WC_LISTBOX or bypass the pre-change notification.
func TestWindowPositionListSubclass(t *testing.T) {
    const (
        id        = 105 // An ordinary application control identifier.
        plain     = 0   // A fixed-pitch text list with no special style.
        pitch     = 11  // Two rows, four border pels and five surplus pels.
        fit       = 26
        first     = 30 // A separate partial row before delegating the next resize.
        requested = 31
        origin    = 5
    )

    m := newCallbackMachine(t, nil)
    list := m.addSystemControl(id, wcListBox, plain, "", origin, origin, registryWidth, registryHeight)
    m.controls[list].port.height = pitch
    delegate := false
    before := queryPositionState(t, m, list)
    result := pmFalse

    var original int

    var adjusted []bool

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case positionAdjust:
                adjusted = append(adjusted, delegate)

                if delegate {
                    return m.invoke(original, p[0], p[1], p[2], p[3])
                }

            case positionChanged:
                checkPositionPair(t, m, p, before, swpSize, result)
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "ListObserver", call: observe}}}
    original = m.winSubclassWindow(params{list, trapAddress(positionObserver)})

    requestPosition(t, m, list, unusedParam, unusedParam, registryWidth, first, swpSize)

    if m.sizes[list][1] != first {
        t.Fatal("stock adjustment overrode the subclass")
    }

    delegate = true
    result = pmTrue
    before = queryPositionState(t, m, list)

    requestPosition(t, m, list, unusedParam, unusedParam, registryWidth, requested, swpSize)

    if m.sizes[list][1] != fit {
        t.Fatal("the delegated class adjustment was ignored")
    }

    result = pmFalse
    before = queryPositionState(t, m, list)

    requestPosition(t, m, list, unusedParam, unusedParam, registryWidth, requested, swpSize | positionSkip)

    if m.sizes[list][1] != requested || !slices.Equal(adjusted, []bool{false, true}) {
        t.Fatal("SWP_NOADJUST did not bypass the subclass")
    }
}

// TestWindowPositionFormat verifies that a manual frame's next SWP is
// never mistaken for the second, previous-state record of its sibling.
func TestWindowPositionFormat(t *testing.T) {
    const (
        records  = 2
        reserved = 0
        firstX   = 7
        secondX  = 123
        bottom   = 14
        height   = 19 // New strip heights in PM pels.
    )

    m := newCallbackMachine(t, nil)
    dimensions := pair{registryWidth, registryHeight}
    m.frameHWND = routingChild(m, hwndDesktop, pair{}, dimensions)
    m.manualFrame = true
    m.formatted = true
    first := routingChild(m, m.frameHWND, pair{}, dimensions)
    second := routingChild(m, m.frameHWND, pair{}, dimensions)
    old := map[int]params{first: queryPositionState(t, m, first), second: queryPositionState(t, m, second)}

    var changed []int

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case queryFrameCtlCount:
                return records

            case formatFrame:
                m.words(p[2], positionPropose, height, registryWidth, bottom, firstX, hwndTop, first, reserved, reserved)
                m.words(p[2] + swpBytes, positionPropose, height, registryWidth, bottom, secondX, hwndTop, second, reserved, reserved)

                return records

            case positionChanged:
                changed = append(changed, p[0])

                checkPositionPair(t, m, p, old[p[0]], positionPropose, unhandledMessage)

                if p[0] == first {
                    //a nested WM_FORMATFRAME can replace the original layout
                    m.write(frameSWP, make([]byte, records * swpBytes))
                }
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "FormatObserver", call: observe}}}

    m.formatControls()

    if !slices.Equal(changed, []int{first, second}) || m.origins[second] != (pair{secondX, bottom}) {
        t.Fatalf("layout notifications %v, second origin %v", changed, m.origins[second])
    }
}

// TestWindowPositionVisibility checks changed-only WS_VISIBLE transitions
// on a subclassed control, independently of the WM_SHOW notification.
func TestWindowPositionVisibility(t *testing.T) {
    const (
        id     = 309
        origin = 0
    )

    m := newCallbackMachine(t, nil)
    h := m.addSystemControl(id, wcButton, wsVisible, "", origin, origin, registryWidth, registryHeight)

    var changed []int

    observe := func(m *Machine, p params) int {
        if p[1] == positionChanged {
            changed = append(changed, m.word(p[2]))
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "VisibilityObserver", call: observe}}}
    m.procs[h] = trapAddress(positionObserver)

    for _, flags := range []int{swpHide, swpHide, swpShow | positionSkip} {
        m.winSetWindowPos(params{h, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, flags})
    }

    if !slices.Equal(changed, []int{swpHide, swpShow}) {
        t.Fatalf("changed visibility flags %v", changed)
    }
}

// TestWindowPositionStates queries the packed SWP before and after frame
// transitions. A control inside the frame has no independent frame state.
func TestWindowPositionStates(t *testing.T) {
    const (
        frameID   = 133 // Synthetic document in the main client.
        stateMask = swpMaximize | swpMinimize | swpRestore
        noState   = 0 // No frame state on the parent client.
    )

    m := newAPIMachine(t)
    parent := m.clientHWND
    frame := m.winCreateWindow(params{
        parent, systemClassPrefix | wcFrame, nullPointer, wsVisible,
        unusedParam, unusedParam, registryWidth, registryHeight, parent, hwndTop, frameID,
    })

    if frame == nullHandle {
        t.Fatal("missing document frame")
    }

    check := func(h, want int) {
        t.Helper()

        state := queryPositionState(t, m, h)

        if got := state[6] & stateMask; got != want {
            t.Fatalf("frame state for %#x is %#x, want %#x", h, got, want)
        }
    }

    check(m.frameHWND, swpRestore)
    check(parent, noState)
    check(frame, swpRestore)

    for _, state := range []int{swpMaximize, swpRestore, swpMinimize, swpRestore} {
        requestPosition(t, m, frame, unusedParam, unusedParam, unusedParam, unusedParam, state)
        check(frame, state)
    }
}

// TestWindowPositionRedundantFrame reasserts a maximized state from
// inside the restore callback. An unchanged child cannot recursively
// enter adjustment. A real nested move is covered by TestWindowPositionPair.
func TestWindowPositionRedundantFrame(t *testing.T) {
    const (
        id       = 132
        x        = 14 // Initial, nonmaximized geometry in logical PM pels.
        y        = 19
        reserved = 0 // SWP trailing words.
        records  = 1
        array    = positionQuery + swpBytes
        same     = swpShow | swpMaximize | swpZOrder
    )

    m := newCallbackMachine(t, nil)
    parent := m.clientHWND
    m.sizes[parent] = pair{registryWidth * 2, registryHeight * 2}
    h := m.winCreateWindow(params{
        parent,
        systemClassPrefix | wcFrame,
        nullPointer,
        wsVisible,
        x,
        y,
        registryWidth,
        registryHeight,
        parent,
        hwndTop,
        id,
    })
    m.procs[h] = trapAddress(positionObserver)

    var notices []int

    observe := func(m *Machine, p params) int {
        switch p[1] {
            case positionAdjust:
                flags := m.word(p[2])
                notices = append(notices, flags)

                if flags & swpRestore != 0 {
                    if m.values[pair{h, qwlStyle}] & wsMaximized == 0 {
                        t.Fatal("the frame committed its state before adjustment")
                    }

                    m.words(array, same, unusedParam, unusedParam, unusedParam, unusedParam, hwndTop, h, reserved, reserved)

                    if callOrdinal(t, m, positionMultiple, unusedParam, array, records) != pmTrue {
                        t.Fatal("nested WinSetMultWindowPos failed")
                    }
                }

            case positionChanged:
                notices = append(notices, m.word(p[2]))
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "FramePosition", call: observe}}}

    for _, state := range []int{swpMaximize, swpMaximize, swpRestore, swpRestore} {
        requestPosition(t, m, h, unusedParam, unusedParam, unusedParam, unusedParam, state)
    }

    grow := swpMaximize | positionPropose
    shrink := swpRestore | positionPropose

    if !slices.Equal(notices, []int{grow, grow, shrink, shrink}) ||
        m.sizes[h] != (pair{registryWidth, registryHeight}) || m.origins[h] != (pair{x, y}) {
        t.Fatalf("frame notices %v, geometry %v %v", notices, m.origins[h], m.sizes[h])
    }
}
