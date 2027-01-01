package pm

import (
    "testing"
    "time"
)

// TestREXXModuleLookup checks that SAA ordinals resolve to matching flat
// procedures from the selected interpreter, never an arbitrary DLL entry.
func TestREXXModuleLookup(t *testing.T) {
    const (
        start    = 1  // REXX.LIB ordinal for RexxStart.
        register = 17 // REXXAPI.LIB ordinal for RexxRegisterFunctionDll.
        first    = 1  // One-based LX object and export numbering.
        second   = first + 1
        flat     = 1 // PT_32BIT from DosQueryProcType.
        output   = rasterPage
        name     = output + dwordBytes
        textBase = tileBytes
        entry    = dwordBytes // Nonzero offset distinguishes the second export.
        dll      = "C:\\OS2\\DLL\\REGINA.DLL"
        symbol   = "RexxRegisterFunctionDll"
    )

    m := newAPIMachine(t)

    if m.moduleHandle("REXX") != nullHandle || m.moduleHandle("REXXAPI") != nullHandle {
        t.Fatal("advertised an absent interpreter")
    }

    provider := &Image{
        names:   map[string]int{symbol: first, rexxStartName: second},
        entries: []entryPoint{{object: first}, {object: first, offset: entry}},
        objects: []object{{addr: textBase, flags: bigObject | trapPermissions, data: make([]byte, page)}},
    }
    m.Image.libraries = []library{{name: dll, handle: firstDLLHandle, image: provider}}

    if m.moduleHandle("rexx") != rexxModule || m.moduleHandle("REXXAPI.DLL") != rexxAPIModule {
        t.Fatal("missing SAA module handle")
    }

    lookup := params{rexxAPIModule, register, nullPointer, output}

    if m.dosQueryProcType(lookup) != rcOK || m.word(output) != flat ||
        m.dosQueryProcAddr(lookup) != rcOK || m.word(output) != textBase {
        t.Fatal("SAA ordinal did not select the named interpreter export")
    }

    m.putText(name, "REXXSTART", guestPathBytes)

    if m.dosQueryProcAddr(params{rexxModule, lookupByName, name, output}) != rcOK ||
        m.importAt(m.word(output)) == nil {
        t.Fatal("RexxStart bypassed the in-store format check")
    }

    checked := m.word(output)
    invalid := lookup
    invalid[3] = output + page - wordBytes

    if m.dosQueryProcAddr(invalid) != rcInvalidAddress ||
        m.dosQueryProcType(invalid) != rcInvalidAddress || m.word(output) != checked {
        t.Fatal("an invalid procedure output was accepted")
    }

    if m.dosQueryProcAddr(params{rexxModule, start, nullPointer, output}) != rcOK ||
        m.word(output) != checked ||
        m.dosQueryProcAddr(params{rexxAPIModule, lookupByName, name, output}) != rcProcNotFound {
        t.Fatal("wrong RexxStart identity or module")
    }

    provider.objects[0].flags = bigObject | dataPermissions

    if m.dosQueryProcAddr(lookup) != rcProcNotFound || m.dosQueryProcType(lookup) != rcProcNotFound {
        t.Fatal("data export accepted as REXX procedure")
    }

    provider.objects[0].flags = bigObject | trapPermissions
    provider.entries[0].offset = page

    if m.dosQueryProcAddr(lookup) != rcProcNotFound || m.word(output) != checked {
        t.Fatal("out-of-bounds query changed caller output")
    }
}

// TestReginaInStore runs a script, reuses the returned token image and
// checks the response to a token image from a different interpreter.
func TestReginaInStore(t *testing.T) {
    const script = "/* REXX */" + "\r\n" + "return 6 * 7\r\n"

    checkReginaSource(t, script)
}

