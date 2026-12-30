package pm

import "testing"

// TestLargeLXAddressSpace links a sparse image across the previous 32 MiB
// boundary. A relocated DLL and its code protection must survive alongside
// the actual process descriptors, trap tile, VIO screen and first heap block.
func TestLargeLXAddressSpace(t *testing.T) {
    useTestEngine(t)

    const (
        formerBoundary = 32 << 20 // Original exclusive limit for all LX objects.
        dataBase       = formerBoundary - page
        dataSize       = 2 * page   // Second data page occupies the old descriptor address.
        baseOffset     = dwordBytes // o32_base follows o32_size.
        marker         = 0x157ac0de // Distinguish a surviving data write from zero fill.
    )

    image := addressTestLX("MEMORY", false)
    table := int(le.Uint32(image[lxObjectTable:]))
    data := image[table + lxObjectBytes:]

    le.PutUint32(data, dataSize)
    le.PutUint32(data[baseOffset:], dataBase)

    libs := map[string][]byte{"HIGH.DLL": addressTestLX("HIGH", true)}
    m, err := NewWithLibraries("MEMORY.EXE", image, "", libs)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.words(formerBoundary, marker)
    m.consoleDevice()

    libraryCode := m.Image.libraries[0].image.objects[0].addr

    if libraryCode < dataBase + dataSize ||
        !m.guestBuffer(libraryCode, page, readAccess | executeAccess) ||
        m.guestBuffer(libraryCode, page, writeAccess) {
        t.Fatal("wrong relocated DLL range or permissions")
    }

    if m.allocatePages(dataBase, page, false) != rcOK ||
        m.word(dataBase) != heap || m.word(formerBoundary) != marker {
        t.Fatal("VIO or heap overlaps the linked image")
    }

    if !m.guestBuffer(formerBoundary, page, writeAccess) ||
        m.guestBuffer(formerBoundary, page, executeAccess) ||
        m.guestBuffer(traps, page, writeAccess) {
        t.Fatal("wrong permissions after mapping the process regions")
    }
}

// TestLXProcessBoundary verifies the complete rounded object fits before
// the descriptor table. Check the last valid page and an overrun by one byte.
func TestLXProcessBoundary(t *testing.T) {
    const baseOffset = dwordBytes // o32_base follows o32_size.

    image := addressTestLX("EDGE", false)
    table := int(le.Uint32(image[lxObjectTable:]))
    data := image[table + lxObjectBytes:]

    le.PutUint32(data[baseOffset:], gdt - page)

    if _, err := Load(image); err != nil {
        t.Fatal(err)
    }

    le.PutUint32(data, page + 1)

    if _, err := Load(image); err == nil {
        t.Fatal("accepted a mapping over the process descriptors")
    }

    _, _, displayBytes := diveGeometry()

    if gdt + processAreaBytes > gis || gis + page > traps ||
        traps + trapPageBytes > apiThunkBase || apiThunkRing + apiThunkRingBytes > video ||
        video + tileBytes > heap || heap + heapBytes > diveBase ||
        diveBase + displayBytes > workerBase || workerBase + maxWorkerThreads * workerSlotBytes > virtualAddressLimit {
        t.Fatal("overlapping or out-of-range runtime address reservations")
    }
}
