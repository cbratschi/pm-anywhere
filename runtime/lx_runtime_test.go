package pm

import (
    "bytes"
    "testing"
    "time"
)

// TestLXPrelinkedDLL moves separately prebound code and data into the
// low image area. The retained fixup must replace the old absolute pointer.
func TestLXPrelinkedDLL(t *testing.T) {
    const (
        preferredText = 448 * bytesPerMiB // OS/2 DLL code above the low image region.
        preferredData = 320 * bytesPerMiB // Separately prebound writable data.
        baseOffset    = dwordBytes        // o32_base follows o32_size.
        movOperand    = 1                 // Skip the MOV EAX opcode.
        internal      = 0                 // LX internal reference to the numbered object.
        dataObject    = 2                 // One-based second object in the DLL.
        displacement  = wordBytes         // Nonzero displacement inside the data page.
        library       = "PRELINK.DLL"
    )

    program := addressTestLX("PROGRAM", false)
    header, code := returningLX("PRELINK", true, page, preferredData + displacement)
    base := le.Uint32(header[lxObjectTable:]) + baseOffset
    fixups := le.Uint32(header[lxFixupPages:])
    start := len(header)

    le.PutUint32(header[lxModuleFlags:], lxDLLFlag | lxInternalDone)
    le.PutUint32(header[base:], preferredText)
    le.PutUint32(header[base + lxObjectBytes:], preferredData)
    le.PutUint32(header[lxFixupRecords:], uint32(start))

    header = append(header, lxOffset32, internal)
    header = le.AppendUint16(header, movOperand)
    header = append(header, dataObject)
    header = le.AppendUint16(header, displacement)

    le.PutUint32(header[fixups + dwordBytes:], uint32(len(header) - start))

    dll := make([]byte, page + len(code))

    copy(dll, header)
    copy(dll[page:], code)

    original := bytes.Clone(dll)
    libraries := map[string][]byte{library: dll}
    im, err := link(program, libraries)

    if err != nil {
        t.Fatal(err)
    }

    text, data := im.libraries[0].image.objects[0], im.libraries[0].image.objects[1]
    pointer := int(le.Uint32(text.data[movOperand:]))

    if pointer != data.addr + displacement || text.addr < im.stack ||
        data.addr < text.addr + len(text.data) || data.addr + len(data.data) > imageLimit ||
        !bytes.Equal(original, dll) {
        t.Fatal("wrong prelinked layout, retained fixup or source bytes", text.addr, data.addr, pointer)
    }

    le.PutUint32(dll[lxModuleFlags:], lxDLLFlag)

    if _, err := link(program, libraries); err == nil {
        t.Fatal("accepted an ordinary image extending into reserved process space")
    }
}

// TestObjectTileAccess compares static and runtime aliases for code at the
// second tile of an LX object. The GDT access byte must describe the object
// even when the source address is not at its base.
func TestObjectTileAccess(t *testing.T) {
    const (
        accessByte  = 5 // Segment descriptor access field in the x86 GDT.
        accessWidth = 1 // The access field occupies one byte.
        codeBase    = tileBytes
        beyond      = codeBase + tileBytes + dwordBytes
        readBase    = codeBase + 2 * tileBytes
        writeBase   = readBase + tileBytes
    )

    m := newAPIMachine(t)
    m.Image.objects = []object{
        {addr: codeBase, data: make([]byte, 2 * tileBytes), flags: trapPermissions},
        {addr: readBase, data: make([]byte, page), flags: readAccess},
        {addr: writeBase, data: make([]byte, page), flags: dataPermissions},
    }
    m.Image.aliases = map[int]int{codeBase: firstAliasSelector}
    m.segments = make(map[int]int)

    m.installAliases(m.Image, nil)

    for address, want := range map[int]byte{
        codeBase:  readableCode,
        beyond:    readableCode,
        readBase:  readOnlyData,
        writeBase: writableData,
        heap:      writableData,
    } {
        pointer := m.tilePointer(address)
        selector := pointer >> wordBits
        got := m.read(gdt + selector + accessByte, accessWidth)[0]

        if got != want || m.segment(selector) + pointer & wordMask != address {
            t.Fatalf("tile %#x has pointer %#x and access %#x, want %#x", address, pointer, got, want)
        }
    }
}

// TestOptionalInfoBlocks exercises the independent DosGetInfoBlocks
// outputs used during C runtime initialization and worker startup.
func TestOptionalInfoBlocks(t *testing.T) {
    const (
        output     = rasterPage
        sentinel   = 0xaaaa5555 // Detect partial output on a rejected second pointer.
        worker     = mainThreadID + 1
        workerInfo = rasterPage + page
    )

    m := newAPIMachine(t)

    if m.dosGetInfoBlocks(params{nullPointer, output}) != rcOK || m.word(output) != pib {
        t.Fatal("could not query just the process block")
    }

    m.workerID = worker
    m.workerTIB = workerInfo

    if m.dosGetInfoBlocks(params{output, nullPointer}) != rcOK || m.word(output) != workerInfo {
        t.Fatal("could not query just the active worker block")
    }

    m.words(output, sentinel)

    if m.dosGetInfoBlocks(params{output, nullPointer + 1}) != rcInvalidAddress || m.word(output) != sentinel {
        t.Fatal("invalid process output changed the thread output")
    }
}

