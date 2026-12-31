package pm

import "math"

// Client-array kinds and scalar GL types from IBM OpenGL 1.1.
const (
    glVertexArray       = 0x8074
    glNormalArray       = 0x8075
    glColorArray        = 0x8076
    glTextureCoordArray = 0x8078
    glByte              = 0x1400
    glShort             = 0x1402
    glUnsignedShort     = 0x1403
    glInt               = 0x1404
    glUnsignedInt       = 0x1405
    glFloatType         = 0x1406
    glDoubleType        = 0x140a
)

// glClientArray records a guest pointer and format. Guest bytes are fetched
// only at array execution, so changing the data affects ordinary draws.
type glClientArray struct {
    enabled                           bool
    components, kind, stride, address int
}

// glClientArrays is private context state for vertex, normal, color and
// texture coordinates. List compilation captures decoded values.
type glClientArrays struct {
    vertex, normal, color, texture glClientArray
}

// glArray selects the addressed client state or returns nil for unknown token.
func (a *glClientArrays) glArray(kind int) *glClientArray {
    switch kind {
        case glVertexArray:
            return &a.vertex

        case glNormalArray:
            return &a.normal

        case glColorArray:
            return &a.color

        case glTextureCoordArray:
            return &a.texture
    }

    return nil
}

// glScalarBytes returns the exact guest size of the supported element types.
func glScalarBytes(kind int) int {
    switch kind {
        case glByte, glUnsignedByte:
            return 1

        case glShort, glUnsignedShort:
            return 2

        case glInt, glUnsignedInt, glFloatType:
            return 4

        case glDoubleType:
            return 8
    }

    return 0
}

// glClientEnable changes a client-state enable independently of server state.
func (m *Machine) glClientEnable(p params, enabled bool) int {
    if g := m.glOutside(); g != nil {
        target := g.arrays.glArray(p[0])

        if target == nil {
            g.setError(glInvalidEnum)
        } else {
            target.enabled = enabled
        }
    }

    return unusedParam
}

// glEnableClientState enables an array for subsequent vertex submission.
func (m *Machine) glEnableClientState(p params) int {
    return m.glClientEnable(p, true)
}

// glDisableClientState disables an array without forgetting its format.
func (m *Machine) glDisableClientState(p params) int {
    return m.glClientEnable(p, false)
}

// glArrayPointer validates the shape without dereferencing the guest pointer.
func (m *Machine) glArrayPointer(kind, components, scalar, stride, address int) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    target := g.arrays.glArray(kind)
    width := glScalarBytes(scalar)

    if target == nil || width == 0 {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    switch kind {
        case glVertexArray, glTextureCoordArray:
            if scalar != glShort && scalar != glInt && scalar != glFloatType && scalar != glDoubleType {
                g.setError(glInvalidEnum)

                return unusedParam
            }

        case glNormalArray:
            if scalar != glByte && scalar != glShort && scalar != glInt && scalar != glFloatType && scalar != glDoubleType {
                g.setError(glInvalidEnum)

                return unusedParam
            }
    }

    if components < 1 || components > 4 || stride < 0 ||
        kind == glVertexArray && components < 2 ||
        kind == glColorArray && components < 3 ||
        kind == glNormalArray && components != 3 {
        g.setError(glInvalidValue)

        return unusedParam
    }

    if stride == 0 {
        stride = components * width
    }

    *target = glClientArray{enabled: target.enabled, components: components, kind: scalar, stride: stride, address: address}

    return unusedParam
}

// glVertexPointer sets the vertex array's size, scalar type, stride and pointer.
func (m *Machine) glVertexPointer(p params) int {
    return m.glArrayPointer(glVertexArray, p[0], p[1], int(int32(p[2])), p[3])
}

// glNormalPointer sets the fixed three-component normal array.
func (m *Machine) glNormalPointer(p params) int {
    return m.glArrayPointer(glNormalArray, glNormalComponents, p[0], int(int32(p[1])), p[2])
}

// glColorPointer sets the client RGB or RGBA array.
func (m *Machine) glColorPointer(p params) int {
    return m.glArrayPointer(glColorArray, p[0], p[1], int(int32(p[2])), p[3])
}

// glTexCoordPointer sets the client texture-coordinate array.
func (m *Machine) glTexCoordPointer(p params) int {
    return m.glArrayPointer(glTextureCoordArray, p[0], p[1], int(int32(p[2])), p[3])
}

