package pm

import (
    "bytes"
    "testing"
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
