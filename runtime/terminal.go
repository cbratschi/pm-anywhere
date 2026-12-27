package pm

import (
    "fmt"
    "time"
)

// terminal owns VIO keyboard, mouse and cursor state plus the 16-bit stub table.
type terminal struct {
    calls        []string
    mouseOpen    bool
    mouseHidden  bool
    keyStatus    [10]byte // KBDINFO, preserved across KbdGetStatus and KbdSetStatus.
    cursorType   [8]byte  // Packed scan line range, width and visibility flags.
    monitor      inputMonitor
    popup        []byte // Interleaved cells saved at VioPopUp.
    savedCursor  int
    cursor       int
    hidden       bool
    key          int
    reading      bool // A blocking KbdCharIn has yielded for input.
    polls        int
    mask         int
    mouse        [10]byte // Packed MOU event with flags, milliseconds, row and column.
    queued       bool
    buttons      int
    debugSession bool   // A detached guest session can answer debugger lifecycle queries.
    debugLoad    bool   // The next stop should announce the guest executable.
    launch       []byte // Detached copy of the compiled program waiting for the host.
}

// terminalPID identifies the one virtual child session available to the IDE.
const terminalPID = 2

// debugDetached answers lifecycle requests for a terminal's detached launch.
// It announces one executable on the first stop. The child runs in a separate
// machine, so the stub never exposes registers, memory or a host process.
func (m *Machine) debugDetached(addr int) int {
    t := m.term

    if t == nil || !t.debugSession || addr == 0 || m.word(addr) != terminalPID {
        return 5
    }

    const (
        connect     = 21
        stop        = 10
        run         = 7
        step        = 9
        resume      = 27
        terminate   = 8
        moduleLoad  = -8
        processTerm = -6
    )

    switch m.word(addr + 8) {
        case connect:
            t.debugLoad = true

        case stop:
            if t.debugLoad {
                t.debugLoad = false

                //the IDE indexes the main module before checking for debug symbols
                m.words(addr + 4, 1, moduleLoad, 0)
                m.words(addr + 32, 1)

                return 0
            }

        case run, step, resume:
            m.words(addr + 4, 1, processTerm, 0)

            return 0

        case terminate:
            t.debugSession = false
            t.debugLoad = false

        default:
            return 5
    }

    m.words(addr + 8, 0, 0)

    return 0
}

// video is the guest linear address of the shared VIO screen buffer.
const video = 0x2800000

// EnableTerminal provides an 80 by 25 text buffer for an interactive VIO
// application. Other programs retain the redirected stream console.
func (m *Machine) EnableTerminal() (err error) {
    defer fault(&err)

    check(m.term == nil && !m.initialized && !m.stopped, "terminal must be selected before startup")

    m.term = m.consoleDevice()

    return nil
}

// TerminalKey runs a bounded group of polling cycles. Key is an OS/2
// character byte, scan byte and keyboard shift state, or zero for idle.
func (m *Machine) TerminalKey(key int) error {
    if m.term == nil || m.stopped {
        return fmt.Errorf("terminal unavailable")
    }

    m.term.key = key
    m.term.polls = 18

    if key != 0 {
        packet := [10]byte{byte(key), byte(key >> 8), 0x40, 0, byte(key >> 16)}

        m.term.monitor.notifyMonitor("KBD$", packet[:])
    }

    return m.RunBatch()
}

// TerminalMouse submits a zero-based VIO cell and the current left, right
// and middle button bits. It returns input bounds or guest execution errors.
func (m *Machine) TerminalMouse(x, y, buttons int) error {
    t := m.term

    if t == nil || m.stopped || x < 0 || x >= 80 || y < 0 || y >= 25 || buttons &^ 7 != 0 {
        return fmt.Errorf("invalid terminal mouse input")
    }

    //MOUCALLS uses separate flags for a press and for motion with a button down
    flags := (buttons & 1) << 2 | (buttons & 2) << 3 | (buttons & 4) << 4

    if buttons == t.buttons {
        flags >>= 1

        if buttons == 0 {
            flags = 1
        }
    }

    t.buttons = buttons

    le.PutUint16(t.mouse[:], uint16(flags))
    le.PutUint32(t.mouse[2:], uint32(time.Now().UnixMilli()))
    le.PutUint16(t.mouse[6:], uint16(y))
    le.PutUint16(t.mouse[8:], uint16(x))

    t.queued = flags == 0 || flags & t.mask != 0

    t.monitor.notifyMonitor("MOUSE$", t.mouse[:])

    return m.TerminalKey(0)
}

// TakeTerminalLaunch transfers a pending OS/2 program to the host for
// execution in a new sandbox. It returns nil when there is no pending image.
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

    check(m.term != nil && m.handle != 0, "terminal unavailable")

    if m.term.hidden {
        cursor = -1
    } else {
        cursor = m.term.cursor
    }

    return m.read(video, 4000), cursor, nil
}
