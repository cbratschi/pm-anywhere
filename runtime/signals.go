package pm

// signalInterrupt and signalBreak share their XCPT_SIGNAL values.
// DosSetSigHandler uses OS/2 1.x signal numbers and 16-bit Pascal pointers.
const (
    signalInterrupt   = 1
    signalTerminate   = 3
    signalBreak       = 4
    signalFlagA       = 5
    signalFlagC       = 7
    signalDefault     = 0
    signalIgnore      = 1
    signalAccept      = 2
    signalReject      = 3
    signalAcknowledge = 4
    rcSignalRefused   = 156 // ERROR_SIGNAL_REFUSED
    rcSignalPending   = 162 // ERROR_SIGNAL_PENDING
    rcInvalidFlag     = 186 // ERROR_INVALID_FLAG_NUMBER
    rcNoSignalSent    = 205 // ERROR_NO_SIGNAL_SENT
)

// guestSignal retains the raw selector and offset for the next handler
// query. A pending flag carries its own user-supplied 16-bit argument.
type guestSignal struct {
    routine  int
    action   int
    argument int
}

// dosSetSigHandler replaces one legacy disposition or acknowledges an
// outstanding signal. Return the original far address without flattening it.
func (m *Machine) dosSetSigHandler(a farArgs) int {
    number, action := a.popWord(), a.popWord()
    prevAction, prevAddress := m.popPointer(&a), m.popPointer(&a)
    routine := int(le.Uint32(a))

    if number != signalInterrupt && (number < signalTerminate || number > signalFlagC) {
        return rcInvalidSignal
    }

    if action > signalAcknowledge || action == signalAccept && routine == nullPointer {
        return rcInvalidFunction
    }

    if prevAction != nullPointer && !m.guestBuffer(prevAction, wordBytes, writeAccess) ||
        prevAddress != nullPointer && !m.guestBuffer(prevAddress, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if action == signalAccept && !m.signalRoutine(routine) {
        return rcInvalidAddress
    }

    entry := &m.process.signals[number]

    if prevAction != nullPointer {
        m.putShort(prevAction, entry.action)
    }

    if prevAddress != nullPointer {
        m.words(prevAddress, entry.routine)
    }

    if action == signalAcknowledge {
        m.process.pendingSignals &^= 1 << number
    } else {
        entry.routine, entry.action = routine, action
    }

    return rcOK
}

// signalTarget restricts guest signals to live processes in this virtual
// tree. A guest process ID never identifies a host process.
func (m *Machine) signalTarget(pid int) *Machine {
    if !m.stopped && pid == m.word(pib) {
        return m
    }

    const firstChildPID = 2 // Child slots follow the root PID.

    if pid >= firstChildPID && pid - firstChildPID < len(m.toolsRunning) {
        child := m.toolsRunning[pid - firstChildPID]

        if child != nil && !child.stopped {
            return child
        }
    }

    return nil
}

// dosFlagProcess delivers a process flag to a virtual PID or its tree.
// Flags default to ignore, unlike Ctrl+C and Ctrl+Break.
func (m *Machine) dosFlagProcess(a farArgs) int {
    const (
        flagTree   = 0 // FLGP_SUBTREE
        flagSingle = 1 // FLGP_PID
    )

    argument, flag := a.popWord(), a.popWord()
    scope, pid := a.popWord(), a.popWord()

    if flag > signalFlagC - signalFlagA {
        return rcInvalidFlag
    }

    if scope != flagTree && scope != flagSingle {
        return rcInvalidFunction
    }

    target := m.signalTarget(pid)

    if target == nil {
        return rcInvalidPID
    }

    return target.queueSignal(signalFlagA + flag, argument, scope == flagTree)
}

// queueSignal coalesces one argument per signal until the guest acknowledges
// receipt. The scheduler only delivers callbacks on the recipient's CPU.
func (m *Machine) queueSignal(number, argument int, descendants bool) int {
    entry := &m.process.signals[number]

    switch {
        case entry.action == signalReject:
            return rcSignalRefused

        case entry.action == signalIgnore || entry.action == signalDefault && number >= signalFlagA:
            //an ignored flag can still target descendants

        case (m.process.queuedSignals | m.process.pendingSignals) & (1 << number) != 0:
            return rcSignalPending

        default:
            entry.argument = argument
            m.process.queuedSignals |= 1 << number
    }

    if descendants {
        for _, child := range m.toolsRunning {
            if child != nil && !child.stopped {
                child.queueSignal(number, argument, true)
            }
        }
    }

    return rcOK
}

// dosSendSignalException requests a Ctrl+C or Ctrl+Break exception on
// another virtual process, independently of the host terminal.
func (m *Machine) dosSendSignalException(p params) int {
    if p[1] != signalInterrupt && p[1] != signalBreak {
        return rcInvalidSignal
    }

    target := m.signalTarget(p[0])

    if target == nil {
        return rcInvalidPID
    }

    if target == m {
        return rcNoSignalSent
    }

    return target.queueSignal(p[1], unusedParam, false)
}

// farSignalReturn uses the first existing INT3 after the Pascal import
// slots. Returning through a 16-bit selector requires a tile-relative IP.
const farSignalReturn = farStubEnd

// signalRoutine restricts a segmented callback to a live executable alias
// registered by the LX loader. Tiled data selectors are never entry points.
func (m *Machine) signalRoutine(routine int) bool {
    const instructionByte = 1 // Probe the entry and leave execution checks to the CPU.

    for base, selector := range m.Image.aliases {
        if selector == routine >> wordBits && base != traps {
            return m.guestBuffer(base + (routine & wordMask), instructionByte, executeAccess)
        }
    }

    return false
}

// deliverSignals runs on the recipient's first thread between guest calls.
// Leave 32-bit exceptions queued while a Pascal thunk owns the stack. A
// callback can acknowledge and requeue its own signal for a later turn.
func (m *Machine) deliverSignals() {
    queued := m.process.queuedSignals

    for number, entry := range m.process.signals {
        bit := 1 << number

        if queued & bit == 0 {
            continue
        }

        if entry.action == signalDefault && number < signalFlagA &&
            (m.reg(cs) != flatCodeSelector || m.reg(ss) != flatDataSelector) {
            continue
        }

        m.process.queuedSignals &^= bit

        switch entry.action {
            case signalAccept:
                m.process.pendingSignals |= bit

                m.invokeSignal(entry.routine, number, entry.argument)

            case signalDefault:
                if number < signalFlagA {
                    m.process.pendingSignals |= bit

                    m.raiseSignal(number)
                }
        }
    }
}

// invokeSignal enters a 16-bit FAR PASCAL handler as (argument, number).
// SS may already be tiled when a guest flags itself from DosFlagProcess.
// Save the complete CPU context before changing CS, SS, IP or SP.
func (m *Machine) invokeSignal(routine, number, argument int) {
    const frameBytes = farReturnBytes + 2 * wordBytes // Return IP, CS and two USHORT arguments.

    stack := m.reg(sp)

    if selector := m.reg(ss); selector != flatDataSelector {
        stack = m.segment(selector) + (stack & wordMask)
    }

    stack -= frameBytes

    check(m.signalRoutine(routine), "invalid guest signal handler %#x", routine)
    check(
        (stack & wordMask) + frameBytes <= tileBytes && m.guestBuffer(stack, frameBytes, writeAccess),
        "invalid guest signal stack %#x",
        stack,
    )

    defer m.restoreCallback(m.saveCallback())

    m.process.inSignal = true

    defer func() {
        m.process.inSignal = false
    }()

    //the LDT provides a writable alias even if the stack shares a code tile
    selector := (stack & -tileBytes) >> tileSelectorShift | localTableBit
    target := m.tilePointer(traps + farSignalReturn)

    m.words(stack, target, argument << wordBits | number)
    m.set(ss, selector)
    m.set(sp, stack & wordMask)
    m.set(cs, routine >> wordBits)
    m.set(ip, routine & wordMask)

    check(m.execute(), "guest signal handler suspended")
}
