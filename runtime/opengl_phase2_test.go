package pm

import (
    "image/color"
    "math"
    "testing"
    "time"
)

// glTestVector writes explicitly encoded IEEE float values to guest memory.
func glTestVector(m *Machine, address int, values ...float32) {
    words := make([]int, len(values))

    for i, value := range values {
        words[i] = glTestFloat(value)
    }

    m.words(address, words...)
}

// TestOpenGLMaterialsAndLighting checks one-float page boundary, four-float
// color and call-time eye-space capture independently of the rendering math.
func TestOpenGLMaterialsAndLighting(t *testing.T) {
    const lastWord = rasterPage + page - dwordBytes
    const output = rasterPage + 64
    const glLightPosition = 0x1203

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestVector(m, lastWord, 43)
    glTestCall(t, m, "glMaterialfv", 0x0404, 0x1601, lastWord)
    glTestCall(t, m, "glGetMaterialfv", 0x0404, 0x1601, output)

    if m.word(output) != glTestFloat(43) || glTestCall(t, m, "glGetError") != 0 {
        t.Fatal("scalar shininess overread page")
    }

    glTestVector(m, rasterPage, 0.1, 0.2, 0.3, 0.4)
    glTestCall(t, m, "glMaterialfv", 0x0408, 0x1201, rasterPage)
    glTestCall(t, m, "glGetMaterialfv", 0x0405, 0x1201, output)

    for i, want := range []float32{.1, .2, .3, .4} {
        if got := m.word(output + i * dwordBytes); got != glTestFloat(want) {
            t.Fatal("wrong material width/value", got, want)
        }
    }

    glTestCall(t, m, "glTranslatef", glTestFloat(2), glTestFloat(3), glTestFloat(4))
    glTestVector(m, rasterPage, 1, 0, 0, 1)
    glTestCall(t, m, "glLightfv", 0x4000, glLightPosition, rasterPage)
    glTestVector(m, rasterPage, 1, 0, 0, 0)
    glTestCall(t, m, "glLightfv", 0x4001, glLightPosition, rasterPage)
    glTestCall(t, m, "glLoadIdentity")

    for light, want := range map[int][]float32{0x4000: {3, 3, 4, 1}, 0x4001: {1, 0, 0, 0}} {
        glTestCall(t, m, "glGetLightfv", light, glLightPosition, output)

        for i, x := range want {
            if m.word(output + i * dwordBytes) != glTestFloat(x) {
                t.Fatal("light was not captured at call time", light, x)
            }
        }
    }
}

// TestOpenGLLitTriangle verifies a lit colored vertex reaches the visible
// raster rather than only recording material/light parameters.
func TestOpenGLLitTriangle(t *testing.T) {
    m := newAPIMachine(t)
    m.workerFrame = false
    m.surface = nil

    glTestContext(t, m)
    glTestCall(t, m, "glClear", 0x4100)
    glTestVector(m, rasterPage, 0, 0, 0, 1)
    glTestCall(t, m, "glLightModelfv", 0x0b53, rasterPage)
    glTestVector(m, rasterPage, 1, 0, 0, 1)
    glTestCall(t, m, "glMaterialfv", 0x0408, 0x1201, rasterPage)
    glTestCall(t, m, "glEnable", 0x0b50)
    glTestCall(t, m, "glEnable", 0x4000)
    glTestCall(t, m, "glNormal3f", 0, 0, glTestFloat(1))
    glTestTriangle(t, m, 0)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    image := glTestCanvas(t, m)

    if got := image.RGBAAt(32, 32); got != (color.RGBA{R: 255, A: 255}) {
        t.Fatal("lit triangle diffuse pixel", got)
    }
}

