package pm

import (
    "testing"
    "time"
)

// TestPMSystemValues verifies the input assignments and timers visible
// through WinQuerySysValue. Expected packed words are independent PMWIN
// fixtures, with the mouse message or virtual key in the low USHORT.
func TestPMSystemValues(t *testing.T) {
    const (
        query          = "PMWIN.829" // WinQuerySysValue
        set            = "PMWIN.873" // WinSetSysValue
        requestedDelay = 235         // Guest preference in milliseconds.
    )

    m := newAPIMachine(t)
    expected := map[int]int{
        svDblClkTime:      500,
        svAlarm:           pmTrue,
        svCursorRate:      500,
        svFirstScrollRate: scrollInitialDelay,
        svScrollRate:      scrollRepeatDelay,
        svWarningFreq:     880,
        svNoteFreq:        1760,
        svErrorFreq:       440,
        svCMouseButtons:   3,
        svMousePresent:    pmTrue,
        svCIconTextLines:  1,
        svBeginDrag:       0x414,
        svSingleSelect:    0x413,
        svOpen:            0x73,
        svContextMenu:     0x416,
        svTextEdit:        0x00200413,
        svSelectKB:        0x10,
        svOpenKB:          0x1e,
        svContextMenuKB:   0x00080029,
        svContextHelpKB:   0x20,
        svTextEditKB:      0x00080028,
    }

    for index, want := range expected {
        if got := callOrdinal(t, m, query, hwndDesktop, index); got != want {
            t.Errorf("SV %d returned %#x, want %#x", index, got, want)
        }
    }

    if callOrdinal(t, m, set, hwndDesktop, svMenuRollDownDelay, requestedDelay) != pmTrue ||
        callOrdinal(t, m, query, hwndDesktop, svMenuRollDownDelay) != requestedDelay ||
        systemValue(svMenuRollDownDelay) == requestedDelay {
        t.Fatal("the delay setting did not remain local to the guest")
    }

    for _, index := range []int{svReservedFirst1, svCxScreen, svPointerLevel, svCTimers, svCSysValues} {
        if callOrdinal(t, m, set, hwndDesktop, index, requestedDelay) != pmFalse {
            t.Errorf("accepted a write to read-only or reserved SV %d", index)
        }
    }
}

// TestEntryInsertMode checks the previous value returned by EM_SETINSERTMODE
// and the shared flag queried by other controls in the same application.
func TestEntryInsertMode(t *testing.T) {
    m := newAPIMachine(t)
    field := standardControl{dialogItem: dialogItem{Class: wcEntryField}}
    combo := standardControl{dialogItem: dialogItem{Class: wcComboBox}}
    query := params{hwndDesktop, svInsertMode}

    previous, handled := m.controlMessage(&field, emSetInsertMode, pmTrue, nullPointer)

    if !handled || previous != pmFalse || m.winQuerySysValue(query) != pmTrue {
        t.Fatal("entry did not switch to insert mode")
    }

    previous, handled = m.controlMessage(&combo, emSetInsertMode, pmFalse, nullPointer)

    if !handled || previous != pmTrue || m.winQuerySysValue(query) != pmFalse {
        t.Fatal("combo did not restore overwrite mode")
    }
}

// TestPMDisplayLevels checks live hide counts, nested requests and the
// timer capacity a guest can still allocate for its object windows.
func TestPMDisplayLevels(t *testing.T) {
    const (
        query   = "PMWIN.829" // WinQuerySysValue
        pointer = "PMWIN.881" // WinShowPointer
        caret   = "PMWIN.880" // WinShowCursor
        create  = "PMWIN.715" // WinCreateCursor
        setPos  = 0x8000      // CURSOR_SETPOS must retain the hide count.
        width   = 1           // One-pel text insertion cursor.
        height  = 12          // Logical text height in pels.
        nested  = 2           // Both hide requests must be paired.
        timerID = 7           // Arbitrary guest timer identity.
        period  = 25          // Timer interval in milliseconds.
    )

    m := newAPIMachine(t)
    owner := m.clientHWND

    for range nested {
        callOrdinal(t, m, pointer, hwndDesktop, pmFalse)
    }

    if !m.PointerHidden() || callOrdinal(t, m, query, hwndDesktop, svPointerLevel) != nested {
        t.Fatal("lost a nested pointer hide")
    }

    for range nested + 1 {
        callOrdinal(t, m, pointer, hwndDesktop, pmTrue)
    }

    if m.PointerHidden() || callOrdinal(t, m, query, hwndDesktop, svPointerLevel) != visibleLevel {
        t.Fatal("pointer show underflow")
    }

    if callOrdinal(t, m, create, owner, 0, 0, width, height) != pmTrue ||
        callOrdinal(t, m, query, hwndDesktop, svCursorLevel) != initialCursorLevel ||
        callOrdinal(t, m, caret, owner, pmFalse) != pmTrue ||
        callOrdinal(t, m, create, owner, width, height, 0, 0, setPos) != pmTrue ||
        callOrdinal(t, m, query, hwndDesktop, svCursorLevel) != nested {
        t.Fatal("moving the caret lost the nested hide level")
    }

    for range nested {
        if callOrdinal(t, m, caret, owner, pmTrue) != pmTrue {
            t.Fatal("rejected a matching cursor show")
        }
    }

    if callOrdinal(t, m, caret, owner, pmTrue) != pmFalse ||
        callOrdinal(t, m, query, hwndDesktop, svCursorLevel) != visibleLevel {
        t.Fatal("accepted a redundant cursor show")
    }

    window := m.next()
    start := params{nullHandle, window, timerID, period}
    remaining := callOrdinal(t, m, query, hwndDesktop, svCTimers)
    m.parents[window] = hwndObject
    m.procs[window] = rasterPage

    if remaining != maxQueuedMessages ||
        m.winStartTimer(start) != timerID || m.winStartTimer(start) != timerID ||
        callOrdinal(t, m, query, hwndDesktop, svCTimers) != remaining - 1 ||
        m.winStopTimer(start) != pmTrue ||
        callOrdinal(t, m, query, hwndDesktop, svCTimers) != remaining {
        t.Fatal("timer replacement or release changed the free slot count")
    }
}

