package pm

import "math"

// OS/2 OpenGL 1.1 GL.H tokens. The S, T, R, Q coordinate and enable
// families use the same order but occupy separate GLenum ranges.
const (
    glS              = 0x2000
    glT              = 0x2001
    glR              = 0x2002
    glQ              = 0x2003
    glTextureGenS    = 0x0c60
    glTextureGenT    = 0x0c61
    glTextureGenR    = 0x0c62
    glTextureGenQ    = 0x0c63
    glTextureGenMode = 0x2500
    glObjectPlane    = 0x2501
    glEyePlane       = 0x2502
    glEyeLinear      = 0x2400
    glObjectLinear   = 0x2401
    glSphereMap      = 0x2402
    noTexgen         = 0 // All coordinates come from the current texture coordinate.
    genBit           = 1 // One enable bit per coordinate, starting with S.
)

// glTexgenState stores the independent coordinate generators of one context.
// A later texture bind leaves the mode, planes and enables in place.
type glTexgenState struct {
    enabled     int
    mode        [glVectorComponents]int
    object, eye [glVectorComponents]glVector
}

// newGLTexgenState starts with eye-linear mode and the unit X and Y
// planes for S and T. Both planes for R and Q start at zero.
func newGLTexgenState() glTexgenState {
    var state glTexgenState

    for i := range state.mode {
        state.mode[i] = glEyeLinear
    }

    state.object[glS - glS] = glVector{1, 0, 0, 0}
    state.object[glT - glS] = glVector{0, 1, 0, 0}
    state.eye = state.object

    return state
}

// enable changes the indicated GL_TEXTURE_GEN capability.
func (s *glTexgenState) enable(capability int, on bool) {
    bit := genBit << (capability - glTextureGenS)

    if on {
        s.enabled |= bit
    } else {
        s.enabled &^= bit
    }
}

// active reports whether the indexed S, T, R or Q generator is enabled.
func (s *glTexgenState) active(index int) bool {
    return s.enabled & (genBit << index) != noTexgen
}

// glEyeCoefficients solves Mᵀ x = plane at specification time. A row of
// the augmented system starts with one column of the model-view matrix.
// Singular transforms have undefined results in GL 1.1 section 2.10.4.
// Keep the last valid plane if no finite solution is available.
func glEyeCoefficients(model glMatrix, plane glVector) (glVector, bool) {
    const rhs = glMatrixOrder // Column following the coefficients of the four unknowns.

    var rows [glMatrixOrder][glMatrixOrder + 1]float64

    for i := range rows {
        copy(rows[i][:rhs], model[i * glMatrixOrder:])

        rows[i][rhs] = plane[i]
    }

    for i := range rows {
        pivot := i

        for j := i + 1; j < len(rows); j++ {
            if math.Abs(rows[j][i]) > math.Abs(rows[pivot][i]) {
                pivot = j
            }
        }

        rows[i], rows[pivot] = rows[pivot], rows[i]
        scale := rows[i][i]

        if scale == 0 || math.IsInf(scale, 0) || math.IsNaN(scale) {
            return glVector{}, false
        }

        for k := i; k <= rhs; k++ {
            rows[i][k] /= scale
        }

        for j := range rows {
            if i == j {
                continue
            }

            factor := rows[j][i]

            for k := i; k <= rhs; k++ {
                rows[j][k] -= factor * rows[i][k]
            }
        }
    }

    var out glVector

    for i := range out {
        out[i] = rows[i][rhs]

        if math.IsNaN(out[i]) || math.IsInf(out[i], 0) {
            return glVector{}, false
        }
    }

    return out, true
}

// texgenValue retains raw coefficients in display lists. The model-view
// effective when the list executes determines the stored eye plane.
func (g *glContext) texgenValue(index, name int, value glVector) {
    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glOutside(); current != nil {
            current.texgenValue(index, name, value)
        }
    }) {
        return
    }

    switch name {
        case glTextureGenMode:
            g.texgen.mode[index] = int(value[0])

        case glObjectPlane:
            g.texgen.object[index] = value

        case glEyePlane:
            if plane, ok := glEyeCoefficients(g.model[len(g.model) - 1], value); ok {
                g.texgen.eye[index] = plane
            }
    }
}

// glTexgenCount returns the exact guest scalar count or zero for an
// invalid coordinate or parameter. Only the mode has a scalar overload.
func glTexgenCount(coord, name int) int {
    if coord < glS || coord > glQ {
        return 0
    }

    switch name {
        case glTextureGenMode:
            return 1

        case glObjectPlane, glEyePlane:
            return glVectorComponents
    }

    return 0
}

// texgenMode sets one generator. Sphere mapping is defined only for S and T.
func (g *glContext) texgenMode(coord, name int, mode float64) {
    if coord < glS || coord > glQ || name != glTextureGenMode ||
        mode != glObjectLinear && mode != glEyeLinear && !(mode == glSphereMap && coord <= glT) {
        g.setError(glInvalidEnum)

        return
    }

    g.texgenValue(coord - glS, name, glVector{mode})
}