// glArrayScalar decodes one guest scalar and normalizes integer color/normal
// values according to OpenGL 1.1 table 2.6. Signed zero lies just above
// the midpoint of the asymmetric integer range.
func glArrayScalar(data []byte, kind int, normalized bool) float64 {
    value, denominator := 0.0, 1.0

    switch kind {
        case glByte:
            value, denominator = float64(int8(data[0])), math.MaxUint8

        case glUnsignedByte:
            value, denominator = float64(data[0]), math.MaxUint8

        case glShort:
            value, denominator = float64(int16(le.Uint16(data))), math.MaxUint16

        case glUnsignedShort:
            value, denominator = float64(le.Uint16(data)), math.MaxUint16

        case glInt:
            value, denominator = float64(int32(le.Uint32(data))), math.MaxUint32

        case glUnsignedInt:
            value, denominator = float64(le.Uint32(data)), math.MaxUint32

        case glFloatType:
            return float64(math.Float32frombits(le.Uint32(data)))

        case glDoubleType:
            return math.Float64frombits(le.Uint64(data))
    }

    if !normalized {
        return value
    }

    switch kind {
        case glByte, glShort, glInt:
            value = 2 * value + 1
    }

    return value / denominator
}

// glArrayRange validates a client's scalar layout using a 64-bit range.
func (m *Machine) glArrayRange(g *glContext, a glClientArray, index int) (int, int, bool) {
    width := glScalarBytes(a.kind)
    address := int64(a.address) + int64(index) * int64(a.stride)
    size := a.components * width

    if index < 0 || a.address == nullPointer || a.stride <= 0 || size <= 0 ||
        address <= 0 || address >= virtualAddressLimit || int64(size) > virtualAddressLimit - address {
        g.setError(glInvalidValue)

        return 0, 0, false
    }

    return int(address), size, true
}

// glArrayDecoded returns a four-component vector from exact copied guest
// bytes. Both normal dispatch and the native capture use the same decoder.
func glArrayDecoded(a glClientArray, data []byte, normalized bool) glVector {
    width := glScalarBytes(a.kind)
    v := glVector{0, 0, 0, 1}

    for i := range a.components {
        v[i] = glArrayScalar(data[i * width:], a.kind, normalized)
    }

    return v
}

// glArrayVector reads one array element after complete bounded guest-memory
// validation. An optional native snapshot was read at the guest interrupt,
// before further guest instructions could alter it.
func (m *Machine) glArrayVector(g *glContext, a glClientArray, index int, normalized bool, snapshot *glFastCall, ordinal int) (glVector, bool) {
    address, size, ok := m.glArrayRange(g, a, index)

    if !ok {
        return glVector{}, false
    }

    var data []byte

    if snapshot == nil {
        if !m.guestBuffer(address, size, readAccess) {
            g.setError(glInvalidValue)

            return glVector{}, false
        }

        data = m.read(address, size)
    } else {
        //The hook copied the entire mapped range at the API boundary.
        //OS/2 protection flags cannot change between captured void GL calls.
        if snapshot.readMask & (1 << ordinal) == 0 || size > len(snapshot.arrays[ordinal]) ||
            !m.glFastReadAllowed(address, size, ordinal) {
            g.setError(glInvalidValue)

            return glVector{}, false
        }

        data = snapshot.arrays[ordinal][:size]
    }

    return glArrayDecoded(a, data, normalized), true
}

// glFastReadAllowed checks all OS/2 flag spans without a second Unicorn
// read: the native capture already proved actual CPU backing.
func (m *Machine) glFastReadAllowed(address, size, ordinal int) bool {
    end := address + size

    for address < end {
        span := m.glFast.spans[ordinal]

        if address < span.start || address >= span.end {
            //Read the complete allocation/protection span once per array per
            //batch rather than resurveying every allocation for each index.
            span = m.memorySpan(address, virtualAddressLimit - address)
            m.glFast.spans[ordinal] = span
        }

        if span.end <= address || span.flags != pagFree &&
            span.flags & (pagGuard | pagCommit | readAccess) != pagCommit | readAccess {
            return false
        }

        address = min(end, span.end)
    }

    return true
}

