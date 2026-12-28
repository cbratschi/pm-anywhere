package pm

import (
    "image"
    "image/color"
    "image/draw"
    "time"

    xdraw "golang.org/x/image/draw"

    "pmanywhere/internal/pmfont"
)

// diveBase reserves the gap between the DOS heap and the worker stacks.
// BGR4 is the OS/2 FOURCC for blue, green, red and a padding byte.
const (
    diveBase = 0x6400000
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
    presented           bool      // A complete blit is ready for the host.
    pending             bool      // A polling guest yielded between frames.
    polls               int       // Consecutive DosGetDateTime calls between host turns.
    lastClockCall       int       // Process import count at the previous clock read.
    clockWake           time.Time // Next DATETIME tick if the caller is polling.
    uninterrupted       uintptr   // Instructions since the last main-thread import.
    blitter             diveBlitter
    held                map[int]event       // WM_CHAR presses awaiting release, keyed by PC scan code.
    buttons             [mouseButtons]event // Button releases owed to the video client.
}

// divePixelBytes is the stride of one BGR4 pixel. The virtual display has
// a single linear plane, LUT8 or BGR4 input and BGR4 output.
const (
    divePixelBytes  = dwordBytes
    diveInputs      = 2 // BGR4 and LUT8.
    diveOutputs     = 1 // BGR4.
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

        m.words(formats, diveBGR4, diveLUT8, diveBGR4)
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
    v.PaintAtDPI(screen, 96)
}

// PaintAtDPI replays shapes, pictures and text at the host density before
// inverting any tracking strips. The supplied image bounds clip the result
// without changing the guest layout.
func (v *ClientView) PaintAtDPI(screen *image.RGBA, dpi int) {
    dpi = min(384, max(96, dpi))
    px := func(n int) int {
        return (n * dpi + 48) / 96
    }

    rect := screen.Rect.Intersect(image.Rect(0, 0, px(v.Width), px(v.Height)))
    client := screen.SubImage(rect)
    background := image.NewUniform(color.RGBA{204, 204, 204, 255})

    draw.Draw(screen, rect, background, image.Point{}, draw.Src)

    if rect.Empty() {
        return
    }

    target := client.(*image.RGBA)

    v.paintControls(target, dpi)

    if picture := v.Picture; picture != nil && picture.Image != nil {
        origin := image.Pt(px(picture.X), px(picture.Y))
        dest := image.Rect(0, 0, px(picture.W), px(picture.H)).Add(origin)

        xdraw.ApproxBiLinear.Scale(target, dest, picture.Image, picture.Image.Bounds(), draw.Over, nil)
    }

    var painter pmfont.Painter

    for _, run := range v.Runs {
        if run.Y < 0 || px(run.Y) >= rect.Max.Y {
            continue
        }

        width := min(v.Width - run.Left(), run.Width())

        if width <= 0 {
            continue
        }

        strip := painter.Draw(run.Font, run.Text, run.RGB(), dpi, width)
        dest := strip.Rect.Add(image.Pt(px(run.Left()), px(run.Y)))

        draw.Draw(target, dest, strip, image.Point{}, draw.Over)
    }

    for _, edge := range v.Outline {
        bounds := image.Rect(px(edge.X), px(edge.Y), px(edge.X + edge.W), px(edge.Y + edge.H))

        area := bounds.Intersect(rect)

        for y := area.Min.Y; y < area.Max.Y; y++ {
            for x := area.Min.X; x < area.Max.X; x++ {
                ink := target.RGBAAt(x, y)
                ink.R, ink.G, ink.B = ^ink.R, ^ink.G, ^ink.B

                target.SetRGBA(x, y, ink)
            }
        }
    }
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
    frame := image.NewRGBA(image.Rect(0, 0, w, h))
    pixels := frame.Pix

    uc(memRead(m.handle, diveBase, &pixels[0], uintptr(len(pixels))))

    for i := 0; i < len(pixels); i += 4 {
        pixels[i], pixels[i + 2], pixels[i + 3] = pixels[i + 2], pixels[i], 255
    }

    size := m.sizes[m.clientHWND]

    m.setClientDrawing(&Drawing{
        Image:   frame,
        W:       min(w, size[0]),
        H:       min(h, size[1]),
        Stretch: true,
        Opaque:  true,
    })

    d.nextFrame = time.Now().Add(80 * time.Millisecond)
}

// VideoPending reports a runnable DIVE client after a frame or time slice.
// A browser message can resume it without accumulating nested timer delays.
// Clock polling still waits for the next guest tick or audio deadline.
func (m *Machine) VideoPending() bool {
    return m.display.pending && m.display.clockWake.IsZero() && !m.stopped && !m.Busy() && !m.Modal()
}

// extendVideo lets the root DIVE client prepare a frame or load a scene
// across host turns. The batch allowance remains finite even if the guest
// never calls another OS/2 API. Worker and callback budgets are unchanged.
func (m *Machine) extendVideo(limit uintptr) bool {
    d := &m.display

    if len(d.images) == 0 || !m.atMainRoot() {
        return false
    }

    d.uninterrupted += limit

    return d.uninterrupted < batchInstructions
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

    if len(d.images) == 0 || m.process.mustComplete[mainThreadID] != 0 || polling {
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
