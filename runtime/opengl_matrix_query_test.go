package pm

import (
    "bytes"
    "image/color"
    "math"
    "testing"
)

// glMatrixQueries pairs each mode with its IBM GL.H query names and
// the implemented depth limit, including the initial identity matrix.
var glMatrixQueries = []struct {
    mode, matrix, depth, maximum, limit int
}{
    {glModelview, glModelviewMatrix, glModelviewStackDepth, glMaxModelviewStackDepth, 32},
    {glProjection, glProjectionMatrix, glProjectionStackDepth, glMaxProjectionStackDepth, 2},
    {glTexture, glTextureMatrix, glTextureStackDepth, glMaxTextureStackDepth, 2},
}

// TestOpenGLMatrixQueryABI checks an asymmetric matrix in all four guest
// layouts. The low bit of the first double detects a lossy float round trip.
// The last two values exceed the range of both GLint and GLfloat.
func TestOpenGLMatrixQueryABI(t *testing.T) {
    const (
        end         = rasterPage + page
        doubleBytes = 2 * dwordBytes
        sentinel    = 0xa5
    )

    doubles := []float64{
        math.Nextafter(1, 2), -2.75, 0, 4.25,
        -5.25, 0, 7.75, 8,
        9, 10, -11, -0.25,
        13, 14, math.MaxFloat64, -math.MaxFloat64,
    }
    floats := []float32{
        1, -2.75, 0, 4.25,
        -5.25, 0, 7.75, 8,
        9, 10, -11, -0.25,
        13, 14, math.MaxFloat32, -math.MaxFloat32,
    }
    integers := []int32{
        1, -3, 0, 4,
        -5, 0, 8, 8,
        9, 10, -11, 0,
        13, 14, math.MaxInt32, math.MinInt32,
    }
    booleans := []byte{
        1, 1, 0, 1,
        1, 0, 1, 1,
        1, 1, 1, 1,
        1, 1, 1, 1,
    }
    wide := make([]byte, len(doubles) * doubleBytes)
    single := make([]byte, len(floats) * dwordBytes)
    signed := make([]byte, len(integers) * dwordBytes)

    for i := range doubles {
        le.PutUint64(wide[i * doubleBytes:], math.Float64bits(doubles[i]))
        le.PutUint32(single[i * dwordBytes:], math.Float32bits(floats[i]))
        le.PutUint32(signed[i * dwordBytes:], uint32(integers[i]))
    }

    outputs := map[string][]byte{
        "glGetDoublev":  wide,
        "glGetFloatv":   single,
        "glGetIntegerv": signed,
        "glGetBooleanv": booleans,
    }
    m := newAPIMachine(t)

    glTestContext(t, m)
    m.write(rasterPage, wide)

    for _, q := range glMatrixQueries {
        glTestCall(t, m, "glMatrixMode", q.mode)
        glTestCall(t, m, "glLoadMatrixd", rasterPage)

        for name, want := range outputs {
            address := end - len(want)
            blank := bytes.Repeat([]byte{sentinel}, len(want))

            m.write(address, blank)
            glTestCall(t, m, name, q.matrix, address + 1)

            if code := glTestCall(t, m, "glGetError"); code != glInvalidValue ||
                !bytes.Equal(m.read(address, len(blank)), blank) {
                t.Fatalf("%s(%#x) short output error %#x or partial write", name, q.matrix, code)
            }

            glTestCall(t, m, name, q.matrix, address)

            if code := glTestCall(t, m, "glGetError"); code != glNoError ||
                !bytes.Equal(m.read(address, len(want)), want) {
                t.Fatalf("%s(%#x) error %#x or mismatched column-major matrix", name, q.matrix, code)
            }
        }

        glTestCall(t, m, "glLoadIdentity")
    }
}

