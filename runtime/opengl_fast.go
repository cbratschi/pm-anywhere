package pm

import (
    "bytes"
    "os"
    "runtime"
    "strings"
    "time"
)

// glFastArrayFlag marks a scalar index plus sampled client array values.
// Each nonzero whitelist byte holds the argument count plus one.
const (
    glFastArrayFlag       = 128
    glFastArgs            = 6
    glFastArrays          = 4
    glFastArrayBytes      = 32
    glFastVertexCacheSize = 512  // Direct-mapped decoded vertices within one immutable-state epoch.
    glFastBatchCalls      = 1024 // Bound deferred host work and guest timer latency.
)

// glFastArray and glFastCall mirror the private native hook ABI. They
// contain only numeric guest values and copied bytes, never host pointers.
type glFastArray struct {
    address, stride, size uint32
}

// glFastCall retains actual scalar call arguments and the bytes of each
// enabled array fetched at the interrupt.
type glFastCall struct {
    slot     uint32
    args     [glFastArgs]uint32
    readMask uint32
    arrays   [glFastArrays][glFastArrayBytes]byte
}

// nativeGLBatch is installed by the native Unicorn loader. Other backends
// leave the optional fast route unavailable.
var nativeGLBatch func(*Machine, int, uintptr, []byte, *[glFastArrays]glFastArray, []glFastCall) (int32, int, int, bool)

// glFastState caches the whitelist for the current bound imports and keeps
// only one bounded reusable buffer for scalar interrupt snapshots.
type glFastState struct {
    whitelist   []byte
    calls       []glFastCall // Allocated only for the opt-in native path.
    enabled     bool
    batches     int
    attempts    int
    vertexEpoch uint64
    vertices    []glFastVertex
    spans       [glFastArrays]memoryRange // Validated immutable flag spans within a captured batch.
}

// glFastVertex caches a transformed vertex only for identical call-time
// array bytes and a state epoch with unchanged matrix, color and attributes.
type glFastVertex struct {
    epoch  uint64
    index  int
    raw    [glFastArrayBytes]byte
    vertex glVertex
}

// fastArrayVertex accelerates the common position-only, unlit client array.
// It still checks the memory permissions and captured bytes for every call.
func (m *Machine) fastArrayVertex(g *glContext, index int, snapshot *glFastCall) bool {
    arrays := &g.arrays

    if snapshot == nil || !arrays.vertex.enabled || arrays.normal.enabled ||
        arrays.color.enabled || arrays.texture.enabled || g.lighting.enabled || g.compiling() ||
        !g.primitiveOpen() {
        return false
    }

    address, size, ok := m.glArrayRange(g, arrays.vertex, index)

    if !ok {
        return true
    }

    if snapshot.readMask & 1 == 0 || size > len(snapshot.arrays[0]) ||
        !m.glFastReadAllowed(address, size, 0) {
        g.setError(glInvalidValue)

        return true
    }

    if len(g.vertices) >= glMaxVertices {
        g.setError(glOutOfMemory)

        return true
    }

    if len(m.glFast.vertices) == 0 {
        m.glFast.vertices = make([]glFastVertex, glFastVertexCacheSize)
    }

    entry := &m.glFast.vertices[index & (glFastVertexCacheSize - 1)]
    raw := snapshot.arrays[0][:size]

    if entry.epoch == m.glFast.vertexEpoch && entry.index == index &&
        bytes.Equal(entry.raw[:size], raw) {
        g.vertices = append(g.vertices, entry.vertex)

        return true
    }

    m.glVertexContext(g, glArrayDecoded(arrays.vertex, raw, false))

    entry.epoch, entry.index = m.glFast.vertexEpoch, index

    copy(entry.raw[:size], raw)

    entry.vertex = g.vertices[len(g.vertices) - 1]

    return true
}

// prepareGLFast checks the explicit experiment and configures only known
// scalar, void IBM OpenGL handlers. Callback, query, pointer and DOS APIs
// still take the ordinary trap path.
func (m *Machine) prepareGLFast() {
    if !m.glFast.enabled || len(m.glFast.whitelist) != len(m.imports) {
        m.glFast.whitelist = make([]byte, len(m.imports))

        for i, slot := range m.imports {
            if !strings.HasPrefix(slot.key, "OPENGL.") {
                continue
            }

            m.glFast.whitelist[i] = glFastOpcode(slot.name)
        }

        m.glFast.enabled = true
    }
}

