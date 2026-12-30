package pm

import (
    "image"
    "testing"
)

// TestOpenGLFrameReplacement checks that a complete PM repaint invalidates
// the earlier direct-upload client even if the host holds an old snapshot.
func TestOpenGLFrameReplacement(t *testing.T) {
    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    stale := m.Canvas()
    stale.Marks = append([]Mark(nil), stale.Marks...)

    if m.OpenGLClientFrame(stale) == nil {
        t.Fatal("initial GL frame is unavailable")
    }

    m.colorMark(m.clientHWND, 0, 0, stale.Width, stale.Height, rgbMask, false)

    if m.OpenGLClientFrame(stale) != nil {
        t.Fatal("an opaque PM repaint left the old GL frame eligible for direct upload")
    }
}

// TestOpenGLResizeAtPictureLimit reserves one picture slot for the drawable.
// Shrinking it must only charge the replacement against the retention limit.
func TestOpenGLResizeAtPictureLimit(t *testing.T) {
    const smaller = apiSurfaceExtent / 2

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    for x := range maxPictures - 1 {
        m.retainImage(m.frameHWND, image.NewRGBA(image.Rect(x, 0, x + 1, 1)))
    }

    if m.markCount != maxPictures {
        t.Fatalf("retained %d marks, expected %d", m.markCount, maxPictures)
    }

    m.sizes[m.clientHWND] = pair{smaller, smaller}

    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    if err := glTestCall(t, m, "glGetError"); err != glNoError {
        t.Fatalf("replacing a drawable at the retention limit failed with %#x", err)
    }

    if m.markCount != maxPictures || len(m.marks[m.clientHWND]) != 1 ||
        m.marks[m.clientHWND][0].W != smaller || m.marks[m.clientHWND][0].H != smaller {
        t.Fatal("the replacement lost an unrelated picture or kept the larger drawable")
    }
}

// TestOpenGLMetalDepthComparison checks a depth whose 24-bit rounding
// differs after conversion to a 32-bit floating-point Metal attachment.
func TestOpenGLMetalDepthComparison(t *testing.T) {
    if !glMetalAvailable() {
        t.Skip("native Metal device or pipeline unavailable")
    }

    const (
        center = apiSurfaceExtent / 2
        depth  = 0.3
    )

    t.Setenv("PMANYWHERE_GL_GPU", "metal")

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glEnable", glDepthTest)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)
    glTestTriangle(t, m, depth)
    glTestCall(t, m, "glDepthFunc", glEqual)
    glTestCall(t, m, "glColor3f", 0, glTestFloat(1), 0)
    glTestTriangle(t, m, depth)

    g := m.glCurrent()

    if got := g.buffer.NRGBAAt(center, center); got.G != glOpaqueByte {
        t.Fatalf("drawing the same triangle at equal depth gave %#v", got)
    }
}

// TestOpenGLMetalDepthAfterSwap checks that a color-only clear between a
// Metal swap and a GL_NOTEQUAL draw cannot erase depth or restore stale ink.
func TestOpenGLMetalDepthAfterSwap(t *testing.T) {
    if !glMetalAvailable() {
        t.Skip("native Metal device or pipeline unavailable")
    }

    const (
        center = apiSurfaceExtent / 2
        depth  = 0.3 // A 24-bit rounding boundary after the NDC conversion.
    )

    t.Setenv("PMANYWHERE_GL_GPU", "metal")

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glEnable", glDepthTest)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)
    glTestTriangle(t, m, depth)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    g := m.glCurrent()

    if g.gpuFrames == 0 || g.gpuFallbacks != 0 {
        t.Fatal("first pass did not run on Metal")
    }

    glTestCall(t, m, "glClearColor", 0, 0, glTestFloat(1), glTestFloat(1))
    glTestCall(t, m, "glClear", glColorBufferBit)
    glTestCall(t, m, "glDepthFunc", glNotEqual)
    glTestCall(t, m, "glColor3f", 0, glTestFloat(1), 0)
    glTestTriangle(t, m, depth)

    if got := g.buffer.NRGBAAt(center, center); got.B != glOpaqueByte {
        t.Fatalf("GL_NOTEQUAL or depth reconstruction changed cleared color to %#v", got)
    }

    glTestCall(t, m, "glClear", glDepthBufferBit)
    glTestTriangle(t, m, depth)

    if got := g.buffer.NRGBAAt(center, center); got.G != glOpaqueByte {
        t.Fatalf("depth clear retained the prior pass, got %#v", got)
    }
}
