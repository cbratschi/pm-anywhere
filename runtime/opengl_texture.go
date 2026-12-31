package pm

import (
    "image"
    "image/color"
    "math"
)

// The 2D texture path accepts GL 1.1 byte luminance, luminance-alpha, RGB
// and RGBA images. Sampling is nearest or bilinear at the base level.
const (
    glTexture2D             = 0x0de1
    glTextureEnv            = 0x2300
    glTextureEnvMode        = 0x2200
    glModulate              = 0x2100
    glDecal                 = 0x2101
    glReplace               = 0x1e01
    glTextureMagFilter      = 0x2800
    glTextureMinFilter      = 0x2801
    glTextureWrapS          = 0x2802
    glTextureWrapT          = 0x2803
    glNearest               = 0x2600
    glLinear                = 0x2601
    glNearestMipmapNearest  = 0x2700
    glLinearMipmapNearest   = 0x2701
    glNearestMipmapLinear   = 0x2702
    glLinearMipmapLinear    = 0x2703
    glRepeat                = 0x2901
    glClampToBorder         = 0x2900 // GL_CLAMP in 1.1 (not later CLAMP_TO_EDGE).
    glTextureWidth          = 0x1000
    glTextureHeight         = 0x1001
    glTextureInternalFormat = 0x1003
    glTextureRedSize        = 0x805c
    glTextureGreenSize      = 0x805d
    glTextureBlueSize       = 0x805e
    glTextureAlphaSize      = 0x805f
    glTextureLuminanceSize  = 0x8060
    glUnpackAlignment       = 0x0cf5
    glPackAlignment         = 0x0d05
    glUnpackRowLength       = 0x0cf2
    glUnpackSkipRows        = 0x0cf3
    glUnpackSkipPixels      = 0x0cf4
    glMaxTextureSize        = 1024              // Bounds retained storage per base texture edge.
    glDefaultTexture        = 0                 // GL 1.1 object zero never consumes a generated name.
    glFirstTexture          = 1                 // First available nonzero GLuint name.
    glMaxTextures           = page / dwordBytes // One guest page of GLuint names, independent of pixel storage.
    glMaxTexturePixels      = 4_000_000         // Total texels per context across mip levels.
    glMaxMipLevel           = 10
    glLuminance             = 0x1909
    glLuminanceAlpha        = 0x190a
    glLuminance8            = 0x8040
    glLuminance8Alpha8      = 0x8045
    glRGB8                  = 0x8051
    glRGBA8                 = 0x8058
)

// Byte counts describe one GL_UNSIGNED_BYTE input group, independently
// of the destination texture format and unpack row alignment.
const (
    luminancePixelBytes      = 1
    luminanceAlphaPixelBytes = 2
    unsupportedTexelBytes    = 0
)

// glTexLevel keeps straight-alpha samples and the internal components used
// by level queries, mipmap completeness and texture environment operations.
type glTexLevel struct {
    pixels           *image.NRGBA
    format           int // Original guest internalformat, including numeric aliases.
    symbol           int // Equivalent GL 1.1 token, preserving sized formats.
    luminance, alpha bool
}

// glTexObject stores a texture name's levels and sampling parameters.
type glTexObject struct {
    levels                             map[int]glTexLevel
    minFilter, magFilter, wrapS, wrapT int
}

// glTextureState retains the bound texture, current coordinate, pixel store,
// and name registry for one nonsharing context.
type glTextureState struct {
    enabled                                       bool
    bound                                         int
    objects                                       map[int]*glTexObject // nil reserves a generated name until its first bind.
    coord                                         glVector
    env                                           int
    unpack, pack, rowLength, skipRows, skipPixels int
}

// newGLTexObject creates the default GL 1.1 texture parameters.
func newGLTexObject() *glTexObject {
    return &glTexObject{levels: make(map[int]glTexLevel), minFilter: glNearestMipmapLinear,
        magFilter: glLinear, wrapS: glRepeat, wrapT: glRepeat}
}

// newGLTextureState sets default alignment, object zero and current coordinate.
func newGLTextureState() glTextureState {
    const rowAlignment = 4 // GL 1.1 starts with four-byte pack and unpack alignment.

    return glTextureState{
        objects: map[int]*glTexObject{glDefaultTexture: newGLTexObject()},
        coord:   glVector{0, 0, 0, 1},
        env:     glModulate,
        unpack:  rowAlignment,
        pack:    rowAlignment,
    }
}

