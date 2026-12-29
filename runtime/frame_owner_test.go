package pm

import "testing"

// TestFrameOwner resolves a notification owner to its sibling in PM's
// parent hierarchy. Changing either relationship must take effect immediately.
func TestFrameOwner(t *testing.T) {
    const (
        queryWindow = "PMWIN.834"
        setOwner    = "PMWIN.864"
    )

    m := newAPIMachine(t)
    m.parents[m.frameHWND] = hwndDesktop
    m.parents[m.clientHWND] = m.frameHWND
    size := pair{apiSurfaceExtent, apiSurfaceExtent}
    child := routingChild(m, m.clientHWND, pair{}, size)
    other := routingChild(m, hwndDesktop, pair{}, size)
    layer := routingChild(m, hwndDesktop, pair{}, size)

    verify := func(owner, normalized int) {
        t.Helper()

        if callOrdinal(t, m, setOwner, layer, owner) != pmTrue ||
            callOrdinal(t, m, queryWindow, layer, qwOwner) != owner ||
            callOrdinal(t, m, queryWindow, layer, qwParent) != hwndDesktop ||
            callOrdinal(t, m, queryWindow, layer, qwFrameOwner) != normalized {
            t.Fatalf("owner %#x did not resolve to sibling %#x", owner, normalized)
        }
    }

    verify(other, other)
    verify(child, m.frameHWND)

    if m.winSetParent(params{child, other, pmFalse}) != pmTrue ||
        callOrdinal(t, m, queryWindow, layer, qwFrameOwner) != other {
        t.Fatal("reparenting left the previous normalized owner")
    }

    verify(nullHandle, nullHandle)

    m.owners[layer] = child
    m.parents[other] = child

    if callOrdinal(t, m, queryWindow, layer, qwFrameOwner) != nullHandle {
        t.Fatal("a cycle produced a synthetic sibling")
    }
}
