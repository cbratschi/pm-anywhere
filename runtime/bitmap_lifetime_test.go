package pm

import "testing"

// TestBitmapSelection reserves an HBITMAP once, even when a second call
// names the very same memory DC. A failed selection cannot release either
// bitmap or replace the existing selection.
func TestBitmapSelection(t *testing.T) {
    m := newAPIMachine(t)
    first, a := bitmapTestSpace(t, m, bitmapBGR)
    second, b := bitmapTestSpace(t, m, bitmapIndexed)

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", first, a), gpiAltError, pmerrBitmapInUse)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", second, a), gpiAltError, pmerrBitmapInUse)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", a), pmFalse, pmerrBitmapIsSelected)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", nullHandle), pmFalse, pmerrInvHBitmap)

    if callOrdinal(t, m, "PMGPI.506", first, nullHandle) != a ||
        callOrdinal(t, m, "PMGPI.506", second, a) != b ||
        callOrdinal(t, m, "PMGPI.371", b) != pmTrue ||
        callOrdinal(t, m, "PMGPI.506", second, nullHandle) != a ||
        callOrdinal(t, m, "PMGPI.371", a) != pmTrue {
        t.Fatal("a failed selection displaced a bitmap or prevented later release")
    }
}

// TestBitmapReservationFrames exercises active and suspended presentations
// in both directions using their real memory PS handles.
func TestBitmapReservationFrames(t *testing.T) {
    const tag = defaultSetID + 1

    m := newAPIMachine(t)
    first, a := bitmapTestSpace(t, m, bitmapBGR)

    m.pushFrame()
    m.pushFrame()

    dialog := m.Presentation
    second, b := bitmapTestSpace(t, m, bitmapIndexed)

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", second, a, tag), pmFalse, pmerrBitmapInUse)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", a), pmFalse, pmerrBitmapIsSelected)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", first, b), gpiAltError, pmerrBitmapInUse)

    if callOrdinal(t, m, "PMGPI.506", first, nullHandle) != a ||
        callOrdinal(t, m, "PMGPI.508", first, a, tag) != pmTrue {
        t.Fatal("the suspended owner could not tag its released bitmap")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", second, a, tag), pmFalse, pmerrBitmapInUse)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", second, a), gpiAltError, pmerrBitmapInUse)

    if callOrdinal(t, m, "PMGPI.371", a) != pmFalse ||
        callOrdinal(t, m, "PMGPI.378", first, tag) != pmTrue ||
        callOrdinal(t, m, "PMGPI.506", second, a) != b ||
        m.Presentation != dialog {
        t.Fatal("a foreign tag was lost or remained after explicit release")
    }
}

// TestBitmapPaintReservation keeps the original memory selection and saved
// pattern alive while WinBeginPaint temporarily attaches the PS to a window.
func TestBitmapPaintReservation(t *testing.T) {
    const tag = defaultSetID + 1

    m := newAPIMachine(t)
    first, a := bitmapTestSpace(t, m, bitmapBGR)
    second, b := bitmapTestSpace(t, m, bitmapIndexed)

    if callOrdinal(t, m, "PMGPI.506", second, nullHandle) != b ||
        callOrdinal(t, m, "PMGPI.508", first, b, tag) != pmTrue {
        t.Fatal("could not install a pattern in the first PS")
    }

    level := callOrdinal(t, m, "PMGPI.501", first)

    const failedSave = 0 // GPI_ERROR from GpiSavePS.

    if level == failedSave || callOrdinal(t, m, "PMGPI.378", first, tag) != pmTrue ||
        callOrdinal(t, m, "PMWIN.703", m.clientHWND, first, nullPointer) != first {
        t.Fatal("could not begin painting with the memory PS")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.371", a), pmFalse, pmerrBitmapIsSelected)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.506", second, b), gpiAltError, pmerrBitmapInUse)

    if callOrdinal(t, m, "PMWIN.738", first) != pmTrue ||
        callOrdinal(t, m, "PMGPI.499", first, level) != pmTrue ||
        callOrdinal(t, m, "PMGPI.506", first, nullHandle) != a ||
        callOrdinal(t, m, "PMGPI.371", b) != pmFalse ||
        callOrdinal(t, m, "PMGPI.378", first, tag) != pmTrue ||
        callOrdinal(t, m, "PMGPI.371", b) != pmTrue {
        t.Fatal("WinEndPaint failed to restore the memory bitmap or pattern")
    }
}

// TestBitmapPatternErrors checks that logical IDs are local and reserved
// for a single font or pattern until the caller releases the tag.
func TestBitmapPatternErrors(t *testing.T) {
    const tag = defaultSetID + 1

    m := newAPIMachine(t)
    first, a := bitmapTestSpace(t, m, bitmapBGR)
    second, b := bitmapTestSpace(t, m, bitmapIndexed)

    if callOrdinal(t, m, "PMGPI.506", first, nullHandle) != a ||
        callOrdinal(t, m, "PMGPI.506", second, nullHandle) != b ||
        callOrdinal(t, m, "PMGPI.508", first, a, tag) != pmTrue {
        t.Fatal("could not reserve the first local ID")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", first, b, tag), pmFalse, pmerrSetIDInUse)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", second, b, defaultSetID), pmFalse, pmerrInvSetID)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", second, b, maxSetID + 1), pmFalse, pmerrInvSetID)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.508", second, nullHandle, tag), pmFalse, pmerrInvHBitmap)

    if callOrdinal(t, m, "PMGPI.508", second, b, tag) != pmTrue {
        t.Fatal("independent spaces could not use the same local ID")
    }
}
