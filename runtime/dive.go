package pm

import (
    "image"
    "image/color"
    "image/draw"
    "time"
)

// diveBase reserves the gap between the DOS heap and the worker stacks.
// BGR4 is the OS/2 FOURCC for blue, green, red and a padding byte.
const (
    diveBase = heap + heapBytes + (4 << 20) // Guard space above private allocations.
    diveBGR4 = 0x34524742
)

// diveDisplay owns one linear guest framebuffer. Only the guest CPU ever
// sees its address. A host snapshot contains no reference to mapped memory.
type diveDisplay struct {
    handle              int
    acquired            bool
    nextFrame           time.Time
    images              map[int]*diveImage
    source, destination divePalette
    preparing           int       // Subscribed PM client preparing its first complete screen frame.
    videoID             int       // DIVE image number last blitted to the display.
    presented           bool      // A complete blit is ready for the host.
    pending             bool      // A polling guest yielded between frames.
    polls               int       // Consecutive DosGetDateTime calls between host turns.
    lastClockCall       int       // Process import count at the previous clock read.
    clockWake           time.Time // Next DATETIME tick if the caller is polling.
    uninterrupted       uintptr   // Instructions since the last main-thread import.
    indexedBatches      int       // Successful single-crossing indexed screen writes.
    blitter             diveBlitter
    scratch             diveWorkspace
    frames              videoFrames
    held                map[int]event       // WM_CHAR presses awaiting release, keyed by PC scan code.
    buttons             [mouseButtons]event // Button releases owed to the video client.
    motionSerial        uint64              // Last physical WM_MOUSEMOVE queued during a render turn.
}

// divePixelBytes is the stride of one true-color pixel. The linear screen
// stores BGR4. Off-screen targets also support RGB4.
const (
    divePixelBytes  = dwordBytes
    diveInputs      = 3 // BGR4, LUT8 and RGB4.
    diveOutputs     = 2 // BGR4 and RGB4.
    diveFormatBytes = (diveInputs + diveOutputs) * dwordBytes
    diveScreen      = 1 // One directly accessible display plane.
)

// diveGeometry returns the logical screen dimensions and guest byte count.
func diveGeometry() (width, height, size int) {
    width, height = systemValue(svCxScreen), systemValue(svCyScreen)

    return width, height, width * height * divePixelBytes
}

// diveQueryCaps reports a linear BGR4 plane and bounds the optional format list by
// the guest buffer.
func (m *Machine) diveQueryCaps(p params) int {
    const (
        capacityOffset = 48 // DIVE_CAPS.ulFormatLength
        formatsOffset  = 52 // DIVE_CAPS.pFormatData
        capsBytes      = formatsOffset + dwordBytes
        linear         = 1 // The framebuffer is directly accessible.
        unbanked       = 0 // It does not require bank switching.
    )

    out := p[0]

    if out == nullPointer || m.word(out) < capsBytes {
        return diveBufferTooSmall
    }

    if p[1] > diveScreen {
        return diveInvalidPlane
    }

    width, height, size := diveGeometry()
    capacity, formats := m.word(out + capacityOffset), m.word(out + formatsOffset)

    m.words(
        out + dwordBytes,
        diveScreen,
        linear,
        unbanked,
        divePixelBytes * byteBits,
        width,
        height,
        width * divePixelBytes,
        diveBGR4,
        size,
        diveInputs,
        diveOutputs,
        diveFormatBytes,
    )

    if formats != nullPointer {
        if capacity < diveFormatBytes {
            return diveBufferTooSmall
        }

        m.words(formats, diveBGR4, diveLUT8, diveRGB4, diveBGR4, diveRGB4)
    }

    return rcOK
}

