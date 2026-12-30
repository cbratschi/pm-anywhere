package pm

import "testing"

// glTestHint checks one hint through the guest API using the last writable word.
func glTestHint(t *testing.T, m *Machine, target, want int) {
    t.Helper()

    const (
        output   = rasterPage + page - dwordBytes
        sentinel = 0x5a5a5a5a // Detect a successful query that skipped the write.
    )

    m.words(output, sentinel)
    glTestCall(t, m, "glGetIntegerv", target, output)

    got, code := m.word(output), glTestCall(t, m, "glGetError")

    if code != glNoError || got != want {
        t.Fatalf("hint %#x returned %#x with error %#x, want %#x", target, got, code, want)
    }
}

// TestOpenGLHintState checks OpenGL 1.1 table 6.18 across two contexts.
// Setting a quality preference must leave all other targets intact.
func TestOpenGLHintState(t *testing.T) {
    m := newAPIMachine(t)
    first := glTestContext(t, m)
    targets := []int{
        glPerspectiveCorrectionHint,
        glPointSmoothHint,
        glLineSmoothHint,
        glPolygonSmoothHint,
        glFogHint,
    }

    for _, target := range targets {
        glTestHint(t, m, target, glDontCare)

        for _, mode := range []int{glFastest, glDontCare, glNicest} {
            glTestCall(t, m, "glHint", target, mode)
            glTestHint(t, m, target, mode)
        }
    }

    glTestContext(t, m)
    glTestHint(t, m, glPolygonSmoothHint, glDontCare)

    if glTestCall(t, m, "pglMakeCurrent", pmAnchor, first, m.clientHWND) != pmTrue {
        t.Fatal("cannot rebind first GL context")
    }

    glTestHint(t, m, glPolygonSmoothHint, glNicest)
}

// TestOpenGLHintList verifies the difference between list compilation and
// execution, including immediate queries while recording a list.
func TestOpenGLHintList(t *testing.T) {
    const (
        listCount      = 1
        polygonHint    = 0x0c53 // GL_POLYGON_SMOOTH_HINT as passed by a 32-bit caller.
        highestQuality = 0x1102 // GL_NICEST.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    list := glTestCall(t, m, "glGenLists", listCount)

    glTestCall(t, m, "glNewList", list, glCompile)
    glTestCall(t, m, "glHint", polygonHint, highestQuality)
    glTestHint(t, m, glPolygonSmoothHint, glDontCare)
    glTestCall(t, m, "glEndList")
    glTestCall(t, m, "glCallList", list)
    glTestHint(t, m, glPolygonSmoothHint, glNicest)

    //an invalid mode is diagnosed on replay, after compilation
    glTestCall(t, m, "glNewList", list, glCompile)
    glTestCall(t, m, "glHint", glPolygonSmoothHint, glFastest)
    glTestCall(t, m, "glHint", glPolygonSmoothHint, glTexture2D)
    glTestCall(t, m, "glEndList")
    glTestHint(t, m, glPolygonSmoothHint, glNicest)
    glTestCall(t, m, "glCallList", list)

    if glTestCall(t, m, "glGetError") != glInvalidEnum {
        t.Fatal("did not reject an invalid hint mode during replay")
    }

    glTestHint(t, m, glPolygonSmoothHint, glFastest)
}

// TestOpenGLHintErrors checks the enum and primitive restrictions on glHint.
// Rejected commands must preserve the last accepted value.
func TestOpenGLHintErrors(t *testing.T) {
    const (
        beforeFirst = glPerspectiveCorrectionHint - 1
        afterLast   = glFogHint + 1
        lowMode     = glDontCare - 1
        highMode    = glNicest + 1
        unmapped    = rasterPage + page
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glHint", glPolygonSmoothHint, glNicest)

    invalid := [][2]int{
        {beforeFirst, glNicest},
        {afterLast, glFastest},
        {glPolygonSmoothHint, lowMode},
        {glPolygonSmoothHint, highMode},
    }

    for _, args := range invalid {
        glTestCall(t, m, "glHint", args[0], args[1])

        if code := glTestCall(t, m, "glGetError"); code != glInvalidEnum {
            t.Fatalf("glHint(%#x, %#x) error %#x", args[0], args[1], code)
        }
    }

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glHint", glPolygonSmoothHint, glFastest)
    glTestCall(t, m, "glEnd")

    if glTestCall(t, m, "glGetError") != glInvalidOperation {
        t.Fatal("accepted a hint inside a primitive")
    }

    glTestCall(t, m, "glGetIntegerv", glPolygonSmoothHint, unmapped)

    if code := glTestCall(t, m, "glGetError"); code != glInvalidValue {
        t.Fatalf("unmapped hint query returned error %#x, want GL_INVALID_VALUE", code)
    }

    glTestHint(t, m, glPolygonSmoothHint, glNicest)
}