// glFastOpcode identifies only scalar void handlers and the one indexed
// client-array call whose bytes the native hook snapshots.
func glFastOpcode(name string) byte {
    switch name {
        case "glBegin":
            return 2

        case "glEnd":
            return 1

        case "glArrayElement":
            return glFastArrayFlag | 2

        case "glVertex2f", "glTexCoord2f":
            return 3

        case "glVertex3f", "glVertex3i", "glColor3f", "glColor3ub", "glNormal3f":
            return 4

        case "glVertex4f", "glColor4f":
            return 5
    }

    return 0
}

// glFastEligible limits the acceleration to explicitly enabled, ordinary
// native Apple silicon GL turns. Every guest audit and trace retains the
// original trap boundaries, as do other workers and cooperative jobs.
func (m *Machine) glFastEligible() bool {
    return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" &&
        nativeGLBatch != nil && glFastOpcode(m.LastAPI) != 0 && m.opengl.current[mainThreadID] != nullHandle &&
        os.Getenv("PMANYWHERE_GL_FAST") == "1" && m.Trace == nil && m.audit == nil && m.Image.kind == windowAPI &&
        m.parent == nil && m.workerID == mainThreadID && m.workerTIB == nullPointer &&
        !m.pump.driving && len(m.workers) == 0 && len(m.eventTimers) == 0 &&
        len(m.blocked) == 0 && len(m.audio.waiting) == 0 && !m.display.pending && m.toolUntil.IsZero() &&
        len(m.imports) != 0 && m.budget >= 0
}

// glFastTurn runs a bounded native interval, applying all recorded void
// commands before the next observable ordinary import.
func (m *Machine) glFastTurn(pc int, count uintptr) (rc int32, next int, captured, limited bool) {
    m.prepareGLFast()

    g := m.glCurrent()

    if g == nil {
        return -1, pc, false, false
    }

    var arrays [glFastArrays]glFastArray

    for i, a := range [...]glClientArray{g.arrays.vertex, g.arrays.normal, g.arrays.color, g.arrays.texture} {
        if a.enabled {
            arrays[i] = glFastArray{uint32(a.address), uint32(a.stride), uint32(a.components * glScalarBytes(a.kind))}
        }
    }

    m.glFast.attempts++

    if len(m.glFast.calls) == 0 {
        m.glFast.calls = make([]glFastCall, glFastBatchCalls)
    }

    maximum := min(glFastBatchCalls, m.budget + 1)
    rc, next, used, limited := nativeGLBatch(m, pc, count, m.glFast.whitelist, &arrays, m.glFast.calls[:maximum])

    if rc < 0 {
        check(rc == -1, "GL fast interrupt hook could not be removed")

        return rc, pc, false, false
    }

    if used != 0 {
        m.glFast.batches++

        clear(m.glFast.spans[:])

        m.glFast.vertexEpoch++

        m.display.uninterrupted = 0
    }

    for i := range used {
        check(time.Now().Before(m.deadline), "execution budget exceeded")

        call := &m.glFast.calls[i]
        slot := &m.imports[call.slot]

        m.Calls++

        m.LastAPI = slot.name

        var p params

        for j := range call.args {
            p[j] = int(call.args[j])
        }

        switch slot.name {
            case "glArrayElement":
                m.glArrayElementContext(g, p, call)

            case "glBegin":
                m.glBeginContext(g, p)

            case "glEnd":
                m.glEndContext(g)

            default:
                //Scalar attribute changes conservatively invalidate cached
                //transformed vertices for the remainder of this batch.
                m.glFast.vertexEpoch++

                check(slot.invoke(m, p) == unusedParam, "unexpected GL scalar result")
        }
    }

    // The surrounding scheduler charged its ordinary loop already. If the
    // hook stopped after a consumed call, no second ordinary trap follows.
    charged := used

    if limited && used != 0 {
        charged--
    }

    m.budget -= charged

    return rc, next, used != 0, limited
}
