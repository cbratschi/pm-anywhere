package pm

import (
    "bytes"
    "testing"
)

// TestMessageCatalog checks a pair of short-index MKMSGF v2 messages,
// including a nonzero first ID, a truncated index and a reversed range.
func TestMessageCatalog(t *testing.T) {
    //the first record starts at byte 35 and the second at byte 40
    const header = "\xffMKMSGF\x00TST\x02\x00\x07\x00\x01\x02\x00\x1f\x00" +
        "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
    const (
        first    = 7
        catalog  = header + "\x23\x00\x28\x00HOK\r\nHHelp\r\n"
        reversed = header + "\x28\x00\x23\x00HOK\r\nHHelp\r\n"
    )

    data, rc := catalogMessage([]byte(catalog), first)

    if rc != rcOK || string(data) != "OK\r\n" {
        t.Fatal("first message", rc, string(data))
    }

    data, rc = catalogMessage([]byte(catalog), first + 1)

    if rc != rcOK || string(data) != "Help\r\n" {
        t.Fatal("last message", rc, string(data))
    }

    if _, rc := catalogMessage([]byte(catalog), first - 1); rc != rcMessageNotFound {
        t.Fatal("missing message", rc)
    }

    for _, damaged := range []string{"", header, reversed} {
        if _, rc := catalogMessage([]byte(damaged), first); rc != rcMessageFormat {
            t.Fatal("malformed catalog", rc)
        }
    }
}

// TestQueryAppType checks the requested file, including a DLL and a
// nonexecutable configuration file. A failed query preserves the output.
func TestQueryAppType(t *testing.T) {
    const (
        name       = rasterPage
        result     = name + guestPathBytes
        executable = 0x4000 // FAPPTYP_32BIT with no window preference.
        library    = 0x4010 // FAPPTYP_32BIT | FAPPTYP_DLL
    )

    m := newAPIMachine(t)

    for file, data := range map[string][]byte{
        "TEST.EXE": addressTestLX("TEST", false),
        "TEST.DLL": addressTestLX("LIB", true),
        "TEST.INI": []byte("[settings]\r\n"),
    } {
        if _, err := m.Drive.Put(file, data); err != nil {
            t.Fatal(err)
        }
    }

    query := func(file string) int {
        m.putText(name, file, guestPathBytes)

        return m.dosQueryAppType(params{name, result})
    }

    if query("test") != rcOK || m.word(result) != executable ||
        query("test.dll") != rcOK || m.word(result) != library ||
        query("test.ini") != rcInvalidEXESignature || query("missing") != rcFileNotFound ||
        m.word(result) != library {
        t.Fatal("DosQueryAppType returned the running application's type or changed the result on failure")
    }
}

