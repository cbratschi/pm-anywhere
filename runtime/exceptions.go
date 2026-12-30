package pm

import "fmt"

// handleException dispatches a software exception or unwinds registered guest
// handlers on the current thread. CPU backend faults remain host diagnostics.
func (m *Machine) handleException(p params, unwind bool) int {
    return m.dispatchException(p, unwind, noSignal)
}

// noSignal distinguishes an explicit DosRaiseException or DosUnwindException
// from asynchronous XCPT_SIGNAL delivery at an instruction boundary.
const noSignal = 0

// raiseSignal uses the interrupted IP and SP instead of assuming that the
// guest has just pushed a flat return address. A handler may resume elsewhere.
func (m *Machine) raiseSignal(number int) {
    m.dispatchException(params{}, false, number)
}

// dispatchException walks the current TIB chain with a guest CONTEXTRECORD.
// Synthetic reports share the space reserved for an unwind without a report.
func (m *Machine) dispatchException(p params, unwind bool, signal int) int {
    const (
        // EXCEPTIONREPORTRECORD and EXCEPTIONREGISTRATIONRECORD from BSEXCPT.H.
        flagsOffset       = dwordBytes
        addressOffset     = 3 * dwordBytes
        countOffset       = 4 * dwordBytes
        parameterLimit    = 4          // EXCEPTION_MAXIMUM_PARAMETERS
        handlerOffset     = dwordBytes // Handler follows the previous registration pointer.
        endOfChain        = dwordMask  // END_OF_CHAIN
        chainLimit        = 256        // Bound callbacks even when the guest mutates its chain.
        continueExecution = dwordMask  // XCPT_CONTINUE_EXECUTION
        continueSearch    = 0          // XCPT_CONTINUE_SEARCH
        noFlags           = 0          // Synthetic reports begin without EH_* flags.
        noncontinuable    = 0x01       // EH_NONCONTINUABLE
        unwinding         = 0x02       // EH_UNWINDING
        exitUnwind        = 0x04       // EH_EXIT_UNWIND
        unwindException   = 0xc0000026 // XCPT_UNWIND
        noParameters      = 0          // An unwind report carries no ExceptionInfo.
        contextBytes      = 176        // OS/2 32-bit CONTEXTRECORD.
        reportSpace       = 48         // Aligned space for a report with up to four parameters.
        signalException   = 0xc0010003 // XCPT_SIGNAL in BSEXCPT.H.
        signalParameters  = 1          // ExceptionInfo[0] identifies the signal.
        exitProcess       = 1          // EXIT_PROCESS on an unhandled signal.
    )

    report := p[0]
    head := tib
    target := nullPointer

    if m.workerID != mainThreadID {
        head = m.workerTIB
    }

    if unwind {
        target, report = p[0], p[2]
    } else if report == nullPointer && signal == noSignal {
        return rcInvalidParameter
    }

    if report != nullPointer && m.word(report + countOffset) > parameterLimit {
        return rcInvalidParameter
    }

    //reserve both packed records above any arguments pushed by invoke
    stack := m.reg(sp)

    var caller int

    if signal == noSignal {
        caller = m.word(stack)
    } else {
        caller = m.reg(ip)
        stack -= dwordBytes
    }

    context := (stack - contextBytes - reportSpace) & -dwordBytes

    if report == nullPointer {
        report = context + contextBytes

        if signal != noSignal {
            m.words(report, signalException, noFlags, nullPointer, caller, signalParameters, signal)
        } else {
            m.words(report, unwindException, noFlags, nullPointer, caller, noParameters)
        }
    }

    flags := m.word(report + flagsOffset)

    if unwind {
        flags |= unwinding

        if target == nullPointer {
            flags |= exitUnwind
        }
    }

    m.words(report + flagsOffset, flags)

    if m.word(report + addressOffset) == nullPointer {
        m.words(report + addressOffset, caller)
    }

    m.saveExceptionContext(context, caller, stack + dwordBytes)

    record := m.word(head)
    seen := make(map[int]bool)

    for record != nullPointer && record != endOfChain && record != target {
        if record & (dwordBytes - 1) != 0 || seen[record] || len(seen) >= chainLimit {
            return rcInvalidParameter
        }

        seen[record] = true
        next, handler := m.word(record), m.word(record + handlerOffset)

        if handler == nullPointer {
            return rcInvalidParameter
        }

        result := m.callExceptionHandler(handler, report, record, context)

        if unwind {
            m.words(head, next)
        } else if result == continueExecution && flags & noncontinuable == 0 {
            return m.resumeException(context, caller, stack + dwordBytes)
        } else if result != continueSearch {
            return rcInvalidParameter
        }

        record = next
    }

    if signal != noSignal {
        m.process.exitReason = tcKillProcess

        return m.dosExit(params{exitProcess, rcInterrupt})
    }

    if !unwind {
        panic(fmt.Errorf("unhandled guest exception %#x at %#x", m.word(report), m.word(report + addressOffset)))
    }

    if target != nullPointer && target != record {
        return rcInvalidParameter
    }

    if p[1] != nullPointer {
        m.set(ip, p[1])
        m.set(sp, stack + dwordBytes)
    }

    return rcOK
}

// callExceptionHandler keeps the exception record above the guest callback
// stack and restores the API caller's stack even if a nested handler exits.
func (m *Machine) callExceptionHandler(handler, report, record, context int) int {
    saved := m.reg(sp)

    m.set(sp, context)

    defer m.set(sp, saved)

    return m.invoke(handler, report, record, context, 0)
}

// exceptionRegisters follows the packed CONTEXTRECORD integer and control
// layout after its 112-byte floating-point header and four segment fields.
var exceptionRegisters = [...]int32{di, si, ax, bx, cx, dx, bp, ip, cs, eflags, sp, ss}

// saveExceptionContext writes the segmented, integer and control fields
// understood by the guest's 32-bit exception handlers.
func (m *Machine) saveExceptionContext(addr, caller, stack int) {
    m.write(addr, make([]byte, 176))
    m.words(addr, 7)
    m.words(addr + 112, 0, m.reg(fs), m.reg(es), m.reg(ds))

    for i, reg := range exceptionRegisters {
        m.words(addr + 128 + 4 * i, m.reg(reg))
    }

    m.words(addr + 156, caller)
    m.words(addr + 168, stack)
}

// resumeException honors a handler's modified integer registers and resume
// address while keeping selectors inside the machine's existing descriptor table.
func (m *Machine) resumeException(addr, caller, stack int) int {
    flags := m.word(addr)
    result := 0

    if flags & 2 != 0 {
        for i, reg := range exceptionRegisters[:6] {
            m.set(reg, m.word(addr + 128 + 4 * i))
        }

        result = m.reg(ax)
    }

    if flags & 1 != 0 {
        next, top := m.word(addr + 156), m.word(addr + 168)

        m.set(bp, m.word(addr + 152))
        m.set(eflags, m.word(addr + 164))

        if next != caller || top != stack {
            m.set(ip, next)
            m.set(sp, top)
        }
    }

    return result
}
