package pm

import (
    "math"
    "time"
)

// OpenGL 1.1 list modes and process-resource limits. Every stored operation
// requires bounded storage, and nested calls share a single execution budget.
const (
    glInvalidListName   = 0 // Index zero is reserved by GenLists for allocation failure.
    glCompile           = 0x1300
    glCompileAndExecute = 0x1301
    glMaxListNames      = 4096
    glMaxListCommands   = 250000
    glMaxListDepth      = 64
    glListReplayTime    = 2 * time.Second
)

// glListCommand captures decoded values, never a pointer into guest memory.
type glListCommand func(*Machine)

// glDisplayLists stores reserved and defined unsigned GL names. A nil
// command slice denotes a generated name that has not yet been defined.
type glDisplayLists struct {
    objects                    map[uint32][]glListCommand
    pending                    []glListCommand
    texels                     map[uint32]int // Retained decoded image data per list.
    pendingTexels, totalTexels int
    name                       uint32
    mode                       int
    inside, failed             bool
    count, depth, remaining    int
    deadline                   time.Time
}

// record retains a command while compiling and returns true when its immediate
// execution must be suppressed. During nested replay no commands are recorded.
func (g *glContext) record(command glListCommand) bool {
    l := &g.lists

    if l.mode == 0 || l.depth != 0 {
        return false
    }

    if l.count + len(l.pending) >= glMaxListCommands {
        g.setError(glOutOfMemory)

        l.failed = true
    } else {
        l.pending = append(l.pending, command)
    }

    return l.mode == glCompile
}

// compiling reports whether this call contributes to a new list definition.
func (g *glContext) compiling() bool {
    return g.lists.mode != 0 && g.lists.depth == 0
}

// primitiveOpen includes the separate compile-time begin/end grammar.
func (g *glContext) primitiveOpen() bool {
    return g.inside || g.compiling() && g.lists.inside
}

// glRecordScalar records a server command whose arguments are all stack
// values. The named entry point remains the actual registered ABI handler.
func (m *Machine) glRecordScalar(p params, handler importHandler) bool {
    if g := m.glCurrent(); g != nil && g.compiling() {
        if g.primitiveOpen() {
            g.setError(glInvalidOperation)

            return true
        }

        return g.record(func(m *Machine) {
            handler(m, p)
        })
    }

    return false
}

// glGenLists reserves a contiguous range of currently unused nonzero names.
func (m *Machine) glGenLists(p params) int {
    g := m.glOutside()

    if g == nil {
        return 0
    }

    l := &g.lists
    count := int(int32(p[0]))

    if count < 0 {
        g.setError(glInvalidValue)

        return 0
    }

    if count == 0 || count > glMaxListNames - len(l.objects) {
        return 0
    }

    if l.objects == nil {
        l.objects = make(map[uint32][]glListCommand)
    }

    start := uint32(1)

    for offset := 0; offset < count; offset++ {
        if _, exists := l.objects[start + uint32(offset)]; exists {
            start += uint32(offset) + 1
            offset = -1
        }
    }

    for offset := 0; offset < count; offset++ {
        l.objects[start + uint32(offset)] = nil
    }

    return int(start)
}

// glNewList starts an atomic definition, retaining an older definition until
// glEndList commits. Compilation without execution does not touch GL state.
func (m *Machine) glNewList(p params) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    l := &g.lists
    name := uint32(p[0])

    switch {
        case l.mode != 0:
            g.setError(glInvalidOperation)

        case name == glInvalidListName:
            g.setError(glInvalidValue)

        case p[1] != glCompile && p[1] != glCompileAndExecute:
            g.setError(glInvalidEnum)

        default:
            if _, exists := l.objects[name]; !exists && len(l.objects) >= glMaxListNames {
                g.setError(glOutOfMemory)

                return unusedParam
            }

            l.name, l.mode = name, p[1]
            l.pending = make([]glListCommand, 0)
            l.pendingTexels = 0
            l.failed, l.inside = false, false
    }

    return unusedParam
}

// glEndList publishes the completed list, including an empty valid list.
func (m *Machine) glEndList(_ params) int {
    g := m.glCurrent()

    if g == nil {
        return unusedParam
    }

    l := &g.lists

    if !g.compiling() || g.primitiveOpen() {
        g.setError(glInvalidOperation)

        return unusedParam
    }

    if !l.failed {
        if l.objects == nil {
            l.objects = make(map[uint32][]glListCommand)
        }

        if l.texels == nil {
            l.texels = make(map[uint32]int)
        }

        l.totalTexels += l.pendingTexels - l.texels[l.name]
        l.texels[l.name] = l.pendingTexels
        l.count -= len(l.objects[l.name])
        l.objects[l.name] = l.pending
        l.count += len(l.pending)
    }

    l.pending, l.name, l.mode = nil, 0, 0

    return unusedParam
}

// glCallList records a late-bound list name or executes its current commands.
// All nested calls share a depth, operation and elapsed-time limit.
// OpenGL 1.1 section 5.4 rejects index zero at execution time.
func (m *Machine) glCallList(p params) int {
    g := m.glCurrent()

    if g == nil {
        return unusedParam
    }

    if g.compiling() && g.record(func(m *Machine) {
        m.glCallList(p)
    }) {
        return unusedParam
    }

    if p[0] == glInvalidListName {
        g.setError(glInvalidValue)

        return unusedParam
    }

    l := &g.lists

    if l.depth == 0 {
        l.remaining = glMaxListCommands
        l.deadline = time.Now().Add(glListReplayTime)
    }

    if l.depth >= glMaxListDepth {
        g.setError(glStackOverflow)

        return unusedParam
    }

    l.depth++

    defer func() {
        l.depth--
    }()

    for _, command := range l.objects[uint32(p[0])] {
        if l.remaining <= 0 || time.Now().After(l.deadline) {
            g.setError(glOutOfMemory)

            break
        }

        l.remaining--

        command(m)
    }

    return unusedParam
}

// glDeleteLists releases defined or reserved names in the specified range
// without iterating any unallocated 32-bit names.
func (m *Machine) glDeleteLists(p params) int {
    if g := m.glOutside(); g != nil {
        count := int64(int32(p[1]))
        start := uint64(uint32(p[0]))

        if count < 0 {
            g.setError(glInvalidValue)

            return unusedParam
        }

        end := min(uint64(math.MaxUint32) + 1, start + uint64(count))

        for name, commands := range g.lists.objects {
            if uint64(name) >= start && uint64(name) < end {
                g.lists.count -= len(commands)
                g.lists.totalTexels -= g.lists.texels[name]

                delete(g.lists.texels, name)
                delete(g.lists.objects, name)
            }
        }
    }

    return unusedParam
}

// glIsList distinguishes a completed (even empty) list from a reserved name.
func (m *Machine) glIsList(p params) int {
    if g := m.glOutside(); g != nil && g.lists.objects[uint32(p[0])] != nil {
        return pmTrue
    }

    return pmFalse
}
