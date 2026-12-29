package pm

import "testing"

// TestRegisteredWindowIdentity covers a desktop window and a second,
// initially hidden window that temporarily shares its ID. OS/2 stores
// QWS_ID on each HWND (PM2.INF topics 437, 2485 and 3227).
func TestRegisteredWindowIdentity(t *testing.T) {
    const (
        className = rasterPage + dwordBytes // Space after the inert guest procedure.
        extent    = 12                      // Equal square windows in PM pels.
        sharedID  = 0x4602                  // Nonzero identifier for both siblings.
        changedID = 0                       // Valid QWS_ID distinct from the shared nonzero ID.
        origin    = 0                       // Lower-left desktop corner.
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    m.write(className, []byte("RepeatedID\x00"))
    m.winRegisterClass(params{nullHandle, className, rasterPage})

    createWindow := func(parent int) int {
        t.Helper()

        h := m.winCreateWindow(params{
            parent,
            className,
            nullPointer,
            wsVisible,
            origin,
            origin,
            extent,
            extent,
            nullHandle,
            hwndTop,
            sharedID,
        })

        if h == nullHandle || m.winQueryWindowUShort(params{h, qwsID}) != sharedID {
            t.Fatal("missing initial window identity", h)
        }

        return h
    }

    main := createWindow(hwndDesktop)
    popup := createWindow(hwndObject)

    if m.winSetParent(params{popup, hwndDesktop, pmFalse}) != pmTrue ||
        m.winQueryWindowUShort(params{main, qwsID}) != sharedID ||
        m.winQueryWindowUShort(params{popup, qwsID}) != sharedID {
        t.Fatal("showing the popup changed a window's QWS_ID")
    }

    if m.winSetParent(params{popup, hwndObject, pmFalse}) != pmTrue ||
        m.winWindowFromID(params{hwndDesktop, sharedID}) != main ||
        m.winWindowFromID(params{hwndObject, sharedID}) != popup {
        t.Fatal("a unique window disappeared from its parent's index")
    }

    child := createWindow(hwndDesktop)

    if m.winSetWindowUShort(params{child, qwsID, changedID}) != pmTrue ||
        m.winWindowFromID(params{hwndDesktop, sharedID}) != main ||
        m.winWindowFromID(params{hwndDesktop, changedID}) != child ||
        m.winQueryWindowUShort(params{child, qwsID}) != changedID {
        t.Fatal("changing one ID removed its sibling")
    }

    other := createWindow(hwndDesktop)

    if m.winSetParent(params{main, child, pmFalse}) != pmTrue ||
        m.winWindowFromID(params{child, sharedID}) != main ||
        m.winWindowFromID(params{hwndDesktop, sharedID}) != other {
        t.Fatal("the obscured ID did not move under its new parent")
    }

    if m.winSetParent(params{main, hwndDesktop, pmFalse}) != pmTrue ||
        m.winDestroyWindow(params{main}) != pmTrue ||
        m.winWindowFromID(params{hwndDesktop, sharedID}) != other {
        t.Fatal("destroying one registered window lost the surviving sibling")
    }

    if _, retained := m.values[pair{main, qwsID}]; retained {
        t.Fatal("destroyed HWND retained identity storage")
    }
}
