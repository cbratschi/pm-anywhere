package pm

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "fmt"
    "image"
    "image/color"
    "image/png"
    "io"
    "math"
    "os"
    "runtime"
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

// TestOpenGLOGFViewer loads the pinned real viewer, supplied DLLs and bundled
// 3DS model. Assert a real idle frame, input and resize; save private render
// evidence outside the source tree using host-specific filenames.
func TestOpenGLOGFViewer(t *testing.T) {
    const (
        archive      = "../../ogf-native-helpers.zip"
        archiveHash  = "55c49f0dbb085195777956758ce2c26169712b02f2e056747ae874824482ae8b"
        viewerHash   = "cb6fab055f3c0a9cd9b83b9076db8803d95669125213081769ec48f02f1f6fd4"
        modelHash    = "182de43a862e9328d1b6472e56118c0103172aeb803e3733e73d57c4e6169ab2"
        resizeWidth  = 600
        resizeHeight = 400
    )

    raw, err := os.ReadFile(archive)

    if os.IsNotExist(err) {
        t.Skip("private original OGFViewer archive unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    if fmt.Sprintf("%x", sha256.Sum256(raw)) != archiveHash {
        t.Fatal("different helper archive")
    }

    reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

    if err != nil {
        t.Fatal(err)
    }

    files := map[string][]byte{}

    for _, member := range reader.File {
        input, err := member.Open()

        if err != nil {
            t.Fatal(err)
        }

        files[member.Name], err = io.ReadAll(input)

        input.Close()

        if err != nil {
            t.Fatal(err)
        }
    }

    exe, model := files["ogf_os2.exe"], files["2101.3DS"]

    if fmt.Sprintf("%x", sha256.Sum256(exe)) != viewerHash || fmt.Sprintf("%x", sha256.Sum256(model)) != modelHash {
        t.Fatal("different original fixture")
    }

    useTestEngine(t)

    libraries := map[string][]byte{"DEVIL.DLL": files["devil.dll"], "ILU.DLL": files["ilu.dll"], "LIB3DS.DLL": files["lib3ds.dll"]}
    m, err := NewWithLibraries("OGF_OS2.EXE", exe, `C:\2101.3DS`, libraries)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if _, err = m.Drive.Put("2101.3DS", model); err != nil {
        t.Fatal(err)
    }

    observation := m.ObserveImports()

    if err = m.Run(); err != nil || m.ExitCode >= 0 {
        t.Fatalf("original model startup: %v / %d", err, m.ExitCode)
    }

    context := m.opengl.contexts[m.opengl.current[mainThreadID]]

    if context == nil || !context.double || context.buffer == nil || context.window == nullHandle {
        t.Fatal("no bound original drawable")
    }

    front := m.opengl.front[context.window]

    if front == nil || front.Bounds().Empty() {
        t.Fatal("no swapped original frame")
    }

    for _, entry := range observation.Imports {
        if entry.Name == "" {
            t.Fatal("unmapped original import", entry.Key)
        }
    }

    count := map[color.RGBA]int{}

    for y := range front.Rect.Dy() {
        for x := range front.Rect.Dx() {
            count[front.RGBAAt(x, y)]++
        }
    }

    if len(count) < 3 {
        t.Fatal("original model image is blank", count)
    }

    t.Logf("original viewer: %v, %d colors, %d mapped imports", front.Rect.Size(), len(count), len(observation.Imports))

    save := func(label string, picture *image.RGBA) {
        t.Helper()

        //Files are private evidence, never a bundled fixture or public asset.
        path := "../../ogf-phase5-" + runtime.GOOS + "-" + label + ".png"
        f, err := os.Create(path)

        if err != nil {
            t.Fatal(err)
        }

        if err = png.Encode(f, picture); err != nil {
            f.Close()
            t.Fatal(err)
        }

        if err = f.Close(); err != nil {
            t.Fatal(err)
        }
    }

    if m.OpenGLClientFrame(m.Canvas()) != front {
        t.Fatal("original viewer did not expose its unchanged opaque base raster")
    }

    save("model", front)

    if err = m.Click(320, 210); err != nil {
        t.Fatal("focus click", err)
    }

    t.Logf("after focus click focus=%x client=%x", m.focus, m.clientHWND)

    if err = m.Key(' ', vkSpace, 0); err != nil {
        t.Fatalf("original draw-mode key: %v", err)
    }

    rotated := m.opengl.front[context.window]

    if rotated == nil || bytes.Equal(front.Pix, rotated.Pix) {
        t.Fatal("original viewer draw-mode change produced no distinct frame")
    }

    save("color", rotated)

    if err = m.Resize(resizeWidth, resizeHeight); err != nil {
        t.Fatalf("original resize: %v", err)
    }

    resized := m.opengl.front[context.window]

    if resized == nil || resized.Rect.Size() != image.Pt(resizeWidth, resizeHeight) {
        t.Fatalf("unexpected resized drawable %v", resized)
    }

    save("resize", resized)
}

// TestOpenGLClientFrame confirms that the accelerated native upload path
// exposes only the unmodified full-window framebuffer. Text remains a
// separate overlaid PM layer, while clipped or composite content falls back.
func TestOpenGLClientFrame(t *testing.T) {
    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glClear", glColorBufferBit | glDepthBufferBit)
    glTestTriangle(t, m, 0)
    glTestCall(t, m, "pglSwapBuffers", pmAnchor, m.clientHWND)

    front := m.opengl.front[m.clientHWND]
    view := m.Canvas()

    if front == nil || m.OpenGLClientFrame(view) != front {
        t.Fatal("plain full-window GL raster was not retained")
    }

    copy := *view
    copy.Runs = []TextRun{{}}

    if m.OpenGLClientFrame(&copy) != front {
        t.Fatal("separate text overlay incorrectly blocks direct upload")
    }

    copy.Marks = append([]Mark(nil), view.Marks...)
    copy.Marks[0].clip = image.Rect(0, 0, 1, 1)

    if m.OpenGLClientFrame(&copy) != nil {
        t.Fatal("clipped frame bypassed PM composition")
    }

    copy = *view
    copy.Marks = append(append([]Mark(nil), view.Marks...), Mark{W: 1, H: 1})

    if m.OpenGLClientFrame(&copy) != nil {
        t.Fatal("additional PM drawing bypassed composition")
    }
}
