package pm

// Immediate-mode command widths in IBM GL.H. GLdouble is the only
// component that occupies more than one 32-bit OS/2 stack word.
const (
    glPairComponents   = 2
    glTripleComponents = 3
    glDoubleWords      = 2
)

// glImmediate describes one exported GL.H attribute signature. The target
// identifies the attribute independently of the enabled client arrays.
type glImmediate struct {
    target, components, kind int
}

// normalized reports whether integer components use the color and normal
// conversion rules rather than the numeric coordinate value.
func (a glImmediate) normalized() bool {
    return a.target == glColorArray || a.target == glNormalArray
}

// scalar decodes stack slots, ignoring padding above byte and short values.
// Omitted coordinates default to zero with W, Q and implicit alpha set to one.
func (a glImmediate) scalar(m *Machine, p params) int {
    var slot [dwordBytes]byte

    value := glVector{0, 0, 0, 1}

    for i := range a.components {
        if a.kind == glDoubleType {
            value[i] = glDouble(p, i * glDoubleWords)

            continue
        }

        le.PutUint32(slot[:], uint32(p[i]))

        value[i] = glArrayScalar(slot[:], a.kind, a.normalized())
    }

    return a.submit(m, value)
}

// vector reads exactly the packed components at the guest pointer. Record
// values immediately so display lists never retain the caller's memory.
func (a glImmediate) vector(m *Machine, p params) int {
    g := m.glCurrent()

    if g == nil {
        return unusedParam
    }

    address := p[0]
    size := a.components * glScalarBytes(a.kind)

    if !m.guestBuffer(address, size, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    format := glClientArray{components: a.components, kind: a.kind}
    value := glArrayDecoded(format, m.read(address, size), a.normalized())

    return a.submit(m, value)
}

// submit uses the same context, primitive and list rules as client arrays.
func (a glImmediate) submit(m *Machine, value glVector) int {
    switch a.target {
        case glVertexArray:
            return m.glVertex(value)

        case glColorArray:
            return m.glColor(value)

        case glNormalArray:
            return m.glSetNormal(value)

        case glTextureCoordArray:
            return m.glSetTexCoord(value)
    }

    return unusedParam
}
