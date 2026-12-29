package pm

import (
    "image"
    "image/color"
    "image/draw"
    "testing"
)

// rasterPage holds guest points and text for the direct GPI tests.
const rasterPage = 0x1000000

// newRasterMachine gives each test an isolated worker frame and a guest page
// for the GPI parameter buffers. The test owns the guest CPU until cleanup.
func newRasterMachine(t testing.TB, width, height int) *Machine {
    t.Helper()
    useTestEngine(t)
    bindCPU()

    m := &Machine{Presentation: newPresentation()}
    m.workerFrame = true
    m.sizes[m.clientHWND] = pair{width, height}
    m.surface = &rasterSurface{image: image.NewRGBA(image.Rect(0, 0, width, height))}

    uc(openCPU(4, 4, &m.handle))
    t.Cleanup(m.cpu.Close)
    uc(memMap(m.handle, rasterPage, 4096, 3))

    return m
}

// TestRasterHalftone checks the pattern phase across a clipped edge and two
// adjoining boxes. The second box preserves the pixels between the ink dots.
func TestRasterHalftone(t *testing.T) {
    m := newRasterMachine(t, 9, 6)
    h := m.clientHWND
    dst := m.surface.image

    draw.Draw(dst, dst.Rect, image.Black, image.Point{}, draw.Src)
    m.gpiSetPattern(params{h, patSymHalftone})
    m.gpiSetColor(params{h, clrBlue})
    m.gpiSetBackColor(params{h, clrWhite})
    m.words(rasterPage, 1, 0)
    m.gpiSetPatternRefPoint(params{h, rasterPage})

    m.gpiSetBackMix(params{h, mixOverpaint})
    m.words(rasterPage, -2, 1, 2, 4)
    m.gpiMove(params{h, rasterPage})
    m.gpiBox(params{h, drawFill, rasterPage + pointBytes})

    m.gpiSetBackMix(params{h, backLeaveAlone})
    m.words(rasterPage, 7, 4, 3, 1)
    m.gpiMove(params{h, rasterPage})
    m.gpiBox(params{h, drawFill, rasterPage + pointBytes})

    for y := range 6 {
        for x := range 9 {
            want := color.RGBA{A: 255}

            if y >= 1 && y <= 4 && x <= 7 {
                if (x + y) % 2 == 1 {
                    want.B = 255
                } else if x <= 2 {
                    want = color.RGBA{255, 255, 255, 255}
                }
            }

            if got := dst.RGBAAt(x, 5 - y); got != want {
                t.Fatalf("GPI pixel (%d,%d) = %v, want %v", x, y, got, want)
            }
        }
    }
}

// TestRasterStripes compares worker boxes with retained replay after a view
// translation. A pattern's phase follows the reference point even when its
// first visible stripe falls inside the clipped area.
func TestRasterStripes(t *testing.T) {
    const (
        id       = 14 // A private retained segment.
        width    = 21
        height   = 19
        originX  = 3
        originY  = 2
        dx       = 2
        dy       = 1
        interval = 4 // Pels per line interval on the virtual display.
    )

    for _, symbol := range []int{patSymVert, patSymHoriz} {
        m := newRasterMachine(t, width, height)
        h := m.clientHWND
        dst := m.surface.image
        ink := rasterColor(pmColor(clrBlue))
        paper := rasterColor(pmColor(clrWhite))

        m.gpiSetPattern(params{h, symbol})
        m.gpiSetColor(params{h, clrBlue})
        m.gpiSetBackColor(params{h, clrWhite})
        m.gpiSetBackMix(params{h, mixOverpaint})
        m.words(rasterPage, originX, originY)
        m.gpiSetPatternRefPoint(params{h, rasterPage})

        for _, retained := range []bool{false, true} {
            xShift, yShift := 0, 0

            if retained {
                xShift, yShift = dx, dy

                m.gpiSetDrawingMode(params{h, retainOnly})
                m.gpiOpenSegment(params{h, id})
            }

            m.words(rasterPage, -dx, -dy, width - 1, height - 1)
            m.gpiMove(params{h, rasterPage})
            m.gpiBox(params{h, drawFill, rasterPage + pointBytes})

            if retained {
                m.gpiCloseSegment(params{h})
                m.gpiSetPattern(params{h, solidPattern})
                m.gpiSetColor(params{h, clrRed})

                m.space(h).defaultView = affine{xx: 1, yy: 1, dx: dx, dy: dy}

                m.gpiDrawChain(params{h})
            }

            for y := range height {
                for x := range width {
                    want := paper

                    if symbol == patSymVert && (x - originX - xShift) % interval == 0 ||
                        symbol == patSymHoriz && (y - originY - yShift) % interval == 0 {
                        want = ink
                    }

                    if got := dst.RGBAAt(x, height - 1 - y); got != want {
                        t.Fatalf(
                            "symbol %d retained %t at (%d,%d) = %v, want %v",
                            symbol, retained, x, y, got, want,
                        )
                    }
                }
            }
        }
    }
}

