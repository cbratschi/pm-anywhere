package pm

import (
    "bytes"
    "math"
    "strconv"
    "testing"
)

// glAttributeOrdinals records the IBM OS/2 OpenGL 1.1 Gold export table
// independently of the Go registry. Each scalar and packed attribute test
// calls the published ordinal, including forms with optimized adapters.
var glAttributeOrdinals = map[string]string{
    "glTexCoord1d":  "11",
    "glTexCoord1f":  "12",
    "glTexCoord1i":  "13",
    "glTexCoord2d":  "14",
    "glTexCoord2f":  "15",
    "glTexCoord2i":  "16",
    "glTexCoord1s":  "17",
    "glTexCoord3d":  "18",
    "glTexCoord3f":  "19",
    "glTexCoord3i":  "20",
    "glTexCoord2s":  "21",
    "glTexCoord4d":  "22",
    "glTexCoord4f":  "23",
    "glTexCoord4i":  "24",
    "glTexCoord3s":  "25",
    "glTexCoord4s":  "28",
    "glNormal3bv":   "34",
    "glNormal3dv":   "35",
    "glNormal3fv":   "38",
    "glNormal3iv":   "40",
    "glTexCoord1dv": "43",
    "glTexCoord1fv": "44",
    "glTexCoord1iv": "45",
    "glTexCoord2dv": "46",
    "glTexCoord2fv": "47",
    "glTexCoord2iv": "48",
    "glTexCoord1sv": "49",
    "glTexCoord3dv": "50",
    "glTexCoord3fv": "52",
    "glTexCoord3iv": "53",
    "glTexCoord2sv": "55",
    "glNormal3sv":   "56",
    "glTexCoord4dv": "57",
    "glTexCoord4fv": "58",
    "glTexCoord4iv": "59",
    "glTexCoord3sv": "60",
    "glTexCoord4sv": "62",
    "glColor3ubv":   "71",
    "glColor4ubv":   "72",
    "glVertex2dv":   "73",
    "glVertex3dv":   "74",
    "glVertex4dv":   "75",
    "glVertex2fv":   "77",
    "glVertex3fv":   "78",
    "glVertex4fv":   "81",
    "glColor3uiv":   "82",
    "glColor4uiv":   "83",
    "glVertex2iv":   "84",
    "glVertex3iv":   "85",
    "glVertex4iv":   "87",
    "glColor3usv":   "98",
    "glColor4usv":   "100",
    "glVertex2sv":   "103",
    "glVertex3sv":   "104",
    "glVertex4sv":   "105",
    "glColor3b":     "308",
    "glColor4b":     "309",
    "glColor3d":     "310",
    "glColor4d":     "311",
    "glColor3f":     "313",
    "glColor4f":     "314",
    "glColor3i":     "315",
    "glColor4i":     "317",
    "glColor3s":     "318",
    "glColor4s":     "319",
    "glNormal3b":    "344",
    "glNormal3d":    "345",
    "glNormal3f":    "347",
    "glNormal3i":    "348",
    "glNormal3s":    "350",
    "glColor3ub":    "352",
    "glColor4ub":    "353",
    "glVertex2d":    "357",
    "glVertex3d":    "358",
    "glVertex4d":    "360",
    "glVertex2f":    "361",
    "glVertex3f":    "362",
    "glVertex4f":    "363",
    "glColor3ui":    "365",
    "glColor4ui":    "366",
    "glVertex2i":    "368",
    "glVertex3i":    "369",
    "glVertex4i":    "370",
    "glColor3bv":    "371",
    "glColor4bv":    "372",
    "glColor3dv":    "373",
    "glColor4dv":    "374",
    "glColor3fv":    "376",
    "glColor4fv":    "377",
    "glColor3iv":    "379",
    "glColor4iv":    "380",
    "glColor3us":    "381",
    "glColor4us":    "382",
    "glVertex2s":    "385",
    "glVertex3s":    "386",
    "glColor3sv":    "387",
    "glColor4sv":    "388",
    "glVertex4s":    "389",
}

// glInputSample specifies the guest representation and independent coordinate
// and color expectations for one IBM GL.H component suffix.
type glInputSample struct {
    suffix     string
    packed     []byte
    coordinate float64
    normalized float64
}

// arguments places each byte or short in the low portion of its own stack
// word. Poison the unused bytes to catch accidental full-width conversions.
func (s glInputSample) arguments(count int) []int {
    const padding = 0xa5

    slot := bytes.Repeat([]byte{padding}, max(len(s.packed), dwordBytes))

    copy(slot, s.packed)

    var args []int

    for range count {
        for i := 0; i < len(slot); i += dwordBytes {
            args = append(args, int(le.Uint32(slot[i:])))
        }
    }

    return args
}

