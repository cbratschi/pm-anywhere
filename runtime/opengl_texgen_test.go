package pm

import (
    "math"
    "testing"
)

// IBM Gold OPENGL export ordinals are independent of the registry under test.
const (
    genD       = "321" // glTexGend
    genF       = "322" // glTexGenf
    genI       = "323" // glTexGeni
    genDV      = "393" // glTexGendv
    genFV      = "394" // glTexGenfv
    genIV      = "396" // glTexGeniv
    queryGenDV = "138" // glGetTexGendv
    queryGenFV = "140" // glGetTexGenfv
    queryGenIV = "141" // glGetTexGeniv
)

// TestOpenGLTexgenLinear combines object and eye coordinates in one
// primitive. The current S and T must survive the temporary enables.
func TestOpenGLTexgenLinear(t *testing.T) {
    const (
        customS = 0.25
        customT = 0.75
        points  = 2  // One generated and one explicit coordinate pair.
        saved   = 13 // Unused display list name for the two plane definitions.
        xOffset = 3
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()

    glTestCall(t, m, "glTexCoord2f", glTestFloat(customS), glTestFloat(customT))
    glTestCall(t, m, "glNewList", saved, glCompile)
    glTestCall(t, m, genI, glS, glTextureGenMode, glObjectLinear)
    glTestCall(t, m, genF, glT, glTextureGenMode, glTestFloat(glEyeLinear))
    m.words(rasterPage, -2, 0, 0, 1)
    glTestCall(t, m, genIV, glS, glObjectPlane, rasterPage)
    glTestVector(m, rasterPage, 1, 2, 0, 0)
    glTestCall(t, m, genFV, glT, glEyePlane, rasterPage)
    glTestCall(t, m, "glEnable", glTextureGenS)
    glTestCall(t, m, "glEnable", glTextureGenT)
    glTestCall(t, m, "glEndList")
    glTestVector(m, rasterPage, 0, 0, 0, 0)

    if glTestCall(t, m, "glIsEnabled", glTextureGenT) != pmFalse {
        t.Fatal("compile changed the current texture state")
    }

    glTestCall(t, m, "glTranslatef", glTestFloat(xOffset), glTestFloat(0), glTestFloat(0))
    glTestCall(t, m, "glCallList", saved)
    glTestCall(t, m, "glLoadIdentity")
    glTestCall(t, m, queryGenFV, glT, glEyePlane, rasterPage)

    if glTestCall(t, m, "glIsEnabled", glTextureGenS) != pmTrue ||
        glFloat(m.word(rasterPage + (glVectorComponents - 1) * dwordBytes)) != -xOffset {
        t.Fatal("list did not transform the captured eye plane at execution time")
    }

    //at (0.25, 0.5, 0, 1), S = 1 - 2x and T = x + 2y - 3
    for _, enabled := range []bool{true, false} {
        if !enabled {
            glTestCall(t, m, "glDisable", glTextureGenS)
            glTestCall(t, m, "glDisable", glTextureGenT)
        }

        glTestCall(t, m, "glBegin", glPoints)

        for range points {
            glTestCall(t, m, "glVertex3f", glTestFloat(0.25), glTestFloat(0.5), glTestFloat(0))
        }

        want := glVector{customS, customT, 0, 1}

        if enabled {
            want = glVector{0.5, -1.75, 0, 1}
        }

        if len(g.vertices) != points || g.vertices[0].tex != want || g.vertices[1].tex != want {
            t.Fatalf("wrong generated coordinates, enabled=%v, vertices=%v", enabled, g.vertices)
        }

        glTestCall(t, m, "glEnd")
    }

    if glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("linear texture generation failed")
    }
}

