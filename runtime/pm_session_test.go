package pm

import "testing"

// sessionImage creates an LX program which exits immediately. Only the
// application type bit field differs between the PM and VIO executables.
func sessionImage(name string, graphical bool) []byte {
    const pmRequired = 0x0300 // E32PMAPI in e32_mflags, independent of the loader.

    header, code := returningLX(name, false, page, rcOK)
    image := make([]byte, page + len(code))

    copy(image, header)
    copy(image[page:], code)

    if graphical {
        le.PutUint32(image[lxModuleFlags:], pmRequired)
    }

    return image
}

// TestPresentationTransfer exercises a related DosStartSession on a private
// system, with and without a command grant on the initial PM executable.
func TestPresentationTransfer(t *testing.T) {
    useTestEngine(t)

    for _, commands := range []bool{false, true} {
        checkPresentationTransfer(t, commands)
    }
}

// checkPresentationTransfer verifies that the parent and child keep
// separate CPUs and the parent waits only for its own termination queue.
func checkPresentationTransfer(t *testing.T, commands bool) {
    t.Helper()

    const (
        start      = frameSWP // Private scratch page for the flat STARTDATA.
        size       = 60       // Flat STARTDATA through Reserved.
        session    = start + size
        pid        = session + dwordBytes
        handle     = pid + dwordBytes
        queueName  = handle + dwordBytes
        queue      = "\\QUEUES\\TEST"
        program    = queueName + len(queue) + 1
        background = 1 // SSF_FGBG_BACK.
        fifo       = 0 // QUE_FIFO.
        element    = 0 // First available element.
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    for _, name := range []string{"START", "DISPLAY", "CONSOLE"} {
        image := sessionImage(name, name != "CONSOLE")

        if _, err := drive.Put("C:\\" + name + ".EXE", image); err != nil {
            t.Fatal(err)
        }
    }

    m, err := drive.StartProgram("start", "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if commands {
        if err := m.EnableCommandSession(); err != nil {
            t.Fatal(err)
        }
    }

    m.write(queueName, []byte(queue + "\x00"))

    if rc := m.dosCreateQueue(params{handle, fifo, queueName}); rc != rcOK {
        t.Fatal("DosCreateQueue", rc)
    }

    //Length/Related, FgBg/TraceOpt, title, executable, arguments, queue,
    //environment and InheritOpt/SessionType. The remaining fields are zero.
    m.write(start, make([]byte, size))
    m.words(
        start,
        size | ssfRelatedChild << wordBits,
        background,
        nullPointer,
        program,
        nullPointer,
        queueName,
        nullPointer,
        ssfInheritParent | ssfTypeDefault << wordBits,
    )
    m.write(program, []byte("DISPLAY.EXE\x00"))

    request := params{start, session, pid}

    if !commands && m.startSession(request) != rcAccessDenied {
        t.Fatal("ordinary input unexpectedly acquired a PM launch grant")
    }

    m.process.startingPM = true

    if !commands {
        m.write(program, []byte("CONSOLE.EXE\x00"))

        if rc := m.startSession(request); rc != rcAccessDenied {
            t.Fatal("PM setup granted implicit VIO commands", rc)
        }

        m.write(program, []byte("DISPLAY.EXE\x00"))
    }

    if rc := m.startSession(request); rc != rcOK {
        t.Fatal("related launch", rc)
    }

    link := m.process.relatedPM
    q := m.queues[m.word(handle)]

    if link == nil || link.launcher != m || link.child == m || link.child.command != nil ||
        link.child.network.transport != nil || link.child.process.termination != q ||
        m.word(pid) != firstChildPID || m.word(session) != firstChildPID {
        t.Fatal("related session did not preserve process and permission boundaries")
    }

    if rc := m.startSession(request); rc != rcAccessDenied {
        t.Fatal("replaced a pending PM child", rc)
    }

    poll := params{m.word(handle), nullPointer, nullPointer, nullPointer, element, dcwwNoWait}

    if m.dosReadQueue(poll) != rcQueueEmpty || link.waiting || m.waitPresentation(&dosQueue{owner: m}) {
        t.Fatal("a poll or unrelated queue took over the presentation")
    }

    poll[5] = dcwwWait

    if m.dosReadQueue(poll) != wait || !link.waiting {
        t.Fatal("blocking read did not suspend the launcher")
    }

    m.process.startingPM = false

    if err := link.child.Run(); err != nil {
        t.Fatal(err)
    }

    if !link.child.Stopped() || !m.Stopped() || link.waiting || len(q.entries) != 1 ||
        q.entries[0].pid != firstChildPID || q.entries[0].completion != firstChildPID {
        t.Fatal("missing, duplicate or malformed CHILDINFO")
    }

    if _, err := link.child.SnapshotSystem(); err != nil {
        t.Fatal("explicit system could not be saved", err)
    }
}
