package pm

import (
    "image"
    "slices"
    "testing"
)

// TestUpdateRegionGuest walks an asynchronous paint through real x86
// import traps. The two RECTLs surround a gap that the caller may draw in.
func TestUpdateRegionGuest(t *testing.T) {
    //zero-based flat import slots in the test program
    const (
        create = iota
        invalidate
        query
        exclude
        validate
        enumerate
        destroyRegion
    )

    const (
        firstRect   = 1              // RGNRECT.ircStart is one-based.
        countOffset = 2 * dwordBytes // RGNRECT.crcReturned.
        leftTop     = 1              // RECTDIR_LFRT_TOPBOT.
        noRects     = 0              // Empty HRGN and count-only query.
        onePaint    = 1              // WM_PAINT coalesces for a single target.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{
        "PMGPI.370", "PMWIN.766", "PMWIN.832", "PMWIN.742",
        "PMWIN.896", "PMGPI.587", "PMGPI.611",
    }

    m.bindImports(m.Image.Imports)

    hwnd := m.clientHWND
    ps := m.winGetPS(params{hwnd})
    bands := []image.Rectangle{image.Rect(1, 2, 7, 13), image.Rect(12, 2, 18, 13)}

    for i, band := range bands {
        m.putGPIRect(rasterPage + i * rectBytes, band)
    }

    src := m.invoke(trapAddress(create), ps, len(bands), rasterPage)
    snapshot := m.invoke(trapAddress(create), ps, noRects, nullPointer)

    if ps == nullHandle || src == nullHandle || snapshot == nullHandle ||
        m.invoke(trapAddress(invalidate), hwnd, src, pmFalse) != pmTrue ||
        m.invoke(trapAddress(destroyRegion), ps, src) != pmTrue ||
        m.invoke(trapAddress(query), hwnd, snapshot) != regionComplex {
        t.Fatal("the window did not retain independent damage after GpiDestroyRegion")
    }

    m.words(rasterPage, firstRect, noRects, noRects, leftTop)

    if m.invoke(trapAddress(enumerate), ps, snapshot, nullPointer, rasterPage, nullPointer) != pmTrue ||
        m.word(rasterPage + countOffset) != len(bands) || !slices.Equal(m.regionParts(snapshot), bands) {
        t.Fatal("the queried HRGN lost a band")
    }

    if m.invoke(trapAddress(exclude), ps, hwnd) != regionComplex ||
        len(m.queue) != onePaint || !slices.Equal(m.updateParts(hwnd), bands) {
        t.Fatal("WinExcludeUpdateRegion consumed the pending paint")
    }

    if m.invoke(trapAddress(validate), hwnd, snapshot, pmFalse) != pmTrue ||
        len(m.queue) != 0 || !slices.Equal(m.regionParts(snapshot), bands) ||
        m.invoke(trapAddress(destroyRegion), ps, snapshot) != pmTrue {
        t.Fatal("WinValidateRegion failed or took ownership of its input")
    }

    if m.gpiQueryClipBox(params{ps, rasterPage}) != regionComplex {
        t.Fatal("validating the window reset the independent PS clip")
    }
}

