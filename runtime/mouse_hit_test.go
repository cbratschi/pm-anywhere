package pm

import (
    "slices"
    "testing"
)

// TestClientHitParameters verifies a CS_HITTEST client without stock
// controls. Each physical sample asks its class once. A quick click and
// a pair of native pointer events both preserve the guest's low USHORT.
func TestClientHitParameters(t *testing.T) {
    const (
        callback    = 0 // Only import in the synthetic LX.
        className   = "PMHitProbe"
        clientX     = 5 // Position within the active client in PM pels.
        clientY     = 7
        hostY       = apiSurfaceExtent - 1 - clientY
        local       = clientX | clientY << wordBits
        code        = 0x4356             // Both bytes are significant.
        foreignBits = 0x2000 << wordBits // Outside the USHORT hit field.
        flags       = kcShift | kcCtrl
        packed      = code | flags << wordBits
        direct      = 1 // One sample for a complete click.
        separate    = 2 // Separate physical press and release samples.
    )

    result := code | foreignBits
    callbacks := 0
    record := func(m *Machine, p params) int {
        if p[0] != m.clientHWND || p[1] != wmHitTest || p[2] != local || p[3] != unusedParam {
            t.Errorf("incorrect hit query %v", p)
        }

        callbacks++

        return int(uint32(result))
    }

    m := hitTestMachine(t, record)
    h := m.clientHWND
    m.systemClasses[h] = registeredClass
    m.classes[className] = windowClass{style: csHitTest, proc: trapAddress(callback)}
    m.Labels = []TextRun{{Window: h, Text: className}}

    m.bindClass(h, className)

    if err := m.ClickWithModifiers(clientX, hostY, flags); err != nil {
        t.Fatal(err)
    }

    want := []event{
        {h, wmButton1Down, local, packed},
        {h, queuedButtonUp, local, packed},
        {h, wmButton1Click, local, packed},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, want) || callbacks != direct {
        t.Fatalf("direct click after %d hit queries got %v, want %v", callbacks, got, want)
    }

    callbacks = 0
    m.queue = nil

    if err := m.BeginDrag(clientX, hostY, flags); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(clientX, hostY, true); err != nil {
        t.Fatal(err)
    }

    want[1][1] = wmButton1Up

    if got := queuedEvents(m.queue); !slices.Equal(got, want) || callbacks != separate {
        t.Fatalf("press and release after %d hit queries got %v, want %v", callbacks, got, want)
    }

    result = htDiscard
    m.queue = nil

    if err := m.ClickWithModifiers(clientX, hostY, flags); err != nil || len(m.queue) != 0 {
        t.Fatal("HT_DISCARD still posted a button event", queuedEvents(m.queue), err)
    }
}

// TestGestureHitParameters preserves each hit result on motion and ends
// the gesture at the release point. Motion boundaries have no key flags.
func TestGestureHitParameters(t *testing.T) {
    const (
        startCode   = 0x687 // Application-defined results at distinct points.
        moveCode    = 0x43
        releaseCode = 0xae5
        startX      = 11 // PM pels relative to a client at the desktop origin.
        startY      = 19
        endX        = apiSurfaceExtent - 1 // Beyond the system drag threshold.
        start       = startX | startY << wordBits
        end         = endX | startY << wordBits
        shift       = kcShift << wordBits
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    m.dragModifiers = kcShift
    m.gesture = primaryGesture{target: h, at: pair{startX, startY}, hit: startCode}
    m.pointer = pair{endX, startY}

    m.postGesture(h, end, moveCode, true, false)
    m.postGesture(h, end, releaseCode, false, true)

    want := []event{
        {h, wmButton1MotionStart, start, startCode},
        {h, wmMouseMove, end, moveCode | shift},
        {h, wmButton1Up, end, releaseCode | shift},
        {h, wmButton1MotionEnd, end, releaseCode},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, want) {
        t.Fatalf("drag messages %v, want %v", got, want)
    }
}

// TestTransferredHitResult keeps the key state when a different window
// captures the release, without leaking another class's private hit code.
func TestTransferredHitResult(t *testing.T) {
    const (
        origin   = 0 // The client and capture child are aligned.
        code     = 0x5461
        keys     = kcAlt << wordBits
        sampleX  = 4 // Lower-left PM coordinates of the press.
        sampleY  = 15
        position = sampleX | sampleY << wordBits
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    capture := routingChild(m, h, pair{origin, origin}, pair{apiSurfaceExtent, apiSurfaceExtent})
    original := event{h, queuedButtonUp, position, code | keys}

    m.post(original)

    m.capture = capture
    want := event{capture, wmButton1Up, position, htNormal | keys}

    if got := m.eventAt(0); got != want || m.queue[0].event != original {
        t.Fatalf("captured release %v, want %v, original %v", got, want, m.queue[0].event)
    }
}
