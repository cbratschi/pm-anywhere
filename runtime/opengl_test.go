package pm

import (
    "crypto/sha256"
    "fmt"
    "image"
    "image/color"
    "math"
    "os"
    "strings"
    "testing"
)

// glTestWords holds the original OGFViewer visual request using the IBM header
// tokens. The requested alpha channel must be backed by actual buffer data.
var glTestWords = []int{4, 8, 8, 9, 8, 10, 8, 11, 8, 5, 0}

// glTestCall uses the normal exported import registry, including names and
// exact IBM Gold ordinal aliases.
func glTestCall(t *testing.T, m *Machine, name string, args ...int) int {
    t.Helper()

    return callOrdinal(t, m, "OPENGL." + name, args...)
}

// glTestFloat encodes independent guest IEEE float inputs.
func glTestFloat(value float32) int {
    return int(math.Float32bits(value))
}

// glTestContext creates a valid double-buffered RGBA visual and binds it to
// the client using the same three public signatures as the original viewer.
func glTestContext(t *testing.T, m *Machine) int {
    t.Helper()

    m.words(rasterPage, glTestWords...)

    visual := glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage)

    if visual == nullPointer {
        t.Fatal("original visual request rejected")
    }

    context := glTestCall(t, m, "pglCreateContext", pmAnchor, visual, nullHandle, pmTrue)

    if context == nullHandle || glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmTrue {
        t.Fatal("indirect context could not bind", context)
    }

    return context
}

// TestOpenGLVisual verifies the guest structure's independent offsets,
// ordinal equivalence, flag grammar, null result and context ownership.
func TestOpenGLVisual(t *testing.T) {
    const (
        visualBytes           = 88
        rgbaOffset            = 4
        alphaOffset           = 20
        doubleBufferOffset    = 52
        depthOffset           = 64
        externalContextThread = 2
        tooMuchDepth          = 64
        configOrdinal         = "232"
        contextOrdinal        = "245"
        otherWindow           = 1900
    )

    m := newAPIMachine(t)

    m.words(rasterPage, glTestWords...)

    pointer := glTestCall(t, m, configOrdinal, pmAnchor, rasterPage)

    if pointer == nullPointer || !m.guestBuffer(pointer, visualBytes, readAccess) ||
        m.word(pointer + rgbaOffset) != pmTrue || m.word(pointer + alphaOffset) != 8 ||
        m.word(pointer + doubleBufferOffset) != pmTrue || m.word(pointer + depthOffset) != 24 ||
        glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage) != pointer {
        t.Fatal("incorrect IBM Gold visual structure")
    }

    for _, request := range [][]int{
        {4, 6, 0}, // unsupported stereo
        {4, 12, tooMuchDepth, 0},
        {4, 5, 18, 0}, // contradictory double and single buffer flags
        {4, 99, 0},    // unknown token
    } {
        m.words(rasterPage, request...)

        if glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage) != nullPointer {
            t.Fatal("unsupported visual advertised", request)
        }
    }

    m.words(rasterPage + page - dwordBytes, 4)

    if glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage + page - dwordBytes) != nullPointer {
        t.Fatal("truncated visual attribute list accepted")
    }

    context := glTestCall(t, m, contextOrdinal, pmAnchor, pointer, nullHandle, pmTrue)

    if context == nullHandle || glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, otherWindow) != pmFalse ||
        glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmTrue ||
        glTestCall(t, m, "pglGetCurrentContext", pmAnchor) != context ||
        glTestCall(t, m, "pglGetCurrentWindow", pmAnchor) != m.clientHWND {
        t.Fatal("bad context lifecycle")
    }

    m.workerID = externalContextThread

    if glTestCall(t, m, "pglGetCurrentContext", pmAnchor) != nullHandle ||
        glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmFalse {
        t.Fatal("context leaked across guest threads")
    }

    m.workerID = mainThreadID

    if glTestCall(t, m, "pglMakeCurrent", pmAnchor, nullHandle, nullHandle) != pmTrue {
        t.Fatal("failed to unbind")
    }

    m.workerID = externalContextThread

    if glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmTrue ||
        glTestCall(t, m, "pglDestroyContext", pmAnchor, context) != pmTrue ||
        glTestCall(t, m, "pglGetCurrentContext", pmAnchor) != nullHandle {
        t.Fatal("context was not released")
    }
}