// TestRasterBitmapCopy checks both directions of a source copy between the
// screen and a decoded memory bitmap, including their different heights.
func TestRasterBitmapCopy(t *testing.T) {
    const (
        memory = 600
        bitmap = 601
    )

    m := newRasterMachine(t, 7, 5)
    h := m.clientHWND
    dst := m.surface.image
    src := image.NewNRGBA(image.Rect(0, 0, 3, 3))
    red := color.RGBA{R: 255, A: 255}
    blue := color.RGBA{B: 255, A: 255}

    src.Set(2, 0, color.White)

    m.bitmaps[bitmap] = src

    m.gpiSetBitmap(params{memory, bitmap})
    dst.SetRGBA(1, 3, red)
    dst.SetRGBA(2, 2, blue)

    m.words(rasterPage, 0, 0, 2, 2, 1, 1)

    if m.gpiBitBlt(params{memory, h, copyPointCount, rasterPage, ropSourceCopy}) != pmTrue {
        t.Fatal("screen to bitmap copy failed")
    }

    target, ok := m.bitmaps[bitmap].(*image.RGBA)

    if !ok || target.RGBAAt(0, 2) != red || target.RGBAAt(1, 1) != blue ||
        target.RGBAAt(2, 0) != (color.RGBA{255, 255, 255, 255}) {
        t.Fatal("copy misplaced source pixels or overwrote the rest of the bitmap")
    }

    clear(dst.Pix)
    m.words(rasterPage, 3, 2, 5, 4, 0, 0)

    if m.gpiBitBlt(params{h, memory, copyPointCount, rasterPage, ropSourceCopy}) != pmTrue {
        t.Fatal("bitmap to screen copy failed")
    }

    if dst.RGBAAt(3, 2) != red || dst.RGBAAt(4, 1) != blue ||
        dst.RGBAAt(5, 0).A != 0 || m.writableBitmap(memory) != target {
        t.Fatal("reverse copy lost pixels, exceeded its bounds or replaced the bitmap")
    }
}

// TestRasterOverpaintEndpoint verifies that a screen copy keeps the last
// pixel of an overpainted stroke on the top row of a memory bitmap.
func TestRasterOverpaintEndpoint(t *testing.T) {
    const (
        memory = 600
        bitmap = 601
    )

    m := newRasterMachine(t, 6, 5)
    h := m.clientHWND
    dst := image.NewRGBA(image.Rect(0, 0, 6, 5))
    blue := color.RGBA{B: 255, A: 255}
    m.bitmaps[bitmap] = dst

    m.gpiSetBitmap(params{memory, bitmap})
    m.gpiSetColor(params{h, clrBlue})
    m.gpiSetMix(params{h, mixOverpaint})
    m.words(rasterPage, 5, 0, 1, 4)

    m.gpiMove(params{h, rasterPage})
    m.gpiLine(params{h, rasterPage + pointBytes})
    m.words(rasterPage, 0, 0, 6, 5, 0, 0)
    m.gpiBitBlt(params{memory, h, copyPointCount, rasterPage, ropSourceCopy})

    for y := range dst.Rect.Dy() {
        for x := range dst.Rect.Dx() {
            want := color.RGBA{}

            if x == y + 1 {
                want = blue
            }

            if got := dst.RGBAAt(x, y); got != want {
                t.Fatalf("copied pixel (%d,%d) = %v, want %v", x, y, got, want)
            }
        }
    }
}

