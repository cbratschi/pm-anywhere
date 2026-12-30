package pm

import (
    "image/color"
    "testing"
)

// TestOpenGLListVertices compiles scalar and array vertices before the
// caller supplies the surrounding primitive. The array is captured by value.
func TestOpenGLListVertices(t *testing.T) {
    const (
        listCount   = 1
        components  = 3 // XYZ floats, tightly packed.
        packed      = 0
        element     = 0 // First vertex in the client array.
        vertexCount = 2 // One scalar and one array element.
        position    = 0.5
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestVector(m, rasterPage, position, 0, 0)
    glTestCall(t, m, "glVertexPointer", components, glFloatType, packed, rasterPage)
    glTestCall(t, m, "glEnableClientState", glVertexArray)

    list := glTestCall(t, m, "glGenLists", listCount)

    glTestCall(t, m, "glNewList", list, glCompile)
    glTestCall(t, m, "glVertex3f", glTestFloat(-position), 0, 0)
    glTestCall(t, m, "glArrayElement", element)
    glTestCall(t, m, "glEndList")

    if err := glTestCall(t, m, "glGetError"); err != glNoError {
        t.Fatalf("vertex list compilation failed with %#x", err)
    }

    glTestVector(m, rasterPage, 0, 0, 0)
    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glCallList", list)

    vertices := m.glCurrent().vertices

    if len(vertices) != vertexCount || vertices[0].p[0] != -position || vertices[1].p[0] != position {
        t.Fatalf("unexpected replayed vertices %v", vertices)
    }

    glTestCall(t, m, "glEnd")
}

// TestOpenGLListZero distinguishes reserved index zero from an undefined
// nonzero list and checks deferred error delivery during list execution.
func TestOpenGLListZero(t *testing.T) {
    const listCount = 1

    m := newAPIMachine(t)

    glTestContext(t, m)

    list := glTestCall(t, m, "glGenLists", listCount)

    glTestCall(t, m, "glCallList", list)
    glTestCall(t, m, "glNewList", list, glCompile)
    glTestCall(t, m, "glCallList", glInvalidListName)
    glTestCall(t, m, "glEndList")

    if err := glTestCall(t, m, "glGetError"); err != glNoError {
        t.Fatalf("premature list error %#x", err)
    }

    for _, index := range []int{list, glInvalidListName} {
        glTestCall(t, m, "glCallList", index)

        if err := glTestCall(t, m, "glGetError"); err != glInvalidValue {
            t.Fatalf("executing list %d returned %#x", index, err)
        }
    }
}

// TestOpenGLUnpackOrigin exercises independent skips and row pitch. The
// checked upload must include the last row after the requested offset.
func TestOpenGLUnpackOrigin(t *testing.T) {
    const (
        defaultTexture = 0
        baseLevel      = 0
        edge           = 1 // Single texel.
        border         = 0
        skip           = 1 // Start at the second pixel.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glPixelStorei", glUnpackSkipPixels, skip)
    m.write(rasterPage, []byte{1, 2, 3, 4, 5, 6, 7, 8})
    glTestCall(t, m, "glTexImage2D", glTexture2D, baseLevel, glRGBAFormat, edge, edge, border,
        glRGBAFormat, glUnsignedByte, rasterPage)

    if err := glTestCall(t, m, "glGetError"); err != glNoError {
        t.Fatalf("unpack offset failed with %#x", err)
    }

    pixels := m.glCurrent().texture.objects[defaultTexture].levels[baseLevel].pixels
    want := color.NRGBA{R: 5, G: 6, B: 7, A: 8}

    if got := pixels.NRGBAAt(0, 0); got != want {
        t.Fatalf("got %v, want %v", got, want)
    }

    lastPixel := rasterPage + page - rgbaPixelBytes

    glTestCall(t, m, "glTexImage2D", glTexture2D, baseLevel, glRGBAFormat, edge, edge, border,
        glRGBAFormat, glUnsignedByte, lastPixel)

    if err := glTestCall(t, m, "glGetError"); err != glInvalidValue ||
        m.glCurrent().texture.objects[defaultTexture].levels[baseLevel].pixels != pixels {
        t.Fatalf("unmapped texel replaced the texture or returned %#x", err)
    }
}

// TestOpenGLUnpackQueries compares all three unpack offset and stride
// parameters with independent GL 1.1 pixel-store fixtures.
func TestOpenGLUnpackQueries(t *testing.T) {
    m := newAPIMachine(t)

    glTestContext(t, m)

    settings := []struct {
        token int
        value int
    }{
        {glUnpackRowLength, 7},
        {glUnpackSkipRows, 3},
        {glUnpackSkipPixels, 2},
    }

    for _, setting := range settings {
        glTestCall(t, m, "glPixelStorei", setting.token, setting.value)
    }

    for _, setting := range settings {
        glTestCall(t, m, "glGetIntegerv", setting.token, rasterPage)

        if err := glTestCall(t, m, "glGetError"); err != glNoError || m.word(rasterPage) != setting.value {
            t.Fatalf("query %#x returned %#x and value %d", setting.token, err, m.word(rasterPage))
        }
    }
}