// TestExcludeUpdatePixels checks every pel of a clipped fill. A hole in
// pending damage remains drawable, and the second PS stays independent.
func TestExcludeUpdatePixels(t *testing.T) {
    const (
        exclude = "PMWIN.742" // WinExcludeUpdateRegion.
        ink     = clrRed
    )

    m := newAPIMachine(t)
    hwnd := m.clientHWND
    ps := m.winGetPS(params{hwnd})
    other := m.winGetPS(params{hwnd})
    area := image.Rect(5, 6, 33, 39)
    hole := image.Rect(7, 14, 24, 33)
    id := m.next()

    m.putGPIRect(rasterPage, area)
    m.winInvalidateRect(params{hwnd, rasterPage})
    m.replaceRegion(id, []image.Rectangle{hole})

    if m.winValidateRegion(params{hwnd, id}) != pmTrue ||
        callOrdinal(t, m, exclude, ps, hwnd) != regionComplex {
        t.Fatal("the center of the damage was not validated")
    }

    clip := m.gpiQueryClipRegion(params{ps})

    if clip == nullHandle || m.gpiQueryClipRegion(params{other}) != nullHandle ||
        callOrdinal(t, m, exclude, ps, hwnd) != regionComplex || m.gpiQueryClipRegion(params{ps}) != clip {
        t.Fatal("exclusion replaced or leaked its clip")
    }

    m.winValidateRect(params{hwnd, nullPointer})
    m.putGPIRect(rasterPage, m.clientRect(hwnd))
    m.winFillRect(params{ps, rasterPage, ink})

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            pt := image.Pt(x, y)
            drawn := m.surface.image.RGBAAt(x, apiSurfaceExtent - 1 - y).A != 0

            if drawn != (!pt.In(area) || pt.In(hole)) {
                t.Fatalf("wrong fill at %v, drawn=%v", pt, drawn)
            }
        }
    }

    if m.winReleasePS(params{ps}) != pmTrue || m.regionType(clip) != regionError {
        t.Fatal("releasing the PS retained its implicit clip")
    }
}

// TestValidateRegionSnapshot protects newer damage even after a previous
// complete validation. Only a successful new query may refresh the snapshot.
func TestValidateRegionSnapshot(t *testing.T) {
    m := newAPIMachine(t)
    hwnd, id := m.clientHWND, m.next()
    ps := m.winGetPS(params{hwnd})

    m.replaceRegion(id, nil)
    m.winInvalidateRegion(params{hwnd, nullHandle})

    if m.winQueryUpdateRegion(params{hwnd, id}) != regionRectangle ||
        m.winValidateRegion(params{hwnd, id}) != pmTrue || len(m.queue) != 0 {
        t.Fatal("a stable complete update was not validated")
    }

    m.winInvalidateRegion(params{hwnd, nullHandle})

    checkGPIError(t, m, m.winQueryUpdateRegion(params{hwnd, nullHandle}), regionError, pmerrInvRegion)
    checkGPIError(t, m, m.winQueryUpdateRect(params{hwnd, bitmapTestInvalid}), pmFalse, pmerrInvRect)

    if m.winExcludeUpdateRegion(params{ps, hwnd}) != regionEmpty ||
        m.winValidateRegion(params{hwnd, id}) != pmTrue || m.winValidateRect(params{hwnd, nullPointer}) != pmTrue ||
        len(m.queue) == 0 || m.winQueryUpdateRect(params{hwnd, rasterPage}) != pmTrue {
        t.Fatal("a failed query or clip exclusion authorized a stale validation")
    }

    if m.winValidateRegion(params{hwnd, id}) != pmTrue || len(m.queue) != 0 {
        t.Fatal("a fresh WinQueryUpdateRect did not authorize validation")
    }
}

