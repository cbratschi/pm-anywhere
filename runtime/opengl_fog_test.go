package pm

import (
    "bytes"
    "math"
    "testing"
)

// glFogQuery reads a single parameter at the last mapped guest word. A
// multiword write or a query that leaves the initial sentinel fails the test.
func glFogQuery(t *testing.T, m *Machine, name int, want float32) {
    t.Helper()

    const output = rasterPage + page - dwordBytes

    m.words(output, glTestFloat(want + 1))
    glTestCall(t, m, "glGetFloatv", name, output)

    got, code := m.word(output), glTestCall(t, m, "glGetError")

    if code != glNoError || got != glTestFloat(want) {
        t.Fatalf("query %#x returned %g with error %#x, want %g", name, glFloat(got), code, want)
    }
}

// TestOpenGLFogState verifies the original IBM Gold LX name and ordinal
// pairs and the initial fog parameters of two independently bound contexts.
func TestOpenGLFogState(t *testing.T) {
    bindings := map[string]string{
        "76":  "glGetDoublev",
        "93":  "glGetFloatv",
        "130": "glGetBooleanv",
        "227": "glFogf",
        "229": "glFogi",
        "284": "glFogfv",
        "286": "glFogiv",
    }

    for ordinal, name := range bindings {
        slot := exports.resolve("OPENGL." + ordinal)

        if slot == nil || slot != exports.resolve("OPENGL." + name) {
            t.Fatalf("OPENGL.%s does not resolve to %s", ordinal, name)
        }
    }

    m := newAPIMachine(t)
    first := glTestContext(t, m)

    glFogQuery(t, m, glFog, pmFalse)
    glFogQuery(t, m, glFogMode, glExp)
    glFogQuery(t, m, glFogDensity, 1)
    glFogQuery(t, m, glFogStart, 0)
    glFogQuery(t, m, glFogEnd, 1)
    glFogQuery(t, m, glFogIndex, 0)

    const (
        negativeStart = -3 // Signed parameters are not normalized like color.
        index         = 7.25
        lastWord      = rasterPage + page - dwordBytes
    )

    m.words(lastWord, glExp2)
    glTestCall(t, m, "glFogiv", glFogMode, lastWord)
    glTestCall(t, m, "glFogi", glFogStart, negativeStart)
    glTestCall(t, m, "glFogf", glFogIndex, glTestFloat(index))
    glTestVector(m, lastWord, 0.25)
    glTestCall(t, m, "glFogfv", glFogDensity, lastWord)
    glTestCall(t, m, "glEnable", glFog)
    glTestContext(t, m)

    if glTestCall(t, m, "glIsEnabled", glFog) != pmFalse {
        t.Fatal("fog was enabled in a new context")
    }

    glFogQuery(t, m, glFogDensity, 1)

    if glTestCall(t, m, "pglMakeCurrent", pmAnchor, first, m.clientHWND) != pmTrue ||
        glTestCall(t, m, "glIsEnabled", glFog) != pmTrue {
        t.Fatal("lost fog enable on context switch")
    }

    glFogQuery(t, m, glFog, pmTrue)
    glFogQuery(t, m, glFogMode, glExp2)
    glFogQuery(t, m, glFogStart, negativeStart)
    glFogQuery(t, m, glFogDensity, 0.25)
    glFogQuery(t, m, glFogIndex, index)
    glTestCall(t, m, "glDisable", glFog)
    glFogQuery(t, m, glFog, pmFalse)
}

