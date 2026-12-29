package pm

import (
    "bytes"
    "slices"
    "testing"
)

// translateAccel and companion ordinals are the 32-bit Toolkit BSEORD.H
// entries. Keep the table bytes and QMSG in separate scratch buffers.
const (
    translateAccel = "PMWIN.904"
    createAccel    = "PMWIN.713"
    setAccel       = "PMWIN.850"
    destroyAccel   = "PMWIN.723"
    accelTableAt   = rasterPage
    accelQMSG      = rasterPage + page / 2
)

// accelRecord supplies the three USHORT fields of a PMWIN.H ACCEL.
type accelRecord struct {
    flags, key, id int
}

// testAccelTable creates a table from guest bytes without attaching it.
func testAccelTable(t *testing.T, m *Machine, codePage int, rows ...accelRecord) int {
    t.Helper()

    data := le.AppendUint16(nil, uint16(len(rows)))
    data = le.AppendUint16(data, uint16(codePage))

    for _, row := range rows {
        data = le.AppendUint16(data, uint16(row.flags))
        data = le.AppendUint16(data, uint16(row.key))
        data = le.AppendUint16(data, uint16(row.id))
    }

    m.write(accelTableAt, data)

    handle := callOrdinal(t, m, createAccel, pmAnchor, accelTableAt)

    if handle == nullHandle {
        t.Fatal("WinCreateAccelTable rejected the test ACCELTABLE")
    }

    return handle
}

// TestTranslateAccel checks the in-place QMSG update, including an HWND
// change. Only a subsequent WinDispatchMsg may invoke the FID_CLIENT.
func TestTranslateAccel(t *testing.T) {
    const (
        dispatch = "PMWIN.912"
        observer = 0      // Only bound guest callback.
        result   = 0x4312 // Distinguish the client's return from a PM BOOL.
        action   = 0x8201 // The USHORT command ID must not be sign-extended.
        oneCall  = 1
        when     = 470 // QMSG.time in milliseconds.
        x        = -24 // Desktop POINTL, independent of the live pointer.
        y        = 119
        reserved = 0xabcdef01 // Sentinel for the final reserved ULONG.
    )

    m := newCallbackMachine(t, nil)
    table := testAccelTable(t, m, guestCodePage, accelRecord{afChar | kcCtrl, 'r', action})
    m.children[pair{m.frameHWND, fidClient}] = m.clientHWND

    var received []event

    observe := func(_ *Machine, p params) int {
        received = append(received, event{p[0], p[1], p[2], p[3]})

        return result
    }
    m.imports = []boundImport{{flatExport: &flatExport{name: "ObserveAccelerator", call: observe}}}
    m.procs[m.clientHWND] = trapAddress(observer)
    sample := messageSample{time: when + 1, at: pair{y, x}}
    m.lastMessage = sample

    m.post(event{m.clientHWND, wmMouseMove})

    pending := slices.Clone(m.queue)

    m.words(accelQMSG, m.clientHWND, wmChar, kcChar | kcCtrl | singleKey, 'r', when, x, y, reserved)

    if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, table, accelQMSG) != pmTrue ||
        len(received) != 0 || !slices.Equal(m.queue, pending) || m.lastMessage != sample {
        t.Fatal("WinTranslateAccel dispatched the command or changed the queue")
    }

    want := []int{m.frameHWND, command, action, cmdSrcAccelerator, when, x, y, reserved}

    for i, value := range want {
        if got := m.word(accelQMSG + i * dwordBytes); uint32(got) != uint32(value) {
            t.Fatalf("QMSG word %d = %#x, want %#x", i, got, value)
        }
    }

    client := event{m.clientHWND, command, action, cmdSrcAccelerator}

    if callOrdinal(t, m, dispatch, pmAnchor, accelQMSG) != result ||
        len(received) != oneCall || received[0] != client {
        t.Fatal("WinDispatchMsg did not deliver the translated command exactly once")
    }
}