// availableNames excludes the permanent default object from the name quota.
func (s *glTextureState) availableNames() int {
    const defaultObjects = 1 // Only GL_TEXTURE_2D is implemented.

    return glMaxTextures - (len(s.objects) - defaultObjects)
}

// glTexCoord2f updates the current two-dimensional texture coordinate.
func (m *Machine) glTexCoord2f(p params) int {
    return m.glSetTexCoord(glVector{glFloat(p[0]), glFloat(p[1]), 0, 1})
}

// glSetTexCoord stores the decoded current coordinate, including list replay.
func (m *Machine) glSetTexCoord(v glVector) int {
    if g := m.glCurrent(); g != nil {
        if g.compiling() && g.record(func(m *Machine) { m.glSetTexCoord(v) }) {
            return unusedParam
        }

        g.texture.coord = v
    }

    return unusedParam
}

// glPixelStorei updates the pixel packing/unpacking controls supported by
// the byte texture and readback paths.
func (m *Machine) glPixelStorei(p params) int {
    if g := m.glOutside(); g != nil {
        value := int(int32(p[1]))

        switch p[0] {
            case glUnpackAlignment, glPackAlignment:
                if value != 1 && value != 2 && value != 4 && value != 8 {
                    g.setError(glInvalidValue)
                } else if p[0] == glPackAlignment {
                    g.texture.pack = value
                } else {
                    g.texture.unpack = value
                }

            case glUnpackRowLength, glUnpackSkipRows, glUnpackSkipPixels:
                if value < 0 || value > glMaxTextureSize {
                    g.setError(glInvalidValue)

                    return unusedParam
                }

                switch p[0] {
                    case glUnpackRowLength:
                        g.texture.rowLength = value

                    case glUnpackSkipRows:
                        g.texture.skipRows = value

                    case glUnpackSkipPixels:
                        g.texture.skipPixels = value
                }

            default:
                g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glGenTextures reserves unique guest texture names after checking the
// complete destination span. Names become objects at first bind.
func (m *Machine) glGenTextures(p params) int {
    if g := m.glOutside(); g != nil {
        count := int(int32(p[0]))

        if count < 0 {
            g.setError(glInvalidValue)

            return unusedParam
        }

        if count == 0 {
            return unusedParam
        }

        if count > g.texture.availableNames() {
            g.setError(glOutOfMemory)

            return unusedParam
        }

        if !m.guestBuffer(p[1], count * dwordBytes, writeAccess) {
            g.setError(glInvalidValue)

            return unusedParam
        }

        names := make([]int, 0, count)

        //reuse holes without wrapping a monotonically increasing GLuint
        for name := glFirstTexture; len(names) < count; name++ {
            if _, taken := g.texture.objects[name]; taken {
                continue
            }

            g.texture.objects[name] = nil
            names = append(names, name)
        }

        m.words(p[1], names...)
    }

    return unusedParam
}

// glBindTexture binds a name to the only implemented target, GL_TEXTURE_2D.
func (m *Machine) glBindTexture(p params) int {
    if m.glRecordScalar(p, (*Machine).glBindTexture) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] != glTexture2D {
            g.setError(glInvalidEnum)
        } else {
            if object, reserved := g.texture.objects[p[1]]; object == nil {
                if !reserved && g.texture.availableNames() == 0 {
                    g.setError(glOutOfMemory)

                    return unusedParam
                }

                g.texture.objects[p[1]] = newGLTexObject()
            }

            g.texture.bound = p[1]
        }
    }

    return unusedParam
}

// glDeleteTextures releases names and texel storage and restores object zero
// if a deleted name was currently bound.
func (m *Machine) glDeleteTextures(p params) int {
    if g := m.glOutside(); g != nil {
        count := int(int32(p[0]))

        if count < 0 || count > glMaxTextures {
            g.setError(glInvalidValue)
        } else if count > 0 {
            if !m.guestBuffer(p[1], count * dwordBytes, readAccess) {
                g.setError(glInvalidValue)

                return unusedParam
            }

            for i := range count {
                name := m.word(p[1] + i * dwordBytes)

                if name != glDefaultTexture {
                    delete(g.texture.objects, name)

                    if name == g.texture.bound {
                        g.texture.bound = glDefaultTexture
                    }
                }
            }
        }
    }

    return unusedParam
}

// glFloatToken converts a GLfloat symbolic argument without accepting a
// fractional token or relying on a host conversion of NaN or infinity.
func glFloatToken(word int) int {
    const invalidToken = -1 // Outside the supported GLenum domains.

    value := glFloat(word)

    if value < 0 || value > math.MaxInt32 || math.Trunc(value) != value {
        return invalidToken
    }

    return int(value)
}

// glTexParameterf sets an enumerated 2D wrap or filter parameter.
// Pass a decoded value to the existing display-list recorder.
func (m *Machine) glTexParameterf(p params) int {
    p[2] = glFloatToken(p[2])

    return m.glTexParameteri(p)
}

// glTexEnvf selects a texture environment mode supplied as a GLfloat.
func (m *Machine) glTexEnvf(p params) int {
    p[2] = glFloatToken(p[2])

    return m.glTexEnvi(p)
}

// glTexParameteri validates filters and wraps on the bound texture.
func (m *Machine) glTexParameteri(p params) int {
    if m.glRecordScalar(p, (*Machine).glTexParameteri) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] != glTexture2D {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        texture := g.texture.objects[g.texture.bound]
        value := p[2]

        switch p[1] {
            case glTextureMinFilter:
                if value == glNearest || value == glLinear ||
                    value >= glNearestMipmapNearest && value <= glLinearMipmapLinear {
                    texture.minFilter = value

                    return unusedParam
                }

            case glTextureMagFilter:
                if value == glNearest || value == glLinear {
                    texture.magFilter = value

                    return unusedParam
                }

            case glTextureWrapS, glTextureWrapT:
                if value == glRepeat || value == glClampToBorder {
                    if p[1] == glTextureWrapS {
                        texture.wrapS = value
                    } else {
                        texture.wrapT = value
                    }

                    return unusedParam
                }
        }

        g.setError(glInvalidEnum)
    }

    return unusedParam
}

