package pm

// presentationSlot reserves the first child PID for the active PM program.
const presentationSlot = 0

// pmSession links a startup program to one related graphical process.
// Each owns its CPU, window handles and message queue. The launcher waits
// on its own OS/2 termination queue while the host displays the child.
type pmSession struct {
    launcher *Machine
    child    *Machine
    waiting  bool
}

// RunStartup advances a host-initiated program launch. Always keep the
// returned machine for subsequent startup slices and input. Only a launcher
// blocked on its own child can transfer the initial presentation. Closing
// either machine releases both, including an interrupted startup.
func (m *Machine) RunStartup() (*Machine, error) {
    m.process.startingPM = m.term == nil && m.parent == nil && m.Image != nil && m.Image.kind == windowAPI

    err := m.Run()

    //a synchronous host cannot bind an unfinished launcher to its first
    //window. Resume only the existing bounded turn, never a new PM event.
    for err == nil && m.process.startingPM && !m.AsyncStartup && !m.interactive.enabled && m.Busy() {
        err = m.Run()
    }

    m.process.startingPM = false

    pair := m.process.relatedPM

    if err != nil || pair == nil || m != pair.launcher || !pair.waiting || m.Busy() {
        return m, err
    }

    return pair.child.RunStartup()
}

// launchPresentation loads a related PM image using the same private C:
// and system settings. It never grants a host process or network capability.
// The launcher must still be at startup with no visible window or other child.
func (m *Machine) launchPresentation(p params, program, args string, environment int, queue *dosQueue) int {
    if !m.process.startingPM || m.process.relatedPM != nil || !m.atMainRoot() ||
        m.manualFrame || m.templateWindow || m.procs[m.clientHWND] != nullPointer ||
        m.Modal() || m.toolSlotTaken(presentationSlot) {
        return rcAccessDenied
    }

    var child *Machine
    var err error

    if boot := m.process.boot; boot != nil {
        child, err = m.Drive.startInstalled(program, args, *boot, m.librarySearch())
    } else {
        child, err = m.Drive.StartProgram(program, args)
    }

    if err != nil {
        return rcBadEXEFormat
    }

    if child.Image.kind != windowAPI {
        child.Close()

        return rcBadEXEFormat
    }

    if rc := m.copyToolEnvironment(child, environment); rc != rcOK {
        child.Close()

        return rc
    }

    child.process.extPath = m.process.extPath
    child.process.termination = queue
    child.timerOrigin = m.timerOrigin
    child.Profile = m.Profile
    child.Trace = m.Trace
    child.StandardDialogs = m.StandardDialogs
    child.SystemLanguage = m.SystemLanguage
    child.AsyncFiles = m.AsyncFiles
    child.AsyncWorkers = m.AsyncWorkers
    child.AsyncFrames = m.AsyncFrames
    child.AsyncStartup = m.AsyncStartup
    child.Choose = m.Choose
    child.ChooseSave = m.ChooseSave

    if m.interactive.enabled {
        child.EnableInteractiveScheduling()
    }

    if m.parallel == nil {
        child.parallel = nil
    } else {
        child.parallel = &processorGroup{extra: m.parallel.extra}
    }

    pair := &pmSession{launcher: m, child: child}
    m.process.relatedPM = pair
    child.process.relatedPM = pair

    child.words(pib, firstChildPID, m.word(pib))
    child.refreshLocalInfo()
    m.words(p[1], firstChildPID)
    m.words(p[2], firstChildPID)

    return rcOK
}

// waitPresentation suspends only the initial thread reading its related
// program's termination queue. The pending import retries after child exit.
func (m *Machine) waitPresentation(queue *dosQueue) bool {
    pair := m.process.relatedPM

    if !m.process.startingPM || pair == nil || pair.launcher != m ||
        pair.child.process.termination != queue || !m.atMainRoot() || pair.child.stopped {
        return false
    }

    pair.waiting = true

    return true
}

// finishPresentation resumes the blocked launcher's guest cleanup after
// delivering the termination record. Its request keeps normal CPU limits.
func (m *Machine) finishPresentation() error {
    pair := m.process.relatedPM

    if !pair.waiting {
        return nil
    }

    pair.waiting = false
    launcher := pair.launcher
    launcher.AsyncStartup = false

    launcher.completeSession(m)

    return launcher.Run()
}