// TestAccelStyles exercises all three WM_CHAR key fields and the separate
// KC_KEYUP, KC_LONEKEY and AF_LONEKEY bits. Unmatched input stays byte exact.
func TestAccelStyles(t *testing.T) {
    const (
        defaultHelp = 0 // Toolkit default help accelerator has cmd zero.
        scanned     = 501
        currency    = 502
        cent437     = 0x9b // The cent sign in the table and queue encodings.
        cent850     = 0xbd
        repeat      = 3 << wordBits // ucrepeat must not leak into the command.
        loneAlt     = kcKeyUp | kcLoneKey | kcVirtualKey
    )

    m := newAPIMachine(t)
    table := testAccelTable(
        t,
        m,
        pcCodePage,
        accelRecord{afVirtualKey | afHelp, vkF1, defaultHelp},
        accelRecord{afVirtualKey | kcAlt | afSysCommand, vkF9, scMinimize},
        accelRecord{afScanCode | kcShift, scanF12, scanned},
        accelRecord{afChar, cent437, currency},
        accelRecord{afVirtualKey | afLoneKey | afSysCommand, vkAlt, scAppMenu},
    )

    for _, tc := range []struct {
        mp1, mp2, message, id int
    }{
        {kcVirtualKey | repeat, vkF1 << wordBits, wmHelp, defaultHelp},
        {kcVirtualKey | kcAlt, vkF9 << wordBits, wmSysCommand, scMinimize},
        {kcScanCode | kcShift | scanF12 << scanShift, noCharacter, command, scanned},
        {kcChar, cent850, command, currency},
        {loneAlt, vkAlt << wordBits, wmSysCommand, scAppMenu},
    } {
        m.words(accelQMSG, m.clientHWND, wmChar, tc.mp1, tc.mp2)

        if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, table, accelQMSG) != pmTrue ||
            m.messageFields(accelQMSG) != (event{m.frameHWND, tc.message, tc.id, cmdSrcAccelerator}) {
            t.Fatalf("failed accelerator %#v, got %#v", tc, m.messageFields(accelQMSG))
        }
    }

    for _, key := range []event{
        {m.clientHWND, wmControl, kcVirtualKey, vkF1 << wordBits},
        {m.clientHWND, wmChar, kcChar, 'x' | vkF1 << wordBits},
        {m.clientHWND, wmChar, kcVirtualKey, vkF9 << wordBits},
        {m.clientHWND, wmChar, kcVirtualKey | kcShift, vkF1 << wordBits},
        {m.clientHWND, wmChar, kcShift | scanF12 << scanShift},
        {m.clientHWND, wmChar, kcVirtualKey | kcKeyUp, vkF1 << wordBits},
        {m.clientHWND, wmChar, kcVirtualKey, vkAlt << wordBits},
        {m.clientHWND, wmChar, kcVirtualKey | kcKeyUp, vkAlt << wordBits},
        {m.clientHWND, wmChar, kcChar, cent437},
    } {
        m.words(accelQMSG, key[:]...)

        before := m.read(accelQMSG, qmsgBytes)

        if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, table, accelQMSG) != pmFalse ||
            !bytes.Equal(before, m.read(accelQMSG, qmsgBytes)) {
            t.Fatalf("unmatched message %#v was consumed or rewritten", key)
        }
    }
}

// TestAccelHandles distinguishes the current window table from a caller's
// explicit one. A stale handle and a short buffer cannot modify the QMSG.
func TestAccelHandles(t *testing.T) {
    const (
        bound = 251
        other = 252
        short = rasterPage + page - dwordBytes // Only hwnd fits on this page.
    )

    m := newAPIMachine(t)
    key := event{m.clientHWND, wmChar, kcVirtualKey | singleKey, vkF11 << wordBits}
    frame := testAccelTable(t, m, guestCodePage, accelRecord{afVirtualKey, vkF11, bound})
    supplied := testAccelTable(t, m, guestCodePage, accelRecord{afVirtualKey, vkF11, other})
    invalid := m.next()

    m.words(accelQMSG, key[:]...)

    if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, nullHandle, accelQMSG) != pmFalse ||
        m.messageFields(accelQMSG) != key ||
        callOrdinal(t, m, setAccel, pmAnchor, frame, m.frameHWND) != pmTrue {
        t.Fatal("missing or newly attached accelerator table handled incorrectly")
    }

    for _, tc := range []struct{ table, want int }{{supplied, other}, {nullHandle, bound}} {
        m.words(accelQMSG, key[:]...)

        if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, tc.table, accelQMSG) != pmTrue ||
            m.messageFields(accelQMSG)[2] != tc.want {
            t.Fatalf("table %#x did not select command %d", tc.table, tc.want)
        }
    }

    m.words(accelQMSG, key[:]...)
    m.words(short, m.clientHWND)

    if callOrdinal(t, m, destroyAccel, supplied) != pmTrue ||
        callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, supplied, accelQMSG) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHAccel ||
        callOrdinal(t, m, translateAccel, pmAnchor, invalid, frame, accelQMSG) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, frame, nullPointer) != pmFalse ||
        callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, frame, short) != pmFalse ||
        m.word(short) != m.clientHWND || m.messageFields(accelQMSG) != key {
        t.Fatal("invalid translation changed memory or reported the wrong error")
    }
}

