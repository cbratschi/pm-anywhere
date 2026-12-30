package pm

import (
    "math"
    "testing"
)

// TestOpenGLVisualList checks IBM PGL.H's pointer vector and the independent
// VISUALCONFIG offsets. Each advertised option must create a real context.
// Releasing a list must revoke exactly its own configuration pointers.
func TestOpenGLVisualList(t *testing.T) {
    const (
        capability    = "279" // pglQueryCapability in IBM Gold.
        configs       = "246" // pglQueryConfigs.
        visualBytes   = 88    // 22 consecutive 32-bit fields.
        rgba          = 4     // VISUALCONFIG.rgba.
        accumulation  = 36    // First accumulation channel depth.
        buffered      = 52    // VISUALCONFIG.doubleBuffer.
        depth         = 64    // Number of depth bits.
        stencil       = 68    // Number of stencil bits.
        next          = 84    // VISUALCONFIG.next.
        expectedDepth = 24
        absentBits    = 0
        expectedModes = 4       // Single and double buffering with and without accumulation.
        indirect      = pmFalse // IsDirect.
        noSharing     = nullHandle
    )

    m := newAPIMachine(t)

    if glTestCall(t, m, capability, nullHandle) != pmTrue {
        t.Fatal("no capability before a PM anchor exists")
    }

    base := glTestCall(t, m, configs, pmAnchor)
    second := glTestCall(t, m, "pglQueryConfigs", pmAnchor)

    if base == nullPointer || second == nullPointer || second == base ||
        m.word(base + expectedModes * dwordBytes) != nullPointer {
        t.Fatal("missing a fresh, terminated configuration list")
    }

    seen := make(map[glVisualKey]bool)

    for i := range expectedModes {
        pointer := m.word(base + i * dwordBytes)

        if !m.guestBuffer(pointer, visualBytes, readAccess) ||
            m.word(pointer + rgba) != pmTrue || m.word(pointer + depth) != expectedDepth ||
            m.word(pointer + stencil) != absentBits || m.word(pointer + next) != nullPointer {
            t.Fatalf("bad VISUALCONFIG at %x", pointer)
        }

        key := glVisualKey{
            double: m.word(pointer + buffered) == pmTrue,
            accum:  m.word(pointer + accumulation) != absentBits,
        }
        handle := glTestCall(t, m, "pglCreateContext", pmAnchor, pointer, noSharing, indirect)
        g := m.opengl.contexts[handle]

        if g == nil || g.double != key.double || g.accumEnabled != key.accum || seen[key] {
            t.Fatalf("unusable or duplicate configuration %+v", key)
        }

        if glTestCall(t, m, "pglDestroyContext", pmAnchor, handle) != pmTrue {
            t.Fatal("could not release the enumerated context")
        }

        seen[key] = true
    }

    released := m.word(base)
    live := m.word(second)

    if m.freePages(base) != rcOK ||
        glTestCall(t, m, "pglCreateContext", pmAnchor, released, noSharing, indirect) != nullHandle ||
        glTestCall(t, m, "pglCreateContext", pmAnchor, live + dwordBytes, noSharing, indirect) != nullHandle ||
        glTestCall(t, m, "pglCreateContext", pmAnchor, live, noSharing, indirect) == nullHandle {
        t.Fatal("configuration lookup did not track the backing allocation")
    }

    m.words(rasterPage, glTestWords...)

    chosen := glTestCall(t, m, "pglChooseConfig", pmAnchor, rasterPage)

    if chosen == nullPointer || m.freePages(chosen) != rcOK || m.allocatePMBlock(visualBytes) != chosen ||
        glTestCall(t, m, "pglCreateContext", pmAnchor, chosen, noSharing, indirect) != nullHandle {
        t.Fatal("recycled memory was accepted as a live visual")
    }
}

