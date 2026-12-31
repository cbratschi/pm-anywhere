package pm

import "math"

// OpenGL 1.1 section 2.10.2 specifies at least 32 model-view entries
// and at least two projection and texture entries, including the base.
const (
    glModelview       = 0x1700
    glProjection      = 0x1701
    glTexture         = 0x1702
    glModelStack      = 32
    glProjectionStack = 2
    glTextureStack    = 2
    glMatrixOrder     = 4
    glMatrixElements  = glMatrixOrder * glMatrixOrder
)

// glVector holds homogeneous coordinates or normalized RGBA components.
// glMatrix is stored in GL's column-major order, independent of host endian.
type glVector [glMatrixOrder]float64
type glMatrix [glMatrixElements]float64

// glIdentity returns the identity transform for a newly selected stack.
func glIdentity() glMatrix {
    var out glMatrix

    for i := range glMatrixOrder {
        out[i * glMatrixOrder + i] = 1
    }

    return out
}

// multiply post-multiplies a GL transform, as specified by glMultMatrix.
func (a glMatrix) multiply(b glMatrix) glMatrix {
    var out glMatrix

    for column := range glMatrixOrder {
        for row := range glMatrixOrder {
            for k := range glMatrixOrder {
                out[column * glMatrixOrder + row] +=
                    a[k * glMatrixOrder + row] * b[column * glMatrixOrder + k]
            }
        }
    }

    return out
}

// vector applies a homogeneous column-vector transform.
func (a glMatrix) vector(b glVector) glVector {
    // The four fixed column contributions retain the reference order and
    // avoid inner-loop indexing for the most frequent vertex operation.
    return glVector{
        a[0] * b[0] + a[4] * b[1] + a[8] * b[2] + a[12] * b[3],
        a[1] * b[0] + a[5] * b[1] + a[9] * b[2] + a[13] * b[3],
        a[2] * b[0] + a[6] * b[1] + a[10] * b[2] + a[14] * b[3],
        a[3] * b[0] + a[7] * b[1] + a[11] * b[2] + a[15] * b[3],
    }
}

// glStack returns the selected fixed-function stack and its depth limit.
func (g *glContext) glStack() (*[]glMatrix, int) {
    switch g.matrixMode {
        case glProjection:
            return &g.projection, glProjectionStack

        case glTexture:
            return &g.textureStack, glTextureStack

        default:
            return &g.model, glModelStack
    }
}

// glMatrixMode selects the model-view, projection or texture stack.
func (m *Machine) glMatrixMode(p params) int {
    if m.glRecordScalar(p, (*Machine).glMatrixMode) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        switch p[0] {
            case glModelview, glProjection, glTexture:
                g.matrixMode = p[0]

            default:
                g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glLoadIdentity replaces only the currently selected top matrix.
func (m *Machine) glLoadIdentity(p params) int {
    if m.glRecordScalar(p, (*Machine).glLoadIdentity) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        stack, _ := g.glStack()
        (*stack)[len(*stack) - 1] = glIdentity()
    }

    return unusedParam
}

// glPushMatrix duplicates the top transform while respecting GL stack limits.
func (m *Machine) glPushMatrix(p params) int {
    if m.glRecordScalar(p, (*Machine).glPushMatrix) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        stack, limit := g.glStack()

        if len(*stack) >= limit {
            g.setError(glStackOverflow)
        } else {
            *stack = append(*stack, (*stack)[len(*stack) - 1])
        }
    }

    return unusedParam
}

// glPopMatrix discards a transform without removing the base matrix.
func (m *Machine) glPopMatrix(p params) int {
    if m.glRecordScalar(p, (*Machine).glPopMatrix) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        stack, _ := g.glStack()

        if len(*stack) == 1 {
            g.setError(glStackUnderflow)
        } else {
            *stack = (*stack)[:len(*stack) - 1]
        }
    }

    return unusedParam
}

