package pm

import "testing"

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
