package pm

import "testing"

// addressTestLX builds two zero-filled LX objects and an ordinal-zero
// resident name. The DLL has no entry points and loads above the executable.
func addressTestLX(name string, dll bool) []byte {
    const (
        table           = 0xb0 // Immediately after the fixed LX header.
        objects         = 2    // Text and data, each one page with a gap between objects.
        resident        = table + objects * lxObjectBytes
        textObject      = 1 // One-based table numbers in the LX header.
        dataObject      = 2
        objectBase      = dwordBytes // o32_base follows o32_size.
        objectFlags     = objectBase + dwordBytes
        nameLengthBytes = 1 // LX Pascal strings have an unsigned byte length.
        terminatorBytes = 1 // Zero count terminates the name and entry lists.
    )

    end := resident + nameLengthBytes + len(name) + wordBytes
    image := make([]byte, end + terminatorBytes)

    le.PutUint32(image[lxSignature:], lxLittleEndian)
    le.PutUint32(image[lxPageSize:], page)
    le.PutUint32(image[lxObjectTable:], table)
    le.PutUint32(image[lxObjectCount:], objects)
    le.PutUint32(image[lxResidentNames:], resident)

    if dll {
        le.PutUint32(image[lxModuleFlags:], lxDLLFlag)
        le.PutUint32(image[lxEntryTable:], uint32(end))
    } else {
        le.PutUint32(image[lxEntryObject:], textObject)
        le.PutUint32(image[lxStackObject:], dataObject)
        le.PutUint32(image[lxStackOffset:], page)
    }

    for i, access := range []int{readAccess | executeAccess, readAccess | writeAccess} {
        obj := image[table + i * lxObjectBytes:]

        le.PutUint32(obj, page)
        le.PutUint32(obj[objectBase:], uint32((i + 1) * tileBytes))
        le.PutUint32(obj[objectFlags:], uint32(access | bigObject))
    }

    image[resident] = byte(len(name))

    copy(image[resident + nameLengthBytes:], name)

    return image
}

// TestQueryModFromEIP resolves actual linked object addresses, including a
// DLL with a different resident name and a zero-filled final byte.
func TestQueryModFromEIP(t *testing.T) {
    const (
        query      = "DOSCALLS.360"
        app        = "PROGRAM"
        dll        = "INTERNAL"
        renamed    = "LIBRARY.DLL"
        handle     = rasterPage
        index      = handle + dwordBytes
        offset     = index + dwordBytes
        name       = offset + dwordBytes
        first      = 0 // DosQueryModFromEIP numbers objects from zero.
        second     = first + 1
        start      = 0 // No offset from the mapped object base.
        inside     = page / 2
        last       = page - 1
        guard      = 0x5afabac0            // Detect incomplete writes on failure.
        split      = rasterPage + page - 1 // Only the first byte is mapped.
        terminator = 1                     // Include the ASCIIZ terminator in BuffLen.
    )

    m := newAPIMachine(t)
    im, err := link(addressTestLX(app, false), map[string][]byte{renamed: addressTestLX(dll, true)})

    if err != nil {
        t.Fatal(err)
    }

    m.Image = im
    m.Name = "C:\\PRIVATE\\RENAMED.EXE"
    lib := im.libraries[0].image

    type addressCase struct {
        module                       *Image
        label                        string
        handle, object, displacement int
    }

    cases := []addressCase{
        {im, app, mainModule, first, start},
        {im, app, mainModule, second, inside},
        {lib, dll, firstDLLHandle, first, start},
        {lib, dll, firstDLLHandle, second, last},
    }

    for _, c := range cases {
        address := c.module.objects[c.object].addr + c.displacement

        m.words(handle, guard, guard, guard, guard)

        rc := callOrdinal(t, m, query, handle, index, len(c.label) + terminator, name, offset, address)

        if rc != rcOK || m.word(handle) != c.handle || m.word(index) != c.object ||
            m.word(offset) != c.displacement || m.text(name) != c.label {
            t.Fatalf("query %#x returned %d, module %d, object %d, offset %d, name %q",
                address, rc, m.word(handle), m.word(index), m.word(offset), m.text(name))
        }
    }

    m.words(handle, guard, guard, guard, guard)

    for _, address := range []int{im.entry + page, lib.objects[second].addr + page, rasterPage, traps} {
        if rc := callOrdinal(t, m, query, handle, index, guestPathBytes, name, offset, address); rc != rcInvalidAddress {
            t.Fatalf("accepted address outside a loaded object %#x, rc %d", address, rc)
        }
    }

    for _, args := range [][]int{
        {nullPointer, index, guestPathBytes, name, offset, im.entry},
        {handle, split, guestPathBytes, name, offset, im.entry},
        {handle, index, len(app), name, offset, im.entry},
        {handle, index, guestPathBytes, split, offset, im.entry},
        {handle, index, guestPathBytes, name, split, im.entry},
    } {
        if rc := callOrdinal(t, m, query, args...); rc != rcInvalidParameter {
            t.Fatalf("invalid result buffer %v returned %d", args, rc)
        }
    }

    if m.word(handle) != guard || m.word(index) != guard || m.word(offset) != guard || m.word(name) != guard {
        t.Fatal("failed module lookup changed an output field")
    }

    im.residentName = ""

    if rc := callOrdinal(t, m, query, handle, index, guestPathBytes, name, offset, im.entry); rc != rcOK ||
        m.text(name) != "RENAMED" {
        t.Fatalf("unexpected missing-name fallback %q, rc %d", m.text(name), rc)
    }
}
