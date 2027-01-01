package pm

import (
    "bytes"
    "testing"
)

// TestREXXExitHandlers exercises a real x86 callback with a signed return
// value. Registration copies user data and prefers the current executable
// over an identically named exit in a DLL.
func TestREXXExitHandlers(t *testing.T) {
    const (
        registerDLL = "REXXAPI.11"
        registerExe = "REXXAPI.12"
        drop        = "REXXAPI.13"
        query       = "REXXAPI.14"
        call        = "REXXAPI.15"
        handler     = rasterPage
        field       = 32 // Enough room for the handler code or one test name.
        name        = handler + field
        module      = name + field
        export      = module + field
        user        = export + field
        result      = user + rexxUserBytes
        flag        = result + rexxUserBytes
        parameter   = flag + dwordBytes
        first       = 0x41424344 // Saved and returned as opaque bytes.
        second      = 0x0058595a
        marker      = 0xbeef0000 // The query writes only the low USHORT.
        ioExit      = 5          // RXSIO.
        trace       = 2          // RXSIOTRC.
    )

    //store the first two arguments through the third and return RXEXIT_RAISE_ERROR
    m := newCallbackMachine(t, []byte{
        0x8b, 0x44, 0x24, 0x0c,
        0x8b, 0x4c, 0x24, 0x04,
        0x89, 0x08,
        0x8b, 0x54, 0x24, 0x08,
        0x89, 0x50, 0x04,
        0xb8, 0xff, 0xff, 0xff, 0xff,
        nearReturn,
    })

    m.putText(name, "Trace", field)
    m.putText(module, "Sample", field)
    m.putText(export, "Callback", field)
    m.words(user, first, second)
    m.words(flag, marker)

    if callOrdinal(t, m, registerExe, name, pib, user) != rxExitBadEntry ||
        callOrdinal(t, m, registerDLL, name, module, export, nullPointer, rxExitNondrop) != rcOK ||
        callOrdinal(t, m, registerExe, name, handler, user) != rexxDuplicate {
        t.Fatal("incorrect validation or duplicate registration")
    }

    m.words(user, second, first)
    m.putText(name, "TRACE", field)

    if callOrdinal(t, m, query, name, nullPointer, flag, result) != rcOK ||
        m.word(flag) != marker | rxExitIsReg || m.word(result) != first || m.word(result + dwordBytes) != second {
        t.Fatal("exit registration did not retain its own eight bytes")
    }

    if callOrdinal(t, m, call, name, nullPointer, ioExit, trace, parameter) != rxExitRaiseError ||
        m.word(parameter) != ioExit || m.word(parameter + dwordBytes) != trace {
        t.Fatal("wrong callback arguments or signed result")
    }

    if callOrdinal(t, m, query, name, module, flag, result) != rcOK ||
        m.word(result) != nullPointer || m.word(result + dwordBytes) != nullPointer ||
        callOrdinal(t, m, drop, name, nullPointer) != rcOK ||
        callOrdinal(t, m, call, name, module, ioExit, trace, parameter) != rxExitRaiseError ||
        callOrdinal(t, m, drop, name, module) != rcOK {
        t.Fatal("module-specific lookup or exit deregistration failed")
    }

    if callOrdinal(t, m, query, name, nullPointer, flag, result) != rexxMissing ||
        m.word(flag) != marker || callOrdinal(t, m, call, name, nullPointer, ioExit, trace, parameter) != rxExitNotHandled {
        t.Fatal("removed handler still visible")
    }
}