// TestValidateRegionDescendants checks both propagation modes, translation
// through multiple origins and HRGNs created on the suspended owner's PS.
func TestValidateRegionDescendants(t *testing.T) {
    const (
        side      = 8 // The child spans two adjacent four-pel strips.
        half      = side / 2
        left      = 11 // Nonzero offsets in the parent.
        bottom    = 3
        onePaint  = 1
        twoPaints = 2
        noRects   = 0 // Create an empty region.
    )

    m := newAPIMachine(t)
    owner := m.Presentation
    parent, child, grandchild := owner.clientHWND, owner.next(), owner.next()
    owner.parents[child], owner.parents[grandchild] = parent, child
    owner.origins[child], owner.origins[grandchild] = pair{left, bottom}, pair{half, 0}
    owner.sizes[child], owner.sizes[grandchild] = pair{side, side}, pair{half, side}
    owner.values[pair{parent, qwlStyle}] = wsVisible | wsClipChildren

    m.pushFrame()

    dialog := m.Presentation
    ps := callOrdinal(t, m, "PMWIN.757", parent)
    childPS := callOrdinal(t, m, "PMWIN.757", child)
    id := callOrdinal(t, m, "PMGPI.370", ps, noRects, nullPointer)

    if ps == nullHandle || id == nullHandle || owner.regionType(id) != regionEmpty {
        t.Fatal("the owner did not receive its empty region")
    }

    m.winInvalidateRegion(params{parent, nullHandle, pmTrue})

    if m.winValidateRegion(params{parent, id, pmTrue}) != pmTrue ||
        m.winQueryUpdateRegion(params{parent, id}) != regionRectangle ||
        m.winValidateRegion(params{parent, id, pmFalse}) != pmTrue ||
        len(owner.queue) != twoPaints {
        t.Fatal("an empty region or WS_CLIPCHILDREN lost descendant damage")
    }

    //a band extending above the child covers only its right half
    band := image.Rect(left + half, bottom, left + side, apiSurfaceExtent)

    owner.replaceRegion(id, []image.Rectangle{band})

    if m.winValidateRegion(params{parent, id, pmTrue}) != pmTrue || len(owner.queue) != onePaint ||
        m.winQueryUpdateRegion(params{child, id}) != regionRectangle || owner.regions[id] != image.Rect(0, 0, half, side) ||
        callOrdinal(t, m, "PMWIN.742", childPS, child) != regionRectangle ||
        owner.values[pair{childPS, psClipRegion}] == nullHandle || m.Presentation != dialog || len(dialog.queue) != 0 {
        t.Fatal("a nested update crossed the wrong window, origin or PS")
    }

    owner.values[pair{parent, qwlStyle}] = wsVisible

    owner.replaceRegion(id, []image.Rectangle{owner.windowRect(child)})

    if m.winValidateRegion(params{parent, id, pmFalse}) != pmTrue || len(owner.queue) != 0 {
        t.Fatal("the unclipped child was not validated implicitly")
    }
}

// TestExcludeUpdateDevice checks a selected memory bitmap and a previously
// installed HRGN. The clip survives deselection in device coordinates.
func TestExcludeUpdateDevice(t *testing.T) {
    const (
        left  = 1 // Omit one full column from the bitmap.
        extra = 3 // Application clip extends beyond the bitmap.
    )

    m := newAPIMachine(t)
    hwnd := m.clientHWND
    ps, _ := bitmapTestSpace(t, m, bitmapBGR)
    clip := m.next()
    limit := image.Rect(0, 0, bitmapTestWidth + extra, bitmapTestHeight)
    damage := image.Rect(0, 0, left, bitmapTestHeight)
    remaining := image.Rect(left, 0, bitmapTestWidth, bitmapTestHeight)
    last := image.Rect(left, 0, bitmapTestWidth - 1, bitmapTestHeight - 1)

    m.replaceRegion(clip, []image.Rectangle{limit})
    m.gpiSetClipRegion(params{ps, clip})
    m.putGPIRect(rasterPage, damage)
    m.winInvalidateRect(params{hwnd, rasterPage})

    if m.winExcludeUpdateRegion(params{ps, hwnd}) != regionRectangle ||
        m.gpiQueryClipBox(params{ps, rasterPage}) != regionRectangle || m.gpiRect(rasterPage) != last {
        t.Fatal("clip bounds did not match the selected bitmap")
    }

    limit.Min.X = left

    if m.gpiSetClipRegion(params{ps, nullHandle, rasterPage}) != regionRectangle ||
        m.word(rasterPage) != clip || m.regions[clip] != limit {
        t.Fatal("the clip was replaced or permanently cropped to the selected bitmap")
    }

    if m.winExcludeUpdateRegion(params{ps, hwnd}) != regionRectangle ||
        m.regions[m.gpiQueryClipRegion(params{ps})] != remaining {
        t.Fatal("the implicit clip did not start at the device bounds")
    }
}