// TestAccelMenu checks that only a matching, disabled menu item consumes
// the shortcut as WM_NULL. Neither the menu nor its visual state changes.
func TestAccelMenu(t *testing.T) {
    const (
        parent = 61
        item   = 62
        deep   = pmTrue << wordBits // MM_SETITEMATTR searches child menus.
    )

    m := newAPIMachine(t)
    table := testAccelTable(
        t,
        m,
        guestCodePage,
        accelRecord{afChar, 'q', item},
        accelRecord{afVirtualKey | afHelp, vkF1, item},
        accelRecord{afVirtualKey | kcAlt | afSysCommand, vkF9, scMinimize},
    )
    m.Menu = []Menu{{ID: parent, Children: []Menu{{ID: item, attributes: miaDisabled}}}}
    m.children[pair{m.frameHWND, fidMenu}] = m.menuHWND
    m.Context = &ContextMenu{Items: []Menu{{ID: item, attributes: miaDisabled}}}

    m.createFrameControls(m.frameHWND, fcfSysMenu)

    system := m.children[pair{m.frameHWND, fidSysMenu}]
    revision := m.MenuRevision

    m.menuMessage(system, mmSetItemAttr, scMinimize | deep, miaDisabled | miaDisabled << wordBits)

    for _, key := range []event{
        {m.clientHWND, wmChar, kcChar, 'q'},
        {m.clientHWND, wmChar, kcVirtualKey, vkF1 << wordBits},
        {m.clientHWND, wmChar, kcVirtualKey | kcAlt, vkF9 << wordBits},
    } {
        m.words(accelQMSG, key[:]...)

        if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, table, accelQMSG) != pmTrue ||
            m.messageFields(accelQMSG)[1] != wmNull || m.MenuRevision != revision {
            t.Fatalf("disabled accelerator was not consumed for %#v", key)
        }
    }

    m.menuMessage(m.menuHWND, mmSetItemAttr, item | deep, miaDisabled)
    m.words(accelQMSG, m.clientHWND, wmChar, kcChar, 'q')

    if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, table, accelQMSG) != pmTrue ||
        m.messageFields(accelQMSG) != (event{m.frameHWND, command, item, cmdSrcAccelerator}) {
        t.Fatal("a disabled popup item shadowed the enabled frame command")
    }
}

// TestAccelTableOrder checks an explicit table, a frame override and a
// user-installed queue table. A miss in an explicit table stays a miss.
func TestAccelTableOrder(t *testing.T) {
    const (
        frameID = 351
        queueID = 352
    )

    m := newAPIMachine(t)
    queue := testAccelTable(t, m, guestCodePage, accelRecord{afChar, 'k', queueID})
    frame := testAccelTable(t, m, guestCodePage, accelRecord{afChar, 'k', frameID})
    key := event{m.clientHWND, wmChar, kcChar | singleKey, 'k'}

    if callOrdinal(t, m, setAccel, pmAnchor, queue, nullHandle) != pmTrue ||
        callOrdinal(t, m, setAccel, pmAnchor, frame, m.frameHWND) != pmTrue {
        t.Fatal("failed to install accelerator tables")
    }

    m.words(accelQMSG, key[:]...)

    if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, nullHandle, accelQMSG) != pmTrue ||
        m.messageFields(accelQMSG)[2] != frameID {
        t.Fatal("the frame accelerator did not override the queue")
    }

    if id, found := m.Accelerator('k', noVirtualKey, noModifiers); !found || id != frameID {
        t.Fatal("host preflight disagreed with WinTranslateAccel")
    }

    m.words(accelQMSG, key[:]...)

    if callOrdinal(t, m, setAccel, pmAnchor, nullHandle, m.frameHWND) != pmTrue ||
        callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, nullHandle, accelQMSG) != pmTrue ||
        m.messageFields(accelQMSG)[2] != queueID {
        t.Fatal("detaching the frame table did not reveal the queue accelerator")
    }

    misses := testAccelTable(t, m, guestCodePage, accelRecord{afChar, 'x', frameID})

    m.words(accelQMSG, key[:]...)

    if callOrdinal(t, m, translateAccel, pmAnchor, m.frameHWND, misses, accelQMSG) != pmFalse ||
        m.messageFields(accelQMSG) != key {
        t.Fatal("WinTranslateAccel consulted another table after an explicit miss")
    }
}

// TestAccelKeys exercises the native and web Key entry point without
// running the caller's loop. A disabled command consumes its key.
func TestAccelKeys(t *testing.T) {
    const (
        item = 41
        help = 42
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.focus = m.clientHWND
    m.accels[m.frameHWND] = testAccelTable(
        t,
        m,
        guestCodePage,
        accelRecord{afChar | kcCtrl, 'k', item},
        accelRecord{afVirtualKey | afHelp, vkF1, help},
        accelRecord{afScanCode | afSysCommand, scanF12, scClose},
    )
    m.Menu = []Menu{{ID: item, attributes: miaDisabled}}
    m.children[pair{m.frameHWND, fidMenu}] = m.menuHWND

    for _, input := range []struct {
        ch        rune
        vk, flags int
    }{
        {'k', noVirtualKey, kcCtrl},
        {noCharacter, vkF1, noModifiers},
        {noCharacter, vkF12, noModifiers},
        {'x', noVirtualKey, noModifiers},
    } {
        if err := m.Key(input.ch, input.vk, input.flags); err != nil {
            t.Fatal(err)
        }
    }

    want := []event{
        {m.clientHWND, wmHelp, help, cmdSrcAccelerator},
        {m.frameHWND, wmSysCommand, scClose, cmdSrcAccelerator},
        {m.clientHWND, wmChar, kcChar | singleKey, 'x'},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, want) {
        t.Fatalf("key translation posted %#v, want %#v", got, want)
    }
}
