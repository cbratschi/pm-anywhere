package pm

import "testing"

// TestEmptyDetailView covers a container before its fields arrive and a
// narrow, untitled column during a resize.
func TestEmptyDetailView(t *testing.T) {
    m := newRasterMachine(t, 16, 16)
    view := &containerView{
        attributes: 0x8008,
        records:    []int{rasterPage},
    }

    m.refreshContainer(view)

    if len(view.rows) != 0 {
        t.Fatal("detail records appeared before the first field")
    }

    view.headings = []string{""}
    m.containers = map[int]*containerView{777: view}
    canvas := &ClientView{}

    m.drawContainer(canvas, dialogItem{Handle: 777, W: 4, H: 8}, 0, 0)

    if len(canvas.Runs) != 1 {
        t.Fatal("expected one empty title")
    }
}

// TestLargeFileCalls checks the OS/2 stack layout, signed seeks, quota
// enforcement and byte-range lock ownership on two sandbox handles.
func TestLargeFileCalls(t *testing.T) {
    const (
        name          = rasterPage
        length        = 12 // Original byte length.
        truncated     = 8  // Successful resize in the low ULONG.
        oversizedLow  = 1  // Together the two ULONGs request 4 GiB plus one byte.
        oversizedHigh = 1
        actions       = openActionOpenIfExists | openActionCreateIfNew
        mode          = openShareDenyNone | openAccessReadWrite
        output        = rasterPage + 128
        region        = rasterPage + 192
    )

    m := newRasterMachine(t, 16, 16)
    m.Drive = NewDrive()

    if err := m.Drive.SetDiskLimit(fixedCapacity); err != nil {
        t.Fatal(err)
    }

    m.write(name, []byte("C:\\TEST.BMP\x00"))

    open := params{name, output, output + dwordBytes, length, 0, 0, actions, mode}

    if rc := m.dosOpenL(open); rc != rcOK {
        t.Fatalf("create returned %d", rc)
    }

    handle := m.word(output)

    if m.word(output + dwordBytes) != fileCreated {
        t.Fatal("expected a new file")
    }

    m.words(output, 0, 1)

    //the signed 64-bit displacement is minus three bytes from the end
    seek := params{handle, 0xfffffffd, 0xffffffff, seekFromEnd, output}

    if rc := m.dosSetFilePtrL(seek); rc != rcOK {
        t.Fatalf("seek returned %d", rc)
    }

    if m.word(output) != 9 || m.word(output + 4) != 0 {
        t.Fatal("incorrect 64-bit seek result")
    }

    if m.dosSetFileSizeL(params{handle, truncated}) != rcOK ||
        m.dosSetFileSizeL(params{handle, oversizedLow, oversizedHigh}) != rcDiskFull ||
        len(m.Drive.files["C:\\TEST.BMP"]) != truncated {
        t.Fatal("invalid resize changed the file")
    }

    open[3] = 0

    if rc := m.dosOpenL(open); rc != rcOK {
        t.Fatalf("second open returned %d", rc)
    }

    second := m.word(output)

    m.words(region, 2, 0, 3, 0)

    if m.dosSetFileLocksL(params{handle, nullPointer, region}) != rcOK ||
        m.dosSetFileLocksL(params{second, nullPointer, region}) != rcLockViolation ||
        m.dosSetFileLocksL(params{handle, region}) != rcOK ||
        m.dosSetFileLocksL(params{second, nullPointer, region}) != rcOK {
        t.Fatal("overlapping lock ownership failed")
    }
}

// TestExtendedFileStatus compares the attribute sizes returned by a path
// query and directory enumeration in both OS/2 file status layouts.
func TestExtendedFileStatus(t *testing.T) {
    const (
        path   = rasterPage
        handle = rasterPage + 64
        count  = rasterPage + 68
        data   = rasterPage + 128
    )

    m := newRasterMachine(t, 16, 16)
    m.Drive = NewDrive()
    m.Drive.files["C:\\ATTR.TXT"] = []byte("sample")
    m.Drive.ea = map[string][]byte{"C:\\ATTR.TXT": make([]byte, 36)}

    m.write(path, []byte("C:\\ATTR.TXT\x00"))

    for _, level := range []int{2, 12} {
        size := fileStatusSize(level)

        if rc := m.pathInfo(params{path, level, data, size}); rc != 0 {
            t.Fatalf("path query at level %d returned %d", level, rc)
        }

        expected := m.word(data + size - 4)

        m.words(handle, 0xffffffff)
        m.words(count, 1)

        if rc := m.findFirst(params{path, handle, 0, data, 128, count, level}); rc != 0 {
            t.Fatalf("directory query at level %d returned %d", level, rc)
        }

        if expected != 36 || m.word(data + size) != expected {
            t.Fatalf("inconsistent extended attribute size at level %d", level)
        }
    }
}

