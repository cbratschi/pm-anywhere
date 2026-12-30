package pm

// glVisualModes lists the visuals that the shared renderer can actually
// bind. Offer double buffering first and keep the accumulation variants
// distinct so the chosen configuration determines the context's storage.
var glVisualModes = [...]glVisualKey{
    {double: true, accum: true},
    {double: true},
    {accum: true},
    {},
}

// Each PGL query returns a fresh, NULL-terminated vector of 32-bit guest
// pointers followed by its VISUALCONFIG records in the same allocation.
const (
    glVisualBytes      = glVisualWords * dwordBytes
    glVisualTerminator = 1 // One NULL pointer follows the last record address.
    glVisualTableBytes = (len(glVisualModes) + glVisualTerminator) * dwordBytes
    glVisualBlockBytes = glVisualTableBytes + len(glVisualModes) * glVisualBytes
)

// pglQueryCapability reports whether this implementation offers an
// OpenGL drawable. IBM Gold accepts the query before a PM anchor exists.
func (m *Machine) pglQueryCapability(_ params) int {
    return guestBool(len(glVisualModes) != 0)
}

// pglQueryConfigs returns a guest pointer vector or NULL on allocation
// failure. It does not depend on a current context or a window.
func (m *Machine) pglQueryConfigs(_ params) int {
    base := m.allocatePMBlock(glVisualBlockBytes)

    if base == nullPointer {
        return nullPointer
    }

    if m.opengl.visualEntries == nil {
        m.opengl.visualEntries = make(map[int]glVisualKey)
    }

    for i, visual := range glVisualModes {
        addr := base + glVisualTableBytes + i * glVisualBytes

        m.words(base + i * dwordBytes, addr)
        m.writeGLVisual(addr, visual)

        m.opengl.visualEntries[addr] = visual
    }

    m.words(base + len(glVisualModes) * dwordBytes, nullPointer)

    return base
}

// lookupVisual accepts a record from either PGL entry point. The guest
// cannot create an unsupported context by editing its copy of the fields.
func (s *glState) lookupVisual(pointer int) (glVisualKey, bool) {
    if visual, ok := s.visualEntries[pointer]; ok {
        return visual, true
    }

    for visual, address := range s.visuals {
        if pointer == address {
            return visual, true
        }
    }

    return glVisualKey{}, false
}

// forgetVisuals retires the records backed by a released guest allocation.
// Already bound contexts own their buffers and can outlive the query.
func (s *glState) forgetVisuals(base int) {
    for visual, address := range s.visuals {
        if address == base {
            delete(s.visuals, visual)
        }
    }

    if _, ok := s.visualEntries[base + glVisualTableBytes]; ok {
        for i := range glVisualModes {
            delete(s.visualEntries, base + glVisualTableBytes + i * glVisualBytes)
        }
    }
}
