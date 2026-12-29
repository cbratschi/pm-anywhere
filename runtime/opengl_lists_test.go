package pm

import "testing"

// TestOpenGLListCapture compiles indexed geometry and then mutates both
// guest vertex data and its pointers. Replay must retain decoded positions and
// attributes while applying the current modelview at execution time.
func TestOpenGLListCapture(t *testing.T) {
    const (
        indices      = rasterPage + 256
        other        = rasterPage + 512
        stride       = 3 * dwordBytes
        count        = 3
        triangle     = 0x0004
        floatType    = 0x1406
        unsignedByte = 0x1401
        vertexArray  = 0x8074
        colorArray   = 0x8076
        compile      = 0x1300
        colorBuffer  = 0x4000
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    for i, v := range [][3]float32{{-.75, -.75, 0}, {.75, -.75, 0}, {0, .75, 0}} {
        glTestVector(m, rasterPage + i * stride, v[0], v[1], v[2])
        glTestVector(m, other + i * stride, 1, 0, 0)
    }

    m.write(indices, []byte{0, 1, 2})
    glTestCall(t, m, "glVertexPointer", count, floatType, stride, rasterPage)
    glTestCall(t, m, "glColorPointer", count, floatType, stride, other)
    glTestCall(t, m, "glEnableClientState", vertexArray)
    glTestCall(t, m, "glEnableClientState", colorArray)

    name := glTestCall(t, m, "glGenLists", 1)

    if name == 0 || glTestCall(t, m, "glIsList", name) != pmFalse {
        t.Fatal("reserved name is not a complete list", name)
    }

    glTestCall(t, m, "glNewList", name, compile)
    glTestCall(t, m, "glDrawElements", triangle, count, unsignedByte, indices)
    glTestCall(t, m, "glEndList")

    g := m.glCurrent()

    if g.buffer.NRGBAAt(32, 32).R != 0 || glTestCall(t, m, "glIsList", name) != pmTrue ||
        glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("compile-only draw changed the raster or failed")
    }

    for i := range count {
        glTestVector(m, rasterPage + i * stride, 2, 2, 0)
        glTestVector(m, other + i * stride, 0, 1, 0)
    }

    glTestCall(t, m, "glVertexPointer", count, floatType, stride, other)
    glTestCall(t, m, "glCallList", name)

    if ink := g.buffer.NRGBAAt(32, 32); ink.R != 255 || ink.G != 0 {
        t.Fatal("list replay reread guest memory", ink)
    }

    glTestCall(t, m, "glClear", colorBuffer)
    glTestCall(t, m, "glTranslatef", glTestFloat(2), 0, 0)
    glTestCall(t, m, "glCallList", name)

    if g.buffer.NRGBAAt(32, 32).R != 0 {
        t.Fatal("list replay used compile-time transform")
    }

    glTestCall(t, m, "glLoadIdentity")
    glTestCall(t, m, "glDrawElements", triangle, count, unsignedByte, indices)

    if g.buffer.NRGBAAt(32, 32).R != 0 {
        t.Fatal("ordinary draw failed to use changed client pointers")
    }

    glTestCall(t, m, "glDeleteLists", name, 1)

    if glTestCall(t, m, "glIsList", name) != pmFalse || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("list deletion or execution failed")
    }
}

// TestOpenGLListReplay covers late binding, compile-and-execute, empty lists,
// matrix pointer capture, and recursion bounds using the published API names.
func TestOpenGLListReplay(t *testing.T) {
    const (
        compile        = 0x1300
        compileExecute = 0x1301
        translation    = 12
        stackOverflow  = 0x0503
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    first := glTestCall(t, m, "glGenLists", 3)
    second, recursive := first + 1, first + 2

    glTestCall(t, m, "glNewList", first, compile)
    glTestCall(t, m, "glCallList", second)
    glTestCall(t, m, "glEndList")
    glTestCall(t, m, "glNewList", second, compileExecute)
    glTestCall(t, m, "glTranslatef", glTestFloat(2), 0, 0)
    glTestCall(t, m, "glEndList")

    g := m.glCurrent()

    if g.model[0][translation] != 2 {
        t.Fatal("compile-and-execute did not execute")
    }

    glTestCall(t, m, "glLoadIdentity")
    glTestCall(t, m, "glCallList", first)

    if g.model[0][translation] != 2 {
        t.Fatal("nested list did not resolve the new definition")
    }

    glTestVector(m, rasterPage, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 3, 0, 0, 1)
    glTestCall(t, m, "glNewList", second, compile)
    glTestCall(t, m, "glLoadMatrixf", rasterPage)
    glTestCall(t, m, "glEndList")
    glTestVector(m, rasterPage, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 9, 0, 0, 1)
    glTestCall(t, m, "glCallList", first)

    if g.model[0][translation] != 3 {
        t.Fatal("list did not snapshot the matrix")
    }

    glTestCall(t, m, "glNewList", second, compile)
    glTestCall(t, m, "glEndList")

    if glTestCall(t, m, "glIsList", second) != pmTrue {
        t.Fatal("empty completed list is valid")
    }

    glTestCall(t, m, "glNewList", recursive, compile)
    glTestCall(t, m, "glCallList", recursive)
    glTestCall(t, m, "glEndList")
    glTestCall(t, m, "glCallList", recursive)

    if glTestCall(t, m, "glGetError") != stackOverflow {
        t.Fatal("recursive list did not stop at the stack limit")
    }

    glTestCall(t, m, "glCallList", first)

    if glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("failed replay corrupted subsequent list execution")
    }
}

