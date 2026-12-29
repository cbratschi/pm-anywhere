package pm

import "testing"

// PMHELP.H identifiers for the synthetic help table. The EXE and DLL
// deliberately share every identifier except their resulting panel IDs.
const (
    testHelpTable   = 17
    testHelpSub     = 32
    testHelpWindow  = 129
    testHelpField   = 43
    testHelpPointer = 0xffff0000 | testHelpTable // MAKEULONG(id, 0xffff).
    testHelpLoad    = 0x225                      // HM_LOAD_HELP_TABLE
    testHelpCreate  = 0x226                      // HM_CREATE_HELP_TABLE
)

// initTableHelp passes an independent 32-bit HELPINIT to WinCreateHelpInstance.
// Only cb, phtHelpTable and hmodHelpTableModule are supplied by this caller.
func initTableHelp(t *testing.T, m *Machine, table, module int) int {
    t.Helper()

    const (
        initBytes  = 44 // One 32-bit field per HELPINIT member.
        tableField = 12 // cb, ulReturnCode and pszTutorialName precede phtHelpTable.
    )

    m.write(rasterPage, make([]byte, initBytes))
    m.words(rasterPage, initBytes)
    m.words(rasterPage + tableField, table, module)

    return callOrdinal(t, m, "HELPMGR.51", pmAnchor, rasterPage)
}

// checkTablePanel verifies the same lookup used for WM_HELP without needing
// a private HLP file, marker spelling or host controls in the test.
func checkTablePanel(t *testing.T, m *Machine, hwnd, item int, want uint16) {
    t.Helper()

    h := m.services.help[hwnd]

    if h == nil {
        t.Fatal("missing Help Manager instance")
    }

    if got := m.tablePanel(h.table, testHelpWindow, item); got != want {
        t.Fatalf("help instance %d, item %d resolved to %d, expected %d", hwnd, item, got, want)
    }
}

// TestHelpTableMemory checks packed pointers, optional subitem words and
// live updates. A terminator can lie at the end of readable guest memory.
func TestHelpTableMemory(t *testing.T) {
    const (
        table       = rasterPage + 64        // Beyond the initialization record.
        sub         = rasterPage + page - 16 // Eight words ending at the page boundary.
        subField    = 10                     // Second subitem's panel ID in the packed fixture.
        initial     = 88
        updated     = 89
        general     = 72
        noControl   = 0   // Extended help for the window.
        otherWindow = 128 // First table record, before the target window.
        row         = 8   // sizeof(HELPTABLE) with word packing.
        pointer     = 2   // Unaligned PHELPSUBTABLE after idAppWindow.
        panel       = 6   // idExtPanel after the four-byte pointer.
    )

    m := newAPIMachine(t)

    m.putShort(table, otherWindow)
    m.putShort(table + row, testHelpWindow)
    m.words(table + row + pointer, sub)
    m.putShort(table + row + panel, general)
    m.words(table + 2 * row, 0, 0)
    //three-word records contain one application value, here a decoy field ID
    m.write(sub, []byte{3, 0, 42, 0, 87, 0, testHelpField, 0, testHelpField, 0, initial, 0, 90, 0, 0, 0})

    h := initTableHelp(t, m, table, nullHandle)

    checkTablePanel(t, m, h, testHelpField, initial)
    checkTablePanel(t, m, h, noControl, general)

    m.putShort(sub + subField, updated)

    checkTablePanel(t, m, h, testHelpField, updated)

    other := initTableHelp(t, m, nullPointer, nullHandle)

    if callOrdinal(t, m, "HELPMGR.56", other, table) != pmTrue ||
        callOrdinal(t, m, "PMWIN.920", h, testHelpCreate, table, unusedParam) != rcOK {
        t.Fatal("could not install an application help table")
    }

    checkTablePanel(t, m, other, testHelpField, updated)

    //unreadable replacements must not discard a valid table or fault the CPU
    const outside = rasterPage + page

    if callOrdinal(t, m, "HELPMGR.56", h, outside) != pmFalse ||
        callOrdinal(t, m, "PMWIN.920", other, testHelpCreate, outside, unusedParam) == rcOK {
        t.Fatal("accepted an unmapped help table")
    }

    checkTablePanel(t, m, h, testHelpField, updated)

    m.words(table + row + pointer, outside)

    checkTablePanel(t, m, other, testHelpField, general)
}

