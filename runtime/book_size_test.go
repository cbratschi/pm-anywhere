package pm

import (
    "bytes"
    "image"
    "math"
    "slices"
    "testing"
)

// Synthetic page dimensions exercise both axes without relying on a guest
// application. The scratch RECTL and packed SWP occupy disjoint buffers.
const (
    bookResizeWidth  = 4 * registryWidth
    bookResizeHeight = 5 * registryHeight
    bookSizeRecord   = bookTestText
    bookSizeOrigin   = 0
    bookSizeAuto     = bkaMajor | bkaAutoPageSize
)

// TestNotebookCalcPageRect checks both directions of BKM_CALCPAGERECT.
// The expected trims describe the shared painter at the default test font.
// In particular, the tab strip overlaps its sheet and moves to the bottom.
func TestNotebookCalcPageRect(t *testing.T) {
    const (
        left        = -87 // Nonzero, signed coordinates in each direction.
        bottom      = 27
        boundWidth  = 42
        boundHeight = 22
        guard       = 0x42
        record      = bookTestRecord
        edge        = 13 // Inner bevel of the Warp 4 sheet, in PM pels.
        heading     = 46 // Default heading row and separator.
        strip       = 19 // Default tab height excluding its overlap.
        spine       = 7  // Binding, margin and rim.
        stack       = 7  // Rear sheets and rim.
        buttons     = 28 // Bound page buttons and bottom margin.
        top         = 1  // Upper edge of the bound sheet.
    )

    type testCase struct {
        style        int
        lower, upper image.Point
    }

    //left and right bound stacks reserve the same four-pel binding
    cases := []testCase{
        {bksTabbedDialog, image.Pt(edge, edge), image.Pt(edge, heading + strip)},
        {bksTabbedDialog | bksMajorTabBottom, image.Pt(edge, edge + strip), image.Pt(edge, heading)},
        {bksSpiralBind, image.Pt(spine, buttons), image.Pt(boundWidth + stack, top)},
        {bksSpiralBind | bksMajorTabLeft, image.Pt(boundWidth + stack, buttons), image.Pt(spine, top)},
    }

    for _, tc := range cases {
        m := newAPIMachine(t)
        h := testNotebook(t, m, bkaMajor)
        m.values[pair{h, qwlStyle}] = wsVisible | tc.style
        original := image.Rect(left, bottom, left + bookResizeWidth, bottom + bookResizeHeight)
        want := image.Rectangle{Min: original.Min.Add(tc.lower), Max: original.Max.Sub(tc.upper)}

        m.send(h, bkmSetDimensions, boundWidth | boundHeight << wordBits, bkaMajorTab)
        m.write(record - singleUnit, bytes.Repeat([]byte{guard}, rectBytes + 2 * singleUnit))
        m.putGPIRect(record, original)

        if callOrdinal(t, m, "PMWIN.920", h, bkmCalcPageRect, record, pmTrue) != pmTrue || m.gpiRect(record) != want {
            t.Fatalf("style %#x page rectangle %v, want %v", tc.style, m.gpiRect(record), want)
        }

        if callOrdinal(t, m, "PMWIN.920", h, bkmCalcPageRect, record, pmFalse) != pmTrue ||
            m.gpiRect(record) != original || m.read(record - singleUnit, singleUnit)[0] != guard ||
            m.read(record + rectBytes, singleUnit)[0] != guard {
            t.Fatalf("style %#x did not restore the original RECTL in place", tc.style)
        }
    }
}

// TestNotebookCalcInvalid rejects malformed guest rectangles without a
// partial write, including an output that would overflow a 32-bit LONG.
func TestNotebookCalcInvalid(t *testing.T) {
    const (
        record    = bookTestRecord
        truncated = rasterPage + page - rectBytes + singleUnit
        short     = 10 // A valid RECTL too small for the tab strip and borders.
        guard     = 0x47
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor)
    full := image.Pt(bookResizeWidth, bookResizeHeight)
    cases := []struct {
        r      image.Rectangle
        toPage int
    }{
        {image.Rectangle{}, pmTrue},
        {image.Rectangle{Min: full}, pmFalse},
        {image.Rectangle{Max: image.Pt(short, short)}, pmTrue},
        {image.Rectangle{Min: image.Pt(math.MinInt32, bookSizeOrigin), Max: full}, pmFalse},
        {image.Rectangle{Max: image.Pt(bookResizeWidth, math.MaxInt32)}, pmFalse},
    }

    for _, tc := range cases {
        m.putGPIRect(record, tc.r)

        if m.send(h, bkmCalcPageRect, record, tc.toPage) != pmFalse || m.gpiRect(record) != tc.r {
            t.Fatalf("invalid RECTL %v was accepted or overwritten", tc.r)
        }
    }

    before := bytes.Repeat([]byte{guard}, rectBytes - singleUnit)

    m.write(truncated, before)

    if m.send(h, bkmCalcPageRect, nullPointer, pmTrue) != pmFalse ||
        m.send(h, bkmCalcPageRect, truncated, pmFalse) != pmFalse ||
        !bytes.Equal(m.read(truncated, len(before)), before) {
        t.Fatal("accepted a partial RECTL or modified the caller's bytes")
    }
}