// TestOpenGLAccumAndPolygon verifies the actual accumulation visual and
// pixel output, and checks that a GL_LINE quad omits its internal diagonal.
func TestOpenGLAccumAndPolygon(t *testing.T) {
    const (
        visualAccumRedOffset = 36
        accumRedRequest      = 14
        requestedBits        = 1
        accumBits            = 16
        accumMask            = 0x0200
        colorMask            = 0x4000
        allFaces             = 0x0408
        lineMode             = 0x1b01
        fillMode             = 0x1b02
        quads                = 0x0007
        accumulate           = 0x0100
        load                 = 0x0101
        ret                  = 0x0102
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    ordinary := m.pglGetCurrentContext(params{pmAnchor})

    if m.glCurrent().accumEnabled {
        t.Fatal("ordinary visual unexpectedly allocated accumulation")
    }

    m.words(rasterPage, 4, 5, accumRedRequest, requestedBits, 0)

    visual := glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage)

    if visual == 0 || m.word(visual + visualAccumRedOffset) != accumBits {
        t.Fatal("accumulation visual not advertised", visual)
    }

    context := glTestCall(t, m, "pglCreateContext", pmAnchor, visual, 0, pmTrue)

    if context == ordinary || glTestCall(t, m, "pglMakeCurrent", pmAnchor, context, m.clientHWND) != pmTrue {
        t.Fatal("could not bind separate accumulation visual")
    }

    g := m.glCurrent()

    glTestCall(t, m, "glClearColor", glTestFloat(1), 0, 0, glTestFloat(1))
    glTestCall(t, m, "glClear", colorMask | accumMask)
    glTestCall(t, m, "glAccum", load, glTestFloat(.5))
    glTestCall(t, m, "glClearColor", 0, 0, glTestFloat(1), glTestFloat(1))
    glTestCall(t, m, "glClear", colorMask)
    glTestCall(t, m, "glAccum", accumulate, glTestFloat(.5))
    glTestCall(t, m, "glAccum", ret, glTestFloat(1))

    if ink := g.buffer.NRGBAAt(32, 32); ink.R != 128 || ink.G != 0 || ink.B != 128 || ink.A != 255 {
        t.Fatal("accumulation did not average the rendered buffers", ink)
    }

    glTestCall(t, m, "glClearColor", 0, 0, 0, glTestFloat(1))
    glTestCall(t, m, "glClear", colorMask)
    glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)

    draw := func(mode int) {
        glTestCall(t, m, "glPolygonMode", allFaces, mode)
        glTestCall(t, m, "glBegin", quads)

        for _, v := range [][2]float32{{-.5, -.5}, {.5, -.5}, {.5, .5}, {-.5, .5}} {
            glTestCall(t, m, "glVertex2f", glTestFloat(v[0]), glTestFloat(v[1]))
        }

        glTestCall(t, m, "glEnd")
    }

    draw(lineMode)

    if g.buffer.NRGBAAt(32, 32).R != 0 || g.buffer.NRGBAAt(16, 32).R != 255 {
        t.Fatal("line mode did not preserve the quad boundary")
    }

    draw(fillMode)

    if g.buffer.NRGBAAt(32, 32).R != 255 || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("fill mode did not restore filled quad")
    }
}

// TestOpenGLTextureListCapture verifies that a compiled texture image uses
// the compile-time guest bytes and unpack state but the replay-time target.
func TestOpenGLTextureListCapture(t *testing.T) {
    const (
        compile         = 0x1300
        target          = 0x0de1
        rgb             = 0x1907
        unsignedByte    = 0x1401
        unpackAlignment = 0x0cf5
        compiledTexture = 1
        otherTexture    = 2
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    m.write(rasterPage, []byte{255, 0, 0})
    glTestCall(t, m, "glPixelStorei", unpackAlignment, 1)
    glTestCall(t, m, "glBindTexture", target, compiledTexture)

    name := glTestCall(t, m, "glGenLists", 1)

    glTestCall(t, m, "glNewList", name, compile)
    glTestCall(t, m, "glTexImage2D", target, 0, rgb, 1, 1, 0, rgb, unsignedByte, rasterPage)
    glTestCall(t, m, "glEndList")

    g := m.glCurrent()

    if len(g.texture.objects[compiledTexture].levels) != 0 {
        t.Fatal("compile-only upload altered the bound object")
    }

    m.write(rasterPage, []byte{0, 255, 0})
    glTestCall(t, m, "glPixelStorei", unpackAlignment, 8)
    glTestCall(t, m, "glBindTexture", target, otherTexture)
    glTestCall(t, m, "glCallList", name)

    level, ok := g.texture.objects[otherTexture].levels[0]

    if !ok || level.pixels.NRGBAAt(0, 0).R != 255 || level.pixels.NRGBAAt(0, 0).G != 0 {
        t.Fatal("texture list retained a guest pointer or wrong destination")
    }

    glTestCall(t, m, "glDeleteLists", name, 1)

    if g.lists.totalTexels != 0 || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("texture list storage not released")
    }
}
