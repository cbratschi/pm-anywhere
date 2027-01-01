package pm

import (
    "bytes"
    "slices"
    "testing"
)

// TestPrivateServices verifies that settings and REXX registrations are
// local to the process and that shutdown posts only to the caller's queue.
func TestPrivateServices(t *testing.T) {
    const (
        function = rasterPage
        module   = function + 32
        export   = module + 32
    )

    m := newAPIMachine(t)
    other := newAPIMachine(t)

    m.putText(function, "Lookup", 32)
    m.putText(module, "MyLib", 32)
    m.putText(export, "DoLookup", 32)

    if callOrdinal(t, m, "REXXAPI.17", function, module, export) != 0 ||
        m.services.rexx["LOOKUP"].export != "DoLookup" || len(other.services.rexx) != 0 {
        t.Fatal("registration missing or visible to another guest")
    }

    m.putText(function, "LOOKUP", 32)

    if callOrdinal(t, m, "REXXAPI.17", function, module, export) != 10 ||
        callOrdinal(t, m, "REXXAPI.19", function) != 0 ||
        callOrdinal(t, m, "REXXAPI.19", function) != 30 {
        t.Fatal("case-insensitive registration lifetime")
    }

    if callOrdinal(t, m, "PMWIN.873", 1, 2, 19) != 1 ||
        callOrdinal(t, m, "PMWIN.829", 1, 2) != 19 ||
        callOrdinal(t, other, "PMWIN.829", 1, 2) != systemValue(2) ||
        callOrdinal(t, m, "PMWIN.873", 1, 20, 0) != 0 {
        t.Fatal("invalid desktop setting or modified screen size")
    }

    if callOrdinal(t, m, "PMWP.149", 16, 99) != 0 ||
        callOrdinal(t, m, "PMWP.149", 16, 17) == 0 ||
        len(m.queue) != 1 || m.queue[0].event[1] != quit || len(other.queue) != 0 {
        t.Fatal("shutdown escaped the virtual message queue")
    }
}