// diveOpen maps and seeds a single private framebuffer, returning its handle and
// optional guest base.
func (m *Machine) diveOpen(p params) int {
    const (
        screenAccess       = 0 // Reject nonzero off-screen-only requests.
        displayPermissions = 3 // Read and write, without execute permission.
    )

    width, height, size := diveGeometry()
    d := &m.display

    if d.handle != nullHandle {
        return diveAlreadyOpen
    }

    if p[0] == nullPointer || p[1] != screenAccess {
        return diveInvalidOpen
    }

    uc(memMap(m.handle, diveBase, uintptr(size), displayPermissions))

    m.seedVideo(width, height)

    d.source.reset()
    d.destination.reset()

    d.handle = m.next()

    m.words(p[0], d.handle)

    if p[2] != nullPointer {
        m.words(p[2], diveBase)
    }

    return rcOK
}

// diveAcquireFrameBuffer grants exclusive guest access until the matching release.
func (m *Machine) diveAcquireFrameBuffer(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    if d.acquired {
        return diveAlreadyAcquired
    }

    d.acquired = true

    return rcOK
}

// diveDeacquireFrameBuffer presents completed framebuffer writes and ends
// acquisition.
func (m *Machine) diveDeacquireFrameBuffer(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    if !d.acquired {
        return diveNotAcquired
    }

    d.nextFrame = time.Time{}

    m.presentVideo()

    d.acquired = false

    return rcOK
}

// diveSwitchBank reports that a linear framebuffer does not support bank switching.
func (m *Machine) diveSwitchBank(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    return diveBankUnavailable
}

// diveClose unmaps the screen and releases its instance.
func (m *Machine) diveClose(p params) int {
    d := &m.display

    if !d.valid(p[0]) {
        return diveInvalidInstance
    }

    m.stopVideo()

    for _, buffer := range d.images {
        if buffer.owned {
            m.freePages(buffer.address)
        }
    }

    _, _, size := diveGeometry()

    uc(memUnmap(m.handle, diveBase, uintptr(size)))

    *d = diveDisplay{}

    return rcOK
}

// seedVideo initializes the DIVE screen from the guest desktop. A direct
// reader can transform existing PM pixels without capturing the host screen.
func (m *Machine) seedVideo(w, h int) {
    active := m.Presentation

    for m.previous != nil && m.workerFrame {
        m.Presentation = m.previous
    }

    view := m.Canvas()
    drawing := m.Drawing
    m.Presentation = active

    screen := image.NewRGBA(image.Rect(0, 0, w, h))
    background := image.NewUniform(color.RGBA{0, 127, 127, 255})

    draw.Draw(screen, screen.Rect, background, image.Point{}, draw.Src)

    if view != nil {
        view.PaintSurface(screen)
    }

    if drawing != nil && drawing.Image != nil {
        bounds := drawing.Image.Bounds()
        dest := bounds.Add(image.Pt(drawing.X, drawing.Y))

        draw.Draw(screen, dest, drawing.Image, bounds.Min, draw.Over)
    }

    data := screen.Pix

    for i := 0; i < len(data); i += 4 {
        data[i], data[i + 2], data[i + 3] = data[i + 2], data[i], 0
    }

    m.write(diveBase, data)
}

// PaintSurface replays a suspended PM client into a clipped 96 DPI surface.
// Only guest graphics and text are included in the snapshot.
func (v *ClientView) PaintSurface(screen *image.RGBA) {
    v.PaintAtDPI(screen, logicalDPI)
}

// presentVideo copies top-down BGR4 pixels at a bounded refresh rate so a
// direct writer can update the visible display while it owns the framebuffer.
// Clip oversized worker windows to the video mode to avoid stretching the
// last row and column past the edge of the virtual screen.
func (m *Machine) presentVideo() {
    d := &m.display

    if !d.acquired || time.Now().Before(d.nextFrame) {
        return
    }

    w, h := systemValue(svCxScreen), systemValue(svCyScreen)
    frame := d.frames.next(image.Pt(w, h), m.Drawing, true)
    pixels := frame.Pix

    uc(memRead(m.handle, diveBase, &pixels[0], uintptr(len(pixels))))

    for i := 0; i < len(pixels); i += 4 {
        pixels[i], pixels[i + 2], pixels[i + 3] = pixels[i + 2], pixels[i], 255
    }

    size := m.sizes[m.clientHWND]

    m.publishVideoFrame(&Drawing{
        Image:   frame,
        W:       min(w, size[0]),
        H:       min(h, size[1]),
        Stretch: true,
        Opaque:  true,
    })

    d.nextFrame = time.Now().Add(80 * time.Millisecond)
}

