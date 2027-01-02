package pm

import (
    "fmt"
    "time"

    "pmanywhere/internal/hostfile"
)

// terminal owns VIO keyboard, mouse and cursor state plus the 16-bit stub table.
type terminal struct {
    calls        []farBinding
    windowed     bool // A windowed VIO session has a PM task and host scrollback.
    history      terminalHistory
    mouseOpen    bool
    mouseHidden  bool
    keyStatus    [kbdStatusBytes]byte  // KBDINFO, preserved across KbdGetStatus and KbdSetStatus.
    cursorType   [cursorInfoBytes]byte // Packed scan line range, width and visibility flags.
    monitor      inputMonitor
    popup        []byte // Interleaved cells saved at VioPopUp.
    savedCursor  int
    cursor       int
    hidden       bool
    display      textDisplay // Guest VIO palette, intensity and ANSI parser state.
    line         []byte      // Incomplete KbdStringIn edit buffer.
    keys         []int       // Queued keystrokes after the current one, preserved across idle polls.
    key          int
    reading      bool // A blocking KbdCharIn has yielded for input.
    polls        int
    sleepUntil   time.Time // Deadline of a polling VIO thread stopped at its DosSleep import.
    mask         int
    mouse        [mouseEventBytes]byte // Packed MOU event with flags, milliseconds, row and column.
    queued       bool
    buttons      int
    debugSession bool           // A detached guest session can answer debugger lifecycle queries.
    debugLoad    bool           // The next stop should announce the guest executable.
    help         *TerminalHelp  // A VIEW request waiting for an independent reader.
    launchViews  hostfile.Scope // Lives until the next terminal launch or close.
    launch       []byte         // Detached copy of the compiled program waiting for the host.
}

// terminalPID identifies a terminal child running an IDE target or VIEW.
const terminalPID = 2

// debugDetached answers lifecycle requests for a terminal's detached launch.
// It announces one executable on the first stop. The child runs in a separate
// machine, so the stub never exposes registers, memory or a host process.
func (m *Machine) debugDetached(addr int) int {
    const (
        threadOffset  = dwordBytes     // DEBUGBUFFER.Tid follows Pid.
        commandOffset = 2 * dwordBytes // DEBUGBUFFER.Cmd, also the notification field.
        moduleOffset  = 8 * dwordBytes // DEBUGBUFFER.MTE.
        connect       = 21             // DBG_C_Connect.
        stop          = 10             // DBG_C_Stop.
        run           = 7              // DBG_C_Go.
        step          = 9              // DBG_C_SStep.
        resume        = 27             // DBG_C_Resume.
        terminate     = 8              // DBG_C_Term.
        moduleLoad    = -8             // DBG_N_ModuleLoad.
        processTerm   = -6             // DBG_N_ProcTerm.
        success       = 0              // DBG_N_Success.
        noValue       = 0              // No extended notification value.
    )

    t := m.term

    if t == nil || !t.debugSession || addr == nullPointer || m.word(addr) != terminalPID {
        return rcAccessDenied
    }

    switch m.word(addr + commandOffset) {
        case connect:
            t.debugLoad = true

        case stop:
            if t.debugLoad {
                t.debugLoad = false

                //the IDE indexes the main module before checking for debug symbols
                m.words(addr + threadOffset, pmThreadID, moduleLoad, noValue)
                m.words(addr + moduleOffset, mainModule)

                return rcOK
            }

        case run, step, resume:
            m.words(addr + threadOffset, pmThreadID, processTerm, noValue)

            return rcOK

        case terminate:
            t.debugSession = false
            t.debugLoad = false

        default:
            return rcAccessDenied
    }

    m.words(addr + commandOffset, success, noValue)

    return rcOK
}

// video reserves a 64 KiB VIO tile midway between process data and the heap.
const video = gdt + (heap - gdt) / 2

// EnableTerminal provides a full-screen VIO application with exclusive
// control of the text display and mouse. It has no PM console frame.
func (m *Machine) EnableTerminal() error {
    const fullScreenVIO = 0 // LIS_PT_FULLSCRN

    return m.enableTerminal(fullScreenVIO)
}

// enableTerminal configures the guest device and startup environment for
// the selected PIB session type before any keyboard or video operation.
func (m *Machine) enableTerminal(sessionType int) (err error) {
    defer fault(&err)

    check(m.term == nil && !m.initialized && !m.stopped, "terminal must be selected before startup")

    m.term = m.consoleDevice()
    m.term.windowed = sessionType == windowedType

    if err := m.SetEnvironment(m.process.environment); err != nil {
        m.term = nil

        return err
    }

    m.words(pib + sessionTypeOffset, sessionType)
    m.refreshLocalInfo()

    return nil
}

// TerminalKey runs a bounded group of polling cycles. Key is an OS/2
// character byte, scan byte and keyboard shift state, or zero for idle.
func (m *Machine) TerminalKey(key int) error {
    target := m.ActiveTerminal()

    return m.finishTerminalInput(target, target.terminalKey(key))
}

