package pm

import "math"

// IBM OpenGL 1.1 GL.H fog selectors and exponential modes. The third
// equation uses the same GL_LINEAR token as texture filtering.
const (
    glFog        = 0x0b60
    glFogIndex   = 0x0b61
    glFogDensity = 0x0b62
    glFogStart   = 0x0b63
    glFogEnd     = 0x0b64
    glFogMode    = 0x0b65
    glFogColor   = 0x0b66
    glExp        = 0x0800
    glExp2       = 0x0801
)

// glFogState stores one context's OpenGL 1.1 fog parameters. The color
// index remains queryable even though the supported visuals are RGBA.
type glFogState struct {
    enabled             bool
    mode                int
    density, start, end float64
    index               float64
    color               glVector
}

// newGLFogState initializes the disabled exponential fog in table 6.8.
func newGLFogState() glFogState {
    const (
        initialDensity = 1 // Inverse eye-space distance.
        initialEnd     = 1 // Eye-space endpoint for GL_LINEAR.
    )

    return glFogState{mode: glExp, density: initialDensity, end: initialEnd}
}

// fogValue captures decoded arguments by value. Validate the mode, density
// and scalar versus vector form when a display list actually executes.
func (g *glContext) fogValue(name int, value glVector, vector bool) {
    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glOutside(); current != nil {
            current.fogValue(name, value, vector)
        }
    }) {
        return
    }

    switch name {
        case glFogMode:
            mode := value[0]

            if mode != glExp && mode != glExp2 && mode != glLinear {
                g.setError(glInvalidEnum)

                return
            }

            g.fog.mode = int(mode)

        case glFogDensity:
            if !(value[0] >= 0) {
                g.setError(glInvalidValue)

                return
            }

            g.fog.density = value[0]

        case glFogStart:
            g.fog.start = value[0]

        case glFogEnd:
            g.fog.end = value[0]

        case glFogIndex:
            g.fog.index = value[0]

        case glFogColor:
            if !vector {
                g.setError(glInvalidEnum)

                return
            }

            for i, channel := range value {
                g.fog.color[i] = glClamp(channel)
            }

        default:
            g.setError(glInvalidEnum)
    }
}

// glFogf sets one fog parameter supplied as a GLfloat.
func (m *Machine) glFogf(p params) int {
    if g := m.glOutside(); g != nil {
        g.fogValue(p[0], glVector{glFloat(p[1])}, false)
    }

    return unusedParam
}

// glFogi sets one fog parameter supplied as a signed guest GLint.
func (m *Machine) glFogi(p params) int {
    if g := m.glOutside(); g != nil {
        g.fogValue(p[0], glVector{float64(int32(p[1]))}, false)
    }

    return unusedParam
}

// glFogVector reads exactly one parameter or four color components. An
// unknown selector has no defined input width and must not read guest data.
func (m *Machine) glFogVector(p params, kind int) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    name, address := p[0], p[1]
    count := glScalarComponents

    if name == glFogColor {
        count = glVectorComponents
    } else if name < glFogIndex || name > glFogMode {
        g.fogValue(name, glVector{}, true)

        return unusedParam
    }

    size := count * glScalarBytes(kind)

    if !m.guestBuffer(address, size, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    input := glClientArray{components: count, kind: kind}
    value := glArrayDecoded(input, m.read(address, size), false)

    //table 2.6 maps the full signed GLint range onto [-1, 1] before clamping
    if kind == glInt && name == glFogColor {
        for i, channel := range value {
            value[i] = (2 * channel + 1) / math.MaxUint32
        }
    }

    g.fogValue(name, value, true)

    return unusedParam
}

// glFogfv reads a GLfloat parameter or RGBA color.
func (m *Machine) glFogfv(p params) int {
    return m.glFogVector(p, glFloatType)
}

// glFogiv reads a GLint parameter or signed, normalized RGBA color.
func (m *Machine) glFogiv(p params) int {
    return m.glFogVector(p, glInt)
}

// glFogDepth carries homogeneous eye-space depth across clip planes.
// At rasterization both terms have been divided by the same clip w.
// Their interpolated ratio recovers Cartesian eye z, even under perspective.
type glFogDepth struct {
    z, w float64
}

// apply blends the post-texture RGB channels while preserving fragment
// alpha. OpenGL 1.1 section 3.9 permits absolute eye z for the distance.
func (s *glFogState) apply(ink glVector, depth glFogDepth) glVector {
    const rgbChannels = 3 // The alpha component is excluded from fog.

    distance := math.Abs(depth.z / depth.w)

    var factor float64

    switch s.mode {
        case glExp:
            factor = math.Exp(-s.density * distance)

        case glExp2:
            scaled := s.density * distance
            factor = math.Exp(-scaled * scaled)

        case glLinear:
            factor = (s.end - distance) / (s.end - s.start)
    }

    factor = glClamp(factor)

    for i := range rgbChannels {
        ink[i] = factor * ink[i] + (1 - factor) * s.color[i]
    }

    return ink
}