// TestRexxExecutableFunction checks process ownership, the shared DLL and
// executable namespace, and validation of the guest callback address.
func TestRexxExecutableFunction(t *testing.T) {
    const (
        registerDLL = "REXXAPI.17"
        registerExe = "REXXAPI.18"
        deregister  = "REXXAPI.19"
        query       = "REXXAPI.20"
        callback    = rasterPage
        name        = callback + dwordBytes
        capacity    = rexxNameBytes + singleUnit
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    other := newAPIMachine(t)

    m.putText(name, "GetValue", capacity)
    other.putText(name, "GetValue", capacity)

    if callOrdinal(t, m, registerExe, name, nullPointer) != rexxBadExport ||
        callOrdinal(t, other, registerExe, name, pib) != rexxBadExport ||
        callOrdinal(t, m, registerExe, name, callback) != rcOK {
        t.Fatal("expected only the executable guest pointer to register")
    }

    m.putText(name, "getvalue", capacity)

    if callOrdinal(t, m, query, name) != rcOK || callOrdinal(t, other, query, name) != rexxMissing ||
        callOrdinal(t, m, registerDLL, name, name, name) != rexxDuplicate ||
        m.services.rexx["GETVALUE"].address != callback {
        t.Fatal("an executable registration was lost, replaced or shared across guests")
    }

    if callOrdinal(t, m, deregister, name) != rcOK || callOrdinal(t, m, query, name) != rexxMissing ||
        callOrdinal(t, m, registerDLL, name, name, name) != rcOK ||
        callOrdinal(t, m, registerExe, name, callback) != rexxDuplicate ||
        m.services.rexx["GETVALUE"].address != nullPointer {
        t.Fatal("an executable callback outlived deregistration or replaced a DLL")
    }
}

// TestMasterVolume checks saved and transient MCI settings and rejection
// of invalid levels, devices and unsupported playback commands.
func TestMasterVolume(t *testing.T) {
    const block = rasterPage

    m := newAPIMachine(t)

    m.words(block, 0, 0, 40)

    if callOrdinal(t, m, "MDM.1", 0, 25, 0x3002, block) != 0 {
        t.Fatal("save guest volume")
    }

    m.words(block + 8, 0)

    if callOrdinal(t, m, "MDM.1", 0, 25, 0x1002, block) != 0 ||
        callOrdinal(t, m, "MDM.1", 0, 25, 0x5002, block) != 0 || m.word(block + 4) != 40 ||
        callOrdinal(t, m, "MDM.1", 0, 25, 0x9002, block) != 0 || m.word(block + 4) != 0 {
        t.Fatal("saved and muted guest volumes were confused")
    }

    m.words(block + 8, 101)

    if callOrdinal(t, m, "MDM.1", 0, 25, 0x1002, block) != 5026 ||
        callOrdinal(t, m, "MDM.1", 1, 25, 0x1002, block) != 5001 ||
        callOrdinal(t, m, "MDM.1", 0, 4, 2, block) == 0 {
        t.Fatal("unsupported MCI request succeeded")
    }
}

// TestSwitchEntries switches between two virtual frames, queries a packed
// SWBLOCK and removes the entry before trying to use the stale handle.
func TestSwitchEntries(t *testing.T) {
    const (
        record = rasterPage
        list   = record + 128
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    first := m.frameHWND

    m.words(record, first)
    m.putText(record + 24, "Document", 64)

    handle := callOrdinal(t, m, "PMSHAPI.121", 16, record)

    if handle == 0 || callOrdinal(t, m, "PMSHAPI.125", first, 0) != handle {
        t.Fatal("missing switch entry")
    }

    m.pushFrame()

    if callOrdinal(t, m, "PMSHAPI.131", handle) != 0 || m.frameHWND != first ||
        m.focus != m.clientHWND || m.activeWindow != first {
        t.Fatal("switch failed to restore the represented frame")
    }

    m.putText(record + 24, "Changed", 64)

    if callOrdinal(t, m, "PMSHAPI.123", handle, record) != 0 ||
        callOrdinal(t, m, "PMSHAPI.124", handle, list) != 0 ||
        m.text(list + 24) != "Changed" ||
        callOrdinal(t, m, "PMSHAPI.126", 16, list, 104) != 1 ||
        m.word(list + 4) != handle ||
        m.text(list + 32) != "Changed" || m.word(list + 20) != m.word(pib) {
        t.Fatal("switch list lost the application title or PID")
    }

    if callOrdinal(t, m, "PMSHAPI.129", handle) != 0 ||
        callOrdinal(t, m, "PMSHAPI.131", handle) == 0 {
        t.Fatal("stale switch entry")
    }
}

// TestFrameResourceCleanup destroys a tool with its own switch entries and
// a shared accelerator. A process entry and an unbound table must survive.
func TestFrameResourceCleanup(t *testing.T) {
    const record = rasterPage

    m := newAPIMachine(t)
    m.workerFrame = false
    m.Image.resources = map[resourceID][]byte{
        {rtAccelTable, 9}: {0, 0, 82, 3},
    }
    document := m.Presentation

    m.words(record, 0)

    process := callOrdinal(t, m, "PMSHAPI.121", 16, record)

    m.words(record, document.frameHWND)

    original := callOrdinal(t, m, "PMSHAPI.121", 16, record)

    m.pushFrame()
    m.words(record, m.frameHWND)

    frameEntry := callOrdinal(t, m, "PMSHAPI.121", 16, record)

    m.words(record, m.clientHWND)

    clientEntry := callOrdinal(t, m, "PMSHAPI.121", 16, record)
    shared := callOrdinal(t, m, "PMWIN.776", 16, 0, 9)
    unbound := callOrdinal(t, m, "PMWIN.776", 16, 0, 9)

    if process == 0 || original == 0 || frameEntry == 0 || clientEntry == 0 ||
        shared == 0 || unbound == 0 || shared == unbound {
        t.Fatal("could not create independent frame resources")
    }

    if callOrdinal(t, m, "PMWIN.910", m.clientHWND, wmSetAccelTable, shared, 0) != 1 ||
        callOrdinal(t, m, "PMWIN.910", m.clientHWND, wmQueryAccelTable, 0, 0) != shared {
        t.Fatal("dialog did not install its accelerator")
    }

    if callOrdinal(t, m, "PMWIN.850", 16, shared, document.frameHWND) != 1 ||
        callOrdinal(t, m, "PMWIN.798", 16, document.frameHWND) != shared {
        t.Fatal("could not share the accelerator with the suspended document")
    }

    callOrdinal(t, m, "PMWIN.728", m.frameHWND)

    if len(m.services.switches) != 2 || m.services.switches[process] == nil ||
        m.services.switches[original] == nil || len(m.tables) != 2 {
        t.Fatal("destroying the tool lost a live entry or retained a stale one")
    }

    m.Presentation = document

    callOrdinal(t, m, "PMWIN.728", document.frameHWND)

    if len(m.services.switches) != 1 || m.services.switches[process] == nil ||
        len(m.tables) != 1 || m.tables[unbound] == nil {
        t.Fatal("closing the last frame should release only the shared table and its own entry")
    }
}

// TestDDEConversation executes a guest procedure that returns the message
// number from WM_DDE_INITIATEACK and records synchronous notifications.
func TestDDEConversation(t *testing.T) {
    const (
        base    = rasterPage
        seen    = base + 64
        context = base + 128
        block   = base + 192
    )

    //load the message from the callback stack, store it and return
    code := []byte{0x8b, 0x44, 0x24, 0x08, 0xa3, 0, 0, 0, 0, 0xc3}

    le.PutUint32(code[5:], seen)

    m := newCallbackMachine(t, code)
    m.procs[m.frameHWND] = base
    m.procs[m.clientHWND] = base

    m.words(context, 28)

    if callOrdinal(t, m, "PMWIN.718", m.clientHWND, 0, 0, context) == 0 ||
        m.word(seen) != 0xa0 ||
        callOrdinal(t, m, "PMWIN.720", m.clientHWND, m.frameHWND, 0, 0, context) != 0xa9 ||
        m.word(seen) != 0xa9 || len(m.alloc) != 0 {
        t.Fatal("DDE callback or temporary conversation block")
    }

    m.words(block, 1, 1 << 16, 12 | 16 << 16)

    if callOrdinal(t, m, "PMWIN.719", m.clientHWND, m.frameHWND, 0xa3, block, 2) == 0 ||
        len(m.queue) != 1 || m.queue[0].event != (event{m.clientHWND, 0xa3, m.frameHWND, block}) {
        t.Fatal("DDE data message lost its sender or block")
    }

    m.words(block + 8, 2)

    if callOrdinal(t, m, "PMWIN.719", m.clientHWND, m.frameHWND, 0xa3, block, 0) != 0 ||
        callOrdinal(t, m, "PMWIN.719", 12345, m.frameHWND, 0xa8, 0, 0) != 0 {
        t.Fatal("accepted a malformed data block or foreign window")
    }
}

// fontDialogProbe preserves the original owner between guest dialog turns.
type fontDialogProbe struct {
    t        *testing.T
    m        *Machine
    original *Presentation
    attempts int
}

// choose tries an invalid point size before committing a bold italic font.
func (p *fontDialogProbe) choose(err error) bool {
    const (
        invalidSizeAttempt = iota + 1 // Each visit advances the counter before dispatch.
        validSizeAttempt
    )

    m, t := p.m, p.t

    p.attempts++

    if err != nil || !m.Modal() || m.ModalOwner() != p.original || !m.FixedDialog() {
        t.Fatal("font picker has no owner", err)
    }

    switch p.attempts {
        case invalidSizeAttempt:
            picker := m.modal.font
            family := m.controls[picker.child(didName)]
            style := m.controls[picker.child(didStyle)]
            index := slices.Index(family.items, "Go Mono")

            if index == litNone {
                t.Fatal("missing bundled fixed-pitch family", family.items)
            }

            m.controlMessage(family, lmSelectItem, index, pmTrue)
            picker.preview()

            boldItalic := slices.Index(style.items, "Bold Italic")

            if boldItalic == litNone {
                t.Fatal("missing actual bold italic variant", style.items)
            }

            m.controlMessage(style, lmSelectItem, boldItalic, pmTrue)

            m.titles[picker.child(didSize)] = "0"

        case validSizeAttempt:
            if !m.Disabled[m.modal.font.child(didOK)] {
                t.Fatal("invalid zero point size was accepted")
            }

            m.titles[m.modal.font.child(didSize)] = "14"

        default:
            t.Fatal("font dialog did not close")
    }

    m.post(event{m.clientHWND, command, didOK})

    return true
}

// TestScreenFontDialog uses the PMApp convention of pointing pszFamilyname
// inside FATTRS. A rejected size and a canceled dialog must not commit a font.
func TestScreenFontDialog(t *testing.T) {
    const (
        block = rasterPage
        name  = block + fontNameOffset
        attrs = block + fontAttrsOffset

        //the point size in FIXED, the em in logical pixels and the nominal size in decipoints
        initialEm       = 12 // 9 points at 96 dpi.
        selectedPoints  = 14
        expectedEm      = 19
        expectedNominal = 140
    )

    m := newAPIMachine(t)
    original := m.Presentation

    m.words(block, fontDialogBytes, m.clientHWND)
    m.words(block + fontFamilyOffset, name, normalPoints << wordBits, fntsCenter | fntsInitFromFAttrs)
    m.words(attrs, fontAttrsBytes)
    m.putText(name, "WarpSans", fontNameBytes)
    m.words(block + fontCapacityOffset, fontNameBytes)

    probe := fontDialogProbe{t: t, m: m, original: original}
    m.yieldUI = probe.choose

    handle := callOrdinal(t, m, "PMCTLS.2", hwndDesktop, m.clientHWND, block)
    font := m.fontAttributes(attrs, initialEm)

    if handle == nullHandle || m.Presentation != original || m.word(block + fontResultOffset) != didOK ||
        m.word(block + fontPointsOffset) != selectedPoints << wordBits ||
        font.Name != "Go Mono" || !font.Bold || !font.Italic || font.Size() != expectedEm ||
        m.word(block + fontNominalOffset) & wordMask != expectedNominal {
        t.Fatal("incorrect FONTDLG output", handle, font)
    }

    metrics := font.Metrics()

    if !metrics.Fixed || !metrics.Italic || !metrics.Bold || metrics.Source != "Go Mono Bold Italic" {
        t.Fatal("FONTDLG returned a substitute", metrics.Source)
    }

    before := m.read(attrs, fontAttrsBytes)
    m.yieldUI = func(error) bool {
        m.post(event{m.clientHWND, closeMsg})

        return true
    }

    handle = callOrdinal(t, m, "PMCTLS.2", hwndDesktop, m.clientHWND, block)

    if handle == nullHandle || m.word(block + fontResultOffset) != didCancel ||
        !bytes.Equal(m.read(attrs, fontAttrsBytes), before) {
        t.Fatal("cancel changed the selected font")
    }
}