// TestRasterTextBackground verifies that overpainting replaces the entire
// text cell, including spaces, without clearing pixels outside the cell.
func TestRasterTextBackground(t *testing.T) {
    const text = "  "

    m := newRasterMachine(t, 128, 64)
    h := m.clientHWND
    dst := m.surface.image
    metrics := m.face(h).Metrics()
    args := params{h, rasterPage, len(text), rasterPage + 8}

    draw.Draw(dst, dst.Rect, image.Black, image.Point{}, draw.Src)
    m.words(rasterPage, 2, 64 - 3 - metrics.Ascent)
    m.write(rasterPage + 8, []byte(text))
    m.gpiSetBackColor(params{h, clrWhite})
    m.gpiSetBackMix(params{h, backLeaveAlone})
    m.gpiCharStringAt(args)

    if dst.RGBAAt(2, 3).R != 0 {
        t.Fatal("transparent text erased the background")
    }

    m.gpiSetBackMix(params{h, mixOverpaint})
    m.gpiCharStringAt(args)

    cell := image.Rect(2, 3, 2 + metrics.Width(text), 3 + metrics.Height())

    for y := range dst.Rect.Dy() {
        for x := range dst.Rect.Dx() {
            want := color.RGBA{A: 255}

            if image.Pt(x, y).In(cell) {
                want = color.RGBA{255, 255, 255, 255}
            }

            if got := dst.RGBAAt(x, y); got != want {
                t.Fatalf("text pixel (%d,%d) = %v, want %v", x, y, got, want)
            }
        }
    }
}

// TestRasterLineRetrace checks positive and negative slopes in both axes.
// Without overpaint each stroke omits its endpoint and retraces the same pixels.
func TestRasterLineRetrace(t *testing.T) {
    a := image.Pt(5, 5)
    ends := []image.Point{
        {1, 3}, {9, 7}, {3, 1}, {7, 9},
        {1, 7}, {9, 3}, {7, 1}, {3, 9},
        {5, 1}, {9, 5}, {2, 4}, {6, 2},
    }
    ink := color.RGBA{A: 255}

    for _, b := range ends {
        dst := image.NewRGBA(image.Rect(0, 0, 11, 11))

        rasterLine(dst, a, b, ink, false)

        if dst.RGBAAt(a.X, a.Y) != ink || dst.RGBAAt(b.X, b.Y).A != 0 {
            t.Fatalf("wrong endpoints drawing from %v to %v", a, b)
        }

        rasterLine(dst, b, a, ink, false)

        count := 0

        for y := range dst.Rect.Dy() {
            for x := range dst.Rect.Dx() {
                if dst.RGBAAt(x, y) == ink {
                    count++
                }
            }
        }

        d := b.Sub(a)
        want := max(d.X, -d.X, d.Y, -d.Y) + 1

        if count != want {
            t.Fatalf("retracing %v to %v painted %d pixels, want %d", a, b, count, want)
        }
    }
}

// TestRasterDiveDisplay checks that direct BGR4 writes reach the correct
// corners without scaling past the video mode or exposing the padding byte.
func TestRasterDiveDisplay(t *testing.T) {
    width, height := systemValue(20), systemValue(21)
    m := newRasterMachine(t, width + 1, height + 1)

    if rc := m.diveOpen(params{rasterPage, pmFalse, rasterPage + dwordBytes}); rc != rcOK {
        t.Fatalf("DiveOpen returned %d", rc)
    }

    handle := m.word(rasterPage)
    video := m.word(rasterPage + 4)

    if rc := m.diveAcquireFrameBuffer(params{handle}); rc != rcOK {
        t.Fatalf("DiveAcquireFrameBuffer returned %d", rc)
    }

    m.write(video, []byte{0, 0, 255, 0})
    m.write(video + 4 * (width * height - 1), []byte{255, 0, 0, 1})

    if rc := m.diveDeacquireFrameBuffer(params{handle}); rc != rcOK {
        t.Fatalf("DiveDeacquireFrameBuffer returned %d", rc)
    }

    if rc := m.diveClose(params{handle}); rc != rcOK {
        t.Fatalf("DiveClose returned %d", rc)
    }

    if m.Drawing == nil || m.Drawing.W != width || m.Drawing.H != height {
        t.Fatal("the worker window stretched the virtual display")
    }

    frame := m.Drawing.Image
    red := color.RGBA{R: 255, A: 255}
    blue := color.RGBA{B: 255, A: 255}

    if frame.At(0, 0) != red || frame.At(width - 1, height - 1) != blue {
        t.Fatal("incorrect DIVE orientation, color channels or opacity")
    }
}

