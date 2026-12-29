package pm

import (
    "slices"
    "testing"
)

// TestTransparentClientHit checks that passing through a desktop child
// does not repeat the client callback or lose its result before dispatch.
func TestTransparentClientHit(t *testing.T) {
    const (
        class    = "LayeredHitProbe"
        callback = 0 // Only import in the synthetic LX.
        x        = 7 // Physical sample within both guest windows.
        y        = 11
        point    = x | (apiSurfaceExtent - 1 - y) << wordBits
        code     = 0x3425 // Private hit returned by the client.
    )

    var calls []int

    hit := func(m *Machine, p params) int {
        if p[1] != wmHitTest {
            t.Errorf("unexpected callback %v", p)
        }

        calls = append(calls, p[0])

        if p[0] == m.clientHWND {
            return code
        }

        transparent := htTransparent

        return int(uint32(transparent))
    }

    m := hitTestMachine(t, hit)
    h := m.clientHWND
    m.systemClasses[h] = registeredClass
    m.classes[class] = windowClass{style: csHitTest, proc: trapAddress(callback)}
    m.Labels = []TextRun{{Window: h, Text: class}}
    m.sizes[m.frameHWND] = m.sizes[h]
    cover := routingChild(m, hwndDesktop, pair{}, m.sizes[h])

    m.bindClass(h, class)
    m.bindClass(cover, class)

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    want := []event{
        {h, wmButton1Down, point, code},
        {h, queuedButtonUp, point, code},
        {h, wmButton1Click, point, code},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, want) || !slices.Equal(calls, []int{cover, h}) {
        t.Fatalf("transparent click hit %v and posted %v", calls, got)
    }

    calls = nil
    m.queue = nil

    if _, err := m.PressControl(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    if err := m.Click(x, y); err != nil {
        t.Fatal(err)
    }

    want[1][1] = wmButton1Up

    if got := queuedEvents(m.queue); !slices.Equal(got, want) ||
        !slices.Equal(calls, []int{cover, h, cover, h}) || m.gesture.target != nullHandle {
        t.Fatalf("transparent gesture hit %v and posted %v", calls, got)
    }
}