// TestOpenGLMatrixQueries checks stack capacities, isolated transformations
// and named queries that must ignore the currently selected edit mode.
func TestOpenGLMatrixQueries(t *testing.T) {
    const (
        baseDepth    = 1
        translationX = (glMatrixOrder - 1) * glMatrixOrder
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    for i, q := range glMatrixQueries {
        glTestCall(t, m, "glGetIntegerv", q.maximum, rasterPage)

        if m.word(rasterPage) != q.limit {
            t.Fatalf("mode %#x returned the wrong stack limit", q.mode)
        }

        glTestCall(t, m, "glMatrixMode", q.mode)

        for depth := baseDepth; depth < q.limit; depth++ {
            glTestCall(t, m, "glPushMatrix")
        }

        glTestCall(t, m, "glPushMatrix")

        if glTestCall(t, m, "glGetError") != glStackOverflow {
            t.Fatalf("mode %#x accepted excess stack depth", q.mode)
        }

        glTestCall(t, m, "glTranslatef", glTestFloat(float32(i + 1)), glTestFloat(0), glTestFloat(0))
    }

    for i, q := range glMatrixQueries {
        glTestCall(t, m, "glGetIntegerv", q.depth, rasterPage)

        if m.word(rasterPage) != q.limit {
            t.Fatalf("mode %#x lost its top matrix", q.mode)
        }

        glTestCall(t, m, "glGetFloatv", q.matrix, rasterPage)

        if m.word(rasterPage + translationX * dwordBytes) != glTestFloat(float32(i + 1)) {
            t.Fatalf("mode %#x returned the wrong X translation", q.mode)
        }

        glTestCall(t, m, "glMatrixMode", q.mode)

        for depth := q.limit; depth > baseDepth; depth-- {
            glTestCall(t, m, "glPopMatrix")
        }

        glTestCall(t, m, "glPopMatrix")

        if glTestCall(t, m, "glGetError") != glStackUnderflow {
            t.Fatalf("mode %#x lost its base matrix", q.mode)
        }

        glTestCall(t, m, "glGetIntegerv", q.depth, rasterPage)

        if m.word(rasterPage) != baseDepth {
            t.Fatalf("mode %#x did not return to its base depth", q.mode)
        }
    }
}

// TestOpenGLTextureMatrix draws a two-texel texture with generated S = 0.25.
// Translating after generation selects the green texel. Popping the texture
// matrix restores red, even while another matrix mode is current.
func TestOpenGLTextureMatrix(t *testing.T) {
    const (
        width     = 2
        height    = 1
        baseLevel = 0
        border    = 0
        center    = apiSurfaceExtent / 2
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    m.write(rasterPage, []byte{255, 0, 0, 255, 0, 255, 0, 255})
    glTestCall(
        t,
        m,
        "glTexImage2D",
        glTexture2D,
        baseLevel,
        glRGBAFormat,
        width,
        height,
        border,
        glRGBAFormat,
        glUnsignedByte,
        rasterPage,
    )
    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMinFilter, glNearest)
    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMagFilter, glNearest)
    glTestCall(t, m, "glEnable", glTexture2D)
    glTestVector(m, rasterPage, 0, 0, 0, 0.25)
    glTestCall(t, m, "glTexGeni", glS, glTextureGenMode, glObjectLinear)
    glTestCall(t, m, "glTexGenfv", glS, glObjectPlane, rasterPage)
    glTestCall(t, m, "glEnable", glTextureGenS)
    glTestCall(t, m, "glMatrixMode", glTexture)
    glTestCall(t, m, "glPushMatrix")
    glTestCall(t, m, "glTranslatef", glTestFloat(0.5), glTestFloat(0), glTestFloat(0))
    glTestCall(t, m, "glMatrixMode", glModelview)
    glTestTriangle(t, m, 0)

    g := m.glCurrent()

    if got := g.buffer.NRGBAAt(center, center); got != (color.NRGBA{G: 255, A: 255}) {
        t.Fatalf("translated texture produced %v, want green", got)
    }

    glTestCall(t, m, "glMatrixMode", glTexture)
    glTestCall(t, m, "glPopMatrix")
    glTestCall(t, m, "glMatrixMode", glProjection)
    glTestTriangle(t, m, 0)

    if got := g.buffer.NRGBAAt(center, center); got != (color.NRGBA{R: 255, A: 255}) ||
        glTestCall(t, m, "glGetError") != glNoError {
        t.Fatalf("restored texture produced %v or a GL error", got)
    }
}
