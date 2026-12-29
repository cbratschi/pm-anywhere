package pm

import "testing"

// borderPoint leaves one guard word on each side of a guest WPOINT.
// borderMarker dirties both halves of each LONG to detect SHORT writes.
const (
    borderPoint  = rasterPage + dwordBytes
    borderMarker = 0x4d1ecafe
)

// checkFrameBorder sends the query through the receiver's queue context
// and checks both guest LONGs independently of frame layout calculations.
func checkFrameBorder(t *testing.T, m *Machine, frame, xMetric, yMetric int) {
    t.Helper()

    const sendMsg = "PMWIN.920" // WinSendMsg.

    want := pair{systemValue(xMetric), systemValue(yMetric)}
    sender := m.Presentation

    m.words(rasterPage, borderMarker, borderMarker, borderMarker, borderMarker)

    rc := callOrdinal(t, m, sendMsg, frame, wmQueryBorderSize, borderPoint, unusedParam)
    got := m.gpiPoint(borderPoint)

    if rc != pmTrue || got != want || m.Presentation != sender ||
        m.word(rasterPage) != borderMarker || m.word(borderPoint + pointBytes) != borderMarker {
        t.Fatalf("frame %#x returned %d, border %v, want %v with intact guards and sender", frame, rc, got, want)
    }
}

// TestFrameBorderFlags checks the distinct standard, embedded and secondary
// frame flags. Title and menu heights must never enter a WPOINT.
func TestFrameBorderFlags(t *testing.T) {
    const (
        createStd = "PMWIN.908" // WinCreateStdWindow.
        flags     = borderPoint + pointBytes + dwordBytes
        controls  = fcfTitleBar | fcfMenu | fcfSysMenu
    )

    m := newAPIMachine(t)

    m.words(flags, controls | fcfSizeBorder)

    main := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, flags, systemClassPrefix | wcMLE)

    m.words(flags, controls | fcfBorder)

    child := callOrdinal(t, m, createStd, m.clientHWND, wsVisible, flags)

    m.words(flags, controls | fcfDlgBorder)

    other := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, flags)

    if m.previous == nil || m.previous.frameHWND != main || m.previous.childFrame(child) == nil ||
        other != m.frameHWND || other == main {
        t.Fatal("the standard frames did not retain independent clients")
    }

    checkFrameBorder(t, m, main, svCxSizeBorder, svCySizeBorder)
    checkFrameBorder(t, m, child, svCxBorder, svCyBorder)
    checkFrameBorder(t, m, other, svCxDlgFrame, svCyDlgFrame)
}

// TestFrameBorderStyles checks a manual frame and an owned WC_FRAME with
// FS_BORDER, whose bit in the FCF namespace would select a dialog border.
func TestFrameBorderStyles(t *testing.T) {
    const (
        ownerID = 81 // Distinct application-assigned desktop frame IDs.
        toolID  = 82
        rect    = borderPoint + pointBytes + dwordBytes
    )

    m := newAPIMachine(t)
    main := m.winCreateWindow(params{
        hwndDesktop, systemClassPrefix | wcFrame, nullPointer, wsVisible | fsSizeBorder,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, nullHandle, hwndTop, ownerID,
    })
    tool := m.winCreateWindow(params{
        hwndDesktop, systemClassPrefix | wcFrame, nullPointer, wsVisible | fsBorder | fsNoMoveWithOwner,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, main, hwndTop, toolID,
    })
    beforeFlags := m.frameFlags
    size, pos := m.frameBounds()

    m.words(rect, 0, 0, apiSurfaceExtent, apiSurfaceExtent)

    client := m.gpiRect(rect)

    checkFrameBorder(t, m, main, svCxSizeBorder, svCySizeBorder)
    checkFrameBorder(t, m, tool, svCxBorder, svCyBorder)

    afterSize, afterPos := m.frameBounds()

    if !m.manualFrame || m.frameFlags != beforeFlags || afterSize != size || afterPos != pos ||
        m.frameBorderFlags(main) != fcfSizeBorder ||
        m.winCalcFrameRect(params{main, rect, pmTrue}) != pmTrue || m.gpiRect(rect) != client {
        t.Fatal("the border query changed manual frame geometry")
    }
}

// TestFrameBorderOwner checks a desktop tool opened from a standard frame
// with either a stock client or a guest-registered client procedure.
func TestFrameBorderOwner(t *testing.T) {
    const (
        flags  = borderPoint + pointBytes + dwordBytes
        name   = flags + dwordBytes
        toolID = 39 // Application-assigned tool window identifier.
    )

    for _, class := range []int{systemClassPrefix | wcMLE, name} {
        m := newCallbackMachine(t, nil)
        m.imports = []boundImport{{flatExport: &flatExport{name: "FrameClient", call: registryDialogProc}}}

        m.words(flags, fcfTitleBar | fcfSizeBorder)
        m.write(name, []byte("Client\x00"))
        m.winRegisterClass(params{pmAnchor, name, trapAddress(0)})

        main := m.winCreateStdWindow(params{hwndDesktop, wsVisible, flags, class})
        client := m.clientHWND
        tool := m.winCreateWindow(params{
            hwndDesktop, systemClassPrefix | wcFrame, nullPointer, wsVisible | fsBorder,
            0, 0, apiSurfaceExtent, apiSurfaceExtent, main, hwndTop, toolID,
        })

        if m.frameHWND != main || m.clientHWND != client || m.manualFrame || m.owners[tool] != main ||
            m.systemClasses[tool] != wcFrame || m.winQueryWindowPtr(params{tool, qwpProc}) == nullPointer {
            t.Fatalf("tool lost its class or replaced the frame of client %#x", class)
        }

        checkFrameBorder(t, m, main, svCxSizeBorder, svCySizeBorder)
        checkFrameBorder(t, m, tool, svCxBorder, svCyBorder)
    }
}