// bookSizeWindow reads the page position and dimensions through the guest
// WinQueryWindowPos interface, including signed coordinates and its HWND.
func bookSizeWindow(t *testing.T, m *Machine, window int) image.Rectangle {
    t.Helper()

    if callOrdinal(t, m, "PMWIN.837", window, bookSizeRecord) != pmTrue {
        t.Fatalf("WinQueryWindowPos failed for %#x", window)
    }

    swp := swpRequest(m.read(bookSizeRecord, swpBytes))

    if swp[0] != window {
        t.Fatalf("SWP returned HWND %#x for %#x", swp[0], window)
    }

    x, y := int(int32(swp[2])), int(int32(swp[3]))

    return image.Rect(x, y, x + swp[4], y + swp[5])
}

// bookSizeArea asks the stock class what a notebook child should occupy.
func bookSizeArea(t *testing.T, m *Machine, h int) image.Rectangle {
    t.Helper()

    m.putGPIRect(bookTestRecord, m.clientRect(h))

    if m.send(h, bkmCalcPageRect, bookTestRecord, pmTrue) != pmTrue {
        t.Fatalf("no page area for notebook %#x", h)
    }

    return m.gpiRect(bookTestRecord)
}

// TestNotebookSizeNotifications exercises a registered owner and three
// page dialogs. The inactive page shares its window with a second ID.
// The manual page keeps its own rectangle throughout the resize.
func TestNotebookSizeNotifications(t *testing.T) {
    const (
        active       = bookTestFirst
        inactive     = active + 1
        shared       = inactive + 1
        manual       = shared + 1
        ownerID      = 791 // An explicit owner other than the notebook's parent.
        expectedCode = 131 // BKN_NEWPAGESIZE in PMSTDDLG.H.
        numWindows   = 1   // One SWP in the WinSetMultWindowPos array.
        observerSlot = 0   // One observer shared between the owner and both page windows.
    )

    m := newCallbackMachine(t, nil)
    h := testNotebook(t, m, bookSizeAuto)
    owner := m.addSystemControl(ownerID, wcStatic, wsVisible, "", bookSizeOrigin, bookSizeOrigin, registryWidth, registryHeight)

    var calls []event
    var positioned []int

    record := func(m *Machine, p params) int {
        switch p[1] {
            case wmControl, size:
                calls = append(calls, event{p[0], p[1], p[2], p[3]})

            case wmWindowPosChanged:
                swp := swpRequest(m.read(p[2], swpBytes))
                positioned = append(positioned, swp[0])
        }

        return pmFalse
    }

    child := dialogItem{ID: bookTestChild, Class: wcStatic, Style: wsVisible}
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog([]dialogItem{child}, wsVisible)}
    m.imports = []boundImport{{flatExport: &flatExport{name: "PageObserver", call: record}}}
    m.owners[h] = owner
    m.procs[owner] = trapAddress(observerSlot)
    load := params{h, h, trapAddress(observerSlot), nullHandle, registryDialogID}
    first := m.loadDialog(load)
    second := m.loadDialog(load)
    fixed := m.loadDialog(load)

    for _, style := range []int{bookSizeAuto, bookSizeAuto, bkaMajor} {
        m.send(h, bkmInsertPage, bookTestNoPage, style | bkaLast << wordBits)
    }

    original := bookSizeWindow(t, m, fixed)
    initial := bookSizeArea(t, m, h)

    m.send(h, bkmSetPageWindowHWND, active, first)
    m.words(bookTestRecord, bookTestBytes, bfaPageFromHWND)
    m.words(bookTestRecord + bpiWindow, second)
    m.send(h, bkmSetPageInfo, inactive, bookTestRecord)
    m.send(h, bkmSetPageWindowHWND, shared, second)
    m.send(h, bkmSetPageWindowHWND, manual, fixed)
    m.send(h, bkmTurnToPage, active, unusedParam)

    if bookSizeWindow(t, m, first) != initial || bookSizeWindow(t, m, second) != initial ||
        bookSizeWindow(t, m, fixed) != original {
        t.Fatal("association did not position just the two automatic pages")
    }

    calls = nil
    positioned = nil

    m.words(bookSizeRecord, swpSize, bookResizeHeight, bookResizeWidth, unusedParam, unusedParam, hwndTop, h)

    if callOrdinal(t, m, "PMWIN.863", unusedParam, bookSizeRecord, numWindows) != pmTrue {
        t.Fatal("WinSetMultWindowPos failed")
    }

    area := bookSizeArea(t, m, h)
    oldSize := initial.Dx() | initial.Dy() << wordBits
    newSize := area.Dx() | area.Dy() << wordBits
    expected := []event{
        {owner, wmControl, m.windowID(h) | expectedCode << wordBits, h},
        {first, size, oldSize, newSize},
        {second, size, oldSize, newSize},
    }

    if !slices.Equal(calls, expected) || !slices.Equal(positioned, []int{first, second}) {
        t.Fatalf("owner and child messages %v, positioned %v, want %v", calls, positioned, expected)
    }

    if area == initial || bookSizeWindow(t, m, first) != area || bookSizeWindow(t, m, second) != area ||
        bookSizeWindow(t, m, fixed) != original {
        t.Fatal("active, shared or manual page geometry changed incorrectly")
    }

    calls = nil
    positioned = nil

    callOrdinal(t, m, "PMWIN.875", h, hwndTop, unusedParam, unusedParam, bookResizeWidth, bookResizeHeight, swpSize)

    if len(calls) != 0 || len(positioned) != 0 {
        t.Fatal("a redundant SWP_SIZE sent notifications")
    }
}

