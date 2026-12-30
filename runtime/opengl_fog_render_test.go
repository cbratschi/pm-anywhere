package pm

import (
    "image/color"
    "testing"
)

// fogTestCenter is the drawable pixel hit by a point at the GL origin.
const fogTestCenter = apiSurfaceExtent / 2

// glFogPoint emits a homogeneous point through the API. The independent
// z and w let tests distinguish eye depth from clip or window depth.
func glFogPoint(t *testing.T, m *Machine, z, w float32) {
    t.Helper()

    const origin = 0

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glVertex4f", origin, origin, glTestFloat(z), glTestFloat(w))
    glTestCall(t, m, "glEnd")
}

// glFogPixel checks an unpremultiplied device pixel and the context error.
func glFogPixel(t *testing.T, m *Machine, x, y int, want color.NRGBA) {
    t.Helper()

    got := m.glCurrent().buffer.NRGBAAt(x, y)
    code := glTestCall(t, m, "glGetError")

    if got != want || code != glNoError {
        t.Fatalf("pixel (%d,%d) is %v with error %#x, want %v", x, y, got, code, want)
    }
}

// TestOpenGLFogEquations checks all three equations at an eye distance
// of one half. Red is the source, blue is the fog and alpha stays at 25%.
func TestOpenGLFogEquations(t *testing.T) {
    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glColor4f", glTestFloat(1), glTestFloat(0), glTestFloat(0), glTestFloat(0.25))
    glTestVector(m, rasterPage, 0, 0, 1, 1)
    glTestCall(t, m, "glFogfv", glFogColor, rasterPage)
    glTestCall(t, m, "glEnable", glFog)

    cases := []struct {
        mode int
        want color.NRGBA
    }{
        {glExp, color.NRGBA{R: 155, B: 100, A: 64}},
        {glExp2, color.NRGBA{R: 199, B: 56, A: 64}},
        {glLinear, color.NRGBA{R: 128, B: 128, A: 64}},
    }

    for _, c := range cases {
        glTestCall(t, m, "glFogi", glFogMode, c.mode)
        glFogPoint(t, m, -1, 2)
        glFogPixel(t, m, fogTestCenter, fogTestCenter, c.want)
        glFogPoint(t, m, 0.5, 1)
        glFogPixel(t, m, fogTestCenter, fogTestCenter, c.want)
    }

    //linear factors clamp at both ends, including a translated eye position
    glTestCall(t, m, "glFogf", glFogStart, glTestFloat(0.25))
    glTestCall(t, m, "glFogf", glFogEnd, glTestFloat(0.75))
    glFogPoint(t, m, 0, 1)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 255, A: 64})
    glTestCall(t, m, "glTranslatef", glTestFloat(0), glTestFloat(0), glTestFloat(-1))
    glFogPoint(t, m, 0, 1)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{B: 255, A: 64})
}

// TestOpenGLFogInterpolation checks clip intersections and perspective on
// a flat-shaded white primitive against black fog. All projection depths
// are identical in the second half, while the eye distances differ.
func TestOpenGLFogInterpolation(t *testing.T) {
    const (
        leftEdge       = 0
        farDistance    = 4
        triangleColumn = fogTestCenter - 1
        triangleRow    = apiSurfaceExtent / 8
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glShadeModel", glFlat)
    glTestCall(t, m, "glFogi", glFogMode, glLinear)
    glTestCall(t, m, "glEnable", glFog)

    //the clipped endpoint at x = -1 has depth 0.25, the center has 0.5
    glTestCall(t, m, "glBegin", glLines)
    glTestCall(t, m, "glVertex3f", glTestFloat(-2), glTestFloat(0), glTestFloat(0))
    glTestCall(t, m, "glVertex3f", glTestFloat(1), glTestFloat(0), glTestFloat(-0.75))
    glTestCall(t, m, "glEnd")
    glFogPixel(t, m, leftEdge, fogTestCenter, color.NRGBA{R: 191, G: 191, B: 191, A: 255})
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

    //clip w = -eye z, clip z = 0. A midpoint between depths 1 and 4
    //has eye distance 1.6 after perspective division, giving 60% white
    projection := []float32{
        1, 0, 0, 0,
        0, 1, 0, 0,
        0, 0, 0, -1,
        0, 0, 0, 0,
    }

    glTestVector(m, rasterPage, projection...)
    glTestCall(t, m, "glMatrixMode", glProjection)
    glTestCall(t, m, "glLoadMatrixf", rasterPage)
    glTestCall(t, m, "glFogi", glFogEnd, farDistance)
    glTestCall(t, m, "glBegin", glLines)
    glTestCall(t, m, "glVertex3f", glTestFloat(-1), glTestFloat(0), glTestFloat(-1))
    glTestCall(t, m, "glVertex3f", glTestFloat(4), glTestFloat(0), glTestFloat(-4))
    glTestCall(t, m, "glEnd")
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 153, G: 153, B: 153, A: 255})

    //the triangle's sample center is half a pixel left of the line midpoint
    glTestCall(t, m, "glBegin", glTriangles)
    glTestCall(t, m, "glVertex3f", glTestFloat(-1), glTestFloat(1), glTestFloat(-1))
    glTestCall(t, m, "glVertex3f", glTestFloat(4), glTestFloat(4), glTestFloat(-4))
    glTestCall(t, m, "glVertex3f", glTestFloat(-1), glTestFloat(-1), glTestFloat(-1))
    glTestCall(t, m, "glEnd")
    glFogPixel(t, m, triangleColumn, triangleRow, color.NRGBA{R: 154, G: 154, B: 154, A: 255})
}