// checkReginaSource verifies the same script with and without its source.
// Tests return 42 to cross-check RexxStart's SHORT and RXSTRING results.
func checkReginaSource(t *testing.T, script string) {
    t.Helper()

    const (
        start      = 1             // REXX.LIB ordinal for RexxStart.
        unmodified = 0             // Exact start address with no LX fixup addend.
        operand    = 1             // MOV EAX, imm32.
        stackSize  = 2 * tileBytes // Allow space for the C library and interpreter.
        address    = 2 * tileBytes // Second LX object built by importedAddressLX.
        program    = address + dwordBytes
        input      = program + guestPathBytes
        stringSize = 2 * dwordBytes // RXSTRING holds ULONG length and pointer.
        tokens     = input + stringSize
        result     = tokens + stringSize
        code       = result + stringSize
        output     = code + dwordBytes
        capacity   = 256 // OS/2 RXAUTOBUFLEN.
        source     = output + capacity
        expected   = 42 // Both the SHORT and RXSTRING results must agree.
        foreign    = "Unknown token image"
        empty      = 0               // Empty RXSTRING or zero arguments.
        command    = 0               // RXCOMMAND.
        timeout    = 5 * time.Second // Bound interpreter initialization and both runs.
    )

    libs := reginaLibraries(t, privateREXXDirectory(t))
    exe := importedAddressLX("REXX", start, lxOffset32, unmodified)
    data := le.Uint32(exe[lxObjectTable:]) + lxObjectBytes

    le.PutUint32(exe[data:], stackSize)
    le.PutUint32(exe[lxStackOffset:], stackSize)

    m, err := NewWithLibraries("COMMAND.EXE", exe, "", libs)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.budget = interactiveCallLimit
    m.instructions = interactiveInstructions
    m.deadline = time.Now().Add(timeout)

    m.initLibraries()

    if m.network.transport != nil || m.dosQueryProcAddr(params{rexxModule, start, nullPointer, address}) != rcOK ||
        m.word(address) != m.word(m.Image.entry + operand) {
        t.Fatal("expected the same offline interpreter for static and dynamic calls")
    }

    m.putText(program, "ANSWER.CMD", guestPathBytes)
    m.putText(source, foreign, capacity)
    m.words(input, empty, nullPointer, len(foreign), source)

    run := func() int {
        m.words(code, empty)
        m.words(result, capacity, output)
        m.words(output, stringTerminator)

        rc := m.invoke(
            m.word(address),
            empty,
            nullPointer,
            program,
            input,
            nullPointer,
            command,
            nullPointer,
            code,
            result,
        )

        return int(int32(rc))
    }

    if rc := run(); rc != rexxUnreadable || m.word(tokens + dwordBytes) != source {
        t.Fatal("foreign image without source was not rejected intact", rc)
    }

    m.putText(source + capacity, script, len(script) + singleUnit)
    m.words(input, len(script), source + capacity)

    for _, pass := range []string{"source with foreign tokens", "interpreter tokens alone"} {
        rc := run()
        answer := m.textLimit(m.word(result + dwordBytes), m.word(result))

        if rc != rcOK || m.word(code) & wordMask != expected || answer != "42" {
            t.Fatalf("%s returned %d, numeric result %d and text %q", pass, rc, m.word(code), answer)
        }

        if !m.reginaTokens(m.word(tokens + dwordBytes), m.word(tokens)) {
            t.Fatalf("%s did not produce a Regina token image", pass)
        }

        m.words(input, empty, nullPointer)
    }
}

// TestLoadInstalledREXX checks a late DosLoadModule request. An absent
// interpreter must leave the result alone. A compatible interpreter must
// publish SAA handles and must never redirect path-qualified requests.
func TestLoadInstalledREXX(t *testing.T) {
    const (
        name      = 2 * tileBytes // Writable data object in the test executable.
        output    = name + guestPathBytes
        result    = output + dwordBytes
        start     = 1               // RexxStart in REXX.LIB.
        timeout   = 5 * time.Second // Bound the initialization of guest libraries.
        untouched = 0xabcde         // Sentinel outside the HMODULE range.
    )

    dir := privateREXXDirectory(t)
    drive := installedTestDrive(t)
    m, err := drive.StartProgram("APP", "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.budget = interactiveCallLimit
    m.instructions = interactiveInstructions
    m.deadline = time.Now().Add(timeout)
    load := func(module string) int {
        m.putText(name, module, guestPathBytes)

        return m.dosLoadModule(params{nullPointer, noFailureBytes, name, output})
    }

    m.words(output, untouched)

    if load("REXX") != rcModuleNotFound || m.word(output) != untouched {
        t.Fatal("loaded an absent interpreter")
    }

    for file, data := range reginaLibraries(t, dir) {
        if _, err := drive.Put("C:\\LIB\\" + file, data); err != nil {
            t.Fatal(err)
        }
    }

    if load("C:\\OTHER\\REXX.DLL") != rcModuleNotFound || m.word(output) != untouched {
        t.Fatal("redirected a path-qualified request")
    }

    if rc := load("REXX"); rc != rcOK || m.word(output) != rexxModule || !m.moduleLoaded(rexxModule) ||
        m.dosQueryProcAddr(params{rexxModule, start, nullPointer, result}) != rcOK || m.word(result) == nullPointer {
        t.Fatalf("interpreter lookup returned %d, handle %#x", rc, m.word(output))
    }

    count := len(m.Image.libraries)

    if load("rexxapi.dll") != rcOK || m.word(output) != rexxAPIModule || len(m.Image.libraries) != count {
        t.Fatal("registered a second interpreter or returned the wrong API handle")
    }
}