// TestPMErrorInfo checks consumption, isolation between guest threads and
// ownership of the returned ERRINFO buffer without requiring an OS/2 app.
func TestPMErrorInfo(t *testing.T) {
    const invalidWindow = 0x7777 // Never assigned to the test presentation.

    m := newRasterMachine(t, 16, 16)
    m.alloc = make(map[int]int)

    m.set(sp, rasterPage + page)

    if m.winSetActiveWindow(params{hwndDesktop, invalidWindow}) != pmFalse {
        t.Fatal("invalid window accepted")
    }

    m.workerID = 1

    if m.winGetLastError(params{}) != 0 {
        t.Fatal("worker saw the owner's PM error")
    }

    m.workerID = 0
    address := m.winGetErrorInfo(params{})

    if address == 0 || m.word(address) != 20 || m.word(address + 4) & 65535 != 0x1001 {
        t.Fatal("missing PMERR_INVALID_HWND details")
    }

    if m.winGetLastError(params{}) != 0 {
        t.Fatal("error remained pending after the query")
    }

    if m.winFreeErrorInfo(params{address}) != 1 ||
        m.winFreeErrorInfo(params{address}) != 0 || len(m.alloc) != 0 {
        t.Fatal("incorrect error buffer ownership")
    }
}

// TestThreadStorage verifies that a fixed guest address holds independent
// values on two threads and is cleared on both before reuse.
func TestThreadStorage(t *testing.T) {
    m := newRasterMachine(t, 16, 16)

    uc(memMap(m.handle, tlsBase, 4096, 3))

    if m.threadMemory(2, rasterPage) != 0 || m.word(rasterPage) != tlsBase {
        t.Fatal("could not allocate two thread-local slots")
    }

    m.words(tlsBase, 42, 21)
    m.switchStorage(0, 1)

    if m.word(tlsBase) != 0 {
        t.Fatal("worker inherited owner data")
    }

    m.words(tlsBase, 17)
    m.switchStorage(1, 0)

    if m.word(tlsBase) != 42 || m.word(tlsBase + 4) != 21 {
        t.Fatal("worker overwrote owner data")
    }

    if m.freeThreadMemory(tlsBase + 4) == 0 || m.freeThreadMemory(tlsBase) != 0 {
        t.Fatal("expected only the base address to free the allocation")
    }

    m.switchStorage(0, 1)

    if m.word(tlsBase) != 0 {
        t.Fatal("released slots retained worker data")
    }
}

// TestContainerRecordLifetime removes a chain in stages, as a folder
// browser may do when it refreshes only one directory at a time.
func TestContainerRecordLifetime(t *testing.T) {
    const (
        h    = 780
        ptr  = rasterPage
        free = 1 << 16
    )

    m := newAPIMachine(t)
    first := m.containerMessage(h, 0x331, 0, 3)

    if first == 0 {
        t.Fatal("could not allocate container records")
    }

    second := m.word(first + 16)
    last := m.word(second + 16)

    m.words(ptr, 24, 0, 0, 0, 0, 3)

    if m.containerMessage(h, 0x339, first, ptr) != 3 {
        t.Fatal("record chain was not inserted")
    }

    c := m.containers[h]

    m.words(ptr, first)

    if m.containerMessage(h, 0x346, ptr, free | 1) != 2 ||
        len(c.parents) != 2 || m.word(second + 16) != last {
        t.Fatal("removing the first record invalidated its siblings")
    }

    m.words(ptr, second)

    if m.containerMessage(h, 0x346, ptr, 1) != 1 ||
        m.containerMessage(h, 0x346, ptr, free) != 0 ||
        len(c.parents) != 0 || len(c.blocks) != 1 {
        t.Fatal("zero-count removal freed a detached record")
    }

    if m.containerMessage(h, 0x336, ptr, 1) != 1 ||
        len(c.blocks) != 0 || m.alloc[first] != 0 {
        t.Fatal("last record left its allocation mapped")
    }
}

// TestContainerSiblings checks tree enumeration when multiple levels are
// interleaved in allocation order. The child of a leaf must not be visited
// while walking the roots or the leaf's siblings.
func TestContainerSiblings(t *testing.T) {
    const (
        handle = 7
        query  = 0x340
        order  = 1 << 16
    )

    view := &containerView{
        attributes: 0x40,
        records:    []int{10, 20, 30, 40, 50, 60},
        parents: map[int]int{
            20: 10,
            30: 20,
            50: 10,
            60: 40,
        },
    }

    m := &Machine{Presentation: newPresentation()}
    m.containers = map[int]*containerView{handle: view}

    if m.containerMessage(handle, query, 30, order | 0x10) != 10 ||
        m.containerMessage(handle, query, 0, order | 0x20) != 40 ||
        m.containerMessage(handle, query, 10, order | 0x100) != 40 ||
        m.containerMessage(handle, query, 40, order | 0x100) != 0 {
        t.Fatal("a root query included a descendant")
    }

    if m.containerMessage(handle, query, 10, order | 2) != 20 ||
        m.containerMessage(handle, query, 10, order | 4) != 50 ||
        m.containerMessage(handle, query, 20, order | 0x100) != 50 ||
        m.containerMessage(handle, query, 50, order | 0x80) != 20 ||
        m.containerMessage(handle, query, 30, order | 1) != 20 ||
        m.containerMessage(handle, query, 30, order | 0x100) != 0 {
        t.Fatal("a sibling query crossed a tree level")
    }
}
