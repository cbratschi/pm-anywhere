package pm

import "strings"

// processState keeps path changes, memory attributes and scheduling decisions
// local to the guest. No host search path, signal or thread is modified.
type processState struct {
    sourceStorage *sessionStorage   // Own the read-only session images until the last launch.
    source        *ChildProgram     // Original executable and DLLs for a new independent PM session.
    sessionID     int               // Host reservation valid only while delivering a user command.
    sessionSlots  int               // Remaining independent starts during the current command.
    startingPM    bool              // Host can transfer an initial presentation to a related PM program.
    relatedPM     *pmSession        // One launcher and its foreground presentation share a virtual drive.
    termination   *dosQueue         // Related sessions report here instead of DosWaitChild.
    programs      map[string][]byte // Original PM candidates from the selected archive, separate from the drive.
    starts        []*SessionStart   // Validated requests in DosStartSession order.
    boot          *bootConfig       // Non-nil only when using an installed system drive.
    profiles      profileStore      // PMSHAPI handles and settings shared by the guest's threads.
    localInfo     bool              // A flat or segmented caller requested the tiled LIS.

    environment    []string     // Explicit CP850-compatible overrides retained across VIO selection.
    codePage       int          // DOS filename and NLS encoding. Zero selects the initial OEM page.
    signalFocus    int          // Nested SIG_SETFOCUS requests for this virtual screen group.
    exitReason     int          // OS/2 TC_EXIT unless a guest signal terminates the process.
    loadedModules  map[int]bool // System modules pinned by DosLoadModule in this process.
    extPath        [3]string    // BEGINLIBPATH, ENDLIBPATH and LIBPATHSTRICT.
    pages          map[int]memoryPages
    fileModes      map[int]int                  // Mutable OPEN_FLAGS for live HFILE values.
    verifyWrites   bool                         // DosSetVerify applies to file writes by this process.
    pools          map[int]*subPool             // Guest DosSubSetMem pools, keyed by allocation base.
    exits          []exitRoutine                // Ordered process termination callbacks.
    exiting        bool                         // EXLST_EXIT transfers control only during termination.
    gettable       map[int]bool                 // OBJ_GETTABLE blocks available to this guest's children.
    queuedSignals  int                          // Undelivered guest signals for thread one.
    inSignal       bool                         // A 16-bit callback may return only to its own trap.
    pendingSignals int                          // Bits indexed by the OS/2 signal numbers.
    signals        [signalFlagC + 1]guestSignal // Legacy dispositions and arguments by OS/2 signal number.
    mustComplete   map[int]int                  // Nesting by guest thread, with ID zero for the main thread.
    critical       criticalSection              // Shared by serial and parallel execution.
    mainSuspended  bool
    activeStack    int // Byte length of the active worker mapping, including its TIB.
}

// extLibraryPath implements the three process-local extended library paths.
// References expand against the previous values without recursive substitution.
func (m *Machine) extLibraryPath(p params, query bool) int {
    const (
        firstSetting  = 1    // BEGINLIBPATH starts the one-based setting table.
        strictSetting = 3    // LIBPATHSTRICT
        maxPath       = 1024 // Characters before the terminating NUL.
    )

    paths := &m.process.extPath

    if p[1] < firstSetting || p[1] > len(paths) {
        return rcInvalidParameter
    }

    slot := &paths[p[1] - firstSetting]

    if query {
        if p[0] == 0 {
            return rcInvalidParameter
        }

        m.putText(p[0], *slot, maxPath + 1)

        return 0
    }

    value := m.text(p[0])

    if p[1] == strictSetting {
        value = strings.ToUpper(value)

        if value != "" && value != "T" && value != "F" {
            return rcInvalidParameter
        }
    } else {
        value = strings.NewReplacer(
            "%BEGINLIBPATH%", paths[0],
            "%ENDLIBPATH%", paths[1],
        ).Replace(value)
    }

    if len([]rune(value)) > maxPath {
        return rcNameTooLong
    }

    *slot = value

    return 0
}

// queryProcType distinguishes 16-bit and 32-bit LX exports and recognizes
// the same virtual system modules as DosQueryProcAddr.
func (m *Machine) queryProcType(p params) int {
    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    const (
        procedure16 = 0 // PT_16BIT
        procedure32 = 1 // PT_32BIT
    )

    kind := procedure32

    if p[0] == rexxModule || p[0] == rexxAPIModule && !m.useREXXServices(p[0]) {
        if m.rexxQuery(p) == nullPointer {
            return rcProcNotFound
        }
    } else if systemModules[p[0]] != "" {
        if m.systemExport(p) == nil {
            if m.farExportKey(p) == "" {
                return rcProcNotFound
            }

            kind = procedure16
        }
    } else {
        if m.Image == nil || p[0] < mainModule || p[0] >= firstDLLHandle + len(m.Image.libraries) {
            return rcInvalidHandle
        }

        image := m.Image

        if p[0] >= firstDLLHandle {
            image = image.libraries[p[0] - firstDLLHandle].image
        }

        ordinal := p[1]

        if ordinal == lookupByName {
            ordinal = image.names[m.text(p[2])]
        }

        if ordinal < 1 || ordinal > len(image.entries) {
            return rcProcNotFound
        }

        entry := image.entries[ordinal - 1]

        if entry.object == 0 {
            return rcProcNotFound
        }

        if image.objects[entry.object - 1].flags & bigObject == 0 {
            kind = procedure16
        }
    }

    m.words(p[3], kind)

    return rcOK
}

// verifyThread checks IDs only within this virtual process tree. Terminated
// tools and threads no longer own an ID even if their results are pending.
func (m *Machine) verifyThread(pid, tid int) int {
    target := m

    if pid != m.word(pib) {
        root := m

        if m.parent != nil {
            root = m.parent
        }

        switch {
            case pid == root.word(pib):
                target = root

            case pid >= 2 && pid < len(root.toolsRunning) + 2:
                target = root.toolsRunning[pid - 2]

            default:
                return rcInvalidPID
        }
    }

    if target == nil || target.stopped {
        return rcInvalidPID
    }

    if tid == pmThreadID ||
        tid != mainThreadID && (tid == target.workerID || target.hasWorker(tid)) {
        return rcOK
    }

    return rcInvalidTID
}

// suspendWorker removes a guest thread from the ready queue. A suspension
// is independent of the thread's pending event or message wait.
func (m *Machine) suspendWorker(id int) int {
    if id == 1 && m.workerID != 0 {
        m.process.mainSuspended = true

        return 0
    }

    for i, w := range m.workers {
        if w.id == id {
            w.suspended = true
            m.blocked = append(m.blocked, w)
            m.workers = append(m.workers[:i], m.workers[i + 1:]...)

            return 0
        }
    }

    for i, w := range m.blocked {
        if w.id == id {
            m.blocked[i].suspended = true

            return 0
        }
    }

    return rcInvalidTID
}
