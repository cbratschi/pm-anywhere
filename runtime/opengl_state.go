package pm

import (
    "image/color"
    "math"
)

// Fixed-function blend factors and the capability query names supported by
// the isolated IBM GL subset. No extension string is advertised.
const (
    glCurrentColor         = 0x0b00
    glCurrentNormal        = 0x0b02
    glCurrentTextureCoords = 0x0b03
    glBlend                = 0x0be2
    glZero                 = 0
    glOne                  = 1
    glSrcColor             = 0x0300
    glOneMinusSrcColor     = 0x0301
    glSrcAlpha             = 0x0302
    glOneMinusSrcAlpha     = 0x0303
    glDstAlpha             = 0x0304
    glOneMinusDstAlpha     = 0x0305
    glDstColor             = 0x0306
    glOneMinusDstColor     = 0x0307
    glSrcAlphaSaturate     = 0x0308
    glVendorString         = 0x1f00
    glRendererString       = 0x1f01
    glVersionString        = 0x1f02
    glExtensionsString     = 0x1f03
    glMaxTextureSizeQuery  = 0x0d33
    glViewportQuery        = 0x0ba2
    glMatrixModeQuery      = 0x0ba0
    glMaxLightsQuery       = 0x0d31
    glTextureBinding2D     = 0x8069
    glDepthBitsQuery       = 0x0d56
    glRedBitsQuery         = 0x0d52
    glGreenBitsQuery       = 0x0d53
    glBlueBitsQuery        = 0x0d54
    glAlphaBitsQuery       = 0x0d55
)