// testHelpResources returns RT_HELPTABLE and RT_HELPSUBTABLE bytes like
// the output of the OS/2 resource compiler, including a short terminator.
func testHelpResources(general, field byte) map[resourceID][]byte {
    return map[resourceID][]byte{
        {rtHelpTable, testHelpTable}:  {testHelpWindow, 0, testHelpSub, 0, 0xff, 0xff, general, 0, 0, 0},
        {rtHelpSubTable, testHelpSub}: {2, 0, testHelpField, 0, field, 0, 0, 0},
    }
}

// TestHelpTableModule checks that a DLL's window and control tables stay
// together during initialization and explicit table changes on two HWNDs.
func TestHelpTableModule(t *testing.T) {
    const (
        exePanel  = 70
        exeField  = 71
        dllPanel  = 80
        dllField  = 81
        noControl = 0 // Window's extended help, independent of focus.
        missing   = firstDLLHandle + 1
        invalidID = 1 << wordBits // One more than WinLoadHelpTable accepts.
    )

    m := newAPIMachine(t)
    dll := &Image{resources: testHelpResources(dllPanel, dllField)}
    m.Image.resources = testHelpResources(exePanel, exeField)
    m.Image.libraries = []library{{name: "C:\\TOPICS.DLL", handle: firstDLLHandle, image: dll}}

    h := initTableHelp(t, m, testHelpPointer, firstDLLHandle)
    other := initTableHelp(t, m, testHelpPointer, nullHandle)

    checkTablePanel(t, m, h, noControl, dllPanel)
    checkTablePanel(t, m, h, testHelpField, dllField)
    checkTablePanel(t, m, other, testHelpField, exeField)

    if callOrdinal(t, m, "HELPMGR.55", h, testHelpTable, nullHandle) != pmTrue ||
        callOrdinal(t, m, "PMWIN.920", other, testHelpLoad, testHelpPointer, firstDLLHandle) != rcOK {
        t.Fatal("failed to replace an existing help resource")
    }

    checkTablePanel(t, m, h, testHelpField, exeField)
    checkTablePanel(t, m, other, testHelpField, dllField)

    if callOrdinal(t, m, "HELPMGR.55", h, invalidID, nullHandle) != pmFalse ||
        callOrdinal(t, m, "HELPMGR.55", nullHandle, testHelpTable, mainModule) != pmFalse ||
        callOrdinal(t, m, "PMWIN.920", other, testHelpLoad, testHelpPointer, missing) == rcOK {
        t.Fatal("invalid resource, instance or module was accepted")
    }

    checkTablePanel(t, m, other, testHelpField, dllField)

    //a library can be installed before the application has a table
    const (
        zeroID  = 0 // WinLoadHelpTable permits the full USHORT range.
        zeroRef = 0xffff0000 | zeroID
    )

    deferred := initTableHelp(t, m, zeroRef, nullHandle)

    if deferred == nullHandle || m.word(rasterPage + dwordBytes) != rcOK ||
        callOrdinal(t, m, "HELPMGR.55", deferred, testHelpTable, firstDLLHandle) != pmTrue {
        t.Fatal("could not install a table after initialization")
    }

    checkTablePanel(t, m, deferred, testHelpField, dllField)

    //MAKEULONG(0, 0xffff) names a real resource when one exists
    m.Image.resources[resourceID{rtHelpTable, zeroID}] = m.Image.Resource(rtHelpTable, testHelpTable)
    atZero := initTableHelp(t, m, zeroRef, nullHandle)

    checkTablePanel(t, m, atZero, testHelpField, exeField)

    if callOrdinal(t, m, "HELPMGR.55", deferred, zeroID, nullHandle) != pmTrue {
        t.Fatal("rejected executable help table zero")
    }

    checkTablePanel(t, m, deferred, testHelpField, exeField)
}