// TestOpenGLFogColor verifies the signed color conversion from OpenGL 1.1
// table 2.6, clamping and the different widths of all four state getters.
func TestOpenGLFogColor(t *testing.T) {
    const (
        end            = rasterPage + page
        doubleBytes    = 2 * dwordBytes // GLdouble occupies two guest words.
        doubles        = end - glVectorComponents * doubleBytes
        words          = end - glVectorComponents * dwordBytes
        booleans       = end - glVectorComponents
        positiveHalf   = math.MaxInt32 / 2 + 1 // First GLint above half the positive range.
        normalizedZero = 1.0 / math.MaxUint32
        normalizedHalf = 0.500000000349246 // GL 1.1 table 2.6 applied to positiveHalf.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    m.words(words, math.MinInt32, 0, positiveHalf, math.MaxInt32)
    glTestCall(t, m, "glFogiv", glFogColor, words)
    glTestCall(t, m, "glGetDoublev", glFogColor, doubles)

    //signed zero converts to a small positive value under the GL 1.1 rule
    expected := glVector{0, normalizedZero, normalizedHalf, 1}

    for i, want := range expected {
        got := le.Uint64(m.read(doubles + i * doubleBytes, doubleBytes))

        if got != math.Float64bits(want) {
            t.Fatalf("component %d returned %g, want %g", i, math.Float64frombits(got), want)
        }
    }

    glTestCall(t, m, "glGetIntegerv", glFogColor, words)

    for i, want := range []int{0, 0, positiveHalf, math.MaxInt32} {
        if got := m.word(words + i * dwordBytes); got != want {
            t.Fatalf("integer component %d returned %d, want %d", i, got, want)
        }
    }

    glTestCall(t, m, "glGetBooleanv", glFogColor, booleans)

    if got := m.read(booleans, glVectorComponents); !bytes.Equal(got, []byte{0, 1, 1, 1}) {
        t.Fatalf("GLboolean bytes %v", got)
    }

    glTestVector(m, words, -1, 0, 0.5, 2)
    glTestCall(t, m, "glFogfv", glFogColor, words)
    glTestCall(t, m, "glGetFloatv", glFogColor, words)

    for i, want := range []float32{0, 0, 0.5, 1} {
        if got := m.word(words + i * dwordBytes); got != glTestFloat(want) {
            t.Fatalf("float component %d returned %g, want %g", i, glFloat(got), want)
        }
    }

    if code := glTestCall(t, m, "glGetError"); code != glNoError {
        t.Fatalf("color conversion returned error %#x", code)
    }
}

// TestOpenGLFogList checks that a display list captures vector contents,
// defers validation and applies the valid commands despite an invalid one.
func TestOpenGLFogList(t *testing.T) {
    const (
        listCount      = 1
        invalidDensity = -1 // Only nonnegative fog densities are valid.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    name := glTestCall(t, m, "glGenLists", listCount)

    glTestVector(m, rasterPage, 1, 0, 0.5, 1)
    glTestCall(t, m, "glNewList", name, glCompile)
    glTestCall(t, m, "glFogfv", glFogColor, rasterPage)
    glTestCall(t, m, "glFogf", glFogMode, glTestFloat(glLinear))
    glTestCall(t, m, "glFogi", glFogDensity, invalidDensity)
    glTestCall(t, m, "glEnable", glFog)
    glTestCall(t, m, "glEndList")
    glFogQuery(t, m, glFog, pmFalse)
    glFogQuery(t, m, glFogMode, glExp)
    glTestVector(m, rasterPage, 0, 0, 0, 0)
    glTestCall(t, m, "glCallList", name)

    if code := glTestCall(t, m, "glGetError"); code != glInvalidValue {
        t.Fatalf("negative density on replay returned %#x", code)
    }

    glFogQuery(t, m, glFog, pmTrue)
    glFogQuery(t, m, glFogMode, glLinear)
    glFogQuery(t, m, glFogDensity, 1)

    if got := m.glCurrent().fog.color; got != (glVector{1, 0, 0.5, 1}) {
        t.Fatalf("display list reread guest color %v", got)
    }
}

// TestOpenGLFogErrors checks invalid selectors and modes, the begin/end
// restriction and all-or-nothing vector reads and writes at a page boundary.
func TestOpenGLFogErrors(t *testing.T) {
    const (
        boundary   = rasterPage + page
        shortColor = boundary - (glVectorComponents - 1) * dwordBytes
        shortBytes = boundary - shortColor
        fractional = glExp + 0.5 // Enum values must be integral.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestVector(m, shortColor, 0.1, 0.2, 0.3)

    before := bytes.Clone(m.read(shortColor, shortBytes))
    initial := m.glCurrent().fog
    cases := []struct {
        name   string
        target int
        value  int
        want   int
    }{
        {"glFogfv", glFog, boundary, glInvalidEnum},
        {"glFogi", glFogColor, glLinear, glInvalidEnum},
        {"glFogf", glFogMode, glTestFloat(fractional), glInvalidEnum},
        {"glFogi", glFogMode, glNearest, glInvalidEnum},
        {"glFogf", glFogDensity, glTestFloat(-0.1), glInvalidValue},
        {"glFogiv", glFogColor, shortColor, glInvalidValue},
        {"glFogfv", glFogColor, shortColor, glInvalidValue},
        {"glGetFloatv", glFogColor, shortColor, glInvalidValue},
        {"glGetDoublev", glFogColor, shortColor, glInvalidValue},
        {"glGetBooleanv", glFogColor, boundary - 1, glInvalidValue},
        {"glGetIntegerv", glFogColor, shortColor, glInvalidValue},
    }

    for _, c := range cases {
        glTestCall(t, m, c.name, c.target, c.value)

        if code := glTestCall(t, m, "glGetError"); code != c.want {
            t.Fatalf("%s(%#x) error %#x, want %#x", c.name, c.target, code, c.want)
        }

        if m.glCurrent().fog != initial || !bytes.Equal(m.read(shortColor, shortBytes), before) {
            t.Fatalf("%s(%#x) changed state or memory", c.name, c.target)
        }
    }

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glFogfv", glFogMode, boundary)
    glTestCall(t, m, "glEnd")

    if glTestCall(t, m, "glGetError") != glInvalidOperation {
        t.Fatal("invalid pointer took precedence over the primitive guard")
    }
}

// TestOpenGLTypedState confirms that all query forms share the viewport,
// capability, texture and hint state. A GLuint name keeps its complete bit
// pattern in a guest GLint, independently of color conversion rules.
func TestOpenGLTypedState(t *testing.T) {
    const (
        lastWord    = rasterPage + page - dwordBytes
        doubleBytes = 2 * dwordBytes
        doubleEnd   = rasterPage + page - glVectorComponents * doubleBytes
        textureName = 0xf2345678 // A valid GLuint with its high bit set.
        negativeX   = -7
        positiveY   = 5
        width       = 17
        height      = 29
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glBindTexture", glTexture2D, textureName)
    glTestCall(t, m, "glGetIntegerv", glTextureBinding2D, lastWord)

    if m.word(lastWord) != textureName {
        t.Fatal("texture name was rounded or saturated")
    }

    glTestCall(t, m, "glViewport", negativeX, positiveY, width, height)
    glTestCall(t, m, "glGetDoublev", glViewportQuery, doubleEnd)

    for i, want := range []float64{negativeX, positiveY, width, height} {
        if got := le.Uint64(m.read(doubleEnd + i * doubleBytes, doubleBytes)); got != math.Float64bits(want) {
            t.Fatalf("viewport component %d was %g, want %g", i, math.Float64frombits(got), want)
        }
    }

    glTestCall(t, m, "glEnable", glDepthTest)
    glTestCall(t, m, "glGetBooleanv", glDepthTest, lastWord)

    if m.read(lastWord, 1)[0] != pmTrue {
        t.Fatal("typed state query lost depth-test enable")
    }

    glTestCall(t, m, "glHint", glFogHint, glNicest)
    glFogQuery(t, m, glFogHint, glNicest)
    glFogQuery(t, m, glFog, pmFalse)
}