// TestRasterBackdrop checks the unpainted worker pixels against the black
// background of the reference eCS display, including the outermost border.
func TestRasterBackdrop(t *testing.T) {
    m := newRasterMachine(t, 8, 6)
    m.surface = nil
    h := m.clientHWND

    m.words(rasterPage, 3, 1, 3, 5)
    m.gpiMove(params{h, rasterPage})
    m.gpiLine(params{h, rasterPage + pointBytes})

    if got := m.surface.image.RGBAAt(0, 0); got != (color.RGBA{A: 255}) {
        t.Fatal("unexpected worker background", got)
    }
}

// TestRLE24 checks BGR runs, absolute packets with padding and invalid input.
func TestRLE24(t *testing.T) {
    data := []byte{
        3, 0, 0, 255, 0, 0,
        0, 3, 255, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 1,
    }

    decoded := decodeRLE24(data, 3, 2)

    if decoded == nil || decoded.At(0, 0) != (color.RGBA{B: 255, A: 255}) ||
        decoded.At(1, 0) != (color.RGBA{G: 255, A: 255}) ||
        decoded.At(2, 1) != (color.RGBA{R: 255, A: 255}) {
        t.Fatal("incorrect RLE24 packet colors or row order")
    }

    for _, bad := range [][]byte{data[:16], {4, 0, 0, 0, 0, 1}, {0, 2, 0, 3, 0, 1}} {
        if decodeRLE24(bad, 3, 2) != nil {
            t.Fatal("malformed RLE24 stream accepted")
        }
    }
}

// TestControlLayer verifies that physical pixels receive partial coverage
// while the logical template and hit regions remain unchanged.
func TestControlLayer(t *testing.T) {
    view := &ClientView{Width: 36, Height: 18}

    view.choiceButton(1, 1, 14, 1, 1, false)
    view.choiceButton(18, 1, 14, 3, 1, false)

    layer := view.ControlLayer(144)

    if layer == nil || layer.Bounds().Size() != image.Pt(54, 27) {
        t.Fatal("incorrect physical control dimensions")
    }

    for i := 3; i < len(layer.Pix); i += 4 {
        if alpha := layer.Pix[i]; alpha != 0 && alpha != 255 {
            return
        }
    }

    t.Fatal("missing edge coverage")
}

// TestControlMarks keeps a selected radio button between the background
// and the final border when a high-density dialog exceeds the layer limit.
func TestControlMarks(t *testing.T) {
    view := &ClientView{Width: 640, Height: 420}

    view.fillControl(0, 0, 640, 420, 0xffffff)
    view.radio(41, 21, 14, 0x123456, true)
    view.fillControl(0, 419, 640, 1, 0x808080)

    layer := view.ControlLayer(384)
    marks := view.ControlMarks()

    if layer != nil || len(marks) <= 2 ||
        marks[0] != view.Marks[0] || marks[len(marks) - 1] != view.Marks[1] {
        t.Fatal("missing fallback or incorrect control paint order")
    }

    for _, mark := range marks {
        if mark.RGB == 0x123456 && mark.Y == 28 && mark.X <= 48 && mark.X + mark.W > 48 {
            return
        }
    }

    t.Fatal("missing selection dot at the logical center of the radio button")
}