// glTexgenScalar decodes the common scalar mode call outside glBegin.
func (m *Machine) glTexgenScalar(p params, value float64) int {
    if g := m.glOutside(); g != nil {
        g.texgenMode(p[0], p[1], value)
    }

    return unusedParam
}

// glTexGend takes the mode as two stack words containing a GLdouble.
func (m *Machine) glTexGend(p params) int {
    return m.glTexgenScalar(p, glDouble(p, 2))
}

// glTexGenf takes the mode as a GLfloat.
func (m *Machine) glTexGenf(p params) int {
    return m.glTexgenScalar(p, glFloat(p[2]))
}

// glTexGeni takes the mode as a GLint.
func (m *Machine) glTexGeni(p params) int {
    return m.glTexgenScalar(p, float64(int32(p[2])))
}

// glTexgenVector captures a single mode or all four plane coefficients
// from guest memory. Integer plane coefficients are signed, unscaled values.
func (m *Machine) glTexgenVector(p params, kind int) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    coord, name, address := p[0], p[1], p[2]
    count := glTexgenCount(coord, name)
    size := count * glScalarBytes(kind)

    if count == 0 {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    if !m.guestBuffer(address, size, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    input := glClientArray{components: count, kind: kind}
    value := glArrayDecoded(input, m.read(address, size), false)

    if name == glTextureGenMode {
        g.texgenMode(coord, name, value[0])
    } else {
        g.texgenValue(coord - glS, name, value)
    }

    return unusedParam
}

// glTexGendv reads a GLdouble mode or plane.
func (m *Machine) glTexGendv(p params) int {
    return m.glTexgenVector(p, glDoubleType)
}

// glTexGenfv reads a GLfloat mode or plane.
func (m *Machine) glTexGenfv(p params) int {
    return m.glTexgenVector(p, glFloatType)
}

// glTexGeniv reads a GLint mode or plane.
func (m *Machine) glTexGeniv(p params) int {
    return m.glTexgenVector(p, glInt)
}

// glGetTexgen returns the current mode or stored coefficients. Validate
// the entire output before touching guest memory, including the fourth term.
func (m *Machine) glGetTexgen(p params, kind int) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    coord, name, address := p[0], p[1], p[2]
    count := glTexgenCount(coord, name)

    if count == 0 {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    index := coord - glS
    value := glVector{float64(g.texgen.mode[index])}

    switch name {
        case glObjectPlane:
            value = g.texgen.object[index]

        case glEyePlane:
            value = g.texgen.eye[index]
    }

    m.glWriteQuery(g, address, kind, value[:count])

    return unusedParam
}

// glGetTexGendv returns a generator parameter in GLdouble storage.
func (m *Machine) glGetTexGendv(p params) int {
    return m.glGetTexgen(p, glDoubleType)
}

// glGetTexGenfv returns a generator parameter in GLfloat storage.
func (m *Machine) glGetTexGenfv(p params) int {
    return m.glGetTexgen(p, glFloatType)
}

// glGetTexGeniv returns a generator parameter in GLint storage.
func (m *Machine) glGetTexGeniv(p params) int {
    return m.glGetTexgen(p, glInt)
}

// sphereCoords reflects the eye-space direction at the transformed normal.
// Choose the center for the singular point of the sphere projection.
func (g *glContext) sphereCoords(eye glVector, model glMatrix) glVector {
    const center = 0.5 // Origin of the normalized sphere image.

    normal := glNormalTransform(model, g.lighting.normal)

    if g.lighting.normalize {
        normal = glUnit(normal)
    }

    u := glUnit(eye)
    twice := 2 * glDot(u, normal)
    rx, ry, rz := u[0] - twice * normal[0], u[1] - twice * normal[1], u[2] - twice * normal[2]
    length := 2 * math.Sqrt(rx * rx + ry * ry + (rz + 1) * (rz + 1))

    if length == 0 || math.IsInf(length, 0) || math.IsNaN(length) {
        return glVector{center, center}
    }

    return glVector{rx / length + center, ry / length + center}
}

// generatedCoords replaces enabled components at vertex submission. It
// leaves the current coordinate intact for later vertices with TexGen off.
func (g *glContext) generatedCoords(object, eye glVector, model glMatrix) glVector {
    coord := g.texture.coord

    var sphere glVector

    projected := false

    for i, mode := range g.texgen.mode {
        if !g.texgen.active(i) {
            continue
        }

        switch mode {
            case glObjectLinear:
                plane := g.texgen.object[i]
                coord[i] = glDot(plane, object) + plane[3] * object[3]

            case glEyeLinear:
                plane := g.texgen.eye[i]
                coord[i] = glDot(plane, eye) + plane[3] * eye[3]

            case glSphereMap:
                if !projected {
                    sphere = g.sphereCoords(eye, model)
                    projected = true
                }

                coord[i] = sphere[i]
        }
    }

    return coord
}
