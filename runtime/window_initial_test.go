package pm

import (
    "slices"
    "testing"
)

// TestWindowCreationAdjustment checks that a private class receives
// WM_ADJUSTWINDOWPOS after WM_CREATE and before its first paint. Its
// writable proposal changes both axes without an initial WM_SIZE.
func TestWindowCreationAdjustment(t *testing.T) {
    const (
        name           = rasterPage + swpBytes // Separate from the WinQueryWindowPos record.
        id             = 93                    // Private control ID.
        x              = 34
        y              = 17
        adjustedX      = 41
        adjustedY      = 13
        adjustedWidth  = 86
        adjustedHeight = 29
        cy             = dwordBytes // First SWP field after fl.
    )

    m := newCallbackMachine(t, nil)

    var sequence []int
    var old params

    observe := func(m *Machine, p params) int {
        sequence = append(sequence, p[1])

        switch p[1] {
            case create:
                old = queryPositionState(t, m, p[0])

            case positionAdjust:
                proposed := swpRequest(m.read(p[2], swpBytes))

                if proposed[0] != p[0] || proposed[1] != hwndTop || proposed[2] != x ||
                    proposed[3] != y || proposed[4] != registryWidth || proposed[5] != registryHeight ||
                    proposed[6] & positionPropose != positionPropose || p[3] != unusedParam {
                    t.Fatalf("wrong creation proposal %v", proposed)
                }

                m.words(p[2] + cy, adjustedHeight, adjustedWidth, adjustedY, adjustedX)

                return positionTag

            case positionChanged:
                checkPositionPair(t, m, p, old, positionPropose, positionTag)
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "InitialObserver", call: observe}}}

    m.write(name, []byte("InitialRectangle\x00"))

    if callOrdinal(t, m, "PMWIN.926", pmAnchor, name, trapAddress(positionObserver)) != pmTrue {
        t.Fatal("WinRegisterClass failed")
    }

    h := callOrdinal(
        t,
        m,
        "PMWIN.909",
        hwndDesktop,
        name,
        nullPointer,
        wsVisible,
        x,
        y,
        registryWidth,
        registryHeight,
        hwndDesktop,
        hwndTop,
        id,
        nullPointer,
    )

    if !slices.Equal(sequence, []int{create, positionAdjust, positionChanged}) ||
        m.origins[h] != (pair{adjustedX, adjustedY}) || m.sizes[h] != (pair{adjustedWidth, adjustedHeight}) {
        t.Fatalf("creation messages %v, geometry %v %v", sequence, m.origins[h], m.sizes[h])
    }
}