// TestVirtualSystemInfo checks the Warp version and compares QSV memory and
// time fields with the guest heap, OS/2 uptime counter and Unix epoch.
func TestVirtualSystemInfo(t *testing.T) {
    const (
        first    = qsvVersionMajor
        apiMajor = 20 // Warp 4.52 reports API version 20.45.
        apiMinor = 45
        last     = qsvVirtualAddressLimit
        values   = rasterPage
        size     = (last - first + 1) * dwordBytes
        output   = values + size
        uptime   = 37 * time.Second // Keep boot-relative ticks distinct from wall time.
    )

    m := newAPIMachine(t)
    m.timerOrigin = time.Now().Add(-uptime)
    value := func(index int) int {
        return m.word(values + (index - first) * dwordBytes)
    }

    before := time.Now().Unix()
    query := params{first, last, values, size}

    if rc := m.dosQuerySysInfo(query); rc != rcOK {
        t.Fatal(rc)
    }

    after := time.Now().Unix()
    epoch := int64(value(qsvTimeHigh)) << dwordBits | int64(uint32(value(qsvTimeLow)))

    if value(qsvVersionMajor) != apiMajor || value(qsvVersionMinor) != apiMinor {
        t.Fatal("unexpected OS/2 API version", value(qsvVersionMajor), value(qsvVersionMinor))
    }

    if epoch < before || epoch > after ||
        value(qsvMSCount) < int(uptime.Milliseconds()) ||
        value(qsvMSCount) > m.winGetCurrentTime(params{}) {
        t.Fatal("wall clock and boot-relative clocks disagree")
    }

    lowBlock := min(maxAllocationBytes, heapBytes)
    highBlock := virtualAddressLimit - tileAddressLimit
    residentHeapBytes := max(0, physicalMemory - systemResidentBytes)

    if value(qsvTotPhysMem) != physicalMemory ||
        value(qsvTotResMem) + value(qsvTotAvailMem) != physicalMemory ||
        value(qsvMaxPrMem) != lowBlock || value(qsvMaxShMem) != lowBlock ||
        value(qsvMaxHighPrMem) != highBlock || value(qsvMaxHighShMem) != highBlock ||
        value(qsvVirtualAddressLimit) * bytesPerMiB != virtualAddressLimit || value(qsvNumProcessors) != m.Processors() ||
        value(qsvMaxProcesses) != maxChildProcesses + 1 {
        t.Fatal("inconsistent virtual machine capacities")
    }

    if m.allocatePages(output, page, false) != rcOK ||
        m.dosQuerySysInfo(query) != rcOK || value(qsvTotAvailMem) != residentHeapBytes - page ||
        m.freePages(m.word(output)) != rcOK || m.dosQuerySysInfo(query) != rcOK ||
        value(qsvTotAvailMem) != residentHeapBytes {
        t.Fatal("QSV_TOTAVAILMEM did not track the guest allocation")
    }

    if nativeHeap {
        //native capacity follows actual RAM instead of the portable paging budget
        return
    }

    //model full resident allocations without committing their backing store
    m.alloc[heap] = maxAllocationBytes
    m.alloc[heap + maxAllocationBytes] = residentHeapBytes - maxAllocationBytes

    const exhausted = 0 // No free physical RAM beyond the resident allocation budget.

    if m.allocatePages(output, page, false) != rcOK ||
        m.word(output) != heap + residentHeapBytes ||
        m.dosQuerySysInfo(query) != rcOK || value(qsvTotAvailMem) != exhausted ||
        value(qsvMaxPrMem) != heapBytes - residentHeapBytes - page ||
        m.freePages(m.word(output)) != rcOK {
        t.Fatal("a virtual page above guest RAM changed the physical memory count")
    }
}

// TestSharedHeapGaps checks unequal parent and child mappings at the same
// address. Only a gap available in both address spaces can hold shared data.
func TestSharedHeapGaps(t *testing.T) {
    const (
        middle     = heap + heapBytes / 2
        parentSize = 2 * page
    )

    parent := Machine{alloc: map[int]int{middle: parentSize}}
    child := Machine{parent: &parent, alloc: map[int]int{heap: page, middle: page}}

    free, largest := child.availableMemory(lowMemory, true)
    private, _ := child.availableMemory(lowMemory, false)

    if free != heapBytes - parentSize - page || largest != min(maxAllocationBytes, heapBytes / 2 - page) ||
        private != heapBytes - 2 * page {
        t.Fatalf("inconsistent heap gaps: shared %d, largest %d, private %d", free, largest, private)
    }
}