// glTexEnvi implements the modulate, decal and replace texture environments.
func (m *Machine) glTexEnvi(p params) int {
    if m.glRecordScalar(p, (*Machine).glTexEnvi) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] != glTextureEnv || p[1] != glTextureEnvMode ||
            p[2] != glModulate && p[2] != glDecal && p[2] != glReplace {
            g.setError(glInvalidEnum)
        } else {
            g.texture.env = p[2]
        }
    }

    return unusedParam
}

// glTextureSourceBytes returns the width of a supported unsigned-byte group.
// Sized formats and numeric aliases are valid only as internal formats.
func glTextureSourceBytes(format int) int {
    switch format {
        case glLuminance:
            return luminancePixelBytes

        case glLuminanceAlpha:
            return luminanceAlphaPixelBytes

        case glRGB:
            return rgbPixelBytes

        case glRGBAFormat:
            return rgbaPixelBytes
    }

    return unsupportedTexelBytes
}

// glTextureInternal resolves the GL 1.0 numeric aliases before deciding
// which components to retain. Sized and unsized names stay distinct.
func glTextureInternal(format int) (glTexLevel, bool) {
    const firstLegacy = 1 // GL 1.1 section 3.8 orders the four legacy component counts.

    legacy := [...]int{glLuminance, glLuminanceAlpha, glRGB, glRGBAFormat}
    level := glTexLevel{format: format, symbol: format}

    if format >= firstLegacy && format < firstLegacy + len(legacy) {
        level.symbol = legacy[format - firstLegacy]
    }

    switch level.symbol {
        case glLuminance, glLuminance8, glLuminanceAlpha, glLuminance8Alpha8:
            level.luminance = true
            level.alpha = level.symbol == glLuminanceAlpha || level.symbol == glLuminance8Alpha8

        case glRGB, glRGB8, glRGBAFormat, glRGBA8:
            level.alpha = level.symbol == glRGBAFormat || level.symbol == glRGBA8

        default:
            return glTexLevel{}, false
    }

    return level, true
}

// unpackLayout returns the first byte offset and aligned row stride. Skip
// counts offset the base independently of the stride (GL 1.1 equations 3.8 and 3.9).
func (s *glTextureState) unpackLayout(width, channels int) (int, int) {
    length := s.rowLength

    if length == 0 {
        length = width
    }

    stride := (length * channels + s.unpack - 1) & -s.unpack
    skip := s.skipRows * stride + s.skipPixels * channels

    return skip, stride
}