// TestNotebookSizeDeferred resizes before the first accepted turn. The
// dialog must be initialized once, then placed using the current page area,
// even though WM_INITDLG inserted another page and moved the page slice.
func TestNotebookSizeDeferred(t *testing.T) {
    const (
        first  = bookTestFirst
        later  = first + 1
        record = bookTestRecord
    )

    m, h, template := notebookDialogMachine(t)

    m.send(h, bkmTurnToPage, first, unusedParam)
    m.send(h, bkmInsertPage, bookTestNoPage, bookSizeAuto | bkaLast << wordBits)
    m.write(bookTestTemplate, template)
    m.words(bookTestInit, bookTestNever, later)
    m.words(record, bookTestBytes, bfaPageFromDlgTemplate, pmFalse)
    m.words(record + bpiProcedure, trapAddress(bookTestDialogProc))
    m.words(record + bpiCreation, bookTestInit, bookTestTemplate)

    if m.send(h, bkmSetPageInfo, later, record) != pmTrue {
        t.Fatal("deferred page was rejected")
    }

    callOrdinal(t, m, "PMWIN.875", h, hwndTop, unusedParam, unusedParam, bookResizeWidth, bookResizeHeight, swpSize)
    m.words(bookTestVeto, pmTrue)
    m.send(h, bkmTurnToPage, later, unusedParam)

    if m.word(bookTestInit) != bookTestNever || m.send(h, bkmQueryPageWindowHWND, later, unusedParam) != nullHandle {
        t.Fatal("resizing or vetoing the page instantiated a deferred dialog")
    }

    m.words(bookTestVeto, pmFalse)
    m.send(h, bkmTurnToPage, later, unusedParam)

    window := m.send(h, bkmQueryPageWindowHWND, later, unusedParam)

    if m.word(bookTestInit) != bookTestOnce || window == nullHandle || m.word(bookTestSelected) != window ||
        bookSizeWindow(t, m, window) != bookSizeArea(t, m, h) {
        t.Fatal("deferred page did not retain its current placement after WM_INITDLG")
    }
}

