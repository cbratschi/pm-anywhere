package pm

import (
    "image"
    "image/color"
    "math"
)

// The first texture path implements 2D unsigned-byte RGB/RGBA, texture
// names and parameters. Sampling is nearest or bilinear at the base level.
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
    glUnpackAlignment       = 0x0cf5
    glPackAlignment         = 0x0d05
    glUnpackRowLength       = 0x0cf2
    glUnpackSkipRows        = 0x0cf3
    glUnpackSkipPixels      = 0x0cf4
    glMaxTextureSize        = 1024      // Bounds retained storage per base texture edge.
    glMaxTextures           = 512       // Reserve names independently from uploaded images.
    glMaxTexturePixels      = 4_000_000 // Total texels per context across mip levels.
    glMaxMipLevel           = 10
    glRGB8                  = 0x8051
    glRGBA8                 = 0x8058
)

// glTexLevel retains exact straight-alpha texels and guest internal format.
type glTexLevel struct {
    pixels *image.NRGBA
    format int
    alpha  bool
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
    bound, next                                   int
    objects                                       map[int]*glTexObject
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
    return glTextureState{objects: map[int]*glTexObject{0: newGLTexObject()}, next: 1,
        coord: glVector{0, 0, 0, 1}, env: glModulate, unpack: 4, pack: 4}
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

// glTexCoord2fv reads exactly two guest GLfloat components.
func (m *Machine) glTexCoord2fv(p params) int {
    if g := m.glCurrent(); g != nil {
        if v, ok := m.glReadFloats(g, p[0], 2); ok {
            m.glSetTexCoord(glVector{v[0], v[1], 0, 1})
        }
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

        if count < 0 || count > glMaxTextures || count > glMaxTextures - len(g.texture.objects) {
            g.setError(glInvalidValue)

            return unusedParam
        }

        if count == 0 {
            return unusedParam
        }

        if !m.guestBuffer(p[1], count * dwordBytes, writeAccess) {
            g.setError(glInvalidValue)

            return unusedParam
        }

        names := make([]int, count)

        for i := range names {
            for g.texture.objects[g.texture.next] != nil {
                g.texture.next++
            }

            name := g.texture.next

            g.texture.next++

            g.texture.objects[name] = newGLTexObject()
            names[i] = name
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
            if g.texture.objects[p[1]] == nil {
                if len(g.texture.objects) >= glMaxTextures {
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

                if name != 0 {
                    delete(g.texture.objects, name)

                    if name == g.texture.bound {
                        g.texture.bound = 0
                    }
                }
            }
        }
    }

    return unusedParam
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

// glTextureInternal normalizes the supported internal component formats.
func glTextureInternal(format int) (bool, bool) {
    switch format {
        case 3, glRGB, glRGB8:
            return false, true

        case 4, glRGBAFormat, glRGBA8:
            return true, true
    }

    return false, false
}

// glTexturePixels counts already allocated texels, excluding the replaced
// level of the bound object so updates do not consume additional budget.
func (s *glTextureState) glTexturePixels(level int) int {
    count := 0

    for name, obj := range s.objects {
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
    alpha, valid := glTextureInternal(p[2])

    if p[0] != glTexture2D || p[7] != glUnsignedByte ||
        p[6] != glRGB && p[6] != glRGBAFormat || !valid {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    if level < 0 || level > glMaxMipLevel || border != 0 || width < 0 || height < 0 ||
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

    channels := rgbPixelBytes

    if p[6] == glRGBAFormat {
        channels = rgbaPixelBytes
    }

    pixels := image.NewNRGBA(image.Rect(0, 0, width, height))

    if p[8] != nullPointer && width > 0 && height > 0 {
        rowLength := g.texture.rowLength

        if rowLength == 0 {
            rowLength = width
        }

        if rowLength < width + g.texture.skipPixels {
            g.setError(glInvalidValue)

            return unusedParam
        }

        rowBytes := rowLength * channels
        stride := (rowBytes + g.texture.unpack - 1) & -g.texture.unpack
        skip := g.texture.skipRows * stride + g.texture.skipPixels * channels
        total := skip + (height - 1) * stride + width * channels

        if !m.guestBuffer(p[8], total, readAccess) {
            g.setError(glInvalidValue)

            return unusedParam
        }

        for y := range height {
            row := m.read(p[8] + skip + y * stride, width * channels)

            for x := range width {
                i := x * channels
                ink := color.NRGBA{R: row[i], G: row[i + 1], B: row[i + 2], A: 255}

                if channels == rgbaPixelBytes && alpha {
                    ink.A = row[i + 3]
                }

                pixels.SetNRGBA(x, y, ink)
            }
        }
    } else if !alpha {
        fillGLColor(pixels, color.NRGBA{A: 255})
    }

    captured := glTexLevel{pixels: pixels, format: p[2], alpha: alpha}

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
                if exists {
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
func glMixTexture(a, b, c glScreenVertex, wa, wb, wc float64) glVector {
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

    if wrapS == glRepeat {
        x = (x % w + w) % w
    }

    if wrapT == glRepeat {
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
    a, b, c, d := glTexel(level, px, py, object.wrapS, object.wrapT),
        glTexel(level, px + 1, py, object.wrapS, object.wrapT),
        glTexel(level, px, py + 1, object.wrapS, object.wrapT),
        glTexel(level, px + 1, py + 1, object.wrapS, object.wrapT)

    var ink glVector

    for i := range ink {
        ink[i] = (a[i] * (1 - fx) + b[i] * fx) * (1 - fy) + (c[i] * (1 - fx) + d[i] * fx) * fy
    }

    return ink
}

// apply combines a texture sample with the interpolated fragment according
// to the fixed-function environment. Incomplete textures do not sample.
func (s *glTextureState) apply(ink, tex glVector) glVector {
    if !s.enabled || tex[3] == 0 {
        return ink
    }

    object := s.objects[s.bound]
    level, ok := object.levels[0]

    if !ok || level.pixels.Rect.Empty() {
        return ink
    }

    if object.minFilter >= glNearestMipmapNearest {
        w, h := level.pixels.Rect.Dx(), level.pixels.Rect.Dy()

        for n := 1; w > 1 || h > 1; n++ {
            w, h = max(1, w / 2), max(1, h / 2)
            next, ok := object.levels[n]

            if !ok || next.pixels.Rect.Dx() != w || next.pixels.Rect.Dy() != h || next.alpha != level.alpha {
                return ink
            }
        }
    }

    sample := glSample(object, level, tex[0] / tex[3], tex[1] / tex[3])

    switch s.env {
        case glReplace:
            if !level.alpha {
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