// importedAddressLX builds a tiny executable whose MOV EAX operand points
// at one ordinal. Its second object provides the stack and scratch area.
func importedAddressLX(module string, ordinal uint16, kind byte, addend uint16) []byte {
    const placeholder = 0 // The loader replaces the MOV EAX operand.

    header, code := returningLX("ADDRESS", false, page, placeholder)

    return addressFixupLX(header, code, module, ordinal, kind, addend)
}

// addressFixupLX adds an ordinal import to the first MOV EAX in a
// synthetic caller. Its single code page starts after the LX tables.
func addressFixupLX(header, code []byte, module string, ordinal uint16, kind byte, addend uint16) []byte {
    const (
        importCount   = 1    // Module indexes are one-based.
        importOrdinal = 0x01 // NRRTYP references a module and ordinal.
        additive      = 0x04 // NRADD supplies a 16-bit unsigned addend.
        operand       = 1    // Immediate value following MOV EAX.
    )

    pageTable := le.Uint32(header[lxPageTable:])
    fixups := le.Uint32(header[lxFixupPages:])
    records := len(header)

    le.PutUint16(header[pageTable + dwordBytes:], uint16(len(code)))

    header = append(header, kind, importOrdinal | additive)
    header = le.AppendUint16(header, operand)
    header = append(header, importCount)
    header = le.AppendUint16(header, ordinal)
    header = le.AppendUint16(header, addend)

    le.PutUint32(header[lxFixupRecords:], uint32(records))
    le.PutUint32(header[fixups + dwordBytes:], uint32(len(header) - records))
    le.PutUint32(header[lxImportCount:], importCount)
    le.PutUint32(header[lxImportModules:], uint32(len(header)))

    header = append(header, byte(len(module)))
    header = append(header, module...)

    image := make([]byte, page + len(code))

    copy(image, header)
    copy(image[page:], code)

    return image
}

// TestLocalInfoSelector loads the imported selector into ES and reads
// LINFOSEG.tidCurrent across a worker switch. IBM's OS/2 Debugging
// Handbook, Volume 4, table 75, places the thread ID at offset 6.
func TestLocalInfoSelector(t *testing.T) {
    useTestEngine(t)

    const (
        localOrdinal        = 216            // DosLocalInfo, exported as an absolute selector.
        exactSelector       = 0              // No displacement on the absolute import.
        threadOffset        = 6              // LIS_CurThrdID, in bytes.
        typeOffset          = 14             // LIS_ProcType and one reserved byte.
        processType         = 6 * dwordBytes // PIB.pib_ultype.
        presentationManager = 3              // LIS_PT_PRESMGR.
        reservedByte        = 0xab           // Must not be copied from PIB to LIS.
        workerID            = pmThreadID + 1
        workerInfo          = 2 * tileBytes  // Second object, below the guest stack.
        immediateEnd        = 1 + dwordBytes // MOV EAX, selector.
        timeout             = 2 * time.Second
    )

    exe := importedAddressLX("DOSCALLS", localOrdinal, lxOffset32, exactSelector)
    suffix := []byte{
        0x06,       // PUSH ES
        0x8e, 0xc0, // MOV ES, AX
        0x26, 0x0f, 0xb7, 0x05, threadOffset, 0, 0, 0, // MOVZX EAX, word ptr ES:[tidCurrent]
        0x07, // POP ES
        nearReturn,
    }
    pageTable := le.Uint32(exe[lxPageTable:])

    exe = append(exe[:page + immediateEnd], suffix...)

    le.PutUint16(exe[pageTable + dwordBytes:], uint16(len(exe) - page))

    m, err := NewWithLibraries("THREAD.EXE", exe, "", nil)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.budget = interactiveCallLimit
    m.instructions = interactiveInstructions
    m.deadline = time.Now().Add(timeout)

    if !m.process.localInfo || m.invoke(m.Image.entry) != pmThreadID ||
        !m.guestBuffer(lis, wordBytes, readAccess) || m.guestBuffer(lis, wordBytes, writeAccess) ||
        m.guestBuffer(gis, wordBytes, writeAccess) {
        t.Fatal("DosLocalInfo failed to expose a read-only initial thread")
    }

    m.words(pib + processType, presentationManager | reservedByte << byteBits)
    m.initializeThread(workerInfo, workerInfo, workerInfo + page, workerID)

    m.workerID, m.workerTIB = workerID, workerInfo

    m.refreshLocalInfo()

    if m.invoke(m.Image.entry) != workerID || m.word(lis + typeOffset) & wordMask != presentationManager ||
        m.word(tib + tib2Offset) != pmThreadID {
        t.Fatal("worker switch damaged the process type, reserved byte or initial TIB")
    }

    m.workerID, m.workerTIB = mainThreadID, nullPointer

    m.refreshLocalInfo()

    if m.invoke(m.Image.entry) != pmThreadID {
        t.Fatal("resumed caller read the worker's thread ID")
    }
}