// glCheckImmediate invokes a scalar or vector form during a primitive and
// inspects only the attribute written by the command.
func glCheckImmediate(t *testing.T, m *Machine, target int, name string, want glVector, args ...int) {
    t.Helper()

    const oneVertex = 1

    g := m.glCurrent()

    //reset each attribute so a no-op cannot inherit an earlier matching value
    poison := glTestFloat(math.MaxFloat32)

    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glColor3f", poison, poison, poison)
    glTestCall(t, m, "glNormal3f", poison, poison, poison)
    glTestCall(t, m, "glTexCoord2f", poison, poison)

    ordinal, ok := glAttributeOrdinals[name]

    if !ok {
        t.Fatal("missing IBM export for", name)
    }

    glTestCall(t, m, ordinal, args...)

    var got glVector

    switch target {
        case glCurrentNormal:
            got = g.lighting.normal

        case glCurrentColor:
            got = g.currentColor

        case glCurrentTextureCoords:
            got = g.texture.coord

        case glVertexArray:
            if len(g.vertices) != oneVertex {
                t.Fatalf("%s produced %d vertices", name, len(g.vertices))
            }

            got = g.vertices[0].p
    }

    glTestCall(t, m, "glEnd")

    if code := glTestCall(t, m, "glGetError"); code != glNoError || got != want {
        t.Fatalf("%s produced %v, want %v, error %#x", name, got, want, code)
    }
}

// check compares the scalar and pointer exports for one arity and type.
func (s glInputSample) check(
    t *testing.T,
    m *Machine,
    address, count, target int,
    stem string,
    value float64,
) {
    t.Helper()

    name := stem + strconv.Itoa(count) + s.suffix
    want := glVector{0, 0, 0, 1}

    for i := range count {
        want[i] = value
    }

    if target == glCurrentNormal {
        want[glNormalComponents] = 0
    }

    glCheckImmediate(t, m, target, name, want, s.arguments(count)...)
    glCheckImmediate(t, m, target, name + "v", want, address)
}

// TestOpenGLImmediateForms exercises every GL 1.1 vertex, color, normal and
// texture coordinate overload. The last packed byte is always the last byte
// in the mapped page. No scalar padding is available to a vector reader.
func TestOpenGLImmediateForms(t *testing.T) {
    const (
        end           = rasterPage + page
        signedZero    = 1.0 / math.MaxUint8
        signedShort   = -3.0 / math.MaxUint16 // Table 2.6 conversion of -2.
        signedInt     = -5.0 / math.MaxUint32 // Table 2.6 conversion of -3.
        unsignedShort = 0x8001
        unsignedInt   = 0x80000001
    )

    //little-endian ABI fixtures include a GLdouble with a nonzero low word
    samples := []glInputSample{
        {"b", []byte{0}, 0, signedZero},
        {"s", []byte{0xfe, 0xff}, -2, signedShort},
        {"i", []byte{0xfd, 0xff, 0xff, 0xff}, -3, signedInt},
        {"f", []byte{0, 0, 0, 0xbf}, -0.5, -0.5},
        {"d", []byte{1, 0, 0, 0, 0, 0, 0xe0, 0x3f}, 0x1.0000000000001p-1, 0x1.0000000000001p-1},
        {"ub", []byte{0xff}, math.MaxUint8, 1},
        {"us", []byte{1, 0x80}, unsignedShort, float64(unsignedShort) / math.MaxUint16},
        {"ui", []byte{1, 0, 0, 0x80}, unsignedInt, float64(unsignedInt) / math.MaxUint32},
    }

    m := newAPIMachine(t)

    glTestContext(t, m)

    for _, sample := range samples {
        for count := glScalarComponents; count <= glVectorComponents; count++ {
            address := end - count * len(sample.packed)

            m.write(address, bytes.Repeat(sample.packed, count))

            if count >= glTripleComponents {
                sample.check(t, m, address, count, glCurrentColor, "glColor", sample.normalized)
            }

            if sample.suffix[0] == 'u' {
                continue
            }

            if count == glNormalComponents {
                sample.check(t, m, address, count, glCurrentNormal, "glNormal", sample.normalized)
            }

            if sample.suffix == "b" {
                continue
            }

            if count >= glPairComponents {
                sample.check(t, m, address, count, glVertexArray, "glVertex", sample.coordinate)
            }

            sample.check(t, m, address, count, glCurrentTextureCoords, "glTexCoord", sample.coordinate)
        }
    }
}