// TestOpenGLTextureUnpack compares exact RGBA samples from identical 2x2 RGB
// content using the default row alignment and explicit one-byte alignment.
func TestOpenGLTextureUnpack(t *testing.T) {
    const (
        texTarget = 0x0de1
        rgb       = 0x1907
        ub        = 0x1401
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glBindTexture", texTarget, 1)
    glTestCall(t, m, "glTexParameteri", texTarget, 0x2800, 0x2600)
    glTestCall(t, m, "glTexParameteri", texTarget, 0x2801, 0x2600)
    glTestCall(t, m, "glEnable", texTarget)
    glTestCall(t, m, "glTexEnvi", 0x2300, 0x2200, 0x1e01)

    g := m.glCurrent()
    want := []glVector{{1, 0, 0, 1}, {0, 1, 0, 1}, {0, 0, 1, 1}, {1, 1, 1, 1}}

    for _, fixture := range []struct {
        align int
        data  []byte
    }{
        {4, []byte{255, 0, 0, 0, 255, 0, 8, 8, 0, 0, 255, 255, 255, 255}},
        {1, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255}},
    } {
        m.write(rasterPage, fixture.data)
        glTestCall(t, m, "glPixelStorei", 0x0cf5, fixture.align)
        glTestCall(t, m, "glTexImage2D", texTarget, 0, rgb, 2, 2, 0, rgb, ub, rasterPage)

        if glTestCall(t, m, "glGetError") != 0 {
            t.Fatal("texture upload failed")
        }

        for i, coord := range []glVector{{.25, .25, 0, 1}, {.75, .25, 0, 1}, {.25, .75, 0, 1}, {.75, .75, 0, 1}} {
            if sample := g.texture.apply(glVector{1, 1, 1, 1}, coord); sample != want[i] {
                t.Fatal("unpack/sample mismatch", fixture.align, i, sample)
            }
        }
    }
}

// TestOpenGLStridedArrays reads a triangle from a guest interleaved format,
// then updates it before a second ordinary draw. An invalid index must not
// read outside mapped guest data. Display-list capture is separate work.
func TestOpenGLStridedArrays(t *testing.T) {
    const stride = 4 * dwordBytes
    const output = rasterPage + 256

    m := newAPIMachine(t)

    glTestContext(t, m)

    for i, v := range [][3]float32{{-.75, -.75, 0}, {.75, -.75, 0}, {0, .75, 0}} {
        glTestVector(m, rasterPage + i * stride, v[0], v[1], v[2], 999)
    }

    m.write(output, []byte{0, 1, 2})
    glTestCall(t, m, "glVertexPointer", 3, 0x1406, stride, rasterPage)
    glTestCall(t, m, "glEnableClientState", 0x8074)
    glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)
    glTestCall(t, m, "glDrawElements", 0x0004, 3, 0x1401, output)

    g := m.glCurrent()

    if got := g.buffer.NRGBAAt(32, 32); got.R != 255 {
        t.Fatal("strided indexed vertex", got)
    }

    glTestCall(t, m, "glClear", 0x4000)

    for i := range 3 {
        glTestVector(m, rasterPage + i * stride, 9, 9, 0, 999)
    }

    glTestCall(t, m, "glDrawArrays", 0x0004, 0, 3)

    if got := g.buffer.NRGBAAt(32, 32); got.R != 0 {
        t.Fatal("draw reused old client bytes", got)
    }

    glTestCall(t, m, "glBegin", 0x0004)
    glTestCall(t, m, "glArrayElement", math.MaxInt32)
    glTestCall(t, m, "glEnd")

    if glTestCall(t, m, "glGetError") != 0x0501 {
        t.Fatal("invalid index was not rejected")
    }
}

// TestTCPIPClock verifies the two-word timeval, not a socket implementation.
func TestTCPIPClock(t *testing.T) {
    m := newAPIMachine(t)
    before := time.Now().Unix()

    if callOrdinal(t, m, "TCPIP32.102", rasterPage, 0) != 0 {
        t.Fatal("clock call failed")
    }

    if seconds, usec := int64(m.word(rasterPage)), m.word(rasterPage + dwordBytes); seconds < before || seconds > time.Now().Unix() || usec < 0 || usec >= 1_000_000 {
        t.Fatal("timeval invalid", seconds, usec)
    }

    if callOrdinal(t, m, "TCPIP32.102", rasterPage + page - dwordBytes, 0) != -1 {
        t.Fatal("short timeval destination accepted")
    }
}
