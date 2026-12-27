package pm

import (
    "image"
    "image/color"
    "image/draw"
    "time"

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
    handle    int
    acquired  bool
    nextFrame time.Time
}

// diveAPI implements direct access to the virtual screen. It reports a
// single unbanked graphics plane and rejects unsupported video modes.
func (m *Machine) diveAPI(api string, p params) int {
    w, h := systemValue(svCxScreen), systemValue(svCyScreen)
    bytes := w * h * 4
    d := &m.display

    switch api {
        case "DiveQueryCaps":
            if p[0] == 0 || m.word(p[0]) < 56 {
                return diveBufferTooSmall
            }

            if p[1] > 1 {
                return diveInvalidPlane
            }

            capacity, formats := m.word(p[0] + 48), m.word(p[0] + 52)

            m.words(p[0] + 4, 1, 1, 0, 32, w, h, w * 4, diveBGR4, bytes, 1, 1, 8)

            if formats != 0 {
                if capacity < 8 {
                    return diveBufferTooSmall
                }

                m.words(formats, diveBGR4, diveBGR4)
            }

            return 0

        case "DiveOpen":
            if d.handle != 0 {
                return diveAlreadyOpen
            }

            if p[0] == 0 || p[1] != 0 {
                return diveInvalidOpen
            }

            uc(memMap(m.handle, diveBase, uintptr(bytes), 3))

            m.seedVideo(w, h)

            d.handle = m.next()

            m.words(p[0], d.handle)

            if p[2] != 0 {
                m.words(p[2], diveBase)
            }

            return 0
    }

    if d.handle == 0 || d.handle != p[0] {
        return diveInvalidInstance
    }

    switch api {
        case "DiveAcquireFrameBuffer":
            if d.acquired {
                return diveAlreadyAcquired
            }

            d.acquired = true

        case "DiveDeacquireFrameBuffer":
            if !d.acquired {
                return diveNotAcquired
            }

            d.nextFrame = time.Time{}

            m.presentVideo()

            d.acquired = false

        case "DiveSwitchBank":
            return diveBankUnavailable

        case "DiveClose":
            uc(memUnmap(m.handle, diveBase, uintptr(bytes)))

            *d = diveDisplay{}
    }

    return 0
}

// divePixelBytes is the stride of one BGR4 pixel. The virtual display has
// a single linear plane and supports BGR4 as both input and output.
const (
    divePixelBytes  = dwordBytes
    diveFormatBytes = 2 * dwordBytes // Input and output FOURCCs.
    diveScreen      = 1              // One directly accessible display plane.
)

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

// PaintAtDPI replays shapes and text directly at the host density. The
// supplied image bounds clip the result without changing the guest layout.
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
    })

    d.nextFrame = time.Now().Add(80 * time.Millisecond)
}