// glTestTriangle uses a fixed triangle with winding and z specified independently
// of the rendering implementation.
func glTestTriangle(t *testing.T, m *Machine, z float32) {
    t.Helper()

    glTestCall(t, m, "glBegin", 0x0004)

    for _, v := range [][2]float32{{-0.75, -0.75}, {0.75, -0.75}, {0, 0.75}} {
        glTestCall(t, m, "glVertex3f", glTestFloat(v[0]), glTestFloat(v[1]), glTestFloat(z))
    }

    glTestCall(t, m, "glEnd")
}

// glTestCanvas paints the same retained client snapshot used by both adapters.
func glTestCanvas(t *testing.T, m *Machine) *image.RGBA {
    t.Helper()

    view := m.Canvas()

    if view == nil {
        t.Fatal("renderer did not publish a canvas")
    }

    screen := image.NewRGBA(image.Rect(0, 0, view.Width, view.Height))

    view.PaintAtDPI(screen, logicalDPI)

    return screen
}

// TestOpenGLRender covers alpha readback, clipping, depth testing, transform
// stack, double buffering, and the native and web shared retained paint path.
func TestOpenGLRender(t *testing.T) {
    const (
        center        = apiSurfaceExtent / 2
        colorDepth    = 0x4100 // GL_COLOR_BUFFER_BIT | GL_DEPTH_BUFFER_BIT
        depthTest     = 0x0b71
        testAlpha     = 0.25
        expectedAlpha = 64
        pixel         = rasterPage + 256
        nearZ         = -0.5
        farZ          = 0.5
        resized       = 48
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.surface = nil
    context := glTestContext(t, m)
    window := m.clientHWND

    glTestCall(t, m, "glClearColor", glTestFloat(0), glTestFloat(0), glTestFloat(1), glTestFloat(testAlpha))
    glTestCall(t, m, "glClear", colorDepth)
    glTestCall(t, m, "glEnable", depthTest)
    glTestCall(t, m, "glColor4f", glTestFloat(1), glTestFloat(0), glTestFloat(0), glTestFloat(testAlpha))
    glTestTriangle(t, m, nearZ)
    glTestCall(t, m, "glColor3f", glTestFloat(0), glTestFloat(1), glTestFloat(0))
    glTestTriangle(t, m, farZ)

    if len(m.marks[window]) != 0 {
        t.Fatal("double buffer displayed before swap")
    }

    glTestCall(t, m, "glReadPixels", center, center, 1, 1, 0x1908, 0x1401, pixel)

    if got := m.read(pixel, 4); got[0] != 255 || got[1] != 0 || got[2] != 0 || got[3] != expectedAlpha {
        t.Fatal("RGBA/depth readback incorrect", got)
    }

    glTestCall(t, m, "pglSwapBuffers", pmAnchor, window)

    first := glTestCanvas(t, m)

    if first.RGBAAt(center, center) != (color.RGBA{R: 255, A: 255}) ||
        first.RGBAAt(0, 0) != (color.RGBA{B: 255, A: 255}) {
        t.Fatal("retained canvas incorrect", first.RGBAAt(center, center), first.RGBAAt(0, 0))
    }

    glTestCall(t, m, "glClearColor", glTestFloat(0), glTestFloat(1), glTestFloat(0), glTestFloat(1))
    glTestCall(t, m, "glClear", colorDepth)

    if got := glTestCanvas(t, m).RGBAAt(center, center); got != (color.RGBA{R: 255, A: 255}) {
        t.Fatal("unpresented changes modified front", got)
    }

    glTestCall(t, m, "glPushMatrix")
    glTestCall(t, m, "glTranslatef", glTestFloat(3), glTestFloat(0), glTestFloat(0))
    glTestCall(t, m, "glColor3f", glTestFloat(1), glTestFloat(0), glTestFloat(0))
    glTestTriangle(t, m, nearZ) // entirely outside homogeneous clip volume
    glTestCall(t, m, "glPopMatrix")
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, window)

    if got := glTestCanvas(t, m).RGBAAt(center, center); got != (color.RGBA{G: 255, A: 255}) {
        t.Fatal("out-of-view triangle escaped clipping", got)
    }

    if first.RGBAAt(center, center) != (color.RGBA{R: 255, A: 255}) {
        t.Fatal("previous snapshot mutated")
    }

    m.sizes[window] = pair{resized, resized}

    glTestCall(t, m, "glViewport", 0, 0, resized, resized)
    glTestCall(t, m, "glClear", colorDepth)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, window)

    latest := glTestCanvas(t, m)

    if latest.Rect.Dx() != resized || latest.Rect.Dy() != resized || len(m.marks[window]) != 1 {
        t.Fatal("resize retained a stale framebuffer", latest.Rect, len(m.marks[window]))
    }

    glTestCall(t, m, "glPopMatrix")

    if glTestCall(t, m, "glGetError") != 0x0504 || glTestCall(t, m, "glGetError") != 0 {
        t.Fatal("GL stack error was not consumed")
    }

    m.releaseGLWindow(window)

    if glTestCall(t, m, "pglGetCurrentContext", pmAnchor) != nullHandle ||
        m.opengl.contexts[context].buffer != nil {
        t.Fatal("window release did not clear context")
    }
}

