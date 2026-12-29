package pm

import (
    "testing"
    "time"
)

// The fixture uses a tiny BGR4 source and a second application buffer of
// equal size to the default test client. A destination ID selects the screen.
const (
    clientDiveHandle    = rasterPage
    clientDiveImage     = clientDiveHandle + dwordBytes
    clientDiveSetup     = clientDiveImage + dwordBytes
    clientDiveRegion    = clientDiveSetup + diveSetupBytes
    clientDiveClock     = clientDiveRegion + rectBytes
    clientDiveAllowance = batchInstructions / 2 // A render turn below the batch limit.
    clientDiveEdge      = 2                     // A two-by-two square in guest pels.
    clientDiveOrigin    = 0
    clientDiveOne       = 1 // One clipping rectangle.
)

// clientDivePair keeps a working source and an offscreen target alive
// together. A remaining target must never keep a retired video source alive.
type clientDivePair struct {
    handle, from, to int
}

// allocClientImage obtains a separate, DIVE-owned image through the guest ABI.
func allocClientImage(t *testing.T, m *Machine, handle, edge int) int {
    t.Helper()

    if callOrdinal(
        t,
        m,
        "DIVE.12",
        handle,
        clientDiveImage,
        diveBGR4,
        edge,
        edge,
        diveAutomaticStride,
        nullPointer,
    ) != rcOK {
        t.Fatal("DiveAllocImageBuffer failed")
    }

    return m.word(clientDiveImage)
}

// openClientImages starts an ordinary PM client with two DIVE images.
func openClientImages(t *testing.T, m *Machine) clientDivePair {
    t.Helper()

    if callOrdinal(t, m, "DIVE.2", clientDiveHandle, pmFalse, nullPointer) != rcOK {
        t.Fatal("DiveOpen failed")
    }

    handle := m.word(clientDiveHandle)
    source := allocClientImage(t, m, handle, clientDiveEdge)
    target := allocClientImage(t, m, handle, apiSurfaceExtent)

    return clientDivePair{handle, source, target}
}

// setup prepares a screen-format blitter. It can blit to either destination.
func (buffers clientDivePair) setup(t *testing.T, m *Machine, width, height, count int) {
    t.Helper()

    const noDither = 0 // BGR4 output has no indexed palette.

    m.words(
        clientDiveSetup,
        diveSetupBytes, diveUpright,
        diveBGR4, clientDiveEdge, clientDiveEdge, clientDiveOrigin, clientDiveOrigin,
        noDither,
        diveScreenFormat, width, height, clientDiveOrigin, clientDiveOrigin,
        clientDiveOrigin, clientDiveOrigin, count, clientDiveRegion,
    )

    if callOrdinal(t, m, "DIVE.4", buffers.handle, clientDiveSetup) != rcOK {
        t.Fatal("DiveSetupBlitter failed")
    }
}

// blit dispatches one transfer through the real API.
func (buffers clientDivePair) blit(t *testing.T, m *Machine, destination int) {
    t.Helper()

    if callOrdinal(t, m, "DIVE.5", buffers.handle, buffers.from, destination) != rcOK {
        t.Fatal("DiveBlitImage failed")
    }
}

// newVideoMachine presents a genuine visible blit before testing physical
// input, frame scheduling or the bounded main-thread instruction allowance.
func newVideoMachine(t *testing.T) *Machine {
    t.Helper()

    m := newAPIMachine(t)
    m.sizes[m.clientHWND] = pair{videoClientWidth, videoClientHeight}
    buffers := openClientImages(t, m)

    buffers.setup(t, m, videoClientWidth, videoClientHeight, diveFullyVisible)
    buffers.blit(t, m, diveScreenBuffer)

    return m
}

// TestVideoConversion checks that allocation, configuration and an actual
// image-to-image conversion leave PM pointer handling and CPU limits alone.
func TestVideoConversion(t *testing.T) {
    const (
        pixel = 0x00112233  // One BGR4 pixel in the source's upper left.
        polls = 16          // Enough consecutive reads to trigger a video clock wait.
        idle  = time.Second // A video client would have yielded to the host.
        proc  = 0           // Guest procedure slot for a registered client.
    )

    m := newAPIMachine(t)
    buffers := openClientImages(t, m)
    m.procs[m.clientHWND] = trapAddress(proc)

    if m.VideoInput() || !m.registeredClient() {
        t.Error("allocating image buffers displaced the PM client")
    }

    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, diveFullyVisible)

    if m.VideoInput() || !m.registeredClient() {
        t.Error("preparing the blitter displaced the PM client")
    }

    m.words(m.display.images[buffers.from].address, pixel)
    buffers.blit(t, m, buffers.to)

    if m.word(m.display.images[buffers.to].address) != pixel || m.Drawing != nil || m.display.presented {
        t.Fatal("offscreen transfer did not stay in the destination buffer")
    }

    pressed := m.postVideoButton(videoPrimaryButton, clientDiveOrigin, clientDiveOrigin, noModifiers, true)

    if m.VideoInput() || !m.registeredClient() || pressed || len(m.queue) != 0 {
        t.Error("offscreen conversion intercepted PM pointer input")
    }

    for range polls {
        m.Calls++

        if callOrdinal(t, m, "DOSCALLS.230", clientDiveClock) != rcOK {
            t.Fatal("DosGetDateTime failed")
        }
    }

    now := time.Now()

    if !m.display.clockWake.IsZero() {
        t.Error("offscreen conversion started video clock polling")
    }

    if m.extendVideo(clientDiveAllowance) {
        t.Error("offscreen conversion extended the CPU allowance")
    }

    if m.yieldVideo(now.Add(-idle), now) || m.VideoPending() {
        t.Error("offscreen conversion scheduled a video turn")
    }
}