// glUpdateMatrix applies or replaces the top matrix in the selected stack.
func (g *glContext) glUpdateMatrix(matrix glMatrix, replace bool) {
    stack, _ := g.glStack()
    last := len(*stack) - 1

    if replace {
        (*stack)[last] = matrix
    } else {
        (*stack)[last] = (*stack)[last].multiply(matrix)
    }
}

// glReadMatrix reads a bounded guest array of float or double values rather
// than casting a guest pointer to a host address.
func (m *Machine) glReadMatrix(address int, wide, replace bool) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    stride := dwordBytes

    if wide {
        stride *= 2
    }

    if !m.guestBuffer(address, glMatrixElements * stride, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    data := m.read(address, glMatrixElements * stride)

    var matrix glMatrix

    for i := range matrix {
        if wide {
            matrix[i] = math.Float64frombits(le.Uint64(data[i * stride:]))
        } else {
            matrix[i] = float64(math.Float32frombits(le.Uint32(data[i * stride:])))
        }
    }

    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glOutside(); current != nil {
            current.glUpdateMatrix(matrix, replace)
        }
    }) {
        return unusedParam
    }

    g.glUpdateMatrix(matrix, replace)

    return unusedParam
}

// glLoadMatrixf replaces the top matrix from a guest GLfloat array.
func (m *Machine) glLoadMatrixf(p params) int {
    return m.glReadMatrix(p[0], false, true)
}

// glLoadMatrixd replaces the top matrix from a guest GLdouble array.
func (m *Machine) glLoadMatrixd(p params) int {
    return m.glReadMatrix(p[0], true, true)
}

// glMultMatrixf post-multiplies the current matrix by guest floats.
func (m *Machine) glMultMatrixf(p params) int {
    return m.glReadMatrix(p[0], false, false)
}

// glMultMatrixd post-multiplies the current matrix by guest doubles.
func (m *Machine) glMultMatrixd(p params) int {
    return m.glReadMatrix(p[0], true, false)
}

// glTranslateMatrix creates a standard homogeneous translation.
func glTranslateMatrix(x, y, z float64) glMatrix {
    out := glIdentity()
    out[12], out[13], out[14] = x, y, z // Translation column in GL order.

    return out
}

// glScaleMatrix creates a diagonal anisotropic scale.
func glScaleMatrix(x, y, z float64) glMatrix {
    out := glIdentity()
    out[0], out[5], out[10] = x, y, z // Diagonal x, y and z entries.

    return out
}

// glApplyMatrix post-multiplies a constructed transform outside glBegin.
func (m *Machine) glApplyMatrix(matrix glMatrix) int {
    if g := m.glOutside(); g != nil {
        g.glUpdateMatrix(matrix, false)
    }

    return unusedParam
}

// glTranslatef decodes the three GLfloat components.
func (m *Machine) glTranslatef(p params) int {
    if m.glRecordScalar(p, (*Machine).glTranslatef) {
        return unusedParam
    }

    return m.glApplyMatrix(glTranslateMatrix(glFloat(p[0]), glFloat(p[1]), glFloat(p[2])))
}

// glTranslated decodes three GLdouble components.
func (m *Machine) glTranslated(p params) int {
    if m.glRecordScalar(p, (*Machine).glTranslated) {
        return unusedParam
    }

    return m.glApplyMatrix(glTranslateMatrix(glDouble(p, 0), glDouble(p, 2), glDouble(p, 4)))
}

// glScalef decodes three GLfloat scale factors.
func (m *Machine) glScalef(p params) int {
    if m.glRecordScalar(p, (*Machine).glScalef) {
        return unusedParam
    }

    return m.glApplyMatrix(glScaleMatrix(glFloat(p[0]), glFloat(p[1]), glFloat(p[2])))
}

// glScaled decodes three GLdouble scale factors.
func (m *Machine) glScaled(p params) int {
    if m.glRecordScalar(p, (*Machine).glScaled) {
        return unusedParam
    }

    return m.glApplyMatrix(glScaleMatrix(glDouble(p, 0), glDouble(p, 2), glDouble(p, 4)))
}

