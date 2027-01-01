package pm

import "testing"

// TestTerminalHelpIsolation checks the virtual VIEW lookup, optional
// volume list, queued snapshot and refusal of unrelated executables.
func TestTerminalHelpIsolation(t *testing.T) {
    const (
        details    = rasterPage
        length     = 72 // 32-bit PROGDETAILS including the initial SWP.
        program    = details + length
        input      = program + guestPathBytes
        result     = input + guestPathBytes
        executable = 16     // PROGDETAILS.pszExecutable
        pmFlags    = 0x4003 // FAPPTYP_32BIT and FAPPTYP_WINDOWAPI.
        original   = "private volume"
        bookPath   = "C:\\BOOKS\\GUIDE BOOK.INF"
    )

    m := newAPIMachine(t)
    start := params{nullHandle, details, input, nullPointer, unusedParam}

    m.write(env, []byte("PATH=C:\\;C:\\OS2;\x00BOOKSHELF=C:\\BOOKS\x00\x00"))
    m.words(details, length)
    m.words(details + executable, program)
    m.putText(program, "view.exe", guestPathBytes)
    m.putText(input, `ABSENT+"guide book" keyword`, guestPathBytes)

    if _, err := m.Drive.Put(bookPath, []byte(original)); err != nil {
        t.Fatal(err)
    }

    if m.winStartApp(start) != nullHandle {
        t.Fatal("a nonterminal started the system viewer")
    }

    m.term = &terminal{windowed: true}

    if m.dosQueryAppType(params{program, result}) != rcOK || m.word(result) != pmFlags ||
        m.winStartApp(start) == nullHandle || m.winStartApp(start) != nullHandle {
        t.Fatal("VIEW was unavailable or replaced a pending request")
    }

    m.Drive.files[bookPath][0]++

    book := m.TakeTerminalHelp()

    if book == nil || book.Name != "GUIDE BOOK.INF" || book.Keyword != "keyword" ||
        string(book.Data) != original || m.TakeTerminalHelp() != nil || m.Drive.HasPath(systemViewer) {
        t.Fatal("VIEW did not transfer one private snapshot")
    }

    for _, name := range []string{"OTHER.EXE", "C:\\ALT\\VIEW.EXE", "..\\VIEW.EXE"} {
        m.putText(program, name, guestPathBytes)

        if m.winStartApp(start) != nullHandle {
            t.Fatal("unexpected executable", name)
        }
    }

    m.putText(program, "view", guestPathBytes)

    if _, err := m.Drive.Put("C:\\VIEW.EXE", []byte("guest-owned")); err != nil {
        t.Fatal(err)
    }

    if m.winStartApp(start) != nullHandle || m.dosQueryAppType(params{program, result}) != rcInvalidEXESignature {
        t.Fatal("system viewer shadowed a guest file")
    }
}
