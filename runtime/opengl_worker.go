package pm

// glIdlePollCalls bounds a rendered toolkit's busy poll of DosEnterCritSec
// and DosExitCritSec before offering the owner and UI another scheduling turn.
// Only an actual frame-producing GL worker is eligible for this idle pause.
const glIdlePollCalls = 512

// glEnterWorkerCritical tracks worker nesting even before a GL context exists so
// publication or idle polling never suspends inside its critical section.
func (m *Machine) glEnterWorkerCritical() {
    if m.workerID == mainThreadID {
        return
    }

    if m.opengl.workerCritical == nil {
        m.opengl.workerCritical = make(map[int]int)
    }

    m.opengl.workerCritical[m.workerID]++
}

// glExitWorkerCritical gives a polling animation worker a fair bounded turn.
// The original IBM GLUT thread polls shared flags between frames; without an
// owner turn that polling can exhaust the entire execution budget.
func (m *Machine) glExitWorkerCritical() {
    if m.workerID == mainThreadID {
        return
    }

    if depth := m.opengl.workerCritical[m.workerID]; depth > 1 {
        m.opengl.workerCritical[m.workerID] = depth - 1

        return
    }

    delete(m.opengl.workerCritical, m.workerID)

    previous, presented := m.opengl.workerPresented[m.workerID]

    if !presented || m.Calls - previous < glIdlePollCalls ||
        !m.atThreadRoot() || !m.toolUntil.IsZero() {
        return
    }

    if g := m.glCurrent(); g != nil && !g.primitiveOpen() && !g.compiling() {
        m.opengl.workerPresented[m.workerID] = m.Calls
        m.opengl.workerPause = true
    }
}