// videoClient identifies an actual image-to-screen presentation. A guest
// can use DIVE solely for offscreen conversions. Image IDs are reusable,
// so the visible frame must still refer to the same allocation.
func (m *Machine) videoClient() bool {
    if m.display.videoID == nullHandle {
        return false
    }

    frame := m.Drawing

    if frame == nil || frame.video == nil || m.display.images[m.display.videoID] != frame.video {
        return false
    }

    enabled, subscribed := m.visibility[m.clientHWND]

    return !subscribed || enabled
}

// renderingVideo also covers preparation of the first frame. A client
// that subscribed to PM visibility and supplied its exact screen region
// can need a bounded render turn before it calls DiveBlitImage.
func (m *Machine) renderingVideo() bool {
    d := &m.display

    return m.videoClient() || d.preparing != nullHandle && d.preparing == m.clientHWND &&
        m.visibility[d.preparing] && len(d.images) != 0
}

// stopVideo retires the current screen source before its association is
// removed. Keep the last immutable pixels available for ordinary PM paint.
func (m *Machine) stopVideo() {
    d := &m.display

    m.releaseVideoInput()

    d.preparing = nullHandle
    d.videoID = nullHandle
    d.frames = videoFrames{}
    d.motionSerial = 0
    d.presented = false
    d.polls = 0
    d.clockWake = time.Time{}
    d.uninterrupted = 0
}

// VideoPending reports a runnable DIVE client after a frame or time slice.
// A browser message can resume it without accumulating nested timer delays.
// Clock polling still waits for the next guest tick or audio deadline.
func (m *Machine) VideoPending() bool {
    return m.display.pending && m.display.clockWake.IsZero() && !m.stopped && !m.Busy() && !m.Modal()
}

// sceneInstructions bounds direct-color scene setup between guest imports.
// A 640 x 480 WarpMesa scene needs up to 3.23 billion x86 instructions.
// The counter spans host turns and must also fit a 32-bit Wasm uintptr.
const sceneInstructions = 4_000_000_000

// extendVideo lets the root DIVE client prepare a frame or load a scene
// across host turns. A direct-color software renderer may build an entire
// scene between imports. Host polling, worker and callback limits stay fixed.
func (m *Machine) extendVideo(limit uintptr) bool {
    d := &m.display

    if !m.atMainRoot() || !m.renderingVideo() {
        return false
    }

    maximum := uintptr(batchInstructions)

    if source := d.images[d.videoID]; source != nil && (source.format == diveRGB4 || source.format == diveBGR4) {
        maximum = sceneInstructions
    }

    if limit >= maximum || d.uninterrupted >= maximum - limit {
        return false
    }

    d.uninterrupted += limit

    return true
}

// yieldVideo gives a polling DIVE application the same input and worker
// opportunities as a client that waits in WinGetMsg. Stop only at a root
// thread boundary. Nested callbacks retain their original bounded budget.
func (m *Machine) yieldVideo(started, now time.Time) bool {
    const (
        pollInterval = 6 * time.Millisecond     // Shorter than one OS/2 clock centisecond.
        reserveCalls = interactiveCallLimit / 4 // Leave room for the next audio worker.
    )

    d := &m.display

    polling := !d.presented && d.clockWake.IsZero() &&
        now.Sub(started) < pollInterval && m.budget > reserveCalls

    if polling || m.process.mustComplete[mainThreadID] != 0 || !m.renderingVideo() {
        return false
    }

    if d.presented {
        d.clockWake = time.Time{}
    }

    d.presented = false
    d.polls = 0
    d.pending = true

    return true
}