// TestUpdateRegionFailures checks empty, null and destroyed handles,
// malformed flags and unreadable rectangles without losing a paint.
func TestUpdateRegionFailures(t *testing.T) {
    const (
        reserved = 2 // Neither TRUE nor FALSE.
        onePaint = 1
    )

    m := newAPIMachine(t)
    hwnd, id := m.clientHWND, m.next()
    ps := m.winGetPS(params{hwnd})

    m.replaceRegion(id, nil)

    if m.winExcludeUpdateRegion(params{ps, hwnd}) != regionRectangle ||
        m.gpiQueryClipRegion(params{ps}) != nullHandle {
        t.Fatal("empty damage installed an application clip")
    }

    m.winInvalidateRegion(params{hwnd, nullHandle})

    checkGPIError(t, m, m.winValidateRegion(params{hwnd, nullHandle}), pmFalse, pmerrInvRegion)
    checkGPIError(t, m, m.winValidateRegion(params{hwnd, id, reserved}), pmFalse, pmerrInvalidFlag)
    checkGPIError(t, m, m.winInvalidateRegion(params{hwnd, id, reserved}), pmFalse, pmerrInvalidFlag)
    checkGPIError(t, m, m.winInvalidateRect(params{hwnd, nullPointer, reserved}), pmFalse, pmerrInvalidFlag)
    checkGPIError(t, m, m.winValidateRect(params{hwnd, nullPointer, reserved}), pmFalse, pmerrInvalidFlag)
    checkGPIError(t, m, m.winInvalidateRect(params{hwnd, bitmapTestInvalid}), pmFalse, pmerrInvRect)
    checkGPIError(t, m, m.winValidateRect(params{hwnd, bitmapTestInvalid}), pmFalse, pmerrInvRect)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{nullHandle, hwnd}), regionError, pmerrInvHPS)

    m.destroying[hwnd] = true

    checkGPIError(t, m, m.winValidateRegion(params{hwnd, id}), pmFalse, pmerrInvalidHWND)
    checkGPIError(t, m, m.winInvalidateRegion(params{hwnd, id}), pmFalse, pmerrInvalidHWND)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{ps, hwnd}), regionError, pmerrInvalidHWND)
    delete(m.destroying, hwnd)
    m.gpiDestroyRegion(params{ps, id})
    m.winReleasePS(params{ps})
    checkGPIError(t, m, m.winValidateRegion(params{hwnd, id}), pmFalse, pmerrInvRegion)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{ps, hwnd}), regionError, pmerrInvHPS)

    if len(m.queue) != onePaint || !m.updates[hwnd].full || len(m.regions) != 0 {
        t.Fatal("a rejected operation changed the pending damage or left a clip")
    }
}

// TestValidateRegionBudget splits a child and a selected clip into more
// than the GPI rectangle budget. Neither the parent nor the PS may change.
func TestValidateRegionBudget(t *testing.T) {
    const (
        pitch  = 2 // Alternate one-pel columns and gaps.
        height = 3 // Splitting the middle row doubles the column count.
        middle = 1
        width  = maxRegionParts * pitch
    )

    m := newAPIMachine(t)
    parent, child := m.clientHWND, m.next()
    m.sizes[parent] = pair{width, height}
    m.sizes[child] = m.sizes[parent]
    m.parents[child] = parent

    mask, clip := m.next(), m.next()
    ps := m.winGetPS(params{parent})
    row := image.Rect(0, middle, width, middle + 1)
    columns := make([]image.Rectangle, maxRegionParts)

    for i := range columns {
        x := i * pitch
        columns[i] = image.Rect(x, 0, x + 1, height)
    }

    m.replaceRegion(mask, []image.Rectangle{row})
    m.replaceRegion(clip, slices.Clone(columns))
    m.invalidateParts(parent, []image.Rectangle{row})
    m.invalidateParts(child, slices.Clone(columns))
    m.gpiSetClipRegion(params{ps, clip})

    before := queuedEvents(m.queue)

    checkGPIError(t, m, m.winValidateRegion(params{parent, mask, pmTrue}), pmFalse, pmerrResourceDepletion)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{ps, parent}), regionError, pmerrResourceDepletion)

    if !slices.Equal(queuedEvents(m.queue), before) || !slices.Equal(m.updateParts(parent), []image.Rectangle{row}) ||
        !slices.Equal(m.updateParts(child), columns) || !slices.Equal(m.regionParts(clip), columns) {
        t.Fatal("an over-budget operation partially applied its subtraction")
    }
}

