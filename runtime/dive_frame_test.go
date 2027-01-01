package pm

import (
    "bytes"
    "image"
    "image/color"
    "testing"
)

// TestDiveFrameOwnership keeps the first frame indefinitely. Only a later
// explicitly released image may serve as storage for a new presentation.
func TestDiveFrameOwnership(t *testing.T) {
    const (
        edge  = clientDiveEdge
        red   = 0xff0000 // BGR4 guest pixels, little-endian.
        green = 0x00ff00
        blue  = 0x0000ff
    )

    m := newAPIMachine(t)
    buffers := openClientImages(t, m)
    source := m.display.images[buffers.from].address

    buffers.setup(t, m, edge, edge, diveFullyVisible)
    m.words(source, red, red, red, red)
    buffers.blit(t, m, diveScreenBuffer)

    retained := m.Drawing
    original := bytes.Clone(retained.Image.(*image.RGBA).Pix)

    buffers.blit(t, m, diveScreenBuffer)

    second := m.Drawing
    reusable := &second.Image.(*image.RGBA).Pix[0]

    m.ReleaseVideoFrame(second)
    m.words(source, green, green, green, green)
    buffers.blit(t, m, diveScreenBuffer)
    m.ReleaseVideoFrame(second)

    third := m.Drawing
    clipped := image.Rect(0, 0, edge - 1, edge - 1)

    m.putGPIRect(clientDiveRegion, clipped)
    buffers.setup(t, m, edge, edge, clientDiveOne)
    m.words(source, blue, blue, blue, blue)
    buffers.blit(t, m, diveScreenBuffer)

    current := m.Drawing.Image.(*image.RGBA)
    untouched := color.RGBA{G: byteMask, A: byteMask}
    changed := color.RGBA{B: byteMask, A: byteMask}

    if &current.Pix[0] != reusable || current == second.Image || current == third.Image ||
        current.RGBAAt(0, 0) != untouched || current.RGBAAt(0, edge - 1) != changed ||
        third.Image.At(0, edge - 1) != untouched || !bytes.Equal(original, retained.Image.(*image.RGBA).Pix) {
        t.Fatal("reused a retained image, lost a clipped pixel or failed to recycle the released buffer")
    }

    buffers.blit(t, m, diveScreenBuffer)

    if m.Drawing.Image == third.Image || &m.Drawing.Image.(*image.RGBA).Pix[0] == &third.Image.(*image.RGBA).Pix[0] {
        t.Fatal("stale acknowledgment incorrectly released a later frame")
    }
}

// TestDiveFrameClear checks buffer reuse after a resize. Pixels in the old
// allocation must never leak into the unpainted portion of a smaller client.
func TestDiveFrameClear(t *testing.T) {
    const edge = clientDiveEdge

    size := image.Pt(edge, edge)
    previous := image.NewRGBA(image.Rectangle{Max: size.Mul(2)})

    for i := range previous.Pix {
        previous.Pix[i] = byteMask
    }

    frames := videoFrames{spare: previous.Pix}
    frame := frames.next(size, nil, false)

    if !bytes.Equal(frame.Pix, make([]byte, edge * edge * divePixelBytes)) {
        t.Fatal("old pixels visible after resize")
    }
}