// TestOpenGLCullAndSingleBuffer checks front-face culling and the publication
// boundary for a single-buffer visual separately from double-buffer swap.
func TestOpenGLCullAndSingleBuffer(t *testing.T) {
    const (
        center      = apiSurfaceExtent / 2
        cull        = 0x0b44
        front       = 0x0404
        back        = 0x0405
        colorBuffer = 0x4000
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.surface = nil

    m.words(rasterPage, 4, 18, 0)

    visual := glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage)
    context := glTestCall(t, m, "pglCreateContext", pmAnchor, visual, 0, 0)

    if context == 0 || glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmTrue {
        t.Fatal("single-buffer binding failed")
    }

    glTestCall(t, m, "glClear", colorBuffer)
    glTestCall(t, m, "glEnable", cull)
    glTestCall(t, m, "glCullFace", front)
    glTestTriangle(t, m, 0)
    glTestCall(t, m, "glFlush")

    if got := glTestCanvas(t, m).RGBAAt(center, center); got != (color.RGBA{A: 255}) {
        t.Fatal("front-facing triangle not culled", got)
    }

    glTestCall(t, m, "glCullFace", back)
    glTestTriangle(t, m, 0)
    glTestCall(t, m, "glFlush")

    if got := glTestCanvas(t, m).RGBAAt(center, center); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
        t.Fatal("front-facing triangle lost", got)
    }
}

// TestOpenGLOGFViewer is an optional original-program acceptance probe for
// the private archive collected for this feature. It never modifies the
// original executable and explicitly does not claim that the model renders.
func TestOpenGLOGFViewer(t *testing.T) {
    const (
        viewer     = "../../ogf_os2.exe"
        model      = "../../2101.3DS"
        viewerHash = "cb6fab055f3c0a9cd9b83b9076db8803d95669125213081769ec48f02f1f6fd4"
        modelHash  = "182de43a862e9328d1b6472e56118c0103172aeb803e3733e73d57c4e6169ab2"
    )

    exe, err := os.ReadFile(viewer)

    if os.IsNotExist(err) {
        t.Skip("private original OGFViewer unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    data, err := os.ReadFile(model)

    if err != nil {
        t.Fatal(err)
    }

    if fmt.Sprintf("%x", sha256.Sum256(exe)) != viewerHash ||
        fmt.Sprintf("%x", sha256.Sum256(data)) != modelHash {
        t.Fatal("different original viewer/model fixture")
    }

    useTestEngine(t)

    m, err := New("OGF_OS2.EXE", exe, `C:\2101.3DS`)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if _, err = m.Drive.Put("2101.3DS", data); err != nil {
        t.Fatal(err)
    }

    //Observe the first unsupported API, then inspect actual context state.
    observation := m.ObserveImports()
    err = m.Run()

    if err == nil || !strings.Contains(err.Error(), "unsupported OS/2 API: OPENGL.") {
        t.Fatalf("unexpected initial guest boundary: %v", err)
    }

    context := m.opengl.contexts[m.opengl.current[mainThreadID]]

    if context == nil || !context.double || context.buffer == nil || context.window == nullHandle {
        t.Fatalf("original program did not create/bind a real context: %v; current=%v", err, m.opengl.current)
    }

    t.Logf("OGFViewer created an RGBA double-buffered %v drawable; last API %s; %d imports",
        context.buffer.Rect.Size(), m.LastAPI, len(observation.Imports))
}