// TestValidateRegionRequeue protects a pending partial update when the
// guest removes its old paint and fills the queue with unrelated input.
func TestValidateRegionRequeue(t *testing.T) {
    m := newAPIMachine(t)
    hwnd, id := m.clientHWND, m.next()
    damage := image.Rect(1, 3, 18, 16)
    cut := image.Rect(1, 3, 9, 16)
    rest := image.Rect(9, 3, 18, 16)

    m.replaceRegion(id, []image.Rectangle{cut})
    m.invalidateParts(hwnd, []image.Rectangle{damage})
    m.retrieveMessage(true)

    for len(m.queue) < maxQueuedMessages {
        m.post(event{hwnd, wmMouseMove})
    }

    checkGPIError(t, m, m.winValidateRegion(params{hwnd, id}), pmFalse, pmerrResourceDepletion)

    if !slices.Equal(m.updateParts(hwnd), []image.Rectangle{damage}) || len(m.queue) != maxQueuedMessages {
        t.Fatal("a refused partial validation dropped damage or input")
    }

    m.retrieveMessage(true)
    m.putGPIRect(rasterPage, cut)

    if m.winValidateRect(params{hwnd, rasterPage}) != pmTrue || len(m.queue) != maxQueuedMessages ||
        m.queue[maxQueuedMessages - 1].event != (event{hwnd, paint}) ||
        !slices.Equal(m.updateParts(hwnd), []image.Rectangle{rest}) {
        t.Fatal("the remaining damage was not queued once a slot became available")
    }
}

// TestUpdateRegionDestroyed verifies that the ended window lifetime cannot
// be extended by passing its old handle or cached PS back through PMWIN.
func TestUpdateRegionDestroyed(t *testing.T) {
    const (
        class         = systemClassPrefix | wcStatic
        callerRegions = 1  // The input HRGN outlives its child window.
        side          = 12 // Square child extent in pels.
        origin        = 0  // Align the child with its parent's lower left corner.
    )

    m := newAPIMachine(t)
    child := m.winCreateWindow(params{
        m.clientHWND, class, nullPointer, wsVisible, origin, origin, side, side,
    })
    ps := m.winGetPS(params{child})
    other := m.winGetPS(params{m.clientHWND})
    id := m.next()

    m.replaceRegion(id, []image.Rectangle{m.clientRect(child)})
    m.winInvalidateRegion(params{child, id})

    if child == nullHandle || ps == nullHandle || m.winExcludeUpdateRegion(params{ps, child}) != regionEmpty ||
        m.winDestroyWindow(params{child}) != pmTrue {
        t.Fatal("the child did not complete its normal window lifetime")
    }

    checkGPIError(t, m, m.winValidateRegion(params{child, id}), pmFalse, pmerrInvalidHWND)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{other, child}), regionError, pmerrInvalidHWND)
    checkGPIError(t, m, m.winExcludeUpdateRegion(params{ps, m.clientHWND}), regionError, pmerrInvHPS)

    if _, pending := m.updates[child]; pending || len(m.regions) != callerRegions || m.regionType(id) != regionRectangle {
        t.Fatal("the child retained a paint or clip, or released the caller's HRGN")
    }
}