// TestOpenGLTriplets validates the final three mapped floats and confirms
// that display lists own their data after the source buffer is overwritten.
func TestOpenGLTriplets(t *testing.T) {
    const (
        vertex       = "78"  // glVertex3fv.
        color        = "376" // glColor3fv.
        components   = 3     // Both vectors have three explicit components.
        last         = rasterPage + page - components * dwordBytes
        polygonList  = 15 // An unused display-list name.
        singleVertex = 1
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()
    expectedColor := glVector{0.25, 0.5, 0.75, 1}
    expectedVertex := glVector{-0.5, 0.5, 0, 1}

    glTestVector(m, last, 0.25, 0.5, 0.75)
    glTestCall(t, m, "glNewList", polygonList, glCompileAndExecute)
    glTestCall(t, m, color, last)
    glTestVector(m, last, -0.5, 0.5, 0)
    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, vertex, last)

    if len(g.vertices) != singleVertex || g.vertices[0].p != expectedVertex {
        t.Fatal("missing implicit vertex coordinate")
    }

    glTestCall(t, m, "glEnd")
    glTestCall(t, m, "glEndList")
    glTestVector(m, last, 0, 0, 0)
    glTestCall(t, m, color, last)
    glTestCall(t, m, "glCallList", polygonList)

    if g.currentColor != expectedColor || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("display list did not preserve all three color channels and opaque alpha")
    }

    for _, entry := range []string{color, vertex} {
        glTestCall(t, m, entry, last + dwordBytes)

        if glTestCall(t, m, "glGetError") != glInvalidValue || g.currentColor != expectedColor {
            t.Fatal("truncated vector affected state", entry)
        }
    }
}

// TestOpenGLPerspectivePeriod verifies the cotangent of the half-angle
// with a full turn added, as well as rejection of a degenerate frustum.
func TestOpenGLPerspectivePeriod(t *testing.T) {
    const (
        rightAngle    = 90        // Vertical field of view in degrees.
        turn          = 360       // Full turn in degrees.
        aspect        = 1         // Square viewport.
        near, far     = 0.5, 10.0 // Eye-space clipping distances.
        tolerance     = 1e-12     // Rounding from tangent and matrix multiplication.
        diagonalY     = glMatrixOrder + 1
        highWordShift = dwordBytes * byteBits // GLdouble on a 32-bit guest stack.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glMatrixMode", glProjection)

    g := m.glCurrent()
    project := func(angle float64) glMatrix {
        var words []int

        for _, value := range []float64{angle, aspect, near, far} {
            bits := math.Float64bits(value)

            words = append(words, int(uint32(bits)), int(bits >> highWordShift))
        }

        glTestCall(t, m, "glLoadIdentity")
        glTestCall(t, m, "gluPerspective", words...)

        return g.projection[len(g.projection) - 1]
    }

    simple := project(rightAngle)
    wrapped := project(rightAngle + turn)

    if math.Abs(simple[diagonalY] - 1) > tolerance || simple != wrapped ||
        glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("an equivalent half-angle produced a different frustum")
    }

    if project(turn) != glIdentity() || glTestCall(t, m, "glGetError") != glInvalidValue {
        t.Fatal("a degenerate frustum replaced the projection")
    }
}

// TestOpenGLFloatParameters checks the symbolic GLfloat entry points used
// by the IBM toolkit, including a malformed guest token and list replay.
func TestOpenGLFloatParameters(t *testing.T) {
    const (
        texture     = "228" // glTexParameterf.
        environment = "336" // glTexEnvf.
        settings    = 7     // An unused display-list name.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()
    object := g.texture.objects[g.texture.bound]

    glTestCall(t, m, "glNewList", settings, glCompile)
    glTestCall(t, m, texture, glTexture2D, glTextureMagFilter, glTestFloat(glNearest))
    glTestCall(t, m, environment, glTextureEnv, glTextureEnvMode, glTestFloat(glDecal))
    glTestCall(t, m, "glEndList")

    if object.magFilter != glLinear || g.texture.env != glModulate {
        t.Fatal("compiling scalar texture state changed the context")
    }

    glTestCall(t, m, "glCallList", settings)

    if object.magFilter != glNearest || g.texture.env != glDecal ||
        glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("wrong texture state after replay")
    }

    for _, value := range []float64{math.Inf(1), math.NaN(), glLinear + 0.5} {
        glTestCall(t, m, texture, glTexture2D, glTextureMagFilter, glTestFloat(float32(value)))

        if glTestCall(t, m, "glGetError") != glInvalidEnum || object.magFilter != glNearest {
            t.Fatalf("accepted invalid token %g", value)
        }
    }
}
