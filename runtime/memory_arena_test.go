package pm

import "testing"

// TestSparseAllocation checks address ownership separately from CPU
// backing. Repeated commits preserve data on both sides of a hole.
func TestSparseAllocation(t *testing.T) {
    const (
        reservedPages = 5 // Leave gaps on both sides of the middle page.
        size          = reservedPages * page
        marker        = 0x19981031 // Distinctive nonzero guest test data.
        result        = rasterPage
    )

    m := newAPIMachine(t)
    before := m.freeRAM()

    if rc := callOrdinal(t, m, "DOSCALLS.299", result, size, dataPermissions); rc != rcOK {
        t.Fatal("DosAllocMem reservation", rc)
    }

    base := m.word(result)
    last := base + size - page
    middle := base + size / page / 2 * page

    if base != heap || m.freeRAM() != before || m.guestBuffer(base, size, readAccess) {
        t.Fatal("uncommitted pages consumed physical memory or were readable")
    }

    for _, address := range []int{base, middle, last} {
        if m.dosSetMem(params{address, page, pagCommit}) != rcOK {
            t.Fatal("could not commit an isolated page")
        }

        m.words(address, marker)
    }

    if m.dosSetMem(params{base, size, pagCommit | pagDefault}) != rcOK ||
        m.freeRAM() != before - size || m.word(middle) != marker || m.word(last) != marker ||
        m.word(base + page) != 0 || !m.guestBuffer(base, size, writeAccess) {
        t.Fatal("committing the gaps lost existing data or charged it again")
    }

    if m.dosSetMem(params{middle, page, pagDecommit}) != rcOK ||
        m.dosSetMem(params{middle, page, pagDecommit}) != rcOK ||
        m.freeRAM() != before - size + page || m.guestBuffer(base, size, readAccess) ||
        m.word(base) != marker || m.word(last) != marker {
        t.Fatal("partial decommit changed another page")
    }

    if m.dosFreeMem(params{base}) != rcOK || m.freeRAM() != before ||
        m.guestBuffer(last, dwordBytes, readAccess) {
        t.Fatal("sparse release leaked backing")
    }
}

// TestNativeHighMemory runs real 32-bit x86 instructions in a reservation
// spanning the signed address boundary. Only its first and last pages
// are ever committed. No high pointer may acquire a 16-bit alias.
func TestNativeHighMemory(t *testing.T) {
    if !nativeHeap {
        t.Skip("requires the native OS/2 high arena")
    }

    const (
        base      = 0x20000000 // First high address, immediately after the last LDT tile.
        end       = 0xc0000000 // Exclusive upper address for VIRTUALADDRESSLIMIT=3072.
        size      = end - base
        last      = end - dwordBytes
        pointer   = rasterPage + page / 2 // Writable slot separate from code and stack.
        marker    = 0x4512ab37
        highFlags = dataPermissions | objAny
    )

    //mov eax,[esp+4], mov edx,[esp+8], mov [eax],edx, mov eax,[eax], ret
    m := newCallbackMachine(t, []byte{
        0x8b, 0x44, 0x24, 0x04, 0x8b, 0x54, 0x24, 0x08,
        0x89, 0x10, 0x8b, 0x00, nearReturn,
    })
    before := m.freeRAM()

    if m.dosAllocMem(params{pointer, size, highFlags}) != rcOK ||
        m.word(pointer) != base || m.freeRAM() != before || m.flatToSel(base) != nullPointer {
        t.Fatal("large OBJ_ANY reservation or selector isolation failed")
    }

    if m.dosSetMem(params{base, page, pagCommit}) != rcOK ||
        m.dosSetMem(params{last, dwordBytes, pagCommit}) != rcOK ||
        m.dosSetMem(params{last, page, pagCommit}) != rcInvalidAddress ||
        m.invoke(rasterPage, last, marker) != marker || m.word(last) != marker ||
        m.freeRAM() != before - 2 * page || !m.guestBuffer(last, dwordBytes, writeAccess) {
        t.Fatal("x86 failed to commit or access the final DWORD of a high reservation")
    }

    if m.dosAllocMem(params{pointer, page, highFlags | pagCommit}) != rcOK || m.word(pointer) != heap {
        t.Fatal("OBJ_ANY did not fall back to low memory when the high arena was full")
    }

    if m.dosFreeMem(params{base}) != rcOK || m.dosFreeMem(params{heap}) != rcOK ||
        m.freeRAM() != before || m.dosAllocMem(params{pointer, size + page, highFlags}) != rcNotEnoughMemory {
        t.Fatal("high release or cross-arena size check failed")
    }
}