// glRotateMatrix constructs the right-handed axis-angle rotation in degrees.
func glRotateMatrix(angle, x, y, z float64) glMatrix {
    const degreesPerHalfTurn = 180

    length := math.Sqrt(x * x + y * y + z * z)

    if length == 0 || math.IsInf(length, 0) || math.IsNaN(length) {
        return glIdentity()
    }

    x, y, z = x / length, y / length, z / length
    s, c := math.Sincos(angle * math.Pi / degreesPerHalfTurn)
    t := 1 - c

    return glMatrix{
        t * x * x + c, t * x * y + s * z, t * x * z - s * y, 0,
        t * x * y - s * z, t * y * y + c, t * y * z + s * x, 0,
        t * x * z + s * y, t * y * z - s * x, t * z * z + c, 0,
        0, 0, 0, 1,
    }
}

// glRotatef decodes an angle and axis from four guest floats.
func (m *Machine) glRotatef(p params) int {
    if m.glRecordScalar(p, (*Machine).glRotatef) {
        return unusedParam
    }

    return m.glApplyMatrix(glRotateMatrix(glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), glFloat(p[3])))
}

// glRotated decodes an angle and axis from four guest doubles.
func (m *Machine) glRotated(p params) int {
    if m.glRecordScalar(p, (*Machine).glRotated) {
        return unusedParam
    }

    return m.glApplyMatrix(glRotateMatrix(glDouble(p, 0), glDouble(p, 2), glDouble(p, 4), glDouble(p, 6)))
}

// glOrthographic constructs a parallel projection, rejecting zero extents.
func glOrthographic(left, right, bottom, top, near, far float64) (glMatrix, bool) {
    width, height, depth := right - left, top - bottom, far - near

    if width == 0 || height == 0 || depth == 0 {
        return glMatrix{}, false
    }

    return glMatrix{
        2 / width, 0, 0, 0,
        0, 2 / height, 0, 0,
        0, 0, -2 / depth, 0,
        -(right + left) / width, -(top + bottom) / height, -(far + near) / depth, 1,
    }, true
}

// glPerspectiveMatrix constructs a perspective frustum with positive near
// and far distances, as specified for glFrustum.
func glPerspectiveMatrix(left, right, bottom, top, near, far float64) (glMatrix, bool) {
    width, height, depth := right - left, top - bottom, far - near

    if width == 0 || height == 0 || depth == 0 || near <= 0 || far <= 0 {
        return glMatrix{}, false
    }

    return glMatrix{
        2 * near / width, 0, 0, 0,
        0, 2 * near / height, 0, 0,
        (right + left) / width, (top + bottom) / height, -(far + near) / depth, -1,
        0, 0, -2 * far * near / depth, 0,
    }, true
}

// glProjectionResult applies a projection or records GL_INVALID_VALUE.
func (m *Machine) glProjectionResult(matrix glMatrix, valid bool) int {
    if g := m.glOutside(); g != nil {
        if valid {
            g.glUpdateMatrix(matrix, false)
        } else {
            g.setError(glInvalidValue)
        }
    }

    return unusedParam
}

// glOrtho decodes six double bounds from the guest stack.
func (m *Machine) glOrtho(p params) int {
    if m.glRecordScalar(p, (*Machine).glOrtho) {
        return unusedParam
    }

    return m.glProjectionResult(glOrthographic(glDouble(p, 0), glDouble(p, 2),
        glDouble(p, 4), glDouble(p, 6), glDouble(p, 8), glDouble(p, 10)))
}

// glFrustum decodes the six double bounds of a perspective volume.
func (m *Machine) glFrustum(p params) int {
    if m.glRecordScalar(p, (*Machine).glFrustum) {
        return unusedParam
    }

    return m.glProjectionResult(glPerspectiveMatrix(glDouble(p, 0), glDouble(p, 2),
        glDouble(p, 4), glDouble(p, 6), glDouble(p, 8), glDouble(p, 10)))
}

