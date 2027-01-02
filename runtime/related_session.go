package pm

import (
    "strings"
    "time"

    "pmanywhere/internal/hostfile"
)

// ssfRelatedChild is SSF_RELATED_CHILD in STARTDATA.Related. Independent
// PM applications have a separate host-controlled session reservation.
const ssfRelatedChild = 1

// relatedProgram searches the guest current directory and PATH for a
// program. Even an explicit path must pass the command session's C: policy.
func (m *Machine) relatedProgram(name string) *ChildProgram {
    if program := m.sessionProgram(name); program != nil {
        return program
    }

    if strings.ContainsAny(name, ":/\\") {
        return nil
    }

    value := m.environmentValue("PATH")

    if value == nullPointer {
        return nil
    }

    for dir := range strings.SplitSeq(m.pathText(value), ";") {
        if dir == "" {
            continue
        }

        if program := m.sessionProgram(strings.TrimRight(dir, "\\/") + "\\" + name); program != nil {
            return program
        }
    }

    return nil
}

// startRelatedSession validates a background request on the virtual drive.
// The parent owns the termination queue. Only command sessions and the
// initial PM presentation can supply a matching execution context.
func (m *Machine) startRelatedSession(p params, program string) int {
    const (
        //flat STARTDATA offsets in bytes, including adjacent USHORT fields
        modeOffset        = 4  // FgBg and TraceOpt.
        inputsOffset      = 16 // PgmInputs.
        queueOffset       = 20 // TermQ.
        environmentOffset = 24 // Environment.
        optionsOffset     = 28 // InheritOpt and SessionType.
        ssfBackground     = 1  // SSF_FGBG_BACK with SSF_TRACEOPT_NONE.
    )

    data := p[0]

    if m.Child != nil || m.parent != nil || m.word(data + modeOffset) != ssfBackground ||
        m.word(data + optionsOffset) != ssfInheritParent | ssfTypeDefault << wordBits {
        return rcAccessDenied
    }

    name, ok := m.sessionText(m.word(data + queueOffset))

    if !ok {
        return rcInvalidParameter
    }

    queue := m.namedQueue(strings.ToUpper(name))

    if queue == nil || queue.owner != m {
        return rcQueueNameNotFound
    }

    var args string

    if input := m.word(data + inputsOffset); input != nullPointer {
        args, ok = m.sessionText(input)

        if !ok {
            return rcInvalidParameter
        }
    }

    tool := m.relatedProgram(program)

    if tool == nil {
        return rcFileNotFound
    }

    if m.process.startingPM {
        //a PM root with command access may also be a graphical launcher
        var views hostfile.Scope

        defer views.Close()

        image, err := m.Drive.fileView(tool.Name, &views)

        if err != nil {
            return rcReadFault
        }

        kind, err := lxAppType(image)

        if err != nil {
            return rcBadEXEFormat
        }

        if kind == app32Bit | windowAPI {
            return m.launchPresentation(p, tool.Name, args, m.word(data + environmentOffset), queue)
        }
    }

    if m.command == nil {
        return rcAccessDenied
    }

    child, rc := m.newTool(tool, args, m.word(data + environmentOffset), false)

    if rc != rcOK {
        return rc
    }

    if rc := m.queueTool(child, nullPointer); rc != rcOK {
        return rc
    }

    child.process.termination = queue

    m.command.related++

    //each related session has its own process, so its PID is also a unique SID
    pid := child.word(pib)

    m.words(p[1], pid)
    m.words(p[2], pid)

    return rcOK
}

// advanceSessions gives related programs a CPU turn. A blocking queue
// read waits only for a child reporting to that same queue. Closing and
// recreating a queue cannot redirect an existing child's completion.
func (m *Machine) advanceSessions(waiting *dosQueue, block bool) {
    for {
        var wake time.Time

        pending := false
        runnable := false

        for slot, child := range m.toolsRunning {
            if child == nil || child.process.termination == nil {
                continue
            }

            queue := child.process.termination
            ready := child.advanceTool()

            if child.stopped {
                m.completeSession(child)

                m.toolsRunning[slot] = nil

                m.command.related--

                child.Close()

                continue
            }

            if queue == waiting {
                pending = true
            }

            if ready.IsZero() {
                runnable = true
            } else if wake.IsZero() || ready.Before(wake) {
                wake = ready
            }
        }

        if !block || !pending || len(waiting.entries) != 0 {
            return
        }

        if !runnable {
            m.waitUntilReady(wake)
        }
    }
}

// completeSession posts CHILDINFO to the original termination queue.
// The two USHORTs are the session ID followed by the exit code. A queue
// recreated under the same name cannot receive an earlier completion.
func (m *Machine) completeSession(child *Machine) {
    queue := child.process.termination

    if queue == nil || queue.owner != m {
        return
    }

    pid := child.word(pib)
    info := pid & wordMask | (child.ExitCode & wordMask) << wordBits

    queue.enqueue(queueEntry{
        pid:        pid,
        size:       dwordBytes,
        completion: info,
    })
}