// TestREXXExternalFunction checks the interpreter-to-function argument
// order, the separate USHORT result and resolution of guest exports only.
func TestREXXExternalFunction(t *testing.T) {
    const (
        registerDLL = "REXXAPI.17"
        registerExe = "REXXAPI.18"
        drop        = "REXXAPI.19"
        call        = "REXXAPI.21"
        handler     = rasterPage
        field       = 32 // Separate executable bytes, ASCIIZ names and RXSTRINGs.
        name        = handler + field
        module      = name + field
        export      = module + field
        queue       = export + field
        arguments   = queue + field
        result      = arguments + rexxStringBytes
        status      = result + rexxStringBytes
        marker      = 0x76540000 // Adjacent high USHORT must not change.
        lowStatus   = 0x5678     // Low half of the callback's MOV EAX immediate.
        count       = 1          // A single RXSTRING argument.
        first       = 1          // One-based LX object and entry table indexes.
    )

    //return argument count and queue address through the fifth argument
    m := newCallbackMachine(t, []byte{
        0x8b, 0x4c, 0x24, 0x14,
        0x8b, 0x44, 0x24, 0x08,
        0x89, 0x01,
        0x8b, 0x54, 0x24, 0x10,
        0x89, 0x51, 0x04,
        0xb8, 0x78, 0x56, 0x34, 0x12,
        nearReturn,
    })

    m.putText(name, "answer", field)
    m.putText(module, "Sample", field)
    m.putText(export, "GetAnswer", field)
    m.putText(queue, "Q", field)
    m.words(arguments, len("Q"), queue)
    m.words(status, marker)

    invoke := func() int {
        m.words(result, field, queue)

        return callOrdinal(t, m, call, name, count, arguments, status, result, queue)
    }

    if invoke() != rexxMissing || callOrdinal(t, m, registerExe, name, handler) != rcOK ||
        callOrdinal(t, m, call, name, count, nullPointer, status, result, queue) != rexxBadType ||
        m.word(status) != marker || invoke() != rcOK || m.word(status) != marker | lowStatus ||
        m.word(result) != count || m.word(result + dwordBytes) != queue {
        t.Fatal("SAA function arguments or status were corrupted")
    }

    if callOrdinal(t, m, drop, name) != rcOK ||
        callOrdinal(t, m, registerDLL, name, module, export) != rcOK || invoke() != rexxBadModule {
        t.Fatal("unavailable guest DLL was accepted")
    }

    provider := &Image{
        names:   map[string]int{"GETANSWER": first},
        entries: []entryPoint{{object: first}},
        objects: []object{{addr: handler, flags: bigObject | dataPermissions, data: make([]byte, page)}},
    }
    m.Image.libraries = []library{{name: "C:\\SAMPLE.DLL", image: provider, handle: firstDLLHandle}}

    if invoke() != rexxBadExport {
        t.Fatal("an exported data object was callable")
    }

    m.Image.libraries[0].image = nil

    if invoke() != rexxBadExport {
        t.Fatal("an unresolved module was callable")
    }

    m.Image.libraries[0].image = provider
    provider.objects[0].flags = bigObject | trapPermissions

    if invoke() != rcOK || m.word(result) != count || m.word(result + dwordBytes) != queue {
        t.Fatal("uppercase DLL function export failed")
    }
}

// TestREXXNameBytes checks the SAA limit in guest code page bytes. A
// full-length accented name takes more bytes when translated into UTF-8.
func TestREXXNameBytes(t *testing.T) {
    const (
        name     = rasterPage
        handler  = name + rexxNameBytes + dwordBytes
        accented = 0x82 // CP850 lowercase e with acute accent.
        upper    = 0x90 // CP850 uppercase E with acute accent.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    data := bytes.Repeat([]byte{accented}, rexxNameBytes)

    m.write(name, append(data, stringTerminator))

    if m.rexxRegisterFunctionExe(params{name, handler}) != rcOK {
        t.Fatal("registration counted host UTF-8 bytes")
    }

    m.write(name, append(bytes.Repeat([]byte{upper}, rexxNameBytes), stringTerminator))

    if m.rexxQueryFunction(params{name}) != rcOK {
        t.Fatal("could not look up the original CP850 name")
    }

    m.write(name, append(data, accented, stringTerminator))

    if m.rexxQueryFunction(params{name}) != rexxBadType ||
        m.rexxRegisterFunctionExe(params{name, handler}) != rexxBadType {
        t.Fatal("truncated a long name to an existing entry")
    }
}
