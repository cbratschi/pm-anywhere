package pm

import "fmt"

// exceptionAPI dispatches a software exception or unwinds registered guest
// handlers on the current thread. CPU backend faults remain host diagnostics.
func (m *Machine) exceptionAPI(api string, p params) int {
    unwind := api == "DosUnwindException"
    report := p[0]
    head := tib
    target := 0

    if m.workerID != 0 {
        head = m.workerTIB
    }

    if unwind {
        target, report = p[0], p[2]
    } else if report == 0 {
        return rcInvalidParameter
    }

    if report != 0 && m.word(report + 16) > 4 {
        return rcInvalidParameter
    }

    //reserve both packed records above any arguments pushed by invoke
    stack := m.reg(sp)
    context := (stack - 224) &^ 3
    caller := m.word(stack)

    if report == 0 {
        report = context + 176

        m.words(report, 0xc0000026, 0, 0, caller, 0)
    }

    flags := m.word(report + 4)

    if unwind {
        flags |= 2

        if target == 0 {
            flags |= 4
        }
    }

    m.words(report + 4, flags)

    if m.word(report + 12) == 0 {
        m.words(report + 12, caller)
    }

    m.saveExceptionContext(context, caller, stack + 4)

    record := m.word(head)
    seen := make(map[int]bool)

    for record != 0 && record != 0xffffffff && record != target {
        if record & 3 != 0 || seen[record] || len(seen) >= 256 {
            return rcInvalidParameter
        }

        seen[record] = true
        next, handler := m.word(record), m.word(record + 4)

        if handler == 0 {
            return rcInvalidParameter
        }

        result := m.callExceptionHandler(handler, report, record, context)

        if unwind {
            m.words(head, next)
        } else if result == 0xffffffff && flags & 1 == 0 {
            return m.resumeException(context, caller, stack + 4)
        } else if result != 0 {
            return rcInvalidParameter
        }

        record = next
    }

    if !unwind {
        panic(fmt.Errorf("unhandled guest exception %#x at %#x", m.word(report), m.word(report + 12)))
    }

    if target != 0 && target != record {
        return rcInvalidParameter
    }

    if p[1] != 0 {
        m.set(ip, p[1])
        m.set(sp, stack + 4)
    }

    return 0
}

// handleException dispatches a software exception or unwinds registered guest
// handlers on the current thread. CPU backend faults remain host diagnostics.
func (m *Machine) handleException(p params, unwind bool) int {
    report := p[0]
    head := tib
    target := 0

    if m.workerID != 0 {
        head = m.workerTIB
    }

    if unwind {
        target, report = p[0], p[2]
    } else if report == 0 {
        return rcInvalidParameter
    }

    if report != 0 && m.word(report + 16) > 4 {
        return rcInvalidParameter
    }

    //reserve both packed records above any arguments pushed by invoke
    stack := m.reg(sp)
    context := (stack - 224) &^ 3
    caller := m.word(stack)

    if report == 0 {
        report = context + 176

        m.words(report, 0xc0000026, 0, 0, caller, 0)
    }

    flags := m.word(report + 4)

    if unwind {
        flags |= 2

        if target == 0 {
            flags |= 4
        }
    }

    m.words(report + 4, flags)

    if m.word(report + 12) == 0 {
        m.words(report + 12, caller)
    }

    m.saveExceptionContext(context, caller, stack + 4)

    record := m.word(head)
    seen := make(map[int]bool)

    for record != 0 && record != 0xffffffff && record != target {
        if record & 3 != 0 || seen[record] || len(seen) >= 256 {
            return rcInvalidParameter
        }

        seen[record] = true
        next, handler := m.word(record), m.word(record + 4)

        if handler == 0 {
            return rcInvalidParameter
        }

        result := m.callExceptionHandler(handler, report, record, context)

        if unwind {
            m.words(head, next)
        } else if result == 0xffffffff && flags & 1 == 0 {
            return m.resumeException(context, caller, stack + 4)
        } else if result != 0 {
            return rcInvalidParameter
        }

        record = next
    }

    if !unwind {
        panic(fmt.Errorf("unhandled guest exception %#x at %#x", m.word(report), m.word(report + 12)))
    }

    if target != 0 && target != record {
        return rcInvalidParameter
    }

    if p[1] != 0 {
        m.set(ip, p[1])
        m.set(sp, stack + 4)
    }

    return 0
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