// gluOrtho2D applies the GLU two-dimensional orthographic projection.
func (m *Machine) gluOrtho2D(p params) int {
    if m.glRecordScalar(p, (*Machine).gluOrtho2D) {
        return unusedParam
    }

    return m.glProjectionResult(glOrthographic(glDouble(p, 0), glDouble(p, 2),
        glDouble(p, 4), glDouble(p, 6), -1, 1))
}

// gluPerspective constructs a symmetric frustum from vertical field of view
// in degrees and the aspect ratio using the guest double calling convention.
// The cotangent of the half-angle repeats after a full turn. Reducing the
// angle before converting units keeps equivalent frusta identical.
func (m *Machine) gluPerspective(p params) int {
    if m.glRecordScalar(p, (*Machine).gluPerspective) {
        return unusedParam
    }

    const degreesPerTurn = 360 // A full turn yields one period of the half-angle tangent.

    angle, aspect, near, far := glDouble(p, 0), glDouble(p, 2), glDouble(p, 4), glDouble(p, 6)
    angle = math.Remainder(angle, degreesPerTurn)

    if angle == 0 || math.IsNaN(angle) || aspect <= 0 || math.IsNaN(aspect) || math.IsInf(aspect, 0) {
        return m.glProjectionResult(glMatrix{}, false)
    }

    top := near * math.Tan(angle * math.Pi / degreesPerTurn)
    right := top * aspect

    return m.glProjectionResult(glPerspectiveMatrix(-right, right, -top, top, near, far))
}

// glUnit normalizes a direction without altering its homogeneous w coordinate.
func glUnit(v glVector) glVector {
    length := math.Sqrt(v[0] * v[0] + v[1] * v[1] + v[2] * v[2])

    if length == 0 || math.IsNaN(length) || math.IsInf(length, 0) {
        return glVector{}
    }

    return glVector{v[0] / length, v[1] / length, v[2] / length, 0}
}

// glCross returns the right-handed cross product of two spatial vectors.
func glCross(a, b glVector) glVector {
    return glVector{a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0], 0}
}

// gluLookAt consumes nine GLdouble parameters. Fetch the complete up
// vector after the eye and center, even if a flat import snapshot contains
// part of its first coordinate.
func (m *Machine) gluLookAt(p params) int {
    const (
        upWords          = glTripleComponents * glDoubleWords // GLdouble coordinates in x86 stack words.
        precedingVectors = 2                                  // Eye and center precede up.
        returnSlot       = 1                                  // Flat return address on the guest stack.
    )

    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    address := m.reg(sp) + (returnSlot + precedingVectors * upWords) * dwordBytes

    if !m.guestBuffer(address, upWords * dwordBytes, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    data := m.read(address, upWords * dwordBytes)
    eye := glVector{glDouble(p, 0), glDouble(p, 2), glDouble(p, 4), 1}
    center := glVector{glDouble(p, 6), glDouble(p, 8), glDouble(p, 10), 1}
    up := glUnit(glVector{
        math.Float64frombits(le.Uint64(data)),
        math.Float64frombits(le.Uint64(data[2 * dwordBytes:])),
        math.Float64frombits(le.Uint64(data[4 * dwordBytes:])), 0,
    })
    f := glUnit(glVector{center[0] - eye[0], center[1] - eye[1], center[2] - eye[2], 0})
    side := glUnit(glCross(f, up))

    if side == (glVector{}) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    u := glCross(side, f)
    matrix := glMatrix{
        side[0], u[0], -f[0], 0,
        side[1], u[1], -f[1], 0,
        side[2], u[2], -f[2], 0,
        0, 0, 0, 1,
    }

    matrix = matrix.multiply(glTranslateMatrix(-eye[0], -eye[1], -eye[2]))

    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glOutside(); current != nil {
            current.glUpdateMatrix(matrix, false)
        }
    }) {
        return unusedParam
    }

    g.glUpdateMatrix(matrix, false)

    return unusedParam
}
