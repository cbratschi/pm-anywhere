package pm

import (
    "bytes"
    "image/color"
    "testing"
)

// The texture upload fixtures use the GL 1.1 ABI tokens independently of
// the decoder. Numeric internal formats are the GL 1.0 compatibility forms.
const (
    lumaSource      = 0x1909 // GL_LUMINANCE.
    lumaAlphaSource = 0x190a // GL_LUMINANCE_ALPHA.
    lumaSized       = 0x8040 // GL_LUMINANCE8.
    lumaAlphaSized  = 0x8045 // GL_LUMINANCE8_ALPHA8.
    lumaSizeQuery   = 0x8060 // GL_TEXTURE_LUMINANCE_SIZE.
    lumaLegacy      = 1
    lumaAlphaLegacy = 2
    lumaBase        = 0 // Base mipmap level.
    lumaBorder      = 0 // No supplied border texels.
    lumaObject      = 0 // Default texture name.
)

// uploadLuma submits a byte image through the registered OS/2 export and
// reports its GL error before any subsequent command can mask it.
func uploadLuma(t *testing.T, m *Machine, level, internal, width, height, source, address int) int {
    t.Helper()

    glTestCall(
        t,
        m,
        "glTexImage2D",
        glTexture2D,
        level,
        internal,
        width,
        height,
        lumaBorder,
        source,
        glUnsignedByte,
        address,
    )

    return glTestCall(t, m, "glGetError")
}