// terminalKey delivers one input packet to the process owning the keyboard.
func (m *Machine) terminalKey(key int) error {
    const pollsPerTurn = 18 // Permit the IDE to drain a short input burst before yielding.

    if m.term == nil || m.stopped {
        return fmt.Errorf("terminal unavailable")
    }

    if !m.Busy() {
        m.term.polls = pollsPerTurn
    }

    if key != noQueuedKey {
        m.term.history.above = liveTerminal
        m.term.history.drag = nil
    }

    const controlC = 0x03 // ASCII ETX. Binary keyboard mode passes the byte to the caller.

    if byte(key) == controlC && m.term.keyStatus[maskOffset] & binaryInput == 0 &&
        (m.process.signalFocus != 0 || m.process.signals[signalInterrupt].action != signalDefault) {
        m.queueSignal(signalInterrupt, unusedParam, false)

        return m.runTerminalTurn()
    }

    if key != noQueuedKey {
        const maxQueuedKeys = 64 // Bound type-ahead during a pending network request.

        if m.term.key == noQueuedKey {
            m.term.key = key
        } else if len(m.term.keys) < maxQueuedKeys {
            m.term.keys = append(m.term.keys, key)
        }

        packet := keyInfo(key)

        m.term.monitor.notifyMonitor("KBD$", packet[:])
    }

    return m.runTerminalTurn()
}

// runTerminalTurn lets an interactive VIO host pump input and close a
// busy session. Synchronous commands retain their finite batch limits.
func (m *Machine) runTerminalTurn() error {
    if m.WindowedTerminal() && m.interactive.enabled {
        return m.Run()
    }

    return m.RunBatch()
}

// TerminalWakeDelay returns the next VIO timer delay in milliseconds.
// A suspended calculation needs a host turn even without a new key.
// A sleeping input loop cannot postpone an earlier worker deadline.
func (m *Machine) TerminalWakeDelay() int {
    m = m.ActiveTerminal()

    if m.Busy() && !m.Stopped() {
        return max(nextTurn, m.ResumeDelay())
    }

    delay := m.WakeDelay()

    if m.term != nil && !m.Stopped() && !m.term.sleepUntil.IsZero() {
        wake := wakeMilliseconds(m.term.sleepUntil)

        if delay == noWake || wake < delay {
            return wake
        }
    }

    return delay
}

// TerminalMouse submits a zero-based VIO cell and the current left, right
// and middle button bits. It returns input bounds or guest execution errors.
func (m *Machine) TerminalMouse(x, y, buttons int) error {
    target := m.ActiveTerminal()

    return m.finishTerminalInput(target, target.terminalMouse(x, y, buttons))
}

// terminalMouse delivers one pointer packet to the process owning the screen.
func (m *Machine) terminalMouse(x, y, buttons int) error {
    const (
        left = 1 << iota // Host input bits for the three guest buttons.
        right
        middle
        supported   = left | right | middle
        released    = 0 // No pressed button is reported on a release.
        motionShift = 1 // MOUSE_MOTION_WITH_BNn_DOWN precedes MOUSE_BNn_DOWN by one bit.
    )

    t := m.term

    if t == nil || m.stopped || x < 0 || x >= textColumns ||
        y < 0 || y >= textRows || buttons &^ supported != 0 {
        return fmt.Errorf("invalid terminal mouse input")
    }

    flags := released

    if buttons & left != 0 {
        flags |= mouseLeftDown
    }

    if buttons & right != 0 {
        flags |= mouseRightDown
    }

    if buttons & middle != 0 {
        flags |= mouseMiddleDown
    }

    if buttons == t.buttons {
        flags >>= motionShift

        if buttons == released {
            flags = mouseMotion
        }
    }

    t.buttons = buttons

    le.PutUint16(t.mouse[:], uint16(flags))
    le.PutUint32(t.mouse[mouseTimeOffset:], uint32(m.uptimeMS(time.Now())))
    le.PutUint16(t.mouse[mouseRowOffset:], uint16(y))
    le.PutUint16(t.mouse[mouseColumnOffset:], uint16(x))

    t.queued = flags == released || flags & t.mask != 0

    t.monitor.notifyMonitor("MOUSE$", t.mouse[:])

    return m.terminalKey(noQueuedKey)
}

// TakeTerminalLaunch transfers a pending OS/2 program to the host for
// execution in a new sandbox. It returns nil when there is no pending image.
// Large mapped images are valid until the next launch or machine close.
func (m *Machine) TakeTerminalLaunch() []byte {
    if m.term == nil {
        return nil
    }

    image := m.term.launch
    m.term.launch = nil

    return image
}

// TerminalScreen snapshots the interleaved CP850 character / VGA attribute
// bytes and the zero-based cursor cell. A negative cursor is hidden.
func (m *Machine) TerminalScreen() (cells []byte, cursor int, err error) {
    defer fault(&err)

    m = m.ActiveTerminal()

    check(m.term != nil && m.handle != 0, "terminal unavailable")

    if m.term.hidden {
        cursor = noCursor
    } else {
        cursor = m.term.cursor
    }

    cells = m.read(video, textBytes)

    m.term.display.applyColors(cells)

    return cells, cursor, nil
}