// TestVideoScreenTarget distinguishes an offscreen buffer and a clipped
// transfer from an actual frame presented to the logical PM client.
func TestVideoScreenTarget(t *testing.T) {
    m := newAPIMachine(t)
    buffers := openClientImages(t, m)

    const outside = apiSurfaceExtent + clientDiveEdge // Disjoint PM rectangle.

    m.words(clientDiveRegion, apiSurfaceExtent, apiSurfaceExtent, outside, outside)
    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, clientDiveOne)
    buffers.blit(t, m, diveScreenBuffer)

    if m.VideoInput() || m.Drawing != nil || m.display.presented {
        t.Error("a fully clipped blit took over the PM client")
    }

    buffers.setup(t, m, clientDiveEdge, clientDiveEdge, diveFullyVisible)
    buffers.blit(t, m, diveScreenBuffer)

    if m.Drawing == nil || m.VideoInput() {
        t.Error("a small embedded image replaced PM input for the entire client")
    }

    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, diveFullyVisible)

    for _, destination := range []int{diveScreenBuffer, diveScreen} {
        buffers.blit(t, m, destination)

        if !m.VideoInput() || m.Drawing == nil || !m.display.presented {
            t.Fatalf("no video frame on plane %d", destination)
        }
    }

    if callOrdinal(t, m, "DIVE.4", buffers.handle, nullPointer) != rcOK || m.VideoInput() {
        t.Fatal("disabled blitter retained the video client")
    }
}

// TestVideoSourceLifetime ensures the buffer number alone cannot resurrect
// a previous video client after the guest has released its source.
func TestVideoSourceLifetime(t *testing.T) {
    m := newAPIMachine(t)
    buffers := openClientImages(t, m)

    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, diveFullyVisible)
    buffers.blit(t, m, diveScreenBuffer)

    if !m.VideoInput() || callOrdinal(t, m, "DIVE.13", buffers.handle, buffers.from) != rcOK {
        t.Fatal("could not retire the screen source")
    }

    if m.VideoInput() {
        t.Error("the second image retained the screen input path")
    }

    if allocClientImage(t, m, buffers.handle, clientDiveEdge) != buffers.from || m.VideoInput() {
        t.Fatal("reusing a retired image number restored video without drawing")
    }
}

// TestVideoPreparation verifies the first render turn. Only a live, mapped
// visible-region setup is evidence of pending screen work. Physical input
// still belongs to the PM client until a frame reaches the display.
func TestVideoPreparation(t *testing.T) {
    const (
        subscribe = "PMWIN.1001"    // WinSetVisibleRegionNotify.
        offset    = clientDiveEdge  // Shift the window away from the screen origin.
        screenX   = diveTargetBytes // SETUP_BLITTER.lScreenPosX
    )

    m := newAPIMachine(t)
    buffers := openClientImages(t, m)
    h := m.clientHWND
    m.parents[h] = m.frameHWND
    m.parents[m.frameHWND] = hwndDesktop
    m.sizes[m.frameHWND] = m.sizes[h]
    m.origins[m.frameHWND] = pair{offset, clientDiveOrigin}

    if callOrdinal(t, m, subscribe, h, pmTrue) != pmTrue || !m.visibility[h] {
        t.Fatal("the visible client failed to subscribe")
    }

    m.words(clientDiveRegion, clientDiveOrigin, clientDiveOrigin, apiSurfaceExtent, apiSurfaceExtent)
    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, clientDiveOne)

    if m.extendVideo(clientDiveAllowance) {
        t.Fatal("another screen origin was accepted as the PM client")
    }

    m.words(clientDiveSetup + screenX, offset)

    if callOrdinal(t, m, "DIVE.4", buffers.handle, clientDiveSetup) != rcOK ||
        !m.extendVideo(clientDiveAllowance) || m.VideoInput() {
        t.Fatal("first render turn or pre-blit PM routing failed")
    }

    m.display.uninterrupted = 0

    buffers.blit(t, m, buffers.to)

    if m.extendVideo(clientDiveAllowance) || m.VideoInput() {
        t.Fatal("an image destination retained the initial render turn")
    }

    buffers.blit(t, m, diveScreenBuffer)

    if !m.VideoInput() {
        t.Fatal("the screen blit did not activate the visible client")
    }

    m.changeVisibility(h, false)

    if m.VideoInput() || m.extendVideo(clientDiveAllowance) {
        t.Fatal("a suspended visible region still owns the screen")
    }
}