// TestMemoryBootLimit checks the same CONFIG.SYS on both adapters.
// Portable CPUs keep their bounded low heap even when the file permits more.
func TestMemoryBootLimit(t *testing.T) {
    const (
        bootMiB      = 1024             // Restrict the virtual system to one GiB.
        large        = 96 * bytesPerMiB // Larger than the previous 80 MiB native heap.
        output       = rasterPage
        privateFlags = pagCommit | dataPermissions
        queryBytes   = dwordBytes * (qsvVirtualAddressLimit - qsvMaxHighPrMem + 1)
    )

    m := newAPIMachine(t)
    m.Drive.files["C:\\CONFIG.SYS"] = []byte("VIRTUALADDRESSLIMIT=1024\r\n")
    boot, err := m.Drive.bootSettings()

    if err != nil {
        t.Fatal(err)
    }

    m.process.boot = &boot
    limit := min(bootMiB * bytesPerMiB, virtualAddressLimit)
    request := params{qsvMaxHighPrMem, qsvVirtualAddressLimit, output, queryBytes}

    if m.dosQuerySysInfo(request) != rcOK || m.word(output) != limit - tileAddressLimit ||
        m.word(output + queryBytes - dwordBytes) != limit / bytesPerMiB {
        t.Fatal("CONFIG.SYS and QSV high-memory values disagree")
    }

    if !nativeHeap {
        if m.dosAllocMem(params{output, large, privateFlags | objAny}) != rcNotEnoughMemory ||
            m.dosAllocMem(params{output, page, privateFlags | objAny}) != rcOK || m.word(output) != heap {
            t.Fatal("portable address or memory limit bypassed")
        }

        return
    }

    if m.dosAllocMem(params{output, large, privateFlags | objAny | objTile}) != rcOK || m.word(output) != heap {
        t.Fatal("a large tiled object did not fit in low native memory")
    }

    end := heap + large - dwordBytes

    m.words(end, large)

    if m.dosSetMem(params{heap + large / 2, page, pagDecommit}) != rcOK ||
        m.word(end) != large || m.dosFreeMem(params{heap}) != rcOK {
        t.Fatal("lost data across a large mapping boundary")
    }

    if m.dosAllocMem(params{output, large, objAny | dataPermissions}) != rcOK || m.word(output) != tileAddressLimit ||
        m.dosQuerySysInfo(request) != rcOK || m.word(output) != limit - tileAddressLimit - large {
        t.Fatal("high arena did not account for the entire reservation")
    }
}

// TestSharedSparseMemory checks both directions of the process snapshot
// transfer. Memory is independent of the file-size limit. A receiving
// process may fill a hole without committing it in the allocating guest.
func TestSharedSparseMemory(t *testing.T) {
    const (
        size   = maxFile + page
        marker = 0x50724f42 // Nonzero word at the end of the last page.
        result = rasterPage
        flags  = objAny | dataPermissions
    )

    for _, give := range []bool{false, true} {
        parent := newAPIMachine(t)
        child := newAPIMachine(t)
        child.parent = parent
        owner, reader := parent, child
        mode := objGettable

        if give {
            owner, reader = child, parent
            mode = objGiveable
        }

        if owner.dosAllocSharedMem(params{result, nullPointer, size, flags | mode}) != rcOK {
            t.Fatal("could not reserve a shared block")
        }

        base := owner.word(result)
        last := base + size - dwordBytes

        if nativeHeap && base < tileAddressLimit || owner.dosSetMem(params{last, dwordBytes, pagCommit}) != rcOK {
            t.Fatal("could not commit the last shared page")
        }

        owner.words(last, marker)

        var code int

        if give {
            code = child.dosGiveSharedMem(params{base, pmProcessID, readAccess})
        } else {
            code = child.dosGetSharedMem(params{base, readAccess})
        }

        if code != rcOK || reader.word(last) != marker ||
            reader.committedHeap() != page || reader.guestBuffer(base, dwordBytes, readAccess) ||
            reader.guestBuffer(last, dwordBytes, writeAccess) {
            t.Fatalf("shared transfer give=%t returned %d or changed access", give, code)
        }

        if reader.dosSetMem(params{base, page, pagCommit | writeAccess}) != rcAccessDenied ||
            reader.dosSetMem(params{base, page, pagCommit}) != rcOK ||
            !reader.guestBuffer(base, page, readAccess) || owner.guestBuffer(base, page, readAccess) {
            t.Fatal("the receiving process enlarged its grant or modified the source reservation")
        }

        if reader.dosFreeMem(params{base}) != rcOK || owner.word(last) != marker ||
            owner.dosFreeMem(params{base}) != rcOK {
            t.Fatal("shared attachment and owner lifetimes were coupled")
        }
    }
}