// TestOpenGLLuminanceRows places the final source byte exactly at a page
// boundary. Padding belongs between rows only. The first row has t = 0.
func TestOpenGLLuminanceRows(t *testing.T) {
    const (
        last         = rasterPage + page // First unmapped byte.
        rows         = 2                 // The second row must start at an aligned offset.
        single       = 1                 // One group per row.
        double       = 2                 // Two groups per row.
        tight        = 1                 // All GL 1.1 unpack alignments in bytes.
        shortAlign   = 2
        defaultAlign = 4
        wide         = 8
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    object := m.glCurrent().texture.objects[lumaObject]
    cases := []struct {
        source, width, align int
        data, want           []byte
    }{{
        source: lumaSource,
        width:  double,
        align:  defaultAlign,
        data:   []byte{7, 31, 97, 98, 61, 83},
        want:   []byte{7, 7, 7, 255, 31, 31, 31, 255, 61, 61, 61, 255, 83, 83, 83, 255},
    }, {
        source: lumaSource,
        width:  single,
        align:  shortAlign,
        data:   []byte{7, 99, 23},
        want:   []byte{7, 7, 7, 255, 23, 23, 23, 255},
    }, {
        source: lumaAlphaSource,
        width:  single,
        align:  wide,
        data:   []byte{7, 0, 91, 92, 93, 94, 95, 96, 31, 8},
        want:   []byte{7, 7, 7, 0, 31, 31, 31, 8},
    }, {
        source: lumaAlphaSource,
        width:  single,
        align:  tight,
        data:   []byte{17, 2, 23, 128},
        want:   []byte{17, 17, 17, 2, 23, 23, 23, 128},
    }}

    for _, c := range cases {
        address := last - len(c.data)

        m.write(address, c.data)
        glTestCall(t, m, "glPixelStorei", glUnpackAlignment, c.align)

        if err := uploadLuma(t, m, lumaBase, glRGBAFormat, c.width, rows, c.source, address); err != glNoError {
            t.Fatalf("source %#x with alignment %d returned %#x", c.source, c.align, err)
        }

        level := object.levels[lumaBase]

        if !bytes.Equal(level.pixels.Pix, c.want) {
            t.Fatalf("source %#x produced %v, want %v", c.source, level.pixels.Pix, c.want)
        }

        //one byte beyond the mapping must reject the entire replacement
        err := uploadLuma(t, m, lumaBase, glRGBAFormat, c.width, rows, c.source, address + 1)

        if err != glInvalidValue || object.levels[lumaBase] != level || !bytes.Equal(level.pixels.Pix, c.want) {
            t.Fatalf("short row changed installed data or returned %#x", err)
        }
    }
}

// TestOpenGLLuminanceFormats checks independent source expansion, destination
// component selection and the component sizes visible through level queries.
func TestOpenGLLuminanceFormats(t *testing.T) {
    const (
        texel      = 1 // A single texel distinguishes all four input components.
        out        = rasterPage + rgbaPixelBytes
        absent     = 0 // An unstored component has no bits.
        stored     = 8 // Actual bits in each retained component.
        legacyRGB  = 3 // GL 1.0 internal component counts.
        legacyRGBA = 4
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    m.write(rasterPage, []byte{17, 53, 97, 201})

    object := m.glCurrent().texture.objects[lumaObject]
    cases := []struct {
        source, internal int
        want             color.NRGBA
        rgb, luma, alpha int
    }{
        {lumaSource, glRGBAFormat, color.NRGBA{17, 17, 17, 255}, stored, absent, stored},
        {lumaAlphaSource, glRGB, color.NRGBA{17, 17, 17, 255}, stored, absent, absent},
        {lumaAlphaSource, glRGBA8, color.NRGBA{17, 17, 17, 53}, stored, absent, stored},
        {glRGB, lumaSource, color.NRGBA{17, 17, 17, 255}, absent, stored, absent},
        {glRGBAFormat, lumaAlphaSource, color.NRGBA{17, 17, 17, 201}, absent, stored, stored},
        {glRGBAFormat, lumaSized, color.NRGBA{17, 17, 17, 255}, absent, stored, absent},
        {glRGB, lumaAlphaSized, color.NRGBA{17, 17, 17, 255}, absent, stored, stored},
        {lumaAlphaSource, lumaLegacy, color.NRGBA{17, 17, 17, 255}, absent, stored, absent},
        {lumaAlphaSource, lumaAlphaLegacy, color.NRGBA{17, 17, 17, 53}, absent, stored, stored},
        {glRGBAFormat, glRGBA8, color.NRGBA{17, 53, 97, 201}, stored, absent, stored},
        {glRGBAFormat, legacyRGB, color.NRGBA{17, 53, 97, 255}, stored, absent, absent},
        {glRGB, legacyRGBA, color.NRGBA{17, 53, 97, 255}, stored, absent, stored},
    }

    for _, c := range cases {
        err := uploadLuma(t, m, lumaBase, c.internal, texel, texel, c.source, rasterPage)

        if err != glNoError {
            t.Fatalf("upload %#x to %#x failed with %#x", c.source, c.internal, err)
        }

        if got := object.levels[lumaBase].pixels.NRGBAAt(0, 0); got != c.want {
            t.Fatalf("source %#x internal %#x produced %v, want %v", c.source, c.internal, got, c.want)
        }

        queries := []pair{
            {glTextureInternalFormat, c.internal},
            {glTextureRedSize, c.rgb},
            {glTextureGreenSize, c.rgb},
            {glTextureBlueSize, c.rgb},
            {lumaSizeQuery, c.luma},
            {glTextureAlphaSize, c.alpha},
        }

        for _, query := range queries {
            glTestCall(t, m, "glGetTexLevelParameteriv", glTexture2D, lumaBase, query[0], out)

            if glTestCall(t, m, "glGetError") != glNoError || m.word(out) != query[1] {
                t.Fatalf("internal %#x query %#x got %#x, want %#x", c.internal, query[0], m.word(out), query[1])
            }
        }
    }
}

// TestOpenGLLuminanceList captures a subrectangle at compile time. Replay
// must use the new binding without rereading guest memory or unpack state.
func TestOpenGLLuminanceList(t *testing.T) {
    const (
        rows             = 2
        width            = 2
        rowLength        = 3 // Six bytes of LA round up to an eight-byte stride.
        alignment        = 4
        skip             = 1 // One row and one group put the first texel at offset ten.
        reset            = 0 // Default row length and offsets.
        listCount        = 1
        otherTexture     = 8 // Bind a different texture name for replay.
        noRetainedTexels = 0 // Deleting the only list releases its storage.
    )

    data := []byte{
        0, 1, 2, 3, 4, 5, 6, 7,
        8, 9, 10, 11, 12, 13, 14, 15,
        16, 17, 18, 19, 20, 21,
    }
    want := []byte{
        10, 10, 10, 11, 12, 12, 12, 13,
        18, 18, 18, 19, 20, 20, 20, 21,
    }
    start := rasterPage + page - len(data)

    for _, mode := range []int{glCompile, glCompileAndExecute} {
        m := newAPIMachine(t)

        glTestContext(t, m)
        m.write(start, data)

        g := m.glCurrent()
        name := glTestCall(t, m, "glGenLists", listCount)

        glTestCall(t, m, "glNewList", name, mode)
        glTestCall(t, m, "glPixelStorei", glUnpackAlignment, alignment)
        glTestCall(t, m, "glPixelStorei", glUnpackRowLength, rowLength)
        glTestCall(t, m, "glPixelStorei", glUnpackSkipRows, skip)
        glTestCall(t, m, "glPixelStorei", glUnpackSkipPixels, skip)

        if err := uploadLuma(t, m, lumaBase, lumaAlphaSource, width, rows, lumaAlphaSource, start); err != glNoError {
            t.Fatalf("list upload failed with %#x", err)
        }

        glTestCall(t, m, "glEndList")

        level, installed := g.texture.objects[lumaObject].levels[lumaBase]

        if installed != (mode == glCompileAndExecute) || installed && !bytes.Equal(level.pixels.Pix, want) ||
            g.lists.totalTexels != width * rows {
            t.Fatalf("incorrect list compilation in mode %#x", mode)
        }

        m.write(start, make([]byte, len(data)))
        glTestCall(t, m, "glPixelStorei", glUnpackRowLength, reset)
        glTestCall(t, m, "glPixelStorei", glUnpackSkipRows, reset)
        glTestCall(t, m, "glPixelStorei", glUnpackSkipPixels, reset)
        glTestCall(t, m, "glBindTexture", glTexture2D, otherTexture)
        glTestCall(t, m, "glCallList", name)
        glTestCall(t, m, "glDeleteLists", name, listCount)

        replayed, ok := g.texture.objects[otherTexture].levels[lumaBase]

        if glTestCall(t, m, "glGetError") != glNoError || !ok || !bytes.Equal(replayed.pixels.Pix, want) ||
            g.texture.skipPixels != reset || g.texture.rowLength != reset || g.texture.skipRows != reset ||
            g.lists.totalTexels != noRetainedTexels {
            t.Fatalf("texture bytes, unpack state or list budget changed on replay of mode %#x", mode)
        }
    }
}

// TestOpenGLLuminanceValidation rejects invalid sources and internal formats
// before touching guest storage. A missing alpha component stays opaque.
func TestOpenGLLuminanceValidation(t *testing.T) {
    const (
        texel         = 1
        invalidFormat = 5          // Outside the legacy range and the named formats.
        badAddress    = 0xffffffff // Addition of a nonzero skip must not wrap.
        skip          = 1
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glPixelStorei", glUnpackSkipPixels, skip)

    //the skipped prefix is outside the mapped page and must never be read
    address := rasterPage - skip

    m.write(rasterPage, []byte{83})

    if err := uploadLuma(t, m, lumaBase, lumaSource, texel, texel, lumaSource, address); err != glNoError {
        t.Fatalf("skipped prefix required guest backing, got %#x", err)
    }

    if err := uploadLuma(t, m, lumaBase, lumaSource, texel, texel, lumaSource, nullPointer); err != glNoError {
        t.Fatalf("allocation without source data failed with %#x", err)
    }

    object := m.glCurrent().texture.objects[lumaObject]
    first := object.levels[lumaBase]

    if first.pixels.NRGBAAt(0, 0).A != glOpaqueByte {
        t.Fatal("an alpha-free texture exposed transparent texels")
    }

    cases := []struct {
        internal, source, err int
    }{
        {lumaSource, lumaSized, glInvalidEnum},
        {lumaSource, lumaLegacy, glInvalidEnum},
        {invalidFormat, lumaSource, glInvalidValue},
        {lumaAlphaSource, lumaAlphaSource, glInvalidValue},
    }

    for _, c := range cases {
        err := uploadLuma(t, m, lumaBase, c.internal, texel, texel, c.source, badAddress)

        if err != c.err || object.levels[lumaBase] != first {
            t.Fatalf("invalid upload %#x to %#x returned %#x or replaced the level", c.source, c.internal, err)
        }
    }
}

// TestOpenGLLuminanceSampling checks GL 1.1 replace and modulate with and
// without alpha, plus mipmaps that share dimensions but differ in format.
func TestOpenGLLuminanceSampling(t *testing.T) {
    const (
        baseWidth = 2
        texel     = 1
        next      = lumaBase + 1
        gray      = 51  // One fifth of the normalized color range.
        alpha     = 102 // Two fifths.
        light     = float64(gray) / glOpaqueByte
        opacity   = float64(alpha) / glOpaqueByte
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    glTestCall(t, m, "glEnable", glTexture2D)
    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMagFilter, glNearest)
    glTestCall(t, m, "glTexEnvi", glTextureEnv, glTextureEnvMode, glReplace)
    m.write(rasterPage, []byte{gray, alpha, gray, alpha})

    g := m.glCurrent()
    ink := glVector{1, .5, .25, .5}
    uv := glVector{.25, .5, 0, 1}
    replace := glVector{light, light, light, ink[3]}

    if err := uploadLuma(t, m, lumaBase, lumaLegacy, baseWidth, texel, lumaSource, rasterPage); err != glNoError {
        t.Fatal("could not define the base image")
    }

    //mixed sized, unsized and RGB symbols cannot complete a mipmap
    for _, internal := range []int{glRGB, lumaSized, lumaAlphaSource} {
        err := uploadLuma(t, m, next, internal, texel, texel, lumaSource, rasterPage)

        if err != glNoError || g.texture.apply(ink, uv) != ink {
            t.Fatalf("mismatched level %#x enabled sampling", internal)
        }
    }

    if uploadLuma(t, m, next, lumaSource, texel, texel, lumaSource, rasterPage) != glNoError ||
        g.texture.apply(ink, uv) != replace {
        t.Fatal("legacy and symbolic luminance did not preserve fragment alpha")
    }

    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMinFilter, glNearest)

    if uploadLuma(t, m, lumaBase, lumaAlphaSource, texel, texel, lumaAlphaSource, rasterPage) != glNoError ||
        g.texture.apply(ink, uv) != (glVector{light, light, light, opacity}) {
        t.Fatal("replace lost texture alpha")
    }

    glTestCall(t, m, "glTexEnvi", glTextureEnv, glTextureEnvMode, glModulate)

    want := glVector{light, light * ink[1], light * ink[2], opacity * ink[3]}

    if got := g.texture.apply(ink, uv); got != want {
        t.Fatalf("modulated fragment %v, want %v", got, want)
    }
}

// TestOpenGLLuminanceTriangle exercises upload, rasterization and readback
// through GL exports. A partially transparent texel retains its full gray.
func TestOpenGLLuminanceTriangle(t *testing.T) {
    const (
        center     = apiSurfaceExtent / 2
        edge       = 2   // Distinct corners expose an inverted row origin.
        upperRight = .75 // Normalized center of the final texel.
        flatDepth  = 0   // Triangle in the middle of the clip volume.
        pixel      = 1   // Read one RGBA pixel.
        out        = rasterPage + edge * edge * rgbaPixelBytes
    )

    m := newAPIMachine(t)

    glTestContext(t, m)
    m.write(rasterPage, []byte{11, 12, 13, 14, 15, 16, 185, 51})

    if err := uploadLuma(t, m, lumaBase, lumaAlphaLegacy, edge, edge, lumaAlphaSource, rasterPage); err != glNoError {
        t.Fatalf("texture upload failed with %#x", err)
    }

    glTestCall(t, m, "glEnable", glTexture2D)
    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMinFilter, glNearest)
    glTestCall(t, m, "glTexParameteri", glTexture2D, glTextureMagFilter, glNearest)
    glTestCall(t, m, "glTexEnvi", glTextureEnv, glTextureEnvMode, glReplace)
    glTestCall(t, m, "glTexCoord2f", glTestFloat(upperRight), glTestFloat(upperRight))
    glTestTriangle(t, m, flatDepth)
    glTestCall(t, m, "glReadPixels", center, center, pixel, pixel, glRGBAFormat, glUnsignedByte, out)

    got := m.read(out, rgbaPixelBytes)

    if glTestCall(t, m, "glGetError") != glNoError || !bytes.Equal(got, []byte{185, 185, 185, 51}) {
        t.Fatalf("upper-right texel read back as %v", got)
    }
}