// TestOpenGLTexgenABI places vector modes and planes immediately before
// an unmapped page. A failed query must preserve the whole destination.
func TestOpenGLTexgenABI(t *testing.T) {
    const (
        highWord    = dwordBytes * byteBits // GLdouble occupies two consecutive 32-bit guest words.
        doubleBytes = 2 * dwordBytes
        boundary    = rasterPage + page
        last        = boundary - dwordBytes
        finalPlane  = boundary - glVectorComponents * doubleBytes
        shortPlane  = finalPlane + dwordBytes
        sentinel    = 0x5a5a5a5a
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    for i, coord := range []int{glS, glT, glR, glQ} {
        glTestCall(t, m, queryGenIV, coord, glTextureGenMode, last)

        if m.word(last) != glEyeLinear || glTestCall(t, m, "glIsEnabled", glTextureGenS + i) != pmFalse {
            t.Fatalf("wrong startup mode for %#x", coord)
        }

        for _, name := range []int{glEyePlane, glObjectPlane} {
            glTestCall(t, m, queryGenDV, coord, name, finalPlane)

            plane := glVector{}

            if coord == glS || coord == glT {
                plane[i] = 1
            }

            for j, value := range plane {
                if bits := le.Uint64(m.read(finalPlane + j * doubleBytes, doubleBytes)); bits != math.Float64bits(value) {
                    t.Fatalf("coordinate %#x, plane %#x, term %d = %x", coord, name, j, bits)
                }
            }
        }
    }

    glTestCall(t, m, genDV, glQ, glObjectPlane, finalPlane)
    m.words(last, glObjectLinear)
    glTestCall(t, m, genIV, glQ, glTextureGenMode, last)
    glTestCall(t, m, queryGenIV, glQ, glTextureGenMode, last)

    if glTestCall(t, m, "glGetError") != glNoError || m.word(last) != glObjectLinear {
        t.Fatal("exact final plane or mode was rejected")
    }

    mode := math.Float64bits(glSphereMap)

    glTestCall(t, m, genD, glR, glTextureGenMode, int(uint32(mode)), int(mode >> highWord))

    if glTestCall(t, m, "glGetError") != glInvalidEnum {
        t.Fatal("sphere map accepted for R")
    }

    glTestCall(t, m, genI, glT, glEyePlane, glEyeLinear)

    if glTestCall(t, m, "glGetError") != glInvalidEnum {
        t.Fatal("accepted scalar plane")
    }

    m.words(shortPlane, sentinel)

    for _, name := range []string{genDV, queryGenDV} {
        glTestCall(t, m, name, glS, glEyePlane, shortPlane)

        if glTestCall(t, m, "glGetError") != glInvalidValue || m.word(shortPlane) != sentinel {
            t.Fatal("short plane was accepted or partly overwritten")
        }
    }

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, genI, glT, glTextureGenMode, glObjectLinear)
    glTestCall(t, m, "glEnd")

    if glTestCall(t, m, "glGetError") != glInvalidOperation {
        t.Fatal("changed mode during primitive")
    }
}

// TestOpenGLTexgenSphere checks a reflected direction and a pitched
// normal with normalization enabled. The Q plane is independent of S and T.
func TestOpenGLTexgenSphere(t *testing.T) {
    const (
        highWord  = dwordBytes * byteBits // High half of the double argument.
        tolerance = 1e-12                 // Projection uses a square root.
        q         = 2                     // Constant projective divisor defined by the offset term.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    mode := math.Float64bits(glSphereMap)
    g := m.glCurrent()

    glTestCall(t, m, genD, glS, glTextureGenMode, int(uint32(mode)), int(mode >> highWord))
    glTestCall(t, m, genF, glT, glTextureGenMode, glTestFloat(glSphereMap))
    glTestVector(m, rasterPage, 0, 0, 0, q)
    glTestCall(t, m, genFV, glQ, glEyePlane, rasterPage)

    for _, flag := range []int{glTextureGenS, glTextureGenT, glTextureGenQ, glNormalizeCap} {
        glTestCall(t, m, "glEnable", flag)
    }

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glNormal3f", glTestFloat(0), glTestFloat(1), glTestFloat(1))
    glTestCall(t, m, "glVertex3f", glTestFloat(0), glTestFloat(0), glTestFloat(-1))

    //reflection of -Z at this normal points along +Y
    want := glVector{0.5, 0.5 + 0.5 / math.Sqrt2, 0, q}

    for i, value := range g.vertices[0].tex {
        if math.Abs(value - want[i]) > tolerance || math.IsNaN(value) {
            t.Fatalf("component %d = %g, want %g", i, value, want[i])
        }
    }

    glTestCall(t, m, "glEnd")

    if glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("sphere coordinates failed")
    }
}