// IBM OpenGL 1.1 GL.H transformation state and stack capacity queries.
const (
    glModelviewStackDepth     = 0x0ba3
    glProjectionStackDepth    = 0x0ba4
    glTextureStackDepth       = 0x0ba5
    glModelviewMatrix         = 0x0ba6
    glProjectionMatrix        = 0x0ba7
    glTextureMatrix           = 0x0ba8
    glMaxModelviewStackDepth  = 0x0d36
    glMaxProjectionStackDepth = 0x0d38
    glMaxTextureStackDepth    = 0x0d39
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

    if b.source == glSrcAlpha && b.destination == glOneMinusSrcAlpha {
        const opacity = 3 // Fourth RGBA component, shared by all four blend equations.

        alpha := source[opacity]
        inverse := 1 - alpha

        for i := range result {
            result[i] = glClamp(source[i] * alpha + dest[i] * inverse)
        }

        return result
    }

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

// Query widths count scalar components, independent of guest element size.
// An unsupported name has no defined output span.
const (
    glUnknownQuery     = 0
    glScalarComponents = 1
)

// matrixValues returns a read-only view of all 16 column-major components
// on the named stack, independent of the active matrix mode.
func (g *glContext) matrixValues(name int) []float64 {
    switch name {
        case glModelviewMatrix:
            return g.model[len(g.model) - 1][:]

        case glProjectionMatrix:
            return g.projection[len(g.projection) - 1][:]

        case glTextureMatrix:
            return g.textureStack[len(g.textureStack) - 1][:]
    }

    return nil
}

// stateValues selects supported scalar and vector state in native precision.
// An empty result denotes an unsupported query. Vector counts determine the
// exact guest write span independently of the requested scalar type.
func (g *glContext) stateValues(name int) (glVector, int) {
    var value glVector

    switch name {
        case glViewportQuery:
            return glVector{
                float64(g.viewport.Min.X),
                float64(g.viewport.Min.Y),
                float64(g.viewport.Dx()),
                float64(g.viewport.Dy()),
            }, glVectorComponents

        case glMaxTextureSizeQuery:
            value[0] = glMaxTextureSize

        case glMaxLightsQuery:
            value[0] = glLightCount

        case glRedBitsQuery, glGreenBitsQuery, glBlueBitsQuery, glAlphaBitsQuery:
            value[0] = glColorBits

        case glDepthBitsQuery:
            value[0] = glDepthBits

        case glMatrixModeQuery:
            value[0] = float64(g.matrixMode)

        case glModelviewStackDepth:
            value[0] = float64(len(g.model))

        case glProjectionStackDepth:
            value[0] = float64(len(g.projection))

        case glTextureStackDepth:
            value[0] = float64(len(g.textureStack))

        case glMaxModelviewStackDepth:
            value[0] = glModelStack

        case glMaxProjectionStackDepth:
            value[0] = glProjectionStack

        case glMaxTextureStackDepth:
            value[0] = glTextureStack

        case glPerspectiveCorrectionHint, glPointSmoothHint, glLineSmoothHint,
            glPolygonSmoothHint, glFogHint:
            value[0] = float64(g.hints[name - glPerspectiveCorrectionHint])

        case glTextureBinding2D:
            value[0] = float64(g.texture.bound)

        case glUnpackAlignment:
            value[0] = float64(g.texture.unpack)

        case glPackAlignment:
            value[0] = float64(g.texture.pack)

        case glUnpackRowLength:
            value[0] = float64(g.texture.rowLength)

        case glUnpackSkipRows:
            value[0] = float64(g.texture.skipRows)

        case glUnpackSkipPixels:
            value[0] = float64(g.texture.skipPixels)

        case glFogMode:
            value[0] = float64(g.fog.mode)

        case glFogDensity:
            value[0] = g.fog.density

        case glFogStart:
            value[0] = g.fog.start

        case glFogEnd:
            value[0] = g.fog.end

        case glFogIndex:
            value[0] = g.fog.index

        case glCurrentColor:
            return g.currentColor, glVectorComponents

        case glCurrentNormal:
            return g.lighting.normal, glNormalComponents

        case glCurrentTextureCoords:
            return g.texture.coord, glVectorComponents

        case glFogColor:
            return g.fog.color, glVectorComponents

        default:
            enabled, known := g.capabilityEnabled(name)

            if !known {
                return value, glUnknownQuery
            }

            if enabled {
                value[0] = pmTrue
            }
    }

    return value, glScalarComponents
}

// glWriteQuery validates the full output span before converting a state
// vector or matrix to guest booleans, signed integers, floats or doubles.
func (m *Machine) glWriteQuery(g *glContext, address, kind int, values []float64) {
    width := glScalarBytes(kind)
    size := len(values) * width

    if !m.guestBuffer(address, size, writeAccess) {
        g.setError(glInvalidValue)

        return
    }

    data := make([]byte, size)

    for i, value := range values {
        at := data[i * width:]

        switch kind {
            case glUnsignedByte:
                if value != 0 {
                    at[0] = pmTrue
                }

            case glInt:
                rounded := min(math.MaxInt32, max(math.MinInt32, math.Round(value)))

                le.PutUint32(at, uint32(int32(rounded)))

            case glFloatType:
                bounded := min(math.MaxFloat32, max(-math.MaxFloat32, value))

                le.PutUint32(at, math.Float32bits(float32(bounded)))

            case glDoubleType:
                le.PutUint64(at, math.Float64bits(value))
        }
    }

    m.write(address, data)
}

// glGetState reads the active context immediately, even while compiling a
// list. Unknown names leave the guest destination untouched.
func (m *Machine) glGetState(p params, kind int) int {
    if g := m.glOutside(); g != nil {
        name, address := p[0], p[1]

        if matrix := g.matrixValues(name); matrix != nil {
            m.glWriteQuery(g, address, kind, matrix)

            return unusedParam
        }

        values, count := g.stateValues(name)

        if count == glUnknownQuery {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        if kind == glInt {
            switch name {
                case glFogColor, glCurrentColor, glCurrentNormal:
                    //table 4.7 reverses signed component normalization
                    for i, channel := range values {
                        values[i] = math.RoundToEven((math.MaxUint32 * channel - 1) / 2)
                    }

                case glTextureBinding2D:
                    //preserve the full GLuint object name in the guest word
                    values[0] = float64(int32(g.texture.bound))
            }
        }

        m.glWriteQuery(g, address, kind, values[:count])
    }

    return unusedParam
}

// glGetIntegerv returns GL state in signed 32-bit guest words.
func (m *Machine) glGetIntegerv(p params) int {
    return m.glGetState(p, glInt)
}

// glGetFloatv returns GL state in single-precision guest words.
func (m *Machine) glGetFloatv(p params) int {
    return m.glGetState(p, glFloatType)
}

// glGetDoublev returns GL state in double-precision guest values.
func (m *Machine) glGetDoublev(p params) int {
    return m.glGetState(p, glDoubleType)
}

// glGetBooleanv writes one GLboolean byte for each state component.
func (m *Machine) glGetBooleanv(p params) int {
    return m.glGetState(p, glUnsignedByte)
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
