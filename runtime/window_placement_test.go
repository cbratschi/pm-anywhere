package pm

import (
    "image"
    "testing"
)

// TestFrameRect checks both directions of the standard frame conversion.
// Manual child frames use their own client layout even before WinProcessDlg.
func TestFrameRect(t *testing.T) {
    const (
        calculate = "PMWIN.704" // WinCalcFrameRect.
        bounds    = rasterPage  // Packed four-LONG RECTL on the scratch page.
    )

    m := newAPIMachine(t)
    m.frameFlags = fcfDlgBorder | fcfTitleBar | fcfMenu
    client := image.Rect(-7, 11, 113, 63) // Signed, nonsquare bounds catch swapped coordinates.
    inset := image.Pt(systemValue(svCxDlgFrame), systemValue(svCyDlgFrame))
    header := systemValue(svCyTitleBar) + systemValue(svCyMenu) + systemValue(svCyBorder)
    outer := image.Rectangle{
        Min: client.Min.Sub(inset),
        Max: client.Max.Add(inset).Add(image.Pt(0, header)),
    }

    m.putGPIRect(bounds, client)

    if callOrdinal(t, m, calculate, m.frameHWND, bounds, pmFalse) != pmTrue || m.gpiRect(bounds) != outer {
        t.Fatal("standard frame trim was lost")
    }

    if callOrdinal(t, m, calculate, m.frameHWND, bounds, pmTrue) != pmTrue || m.gpiRect(bounds) != client {
        t.Fatal("standard frame conversion did not round-trip")
    }

    m.manualFrame = true
    secondary := m.next()
    m.systemClasses[secondary] = wcFrame
    m.parents[secondary] = hwndDesktop

    if callOrdinal(t, m, calculate, secondary, bounds, pmFalse) != pmTrue || m.gpiRect(bounds) != client {
        t.Fatal("valid secondary frame rejected or sized with the main frame decorations")
    }

    if callOrdinal(t, m, calculate, m.clientHWND, bounds, pmFalse) != pmFalse ||
        callOrdinal(t, m, calculate, secondary, nullPointer, pmTrue) != pmFalse {
        t.Fatal("accepted invalid frame or rectangle")
    }
}

// TestWindowPlacement saves a PMTree-style profile entry, destroys the
// original window and restores the entry into a new window on the same drive.
func TestWindowPlacement(t *testing.T) {
    const (
        store       = "PMWP.207"  // WinStoreWindowPos.
        restore     = "PMWP.208"  // WinRestoreWindowPos.
        attribute   = "PMWIN.938" // WinSetPresParam.
        application = rasterPage
        appName     = "Viewer"
        key         = application + len(appName) + 1 // Skip the terminating NUL.
        keyName     = "Main"
        value       = key + len(keyName) + 1
        foreground  = 0x286f92 // Distinct RGB components expose byte-order errors.
    )

    m := newAPIMachine(t)
    first, next := m.next(), m.next()
    origin := pair{-9, 17} // Part of the original window lies left of its parent.
    size := pair{91, 48}   // Deliberately nonsquare to detect swapped SWP fields.
    m.parents[first], m.parents[next] = m.clientHWND, m.clientHWND
    m.sizes[first], m.origins[first] = size, origin

    m.write(application, []byte(appName + "\x00"))
    m.write(key, []byte(keyName + "\x00"))
    m.words(value, foreground)

    if callOrdinal(t, m, attribute, first, ppForegroundColor, dwordBytes, value) != pmTrue ||
        callOrdinal(t, m, store, application, key, first) != pmTrue {
        t.Fatal("failed to save the window profile")
    }

    m.destroyWindow(first)
    m.write(key, []byte("main\x00"))

    if callOrdinal(t, m, restore, application, key, next) != pmFalse ||
        m.sizes[next] != (pair{}) || m.origins[next] != (pair{}) {
        t.Fatal("a different case matched the stored profile key")
    }

    m.write(key, []byte(keyName + "\x00"))

    if callOrdinal(t, m, restore, application, key, next) != pmTrue ||
        m.sizes[next] != size || m.origins[next] != origin {
        t.Fatal("the new window did not receive the saved geometry")
    }

    color, ok := m.presentationColor(next, ppForegroundColor, ppForegroundColorIndex)

    if !ok || color != foreground {
        t.Fatalf("restored foreground = %#x, present = %v", color, ok)
    }

    m.origins[next] = pair{}

    if callOrdinal(t, m, store, application, key, next) != pmTrue {
        t.Fatal("could not overwrite the stored position")
    }

    m.origins[next] = origin

    if callOrdinal(t, m, restore, application, key, next) != pmTrue || m.origins[next] != (pair{}) {
        t.Fatal("restore ignored the replacement record")
    }

    m.Drive = NewDrive()

    if callOrdinal(t, m, restore, application, key, next) != pmFalse ||
        callOrdinal(t, m, store, nullPointer, key, next) != pmFalse ||
        callOrdinal(t, m, store, application, key, nullHandle) != pmFalse {
        t.Fatal("profile data crossed drives or an invalid call succeeded")
    }
}