// glSubmitArray validates all enabled array elements before changing
// current attributes or emitting a vertex at the selected index.
func (m *Machine) glSubmitArray(g *glContext, index int) bool {
    return m.glSubmitArrayValues(g, index, nil)
}

// glSubmitArrayValues applies either live guest reads or the call-time
// snapshots using exactly the same array validation and attribute order.
func (m *Machine) glSubmitArrayValues(g *glContext, index int, snapshot *glFastCall) bool {
    if index < 0 {
        g.setError(glInvalidValue)

        return false
    }

    var vertex, normal, ink, tex glVector
    var ok bool

    if g.arrays.vertex.enabled {
        if vertex, ok = m.glArrayVector(g, g.arrays.vertex, index, false, snapshot, 0); !ok {
            return false
        }
    }

    if g.arrays.normal.enabled {
        if normal, ok = m.glArrayVector(g, g.arrays.normal, index, true, snapshot, 1); !ok {
            return false
        }
    }

    if g.arrays.color.enabled {
        if ink, ok = m.glArrayVector(g, g.arrays.color, index, true, snapshot, 2); !ok {
            return false
        }
    }

    if g.arrays.texture.enabled {
        if tex, ok = m.glArrayVector(g, g.arrays.texture, index, false, snapshot, 3); !ok {
            return false
        }
    }

    if g.arrays.normal.enabled {
        m.glSetNormal(normal)
    }

    if g.arrays.color.enabled {
        m.glColor(ink)
    }

    if g.arrays.texture.enabled {
        m.glSetTexCoord(tex)
    }

    if g.arrays.vertex.enabled {
        m.glVertexContext(g, vertex)
    }

    return true
}

// glArrayElement updates current attributes and issues a vertex inside the
// active primitive from one index into each enabled client array.
func (m *Machine) glArrayElement(p params) int {
    return m.glArrayElementFast(p, nil)
}

// glArrayElementFast processes a normal or captured array element using the
// same current context, primitive rules and call-time data.
func (m *Machine) glArrayElementFast(p params, snapshot *glFastCall) int {
    if g := m.glCurrent(); g != nil {
        m.glArrayElementContext(g, p, snapshot)
    }

    return unusedParam
}

// glArrayElementContext consumes one index in the already selected
// context, including any immutable array bytes captured at the trap.
// During list compilation snapshot the enabled arrays now. The caller
// can provide the enclosing primitive when executing the stored vertices.
func (m *Machine) glArrayElementContext(g *glContext, p params, snapshot *glFastCall) {
    if !g.compiling() && !g.primitiveOpen() && g.arrays.vertex.enabled {
        g.setError(glInvalidOperation)
    } else if !m.fastArrayVertex(g, int(int32(p[0])), snapshot) {
        m.glSubmitArrayValues(g, int(int32(p[0])), snapshot)
    }
}

// glDrawArrays submits an ordinary consecutive array draw.
func (m *Machine) glDrawArrays(p params) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    first, count := int(int32(p[1])), int(int32(p[2]))

    if first < 0 || count < 0 || count > glMaxVertices || first > math.MaxInt32 - count {
        g.setError(glInvalidValue)

        return unusedParam
    }

    m.glBegin(params{p[0]})

    if !g.primitiveOpen() {
        return unusedParam
    }

    for i := range count {
        if !m.glSubmitArray(g, first + i) {
            break
        }
    }

    return m.glEnd(params{})
}

// glDrawElements reads a validated array of unsigned guest indices and
// submits the associated current client data.
func (m *Machine) glDrawElements(p params) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    count := int(int32(p[1]))

    if count < 0 || count > glMaxVertices {
        g.setError(glInvalidValue)

        return unusedParam
    }

    if p[2] != glUnsignedByte && p[2] != glUnsignedShort && p[2] != glUnsignedInt {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    if count == 0 {
        return unusedParam
    }

    width := glScalarBytes(p[2])

    if !m.guestBuffer(p[3], width * count, readAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    data := m.read(p[3], width * count)

    m.glBegin(params{p[0]})

    if !g.primitiveOpen() {
        return unusedParam
    }

    for i := range count {
        index := glArrayScalar(data[i * width:], p[2], false)

        if index > math.MaxInt32 || !m.glSubmitArray(g, int(index)) {
            g.setError(glInvalidValue)

            break
        }
    }

    return m.glEnd(params{})
}