// TestOpenGLImmediateCapture checks two IBM Gold ordinal calls inside a
// display list and rejects partially readable GLdouble triples atomically.
func TestOpenGLImmediateCapture(t *testing.T) {
    const (
        normalOrdinal = "35" // glNormal3dv.
        vertexOrdinal = "74" // glVertex3dv.
        listCount     = 1
        oneVertex     = 1
        doubleBytes   = glDoubleWords * dwordBytes
        address       = rasterPage + page - glTripleComponents * doubleBytes
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()
    list := glTestCall(t, m, "glGenLists", listCount)
    data := make([]byte, glTripleComponents * doubleBytes)
    xyz := [...]float64{0.25, -0.5, 0.75}

    for i, coordinate := range xyz {
        le.PutUint64(data[i * doubleBytes:], math.Float64bits(coordinate))
    }

    m.write(address, data)
    glTestCall(t, m, "glNewList", list, glCompile)
    glTestCall(t, m, normalOrdinal, address)
    glTestCall(t, m, vertexOrdinal, address)
    glTestCall(t, m, "glEndList")
    m.write(address, make([]byte, len(data)))
    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glCallList", list)

    wantNormal := glVector{xyz[0], xyz[1], xyz[2], 0}
    wantPosition := glVector{xyz[0], xyz[1], xyz[2], 1}

    if g.lighting.normal != wantNormal || len(g.vertices) != oneVertex || g.vertices[0].p != wantPosition {
        t.Fatalf("bad list capture, normal %v and vertices %v", g.lighting.normal, g.vertices)
    }

    glTestCall(t, m, "glEnd")

    if code := glTestCall(t, m, "glGetError"); code != glNoError {
        t.Fatalf("ordinal capture failed with %#x", code)
    }

    for _, name := range []string{"glNormal3dv", "glVertex3dv"} {
        glTestCall(t, m, "glBegin", glPoints)
        glTestCall(t, m, name, address + 1)

        if g.lighting.normal != wantNormal || len(g.vertices) != 0 {
            t.Fatalf("%s accepted a triple missing its last byte", name)
        }

        glTestCall(t, m, "glEnd")

        if code := glTestCall(t, m, "glGetError"); code != glInvalidValue {
            t.Fatalf("%s rejected the short input with %#x", name, code)
        }
    }
}

// TestOpenGLCurrentAttributes compares the call, array and query conversions
// for signed values and checks where unlit vertex color clamping occurs.
func TestOpenGLCurrentAttributes(t *testing.T) {
    const (
        result         = rasterPage + page - glVectorComponents * dwordBytes
        tightStride    = 0
        firstElement   = 0
        oneVertex      = 1
        normalizedZero = 1.0 / math.MaxUint8
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    g := m.glCurrent()
    want := glVector{-1, normalizedZero, 1, -normalizedZero}

    glTestCall(t, m, "glColor4b", math.MinInt8, 0, math.MaxInt8, -1)
    glTestCall(t, m, "glGetFloatv", glCurrentColor, result)

    for i, value := range want {
        if got := m.word(result + i * dwordBytes); got != glTestFloat(float32(value)) {
            t.Fatalf("component %d returned bits %#x for %g", i, got, value)
        }
    }

    glTestCall(t, m, "glColor3f", 0, 0, 0)
    m.write(rasterPage, []byte{0x80, 0, 0x7f, 0xff})
    glTestCall(t, m, "glColorPointer", glVectorComponents, glByte, tightStride, rasterPage)
    glTestCall(t, m, "glEnableClientState", glColorArray)
    glTestCall(t, m, "glBegin", glPoints)
    glTestCall(t, m, "glArrayElement", firstElement)
    glTestCall(t, m, "glVertex2f", 0, 0)

    clamped := glVector{0, normalizedZero, 1, 0}

    if g.currentColor != want || len(g.vertices) != oneVertex || g.vertices[0].color != clamped {
        t.Fatalf("current color %v and generated vertices %v", g.currentColor, g.vertices)
    }

    glTestCall(t, m, "glEnd")
    glTestCall(t, m, "glNormal3i", math.MinInt32, 0, math.MaxInt32)
    glTestCall(t, m, "glGetIntegerv", glCurrentNormal, result)

    //the fourth word still contains the preceding color query's alpha
    normal := []int{math.MinInt32, 0, math.MaxInt32, glTestFloat(-normalizedZero)}

    for i, value := range normal {
        if got := m.word(result + i * dwordBytes); uint32(got) != uint32(value) {
            t.Fatalf("normal query word %d returned %#x, want %#x", i, got, value)
        }
    }

    glTestCall(t, m, "glTexCoord2s", -2, 3)
    glTestCall(t, m, "glGetIntegerv", glCurrentTextureCoords, result)

    for i, value := range []int{-2, 3, 0, 1} {
        if got := m.word(result + i * dwordBytes); uint32(got) != uint32(value) {
            t.Fatalf("texture query word %d returned %#x, want %#x", i, got, value)
        }
    }

    if code := glTestCall(t, m, "glGetError"); code != glNoError {
        t.Fatalf("attribute query failed with %#x", code)
    }
}