// glTexturePixels counts already allocated texels, excluding the replaced
// level of the bound object so updates do not consume additional budget.
func (s *glTextureState) glTexturePixels(level int) int {
    count := 0

    for name, obj := range s.objects {
        if obj == nil {
            continue
        }

        for n, image := range obj.levels {
            if name == s.bound && n == level {
                continue
            }

            count += image.pixels.Rect.Dx() * image.pixels.Rect.Dy()
        }
    }

    return count
}

// glTexImage2D validates target/type/level/size and copies guest byte rows
// respecting the active unpack stride and skips. Texture rows are kept in
// bottom-origin order, with t=0 corresponding to the first input row.
func (m *Machine) glTexImage2D(p params) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    level, width, height, border := int(int32(p[1])), int(int32(p[3])), int(int32(p[4])), int(int32(p[5]))
    captured, valid := glTextureInternal(p[2])
    channels := glTextureSourceBytes(p[6])

    if p[0] != glTexture2D || p[7] != glUnsignedByte || channels == unsupportedTexelBytes {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    if !valid || level < 0 || level > glMaxMipLevel || border != 0 || width < 0 || height < 0 ||
        width > glMaxTextureSize >> level || height > glMaxTextureSize >> level ||
        width > 0 && width & (width - 1) != 0 || height > 0 && height & (height - 1) != 0 {
        g.setError(glInvalidValue)

        return unusedParam
    }

    if g.compiling() {
        l := &g.lists

        if width * height > glMaxTexturePixels - l.totalTexels - l.pendingTexels {
            g.setError(glOutOfMemory)

            l.failed = true

            return unusedParam
        }
    } else if width * height > glMaxTexturePixels - g.texture.glTexturePixels(level) {
        g.setError(glOutOfMemory)

        return unusedParam
    }

    upload := p[8] != nullPointer && width > 0 && height > 0
    skip, stride := g.texture.unpackLayout(width, channels)

    if upload {
        //the final row needs no trailing alignment bytes
        size := (height - 1) * stride + width * channels

        if p[8] < nullPointer || p[8] > virtualAddressLimit - skip ||
            !m.guestBuffer(p[8] + skip, size, readAccess) {
            g.setError(glInvalidValue)

            return unusedParam
        }
    }

    captured.pixels = image.NewNRGBA(image.Rect(0, 0, width, height))

    if upload {
        //source luminance expands to RGB, destination luminance retains red
        gray := captured.luminance || p[6] == glLuminance || p[6] == glLuminanceAlpha
        copyAlpha := captured.alpha && (p[6] == glLuminanceAlpha || p[6] == glRGBAFormat)

        for y := range height {
            row := m.read(p[8] + skip + y * stride, width * channels)

            for x := range width {
                i := x * channels
                ink := color.NRGBA{R: row[i], G: row[i], B: row[i], A: glOpaqueByte}

                if !gray {
                    ink.G, ink.B = row[i + 1], row[i + 2]
                }

                if copyAlpha {
                    ink.A = row[i + channels - 1]
                }

                captured.pixels.SetNRGBA(x, y, ink)
            }
        }
    } else if !captured.alpha {
        fillGLColor(captured.pixels, color.NRGBA{A: glOpaqueByte})
    }

    if g.compiling() {
        g.lists.pendingTexels += width * height

        if g.record(func(m *Machine) {
            if current := m.glOutside(); current != nil {
                current.installTextureLevel(level, captured)
            }
        }) {
            return unusedParam
        }
    }

    g.installTextureLevel(level, captured)

    return unusedParam
}

// installTextureLevel applies immutable decoded pixels to the currently bound
// object, checking the resident-texture budget at replay as well as upload.
func (g *glContext) installTextureLevel(level int, data glTexLevel) {
    if data.pixels.Rect.Dx() * data.pixels.Rect.Dy() > glMaxTexturePixels - g.texture.glTexturePixels(level) {
        g.setError(glOutOfMemory)

        return
    }

    g.texture.objects[g.texture.bound].levels[level] = data
}