// TestOpenGLFogOrdering replaces white with a red texel at alpha 128.
// Half blue fog leaves alpha above the threshold before blending over green.
func TestOpenGLFogOrdering(t *testing.T) {
    const (
        texel     = 1
        baseLevel = 0
        noBorder  = 0
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glClearColor", glTestFloat(0), glTestFloat(1), glTestFloat(0), glTestFloat(1))
    glTestCall(t, m, "glClear", glColorBufferBit)
    m.write(rasterPage, []byte{255, 0, 0, 128})
    glTestCall(
        t,
        m,
        "glTexImage2D",
        glTexture2D,
        baseLevel,
        glRGBAFormat,
        texel,
        texel,
        noBorder,
        glRGBAFormat,
        glUnsignedByte,
        rasterPage,
    )
    glTestCall(t, m, "glTexEnvi", glTextureEnv, glTextureEnvMode, glReplace)
    glTestCall(t, m, "glEnable", glTexture2D)
    glTestVector(m, rasterPage, 0, 0, 1, 0)
    glTestCall(t, m, "glFogfv", glFogColor, rasterPage)
    glTestCall(t, m, "glFogi", glFogMode, glLinear)
    glTestCall(t, m, "glEnable", glFog)
    glTestCall(t, m, "glAlphaFunc", glGreater, glTestFloat(0.5))
    glTestCall(t, m, "glEnable", glAlphaTest)
    glTestCall(t, m, "glBlendFunc", glSrcAlpha, glOneMinusSrcAlpha)
    glTestCall(t, m, "glEnable", glBlend)
    glFogPoint(t, m, -0.5, 1)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 64, G: 127, B: 64, A: 191})
}

// TestOpenGLFogDeferredReplay forces the platform-independent fallback.
// Earlier batches keep their unfogged colors and the next draw uses fog.
func TestOpenGLFogDeferredReplay(t *testing.T) {
    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()
    g.gpu = &glGPUFrame{}

    glTestTriangle(t, m, -0.5)

    frame := g.gpu
    g.gpu = nil

    if frame == nil || len(frame.vertices) == 0 {
        t.Fatal("missing unfogged deferred geometry")
    }

    glTestCall(t, m, "glFogi", glFogMode, glLinear)
    glTestCall(t, m, "glEnable", glFog)
    g.replayHardware(frame)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

    g.gpu = &glGPUFrame{}

    glTestTriangle(t, m, -0.5)

    if g.gpu != nil || !g.fog.enabled {
        t.Fatal("fog state was lost or fogged vertices entered a hardware batch")
    }

    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
}

// TestOpenGLMetalFog checks both sides of a native Metal to CPU transition.
// A fogged point behind a deferred triangle must fail the depth test, while
// one in front must use the restored fog parameters after depth replay.
func TestOpenGLMetalFog(t *testing.T) {
    if !glMetalAvailable() {
        t.Skip("native Metal device or pipeline unavailable")
    }

    const (
        expectedFrames = 1 // Only the initial triangle is hardware compatible.
        noFallbacks    = 0 // A planned CPU draw is not a failed GPU submission.
    )

    t.Setenv("PMANYWHERE_GL_GPU", "metal")

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestCall(t, m, "glEnable", glDepthTest)
    glTestCall(t, m, "glColor3f", glTestFloat(1), glTestFloat(0), glTestFloat(0))
    glTestTriangle(t, m, 0)
    glTestCall(t, m, "glFogi", glFogMode, glLinear)
    glTestCall(t, m, "glEnable", glFog)
    glTestCall(t, m, "glColor3f", glTestFloat(1), glTestFloat(1), glTestFloat(1))
    glFogPoint(t, m, 0.5, 1)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 255, A: 255})
    glFogPoint(t, m, -0.5, 1)
    glFogPixel(t, m, fogTestCenter, fogTestCenter, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

    g := m.glCurrent()

    if g.gpuFrames != expectedFrames || g.gpuFallbacks != noFallbacks || g.gpuDepthFrame != nil {
        t.Fatalf("unexpected hardware route, %d frames and %d failed submissions", g.gpuFrames, g.gpuFallbacks)
    }
}