// TestNotebookSizeReentry replaces a page from the owner's WM_CONTROL
// callback. The original association must never be used after that call.
func TestNotebookSizeReentry(t *testing.T) {
    const (
        pageID    = bookTestFirst
        firstID   = 704 // Sibling HWNDs relative to the notebook's parent.
        secondID  = firstID + 1
        offsetX   = 37
        offsetY   = 29
        ownerSlot = 0  // First import trap in this machine.
        labels    = 44 // Width of the bound right-side tab column in PM pels.
    )

    m := newCallbackMachine(t, nil)
    h := testNotebook(t, m, bookSizeAuto)
    m.values[pair{h, qwlStyle}] = wsVisible | bksSpiralBind
    first := m.addSystemControl(firstID, wcStatic, wsVisible, "", bookSizeOrigin, bookSizeOrigin, registryWidth, registryHeight)
    second := m.addSystemControl(secondID, wcStatic, wsVisible, "", bookSizeOrigin, bookSizeOrigin, registryWidth, registryHeight)

    var observed []image.Rectangle

    replace := func(m *Machine, p params) int {
        if p[1] == wmControl && p[2] >> wordBits == bknNewPageSize {
            observed = append(observed, bookSizeArea(t, m, p[3]))

            m.send(p[3], bkmSetPageWindowHWND, pageID, second)
        }

        return pmTrue
    }

    callOrdinal(t, m, "PMWIN.875", h, hwndTop, offsetX, offsetY, unusedParam, unusedParam, swpMove)
    m.send(h, bkmSetPageWindowHWND, pageID, first)

    offset := image.Pt(offsetX, offsetY)
    initial := bookSizeWindow(t, m, first)

    if initial != bookSizeArea(t, m, h).Add(offset) {
        t.Fatal("parent-relative placement ignored the notebook origin")
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "ReplacePage", call: replace}}}
    m.procs[m.clientHWND] = trapAddress(ownerSlot)

    callOrdinal(t, m, "PMWIN.875", h, hwndTop, unusedParam, unusedParam, bookResizeWidth, bookResizeHeight, swpSize)

    resized := bookSizeArea(t, m, h)

    if bookSizeWindow(t, m, first) != initial || bookSizeWindow(t, m, second) != resized.Add(offset) {
        t.Fatal("automatic placement used a stale page after the callback")
    }

    //the second call describes the same trim and should be a no-op
    m.send(h, bkmSetDimensions, labels | registryHeight << wordBits, bkaMajorTab)
    m.send(h, bkmSetDimensions, labels | registryHeight << wordBits, bkaMajorTab)

    changed := bookSizeArea(t, m, h)

    if changed == resized || !slices.Equal(observed, []image.Rectangle{resized, changed}) ||
        bookSizeWindow(t, m, second) != changed.Add(offset) || bookSizeWindow(t, m, first) != initial {
        t.Fatalf("owner observed %v, expected [%v %v]", observed, resized, changed)
    }
}

// TestNotebookSizeCollection checks that collecting program-created pages
// leaves the actual HWND and the guest's child offsets unchanged, even if
// a child extends beyond the page. Input must clip at the page boundary.
func TestNotebookSizeCollection(t *testing.T) {
    const (
        pageID   = bookTestFirst
        windowID = 721
        childID  = windowID + 1
        x        = 34
        y        = 17
        inset    = 3
    )

    for _, style := range []int{bookSizeAuto, bkaMajor} {
        m := newAPIMachine(t)
        h := testNotebook(t, m, style)
        window := m.addSystemControl(windowID, wcStatic, wsVisible, "", x, y, registryWidth, registryHeight)
        child := m.addSystemControl(childID, wcButton, bsPushButton, "Child", inset, inset, bookResizeWidth, registryHeight)
        m.parents[window] = h
        m.parents[child] = window

        m.send(h, bkmSetPageWindowHWND, pageID, window)

        before := bookSizeWindow(t, m, window)

        m.collectBookPages()

        if got := bookSizeWindow(t, m, window); got != before {
            t.Fatalf("collecting an oversized child changed page %v to %v", before, got)
        }

        if style == bkaMajor && before.Min != image.Pt(x, y) {
            t.Fatal("manual child positioning was ignored")
        }

        _, items := m.bookLayout(m.dialogItems[0], m.books[h])

        if len(items) != singleUnit || items[0].Handle != child || items[0].X != before.Min.X + inset ||
            items[0].Y != before.Min.Y + inset || m.controlArea(items[0]).Max.X != before.Max.X {
            t.Fatalf("incorrect translated or clipped child for %v", before)
        }
    }
}