// TestVideoRetireInput checks explicit source deletion, releasing its
// guest memory, disabling blits and closing DIVE with two inputs held.
func TestVideoRetireInput(t *testing.T) {
    const (
        key      = 'a'
        messages = 3 // Button down, keyboard break and button up.
    )

    for _, operation := range []string{"free", "unmap", "disable", "close"} {
        t.Run(operation, func(t *testing.T) {
            m := newAPIMachine(t)
            buffers := openClientImages(t, m)
            address := m.display.images[buffers.from].address

            buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, diveFullyVisible)
            buffers.blit(t, m, diveScreenBuffer)

            if !m.postVideoButton(videoPrimaryButton, clientDiveOrigin, clientDiveOrigin, noModifiers, true) {
                t.Fatal("button press rejected")
            }

            m.videoPress(event{m.clientHWND, wmChar, singleKey | kcChar, key}, scanCode(key, noVirtualKey))

            var rc int

            switch operation {
                case "free":
                    rc = callOrdinal(t, m, "DIVE.13", buffers.handle, buffers.from)

                case "unmap":
                    rc = callOrdinal(t, m, "DOSCALLS.304", address)

                case "disable":
                    rc = callOrdinal(t, m, "DIVE.4", buffers.handle, nullPointer)

                case "close":
                    rc = callOrdinal(t, m, "DIVE.3", buffers.handle)
            }

            queue := queuedEvents(m.queue)

            if rc != rcOK || m.VideoInput() || len(queue) != messages ||
                queue[0][1] != wmButton1Down || queue[1][1] != wmChar || queue[1][2] & kcKeyUp == 0 ||
                queue[2][1] != wmButton1Up || m.releaseVideoInput() {
                t.Fatalf("unexpected result %d and input %v", rc, queue)
            }
        })
    }
}

// TestVideoOwnership checks the focused PM control, an unrelated pointer
// capture and an ordinary replacement of the same-sized client picture.
func TestVideoOwnership(t *testing.T) {
    const capture = "PMWIN.852" // WinSetCapture.

    m := newVideoMachine(t)
    frame := m.Drawing
    m.focus = m.frameHWND

    if m.VideoInput() {
        t.Fatal("a DIVE picture intercepted a different focus window")
    }

    m.focus = m.clientHWND

    if callOrdinal(t, m, capture, hwndDesktop, m.frameHWND) != pmTrue || m.VideoInput() {
        t.Fatal("the DIVE client displaced an explicit PM capture")
    }

    if callOrdinal(t, m, capture, hwndDesktop, nullHandle) != pmTrue || !m.VideoInput() {
        t.Fatal("the DIVE client did not regain input")
    }

    const key = 'a'

    scan := scanCode(key, noVirtualKey)

    if !m.postVideoButton(videoPrimaryButton, clientDiveOrigin, clientDiveOrigin, noModifiers, true) {
        t.Fatal("initial button down rejected")
    }

    m.videoPress(event{m.clientHWND, wmChar, singleKey | kcChar, key}, scan)
    m.setClientDrawing(&Drawing{Image: frame.Image, W: frame.W, H: frame.H, Opaque: true})

    if m.VideoInput() || m.extendVideo(clientDiveAllowance) {
        t.Fatal("ordinary PM drawing retained video input or scheduling")
    }

    if !m.releaseScan(scan, noModifiers) ||
        !m.postVideoButton(videoPrimaryButton, clientDiveOrigin, clientDiveOrigin, noModifiers, false) ||
        m.releaseVideoInput() {
        t.Fatal("the original client lost an input release after repainting")
    }
}

// TestVideoAssociation verifies that a reused image ID does not bind an
// old displayed frame to new caller-owned memory without another blit.
func TestVideoAssociation(t *testing.T) {
    const (
        first  = clientDiveClock
        second = first + clientDiveEdge * clientDiveEdge * divePixelBytes
    )

    m := newAPIMachine(t)
    buffers := openClientImages(t, m)
    associate := func(address int) {
        t.Helper()

        if callOrdinal(
            t,
            m,
            "DIVE.12",
            buffers.handle,
            clientDiveImage,
            diveBGR4,
            clientDiveEdge,
            clientDiveEdge,
            diveAutomaticStride,
            address,
        ) != rcOK {
            t.Fatal("caller-owned association failed")
        }
    }

    m.words(clientDiveImage, nullHandle)
    associate(first)

    buffers.from = m.word(clientDiveImage)

    buffers.setup(t, m, apiSurfaceExtent, apiSurfaceExtent, diveFullyVisible)
    buffers.blit(t, m, diveScreenBuffer)

    if !m.VideoInput() {
        t.Fatal("caller-owned screen source did not activate")
    }

    associate(second)

    if m.VideoInput() || m.word(clientDiveImage) != buffers.from {
        t.Fatal("reassociation kept the old screen source active")
    }

    buffers.blit(t, m, diveScreenBuffer)

    if !m.VideoInput() {
        t.Fatal("the new association did not present a frame")
    }
}
