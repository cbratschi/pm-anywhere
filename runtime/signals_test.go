package pm

import "testing"

// TestSignalFlag runs a 16-bit Pascal callback and resumes the interrupted
// flat caller. The guest records both stack words before executing RETF 4.
func TestSignalFlag(t *testing.T) {
    const (
        entryOffset = 64               // Leave the flat entry point at the start of the tile.
        output      = rasterPage + 128 // Scratch word pair following the handler.
        argument    = 0xface           // Both bytes and the unsigned high bit must survive.
        flagA       = 0                // FLG_A
        single      = 1                // FLGP_PID
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    selector := aliasSelector(0)

    m.Image.aliases = map[int]int{rasterPage: selector}

    m.descriptor(selector, rasterPage, readableCode, tileMode)
    m.set(ip, rasterPage)

    //mov bp,sp; mov eax,[bp+4]; mov [flat output],eax; retf 4
    body := []byte{0x89, 0xe5, 0x66, 0x8b, 0x46, 0x04, 0x66, 0x67, 0xa3}
    body = le.AppendUint32(body, output)
    body = append(body, 0xca, 0x04, 0x00)

    m.write(rasterPage + entryOffset, body)

    install := farArgs{signalFlagA, 0, signalAccept, 0}
    install = le.AppendUint32(install, nullPointer)
    install = le.AppendUint32(install, nullPointer)
    install = le.AppendUint32(install, uint32(selector << wordBits | entryOffset))
    flag := farArgs(le.AppendUint16(nil, argument))
    flag = append(flag, flagA, 0, single, 0, pmProcessID, 0)

    if m.dosSetSigHandler(install) != rcOK || m.dosFlagProcess(flag) != rcOK ||
        m.dosFlagProcess(flag) != rcSignalPending {
        t.Fatal("did not register and queue a single flag")
    }

    stack := m.reg(sp)

    if !m.execute() || m.word(output) != argument << wordBits | signalFlagA ||
        m.reg(cs) != flatCodeSelector || m.reg(ss) != flatDataSelector ||
        m.reg(sp) != stack + dwordBytes || m.dosFlagProcess(flag) != rcSignalPending {
        t.Fatalf(
            "wrong flag frame or interrupted state: %#x, CS:IP %x:%x, SS:SP %x:%x",
            m.word(output),
            m.reg(cs),
            m.reg(ip),
            m.reg(ss),
            m.reg(sp),
        )
    }

    install[wordBytes] = signalAcknowledge

    if m.dosSetSigHandler(install) != rcOK || m.dosFlagProcess(flag) != rcOK {
        t.Fatal("acknowledgment did not rearm the signal")
    }
}

// TestSignalException verifies the OS/2 EXCEPTIONREPORTRECORD seen by a
// guest child. The parent must never run a child's handler on its own CPU.
func TestSignalException(t *testing.T) {
    const (
        childPID   = 2                // First virtual child slot.
        handler    = rasterPage + 64  // Flat handler after the initial RET.
        record     = rasterPage + 128 // Two-word registration followed by the observed fields.
        code       = record + 2 * dwordBytes
        info       = code + dwordBytes
        signalCode = 0xc0010003 // XCPT_SIGNAL
    )

    parent := newAPIMachine(t)
    child := newCallbackMachine(t, []byte{nearReturn})
    parent.toolsRunning[0] = child

    defer func() {
        parent.toolsRunning[0] = nil
    }()

    //load the report pointer, save ExceptionNum and ExceptionInfo[0],
    //then return XCPT_CONTINUE_EXECUTION in EAX
    body := []byte{0x8b, 0x44, 0x24, 0x04, 0x8b, 0x10, 0x89, 0x15}
    body = le.AppendUint32(body, code)
    body = append(body, 0x8b, 0x50, 0x14, 0x89, 0x15)
    body = le.AppendUint32(body, info)
    body = append(body, 0xb8, 0xff, 0xff, 0xff, 0xff, nearReturn)

    child.write(handler, body)
    child.words(record, dwordMask, handler)
    child.words(tib, record)
    child.words(pib, childPID, pmProcessID)
    child.set(ip, rasterPage)

    if callOrdinal(t, parent, "DOSCALLS.379", childPID, signalInterrupt) != rcOK ||
        child.word(code) != 0 || parent.process.queuedSignals != 0 {
        t.Fatal("signal did not stay queued on the intended recipient")
    }

    if !child.execute() || child.word(code) != signalCode || child.word(info) != signalInterrupt ||
        callOrdinal(t, child, "DOSCALLS.418", signalInterrupt) != rcOK || child.process.pendingSignals != 0 {
        t.Fatal("wrong exception report or acknowledgment")
    }
}

// TestSignalFocus exercises nested focus requests and compares a masked
// signal to the default disposition. Neither path may signal the host.
func TestSignalFocus(t *testing.T) {
    const (
        setFocus   = 1               // SIG_SETFOCUS
        unsetFocus = 0               // SIG_UNSETFOCUS
        counter    = rasterPage + 64 // Guest ULONG after the flat entry point.
        controlC   = 0x2e03          // Scan 2Eh, ASCII ETX.
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    if err := m.EnableTerminal(); err != nil {
        t.Fatal(err)
    }

    m.set(ip, rasterPage)

    if callOrdinal(t, m, "DOSCALLS.378", unsetFocus, counter) != rcAlreadyReset {
        t.Fatal("focus underflow")
    }

    want := []int{1, 2, 1} // Nested focus depth after each call.

    for i, flag := range []int{setFocus, setFocus, unsetFocus} {
        if callOrdinal(t, m, "DOSCALLS.378", flag, counter) != rcOK || m.word(counter) != want[i] {
            t.Fatal("incorrect signal focus depth", i)
        }
    }

    m.process.signals[signalInterrupt].action = signalIgnore

    if m.queueSignal(signalInterrupt, unusedParam, false) != rcOK || m.process.queuedSignals != 0 {
        t.Fatal("ignored signal reached the queue")
    }

    m.process.signals[signalInterrupt].action = signalDefault

    if err := m.TerminalKey(controlC); err != nil || !m.Stopped() ||
        m.process.exitReason != tcKillProcess || m.ExitCode != rcInterrupt {
        t.Fatal("unhandled Ctrl+C did not terminate just the guest", err)
    }
}
