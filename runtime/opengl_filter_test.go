package pm

import (
    "image"
    "image/color"
    "math"
    "testing"
)

// TestOpenGLFilterFootprint checks the two-by-two sampler against known
// weights in a padded subimage and against the GL 1.1 border and wrap rules.
func TestOpenGLFilterFootprint(t *testing.T) {
    const (
        edge       = 2    // Four corner texels, each with a single nonzero channel.
        rowPadding = 3    // Extra pixels outside the subimage.
        first      = 0.25 // First texel center in a two-texel row.
        second     = 0.75 // Second texel center.
        mid        = 0.5
        offset     = 0.375 // Weights of 3/4 and 1/4 along each axis.
    )

    backing := image.NewNRGBA(image.Rect(0, 0, edge + rowPadding, edge))
    pixels := backing.SubImage(image.Rect(0, 0, edge, edge)).(*image.NRGBA)
    object := newGLTexObject()
    level := glTexLevel{pixels: pixels, alpha: true}

    pixels.SetNRGBA(0, 0, color.NRGBA{R: math.MaxUint8})
    pixels.SetNRGBA(1, 0, color.NRGBA{G: math.MaxUint8})
    pixels.SetNRGBA(0, 1, color.NRGBA{B: math.MaxUint8})
    pixels.SetNRGBA(1, 1, color.NRGBA{A: math.MaxUint8})

    cases := []struct {
        s, t float64
        want glVector
    }{
        {first, first, glVector{1, 0, 0, 0}},
        {first, second, glVector{0, 0, 1, 0}},
        {mid, mid, glVector{0.25, 0.25, 0.25, 0.25}},
        {offset, offset, glVector{9.0 / 16, 3.0 / 16, 3.0 / 16, 1.0 / 16}},
        {0, first, glVector{0.5, 0.5, 0, 0}},
        {-first, second, glVector{0, 0, 0, 1}},
    }

    for _, sample := range cases {
        if got := glSample(object, level, sample.s, sample.t); got != sample.want {
            t.Fatalf("repeat (%g, %g) returned %v, want %v", sample.s, sample.t, got, sample.want)
        }
    }

    object.wrapS = glClampToBorder

    if got := glSample(object, level, 0, first); got != (glVector{0.5, 0, 0, 0}) {
        t.Fatalf("clamp blended the opposite edge into the sample %v", got)
    }

    for value := range math.MaxUint8 + 1 {
        pixels.SetNRGBA(0, 0, color.NRGBA{R: uint8(value)})

        if got := glSample(object, level, first, first); got[0] != float64(value) / math.MaxUint8 {
            t.Fatalf("channel %d decoded as %g", value, got[0])
        }
    }
}