// TestDosGetMessage checks MSG.6 with guest pointers. The true entry
// removes the hidden segment DWORD on both success and failure, leaves
// the return address intact and writes no uncounted trailing NUL.
func TestDosGetMessage(t *testing.T) {
    const (
        ordinal      = "MSG.6"
        name         = rasterPage
        actual       = name + guestPathBytes
        target       = actual + dwordBytes
        capacity     = 256 // Room for the complete localized diagnostic.
        stack        = rasterPage + page - 2 * dwordBytes
        hidden       = 0 // No linked message segment.
        noValues     = 0
        untouched    = 0xce // Marker beyond the last counted message byte.
        defaultFile  = "OSO001.MSG"
        fileNotFound = 2 // SYS0002.
        missingFile  = "MISSING.MSG"
        german       = "de-CH"
        first        = 7 // The short-index catalog below has entries 7 and 8.
        fixture      = "\xffMKMSGF\x00TST\x02\x00\x07\x00\x01\x02\x00\x1f\x00" +
            "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
            "\x23\x00\x28\x00EOK\r\nWCheck\r\n"
    )

    m := newAPIMachine(t)
    checkText := func(file string, id, limit, expected int, want string) {
        t.Helper()

        m.putText(name, file, guestPathBytes)
        m.write(target, bytes.Repeat([]byte{untouched}, capacity))
        m.set(sp, stack)
        m.words(stack, traps, hidden)

        status := callOrdinal(t, m, ordinal, hidden, nullPointer, noValues, target, limit, id, name, actual)

        if status != expected || m.reg(sp) != stack + dwordBytes || m.word(m.reg(sp)) != traps {
            t.Fatalf("%s %d status %d, stack %#x", file, id, status, m.reg(sp))
        }

        n := m.word(actual)

        if n >= capacity || decode(m.read(target, n)) != want || m.read(target + n, singleUnit)[0] != untouched {
            t.Fatalf("%s %d returned %d bytes, expected %q", file, id, n, want)
        }
    }

    checkText(defaultFile, fileNotFound, capacity, rcOK, "SYS0002: The system cannot find the file specified.\r\n")
    checkText(missingFile, first, capacity, rcMessageUnavailable, "SYS0318: The message file cannot be opened.\r\n")

    m.SystemLanguage = german

    checkText(defaultFile, fileNotFound, capacity, rcOK, "SYS0002: Die angegebene Datei wurde nicht gefunden.\r\n")
    checkText(missingFile, first, capacity, rcMessageUnavailable, "SYS0318: Die Nachrichtendatei kann nicht geöffnet werden.\r\n")

    if _, err := m.Drive.Put(defaultFile, []byte(fixture)); err != nil {
        t.Fatal(err)
    }

    checkText(defaultFile, first, capacity, rcOK, "TST0007: OK\r\n")
    checkText(defaultFile, first + 1, capacity, rcOK, "TST0008: Check\r\n")
    checkText(defaultFile, first, len("TST0007"), rcMessageTooLong, "TST0007")
    checkText(defaultFile, fileNotFound, capacity, rcMessageNotFound, "SYS0317: Die angeforderte Nachricht wurde nicht gefunden.\r\n")
}

// TestWritableGuestStack verifies the hidden argument removal on an OS/2
// stack allocated with PAG_WRITE alone. Intel data writes imply reads.
func TestWritableGuestStack(t *testing.T) {
    const (
        address    = rasterPage
        name       = address + dwordBytes
        actual     = name + guestPathBytes
        target     = actual + dwordBytes
        capacity   = 256         // Space for the localized system diagnostic.
        hidden     = nullPointer // No linked message segment.
        noValues   = 0
        stackBytes = 2 * dwordBytes // Return address and hidden argument.
    )

    m := newAPIMachine(t)

    if rc := m.dosAllocMem(params{address, page, objTile | pagCommit | writeAccess}); rc != rcOK {
        t.Fatalf("allocate writable stack: %d", rc)
    }

    stack := m.word(address) + page - stackBytes

    m.putText(name, "OSO001.MSG", guestPathBytes)
    m.set(sp, stack)
    m.words(stack, traps, hidden)

    rc := callOrdinal(
        t,
        m,
        "MSG.6",
        hidden,
        nullPointer,
        noValues,
        target,
        capacity,
        rcFileNotFound,
        name,
        actual,
    )

    if rc != rcOK || m.word(actual) <= 0 || m.reg(sp) != stack + dwordBytes || m.word(m.reg(sp)) != traps {
        t.Fatalf("message status %d, length %d, return stack %#x", rc, m.word(actual), m.reg(sp))
    }

    if m.guestBuffer(stack, stackBytes, executeAccess) ||
        m.setMemory(params{m.word(address), page, readAccess}) != rcOK ||
        m.guestBuffer(stack, stackBytes, writeAccess) ||
        m.setMemory(params{m.word(address), page, writeAccess}) != rcOK ||
        !m.guestBuffer(stack, stackBytes, dataPermissions) ||
        m.guestBuffer(stack, stackBytes, executeAccess) {
        t.Fatal("private write permission should allow data reads without instruction fetch")
    }

    if m.setMemory(params{m.word(address), page, writeAccess | pagGuard}) != rcOK ||
        m.guestBuffer(stack, stackBytes, readAccess) ||
        effectivePageFlags(pagShared | writeAccess) & readAccess != 0 {
        t.Fatal("private data permissions bypassed a guard or widened a shared grant")
    }
}
