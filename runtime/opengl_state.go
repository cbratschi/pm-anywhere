package pm

import "image/color"

// Fixed-function blend factors and the capability query names supported by
// the isolated IBM GL subset. No extension string is advertised.
const (
    glBlend               = 0x0be2
    glZero                = 0
    glOne                 = 1
    glSrcColor            = 0x0300
    glOneMinusSrcColor    = 0x0301
    glSrcAlpha            = 0x0302
    glOneMinusSrcAlpha    = 0x0303
    glDstAlpha            = 0x0304
    glOneMinusDstAlpha    = 0x0305
    glDstColor            = 0x0306
    glOneMinusDstColor    = 0x0307
    glSrcAlphaSaturate    = 0x0308
    glVendorString        = 0x1f00
    glRendererString      = 0x1f01
    glVersionString       = 0x1f02
    glExtensionsString    = 0x1f03
    glMaxTextureSizeQuery = 0x0d33
    glViewportQuery       = 0x0ba2
    glMatrixModeQuery     = 0x0ba0
    glMaxLightsQuery      = 0x0d31
    glTextureBinding2D    = 0x8069
    glDepthBitsQuery      = 0x0d56
    glRedBitsQuery        = 0x0d52
    glGreenBitsQuery      = 0x0d53
    glBlueBitsQuery       = 0x0d54
    glAlphaBitsQuery      = 0x0d55
)

// glBlendState stores the blend enable and source/destination factors.
type glBlendState struct {
    enabled             bool
    source, destination int
}

// glPixelVector normalizes straight-alpha framebuffer channels.
func glPixelVector(pixel color.NRGBA) glVector {
    const denominator = 255

    return glVector{float64(pixel.R) / denominator, float64(pixel.G) / denominator,
        float64(pixel.B) / denominator, float64(pixel.A) / denominator}
}

// glBlendFactor returns the per-channel multiplier for a fixed-function
// source or destination factor.
func glBlendFactor(factor, index int, source, dest glVector) float64 {
    switch factor {
        case glZero:
            return 0

        case glOne:
            return 1

        case glSrcColor:
            return source[index]

        case glOneMinusSrcColor:
            return 1 - source[index]

        case glDstColor:
            return dest[index]

        case glOneMinusDstColor:
            return 1 - dest[index]

        case glSrcAlpha:
            return source[3]

        case glOneMinusSrcAlpha:
            return 1 - source[3]

        case glDstAlpha:
            return dest[3]

        case glOneMinusDstAlpha:
            return 1 - dest[3]

        case glSrcAlphaSaturate:
            if index == 3 {
                return 1
            }

            return min(source[3], 1 - dest[3])
    }

    return 0
}

// apply blends normalized source and destination using GL's additive equation.
func (b glBlendState) apply(source glVector, destination color.NRGBA) glVector {
    dest := glPixelVector(destination)

    var result glVector

    for i := range result {
        result[i] = glClamp(source[i] * glBlendFactor(b.source, i, source, dest) +
            dest[i] * glBlendFactor(b.destination, i, source, dest))
    }

    return result
}

// glBlendFunc validates the source/destination factor sets for GL 1.1.
func (m *Machine) glBlendFunc(p params) int {
    if m.glRecordScalar(p, (*Machine).glBlendFunc) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        source, dest := p[0], p[1]
        validSource := source == glZero || source == glOne || source >= glSrcAlpha && source <= glSrcAlphaSaturate
        validDest := dest == glZero || dest == glOne || dest >= glSrcColor && dest <= glOneMinusDstAlpha

        if !validSource || !validDest {
            g.setError(glInvalidEnum)
        } else {
            g.blend.source, g.blend.destination = source, dest
        }
    }

    return unusedParam
}

// glWriteInts validates the entire output array, then writes guest words.
func (m *Machine) glWriteInts(g *glContext, address int, values ...int) {
    if !m.guestBuffer(address, len(values) * dwordBytes, writeAccess) {
        g.setError(glInvalidValue)

        return
    }

    m.words(address, values...)
}

// glGetIntegerv exposes actual limits and selected state; unsupported enums
// produce GL_INVALID_ENUM without touching caller memory.
func (m *Machine) glGetIntegerv(p params) int {
    if g := m.glOutside(); g != nil {
        switch p[0] {
            case glViewportQuery:
                m.glWriteInts(g, p[1], g.viewport.Min.X, g.viewport.Min.Y, g.viewport.Dx(), g.viewport.Dy())

            case glMaxTextureSizeQuery:
                m.glWriteInts(g, p[1], glMaxTextureSize)

            case glMaxLightsQuery:
                m.glWriteInts(g, p[1], glLightCount)

            case glRedBitsQuery, glGreenBitsQuery, glBlueBitsQuery, glAlphaBitsQuery:
                m.glWriteInts(g, p[1], glColorBits)

            case glDepthBitsQuery:
                m.glWriteInts(g, p[1], glDepthBits)

            case glMatrixModeQuery:
                m.glWriteInts(g, p[1], g.matrixMode)

            case glTextureBinding2D:
                m.glWriteInts(g, p[1], g.texture.bound)

            case glUnpackAlignment:
                m.glWriteInts(g, p[1], g.texture.unpack)

            case glPackAlignment:
                m.glWriteInts(g, p[1], g.texture.pack)

            default:
                g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glGetString publishes stable guest pointers to actual implementation
// strings. The prototype deliberately reports a pre-compliance version,
// not the complete OpenGL 1.1 conformance level.
func (m *Machine) glGetString(p params) int {
    g := m.glOutside()

    if g == nil {
        return nullPointer
    }

    if existing := g.strings[p[0]]; existing != nullPointer {
        return existing
    }

    var value string

    switch p[0] {
        case glVendorString:
            value = "PM Anywhere"

        case glRendererString:
            value = "PM Anywhere software fixed-function prototype"

            if glMetalRequested() {
                value = "PM Anywhere Metal/CPU fixed-function prototype"
            }

        case glVersionString:
            value = "0.3 experimental OpenGL subset"

        case glExtensionsString:
            value = ""

        default:
            g.setError(glInvalidEnum)

            return nullPointer
    }

    pointer := m.allocatePMBlock(len(value) + 1)

    if pointer == nullPointer {
        g.setError(glOutOfMemory)

        return nullPointer
    }

    m.write(pointer, append([]byte(value), 0))

    if g.strings == nil {
        g.strings = make(map[int]int)
    }

    g.strings[p[0]] = pointer

    return pointer
}