// TestFrameBorderDialog verifies that WinDefDlgProc uses frame processing
// for a dialog template. Direct WinDefWindowProc must leave WPOINT alone.
func TestFrameBorderDialog(t *testing.T) {
    m := newAPIMachine(t)
    raw := registryDialog(nil, wsVisible | fsDlgBorder)
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}
    root := m.loadDialog(params{hwndDesktop, hwndDesktop, nullPointer, nullHandle, registryDialogID})
    query := params{root, wmQueryBorderSize, borderPoint, unusedParam}

    checkFrameBorder(t, m, root, svCxDlgFrame, svCyDlgFrame)
    m.words(borderPoint, borderMarker, borderMarker)

    if m.winDefWindowProc(query) != pmFalse || m.gpiPoint(borderPoint) != (pair{borderMarker, borderMarker}) {
        t.Fatal("WinDefWindowProc handled a frame-only query")
    }

    if m.winDefDlgProc(query) != pmTrue || m.frameBorderFlags(root) != fcfDlgBorder ||
        m.gpiPoint(borderPoint) != (pair{systemValue(svCxDlgFrame), systemValue(svCyDlgFrame)}) {
        t.Fatal("WinDefDlgProc did not report the dialog border")
    }
}

// TestFrameBorderSubclass exercises the original WC_FRAME procedure through
// a guest call, including delegation and both ways to remove a subclass.
func TestFrameBorderSubclass(t *testing.T) {
    const flags = borderPoint + pointBytes

    m := newCallbackMachine(t, nil)
    subclass := trapAddress(0)
    m.imports = []boundImport{{flatExport: &flatExport{name: "FrameOverride", call: registryDialogProc}}}

    m.words(flags, fcfBorder)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, flags})
    original := m.winQueryWindowPtr(params{frame, qwpProc})

    if original == nullPointer || original == m.defaultProc || m.importAt(original) == nil ||
        m.winSubclassWindow(params{frame, subclass}) != original ||
        m.send(frame, wmQueryBorderSize, borderPoint, unusedParam) != wmQueryBorderSize {
        t.Fatal("the subclass did not receive the query first")
    }

    if m.invoke(original, frame, wmQueryBorderSize, borderPoint, unusedParam) != pmTrue ||
        m.gpiPoint(borderPoint) != (pair{systemValue(svCxBorder), systemValue(svCyBorder)}) ||
        m.invoke(original, frame, wmHitTest, unusedParam, unusedParam) != htNormal {
        t.Fatal("the saved frame procedure lost its class or default behavior")
    }

    if m.winSubclassWindow(params{frame, original}) != subclass || m.procs[frame] != nullPointer ||
        m.winSetWindowPtr(params{frame, qwpProc, subclass}) != pmTrue ||
        m.winSetWindowPtr(params{frame, qwpProc, original}) != pmTrue || m.procs[frame] != nullPointer {
        t.Fatal("restoring the saved address did not restore class dispatch")
    }

    checkFrameBorder(t, m, frame, svCxBorder, svCyBorder)
}

// TestFrameBorderValidation rejects non-frame styles, missing selectors and
// incomplete output storage before writing either component of WPOINT.
func TestFrameBorderValidation(t *testing.T) {
    const (
        short = rasterPage + page - dwordBytes // Only x would fit.
        flags = borderPoint + pointBytes
    )

    m := newAPIMachine(t)

    m.words(flags, fcfTitleBar)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible | fsTaskList, flags})
    m.values[pair{m.clientHWND, qwlStyle}] = fsBorder

    m.words(borderPoint, borderMarker, borderMarker)

    if m.send(frame, wmQueryBorderSize, borderPoint, unusedParam) != pmFalse ||
        m.send(m.clientHWND, wmQueryBorderSize, borderPoint, unusedParam) != pmFalse ||
        m.gpiPoint(borderPoint) != (pair{borderMarker, borderMarker}) {
        t.Fatal("a non-frame or unrelated style produced a border")
    }

    m.frameFlags |= fcfBorder

    m.words(short, borderMarker)

    if m.send(frame, wmQueryBorderSize, nullPointer, unusedParam) != pmFalse ||
        m.send(frame, wmQueryBorderSize, short, unusedParam) != pmFalse || m.word(short) != borderMarker {
        t.Fatal("an incomplete WPOINT was accepted or partly overwritten")
    }
}
