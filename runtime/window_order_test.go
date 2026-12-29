package pm

import (
    "image"
    "testing"
)

// TestWindowOrder exercises ordinary children through the same PM calls
// used for frames. Hit testing and window queries must see identical stacks.
func TestWindowOrder(t *testing.T) {
    const (
        extent = 32 // Three overlapping square children in PM pels.
        point  = extent / 2
        at     = rasterPage // Guest storage for one SWP.
    )

    m := newAPIMachine(t)
    parent := m.clientHWND
    size := pair{extent, extent}
    back := routingChild(m, parent, pair{}, size)
    middle := routingChild(m, parent, pair{}, size)
    front := routingChild(m, parent, pair{}, size)

    for _, child := range []int{back, middle, front} {
        m.procs[child] = nullPointer
    }

    walk := m.winBeginEnumWindows(params{parent})
    target := image.Pt(point, point)

    if walk == nullHandle || m.windowAt(parent, target, true) != front ||
        m.winQueryWindow(params{parent, qwBottom}) != back ||
        m.winGetNextWindow(params{walk}) != front {
        t.Fatal("the initial child stack or enumeration was reversed")
    }

    m.winSetWindowPos(params{front, hwndBottom, 0, 0, 0, 0, swpZOrder})
    m.winSetWindowPos(params{back, hwndTop, 0, 0, 0, 0, swpZOrder})

    if m.windowAt(parent, target, true) != back ||
        m.winQueryWindow(params{back, qwNext}) != middle ||
        m.winQueryWindow(params{front, qwPrev}) != middle ||
        m.winQueryWindowPos(params{middle, at}) != pmTrue {
        t.Fatal("moving both siblings did not change PM hit order")
    }

    swp := swpRequest(m.read(at, swpBytes))

    if swp[0] != middle || swp[1] != back || swp[6] != swpSize | swpMove | swpDeactivate {
        t.Fatal("WinQueryWindowPos did not describe the current placement", swp)
    }

    for _, want := range []int{middle, back, nullHandle, front, middle, back, nullHandle} {
        if got := m.winGetNextWindow(params{walk}); got != want {
            t.Fatalf("original snapshot lost or failed to wrap, got %#x want %#x", got, want)
        }
    }

    if m.winEndEnumWindows(params{walk}) != pmTrue ||
        m.winGetNextWindow(params{walk}) != nullHandle {
        t.Fatal("released enumeration still yielded an HWND")
    }

    m.winSetWindowPos(params{front, back, 0, 0, 0, 0, swpZOrder})

    if m.winQueryWindow(params{back, qwNext}) != front ||
        m.winQueryWindow(params{front, qwNext}) != middle ||
        m.winSetParent(params{front, middle, pmFalse}) != pmTrue ||
        m.winQueryWindow(params{back, qwNext}) != middle ||
        m.winQueryWindow(params{middle, qwTop}) != front {
        t.Fatal("relative placement or reparenting corrupted a sibling chain")
    }
}

// TestStaticProcedure checks the original class procedure, the independent
// default procedure and restoration via both subclass APIs.
func TestStaticProcedure(t *testing.T) {
    const (
        installed = 0x10340 // Synthetic subclass pointer, never executed.
        hitFrame  = wsVisible | ssFgndFrame
    )

    m := newAPIMachine(t)
    h := routingChild(m, m.clientHWND, pair{}, m.sizes[m.clientHWND])
    m.procs[h] = nullPointer
    m.systemClasses[h] = wcStatic
    m.values[pair{h, qwlStyle}] = hitFrame

    original := m.winQueryWindowPtr(params{h, qwpProc})
    callback := m.importAt(original)

    if original == nullPointer || callback == nil ||
        m.winSubclassWindow(params{h, installed}) != original ||
        m.winQueryWindowPtr(params{h, qwpProc}) != installed {
        t.Fatal("the class procedure was not a callable guest address")
    }

    hit := params{h, wmHitTest, unusedParam, unusedParam}

    if callback.call(m, hit) != htTransparent || m.winDefWindowProc(hit) != htNormal {
        t.Fatal("the class and default window procedures treated the border alike")
    }

    if m.winSubclassWindow(params{h, original}) != installed ||
        m.procs[h] != nullPointer ||
        m.winSetWindowPtr(params{h, qwpProc, installed}) != pmTrue ||
        m.winSetWindowPtr(params{h, qwpProc, original}) != pmTrue ||
        m.procs[h] != nullPointer ||
        m.send(h, wmHitTest, unusedParam, unusedParam) != htTransparent {
        t.Fatal("restoring the original did not restore WC_STATIC message handling")
    }
}