// glGetTexParameteriv queries the implemented texture parameters.
func (m *Machine) glGetTexParameteriv(p params) int {
    if g := m.glOutside(); g != nil {
        if p[0] != glTexture2D {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        obj := g.texture.objects[g.texture.bound]
        value := 0

        switch p[1] {
            case glTextureMagFilter:
                value = obj.magFilter

            case glTextureMinFilter:
                value = obj.minFilter

            case glTextureWrapS:
                value = obj.wrapS

            case glTextureWrapT:
                value = obj.wrapT

            default:
                g.setError(glInvalidEnum)

                return unusedParam
        }

        m.glWriteInts(g, p[2], value)
    }

    return unusedParam
}

// glGetTexLevelParameteriv reads dimensions and format of an uploaded level.
func (m *Machine) glGetTexLevelParameteriv(p params) int {
    if g := m.glOutside(); g != nil {
        if p[0] != glTexture2D {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        if p[1] < 0 || p[1] > glMaxMipLevel {
            g.setError(glInvalidValue)

            return unusedParam
        }

        level, exists := g.texture.objects[g.texture.bound].levels[p[1]]
        value := 0

        switch p[2] {
            case glTextureWidth:
                if exists {
                    value = level.pixels.Rect.Dx()
                }

            case glTextureHeight:
                if exists {
                    value = level.pixels.Rect.Dy()
                }

            case glTextureInternalFormat:
                if exists {
                    value = level.format
                }

            case glTextureRedSize, glTextureGreenSize, glTextureBlueSize:
                if exists && !level.luminance {
                    value = glColorBits
                }

            case glTextureLuminanceSize:
                if exists && level.luminance {
                    value = glColorBits
                }

            case glTextureAlphaSize:
                if exists && level.alpha {
                    value = glColorBits
                }

            default:
                g.setError(glInvalidEnum)

                return unusedParam
        }

        m.glWriteInts(g, p[3], value)
    }

    return unusedParam
}

// glMixTexture interpolates texture coordinates with reciprocal-w weighting.
// The caller retains ownership of the read-only screen vertices.
func glMixTexture(a, b, c *glScreenVertex, wa, wb, wc float64) glVector {
    aw, bw, cw := wa * a.invW, wb * b.invW, wc * c.invW
    total := aw + bw + cw

    var v glVector

    if total != 0 {
        for i := range v {
            v[i] = (aw * a.tex[i] + bw * b.tex[i] + cw * c.tex[i]) / total
        }
    }

    return v
}

// glTexel resolves coordinates with repeat wrapping or the default zero
// border color of GL_CLAMP, returning normalized straight-alpha values.
func glTexel(level glTexLevel, x, y, wrapS, wrapT int) glVector {
    w, h := level.pixels.Rect.Dx(), level.pixels.Rect.Dy()

    if wrapS == glRepeat && (x < 0 || x >= w) {
        x = (x % w + w) % w
    }

    if wrapT == glRepeat && (y < 0 || y >= h) {
        y = (y % h + h) % h
    }

    if x < 0 || y < 0 || x >= w || y >= h {
        if level.alpha {
            return glVector{}
        }

        return glVector{0, 0, 0, 1}
    }

    return glPixelVector(level.pixels.NRGBAAt(x, y))
}

// glUnitChannel stores each normalized byte at the precision used by the
// software rasterizer. Divide once per value to keep exact GL rounding.
var glUnitChannel = func() [glOpaqueByte + 1]float64 {
    var table [glOpaqueByte + 1]float64

    for value := range table {
        table[value] = float64(value) / glOpaqueByte
    }

    return table
}()

// glFilterPair keeps the second product rounded before addition, as in
// the scalar sampler, even on platforms that combine multiply and add.
func glFilterPair(left, right, weight float64) float64 {
    return left * (1 - weight) + float64(right * weight)
}

// glInteriorSample interpolates a fully in-bounds two-by-two footprint.
// The caller handles border colors and wrapping. Respect the NRGBA stride
// even for a subimage with padding between its rows.
func glInteriorSample(pixels *image.NRGBA, x, y int, fx, fy float64) glVector {
    const pairBytes = 2 * rgbaPixelBytes // Adjacent four-channel texels.

    first := pixels.PixOffset(x, y)
    second := first + pixels.Stride
    lower := pixels.Pix[first : first + pairBytes]
    upper := pixels.Pix[second : second + pairBytes]

    var result glVector

    for i := range result {
        a := glUnitChannel[lower[i]]
        b := glUnitChannel[lower[i + rgbaPixelBytes]]
        c := glUnitChannel[upper[i]]
        d := glUnitChannel[upper[i + rgbaPixelBytes]]

        result[i] = glFilterPair(glFilterPair(a, b, fx), glFilterPair(c, d, fx), fy)
    }

    return result
}

// glSample reads the base level using nearest or bilinear filtering.
// Mipmap level selection is deliberately not claimed by this first path.
func glSample(object *glTexObject, level glTexLevel, s, t float64) glVector {
    if math.IsNaN(s) || math.IsNaN(t) || math.IsInf(s, 0) || math.IsInf(t, 0) {
        return glVector{}
    }

    if object.wrapS == glRepeat {
        s -= math.Floor(s)
    } else {
        s = glClamp(s)
    }

    if object.wrapT == glRepeat {
        t -= math.Floor(t)
    } else {
        t = glClamp(t)
    }

    w, h := level.pixels.Rect.Dx(), level.pixels.Rect.Dy()
    x, y := s * float64(w), t * float64(h)

    if object.magFilter == glNearest {
        return glTexel(level, min(w - 1, int(x)), min(h - 1, int(y)), object.wrapS, object.wrapT)
    }

    x, y = x - 0.5, y - 0.5
    px, py := int(math.Floor(x)), int(math.Floor(y))
    fx, fy := x - float64(px), y - float64(py)

    if level.pixels.Rect.Min == (image.Point{}) && px >= 0 && py >= 0 && px + 1 < w && py + 1 < h {
        return glInteriorSample(level.pixels, px, py, fx, fy)
    }

    a, b, c, d := glTexel(level, px, py, object.wrapS, object.wrapT),
        glTexel(level, px + 1, py, object.wrapS, object.wrapT),
        glTexel(level, px, py + 1, object.wrapS, object.wrapT),
        glTexel(level, px + 1, py + 1, object.wrapS, object.wrapT)

    var ink glVector

    for i := range ink {
        ink[i] = glFilterPair(glFilterPair(a[i], b[i], fx), glFilterPair(c[i], d[i], fx), fy)
    }

    return ink
}

// glSampler holds the complete base level for the current primitive. A nil
// object disables sampling. No cached state survives a bind or redefinition.
type glSampler struct {
    object *glTexObject
    level  glTexLevel
    env    int
}

// sampler checks mipmap completeness once while state is constant for all
// fragments of a point, line or triangle.
func (s *glTextureState) sampler() glSampler {
    if !s.enabled {
        return glSampler{}
    }

    object := s.objects[s.bound]
    level, ok := object.levels[0]

    if !ok || level.pixels.Rect.Empty() {
        return glSampler{}
    }

    if object.minFilter >= glNearestMipmapNearest {
        w, h := level.pixels.Rect.Dx(), level.pixels.Rect.Dy()

        for n := 1; w > 1 || h > 1; n++ {
            w, h = max(1, w / 2), max(1, h / 2)
            next, ok := object.levels[n]

            if !ok || next.symbol != level.symbol ||
                next.pixels.Rect.Dx() != w || next.pixels.Rect.Dy() != h {
                return glSampler{}
            }
        }
    }

    return glSampler{object: object, level: level, env: s.env}
}

// apply samples a single point using the current fixed-function environment.
func (s *glTextureState) apply(ink, tex glVector) glVector {
    sampler := s.sampler()

    return sampler.apply(ink, tex)
}

// apply combines the selected texture and the interpolated fragment.
func (s *glSampler) apply(ink, tex glVector) glVector {
    const q = 3 // Projective divisor in an OpenGL (s, t, r, q) coordinate.

    if s.object == nil || tex[q] == 0 {
        return ink
    }

    sample := glSample(s.object, s.level, tex[0] / tex[q], tex[1] / tex[q])

    switch s.env {
        case glReplace:
            if !s.level.alpha {
                sample[3] = ink[3]
            }

            return sample

        case glDecal:
            for i := range rgbPixelBytes {
                ink[i] = ink[i] * (1 - sample[3]) + sample[i] * sample[3]
            }

            return ink

        default:
            for i := range ink {
                ink[i] *= sample[i]
            }

            return ink
    }
}
