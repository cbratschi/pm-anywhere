package pm

import (
    "bytes"
    "fmt"
    "time"
    "unsafe"

    "pmanywhere/internal/os2text"
)

// Unicorn 2 C ABI. Guest values are offsets, never host pointers.
const (
    ip     = 26
    sp     = 30
    ax     = 19
    bp     = 20
    bx     = 21
    cx     = 22
    di     = 23
    dx     = 24
    eflags = 25
    si     = 29
    gdtr   = 243
    ldtr   = 244 // UC_X86_REG_LDTR, a packed uc_x86_mmr like GDTR.
    cs     = 11
    ss     = 49
    ds     = 17
    es     = 28
    fs     = 32
)

// imageLimit bounds the combined executable, zero-filled objects and
// relocated DLLs. Leave room for a 32 MiB arena plus code and stacks.
// The process regions move together and consume memory only when mapped.
const (
    imageLimit = 64 << 20 // Exclusive upper address for LX objects.
    gdt        = imageLimit
    gis        = gdt + (512 << 10) // Tiled, read-only global information segment.
    lis        = gis + tileBytes   // Tiled, read-only view of the active thread.
    tib        = gdt + 2 * page
    pib        = tib + page
    env        = pib + page
    envBytes   = 2 * page         // Environment followed by the absolute program path and command strings.
    traps      = gdt + (1 << 20)  // Leave a separate tile for the process data.
    heap       = gdt + (16 << 20) // Above the import thunks, command ring and VIO.
)

// ucArchX86 and the associated control and error codes follow Unicorn 2.
// Keep the translation cache small enough to run several guest processes.
const (
    ucArchX86        = 4          // UC_ARCH_X86.
    ucMode32         = 4          // UC_MODE_32.
    ucSetCacheSize   = 0x4400000d // UC_CTL_WRITE(UC_CTL_TCG_BUFFER_SIZE, 1).
    translationBytes = 8 << 20    // Per-engine translation buffer in bytes.
    ucSuccess        = 0          // UC_ERR_OK.
    ucException      = 21         // UC_ERR_EXCEPTION, including import traps.
)

// readAccess, writeAccess and executeAccess are the shared low permission
// bits in LX object flags, Unicorn mappings and OS/2 page queries.
const (
    readAccess = 1 << iota
    writeAccess
    executeAccess
    objectAccessMask = readAccess | writeAccess | executeAccess
    dataPermissions  = readAccess | writeAccess
    trapPermissions  = readAccess | executeAccess
)

// entryProbeBytes checks the first byte before transferring control to a guest callback.
const entryProbeBytes = 1

// breakpointBytes is the length of the INT3 instruction that ends an import
// or callback. Unicorn returns with EIP just beyond that byte.
const (
    breakpointBytes = 1
    untilTrap       = 0    // Run until a trap, a fault or the instruction bound in uc_emu_start.
    nearReturn      = 0xc3 // RET resumes a 32-bit caller.
)

// descriptorBytes is the size of one x86 GDT entry. The null selector
// occupies the first entry. Static and dynamic aliases share the remaining
// lower table. The upper half is reserved for fixed system selectors.
const (
    descriptorBytes    = 8
    flatCodeSelector   = descriptorBytes
    flatDataSelector   = flatCodeSelector + descriptorBytes
    firstAliasSelector = flatDataSelector + descriptorBytes
    gdtBytes           = tib - gdt
    aliasLimit         = gdtBytes / 2
    tileBytes          = 1 << wordBits // Maximum span of a 16-bit offset.
    tileSelectorShift  = 13            // Tile base divided by 64 KiB, then scaled by eight.
    readableCode       = 0x9b          // Present, accessed, readable executable segment.
    writableData       = 0x93          // Present, accessed, writable data segment.
    readOnlyData       = 0x91          // Read-only global information segment.
    flatMode           = 0xcf          // 32-bit operand size, page granularity and full limit.
    tileMode           = 0             // 16-bit operands and byte granularity.
)

// threadInfoSelector is the OS/2 FS value published in the IBM OS/2
// Debugging Handbook, volume IV, Thread Information Block. Some runtimes
// reload it directly. The low privilege bits are not part of the GDT slot.
const (
    threadInfoSelector = 0x150b
    threadInfoSlot     = threadInfoSelector & -descriptorBytes
    threadInfoPage     = gdt + (threadInfoSlot & -page)
    threadInfoOffset   = threadInfoSlot % page
    threadInfoAccess   = 0xf3 // Present, accessed, writable user data at privilege level three.
)

// aliasSelector returns a GDT offset shared by the LX loader and DosFlatToSel.
// A guest never receives an alias overlapping a reserved descriptor.
func aliasSelector(index int) int {
    selector := firstAliasSelector + index * descriptorBytes

    check(selector < aliasLimit, "out of selectors")

    return selector
}

// freeAliasSelector finds a vacant GDT slot without assuming that linked
// objects precede all live process selectors. DLL initializers can allocate
// selectors and then fail, leaving a gap when the loader rolls back.
func freeAliasSelector(aliases, segments map[int]int) int {
    var used [aliasLimit / descriptorBytes]bool

    for _, table := range []map[int]int{aliases, segments} {
        for _, slot := range table {
            if slot >= firstAliasSelector && slot < aliasLimit {
                used[slot / descriptorBytes] = true
            }
        }
    }

    for index := 0; ; index++ {
        slot := aliasSelector(index)

        if !used[slot / descriptorBytes] {
            return slot
        }
    }
}

// processAreaBytes spans the descriptor table, both information blocks,
// arguments, environment and the reserved runtime scratch pages.
const (
    processAreaBytes = 9 * page
    tib2Offset       = 64    // TIB2 follows the runtime's reserved TIB area.
    threadVersion    = 1     // tib2_version for this session.
    normalPriority   = 0x200 // PRTYC_REGULAR with no delta.
    endOfChain       = -1    // End of the guest exception registration chain.
    noMustComplete   = 0     // No active DosEnterMustComplete sections.
    mainModule       = 1     // HMODULE reserved for the process executable.
)

// initializeThread writes the same TIB and TIB2 layout for main and worker
// threads. The caller supplies the thread's guest stack extent and OS/2 ID.
func (c *cpu) initializeThread(base, bottom, top, id int) {
    const (
        noVersion      = 0 // No secondary TIB version override.
        initialOrdinal = 1 // The runtime exposes one current TIB per execution context.
    )

    c.words(base, endOfChain, bottom, top, base + tib2Offset, noVersion, initialOrdinal)
    c.words(base + tib2Offset, id, normalPriority, threadVersion, noMustComplete)
}

// uc turns native emulator failures into faults caught at the machine boundary.
func uc(rc int32) {
    if rc != ucSuccess {
        panic(fmt.Errorf("Unicorn: %s", errorString(rc)))
    }
}

// cpu owns a Unicorn engine and a per-guest table of tiled 16-bit selectors.
// All integer addresses passed to its memory methods are guest addresses.
type cpu struct {
    handle       uintptr
    segments     map[int]int
    startupTail  []byte // CP850 program path, argv[0] and argument tail for the initial LX stack.
    programBytes int    // Absolute path including the terminating NUL before argv[0].
}

// Close releases the engine and all its guest mappings. Calling it twice is safe.
func (c *cpu) Close() {
    if c.handle != 0 {
        closeCPU(c.handle)

        c.handle = 0
    }
}

// reg reads a 32-bit Intel register. Segment selectors use the low 16 bits.
func (c *cpu) reg(id int32) int {
    var v uint32

    uc(regRead(c.handle, id, unsafe.Pointer(&v)))

    return int(v)
}

// set writes the low 32 bits of value to an emulated register.
func (c *cpu) set(id int32, value int) {
    v := uint32(value)

    uc(regWrite(c.handle, id, unsafe.Pointer(&v)))
}

// read copies n bytes from guest memory. No returned slice aliases CPU storage.
func (c *cpu) read(addr, n int) []byte {
    check(n >= 0 && n <= maxFile, "oversize read")

    b := make([]byte, n)

    if n != 0 {
        uc(memRead(c.handle, uint64(addr), &b[0], uintptr(n)))
    }

    return b
}

// write copies a host buffer into a mapped guest range through Unicorn.
func (c *cpu) write(addr int, b []byte) {
    if len(b) > 0 {
        uc(memWrite(c.handle, uint64(addr), &b[0], uintptr(len(b))))
    }
}

// words packs adjacent OS/2 ULONG values into a single guest memory write.
func (c *cpu) words(addr int, words ...int) {
    b := make([]byte, dwordBytes * len(words))

    for i, v := range words {
        le.PutUint32(b[i * dwordBytes:], uint32(v))
    }

    c.write(addr, b)
}

// word reads one little-endian guest ULONG, including unaligned structure fields.
func (c *cpu) word(addr int) int {
    return int(le.Uint32(c.read(addr, dwordBytes)))
}

// decode converts guest code page 850 strings to UTF-8 for the host interface.
func decode(b []byte) string {
    text, _ := os2text.Page850.NewDecoder().Bytes(b)

    return string(text)
}

// guestTemp names the default writable folder on the private OS/2 drive.
// Never pass the host's temporary directory to a guest.
const guestTemp = "C:\\TEMP"

// initialEnvironment is the private OS/2 environment, including the
// second NUL that terminates the list of strings.
const initialEnvironment = "PATH=" + defaultProgramPath + "\x00TMP=" + guestTemp + "\x00TEMP=" + guestTemp +
    "\x00DESKTOP=" + desktopFolder + "\x00USER_INI=" + userProfilePath + "\x00SYSTEM_INI=" + systemProfilePath + "\x00\x00"

// maxGuestText limits a scalar ASCIIZ argument in guest bytes.
const maxGuestText = 1024

// stringTerminator is the single NUL byte ending an OS/2 ASCIIZ string.
const stringTerminator = 0

// text reads a bounded ASCIIZ string without crossing an unmapped page after
// its terminator. The OS/2 null pointer represents an omitted string.
func (c *cpu) text(p int) string {
    return c.textLimit(p, maxGuestText)
}

// textLimit reads at most limit guest bytes up to the first NUL, even
// when the caller's field ends in the middle of a mapped page.
func (c *cpu) textLimit(p, limit int) string {
    return decode(c.stringBytes(p, limit))
}

// stringBytes reads a bounded ASCIIZ argument without assuming a code page.
// A null address denotes an omitted string.
func (c *cpu) stringBytes(p, limit int) []byte {
    if p == nullPointer {
        return nil
    }

    var data []byte

    for len(data) < limit {
        b := c.read(p, min(page - p % page, limit - len(data)))

        if i := bytes.IndexByte(b, stringTerminator); i >= 0 {
            return append(data, b[:i]...)
        }

        data = append(data, b...)
        p += len(b)
    }

    return data
}

// putText writes a NUL-terminated CP850 string into a guest buffer.
// The capacity includes the terminator. The returned byte count excludes it.
func (c *cpu) putText(p int, s string, limit int) int {
    if limit == 0 {
        return 0
    }

    b, err := os2text.Page850.NewEncoder().Bytes([]byte(s))

    must(err)

    b = b[:min(len(b), limit - 1)]

    c.write(p, append(b, stringTerminator))

    return len(b)
}

// descriptor writes one eight-byte x86 segment descriptor to the guest GDT.
// Flat selectors use page granularity. Tiled aliases cover exactly 64 KiB.
func (c *cpu) descriptor(slot, base, access, mode int) {
    c.write(gdt + slot, segmentBytes(base, access, mode))
}

// segmentBytes encodes a GDT entry for the owner or an isolated worker.
func segmentBytes(base, access, mode int) []byte {
    return []byte{
        byteMask, byteMask, byte(base), byte(base >> byteBits),
        byte(base >> wordBits), byte(access), byte(mode), byte(base >> (wordBits + byteBits)),
    }
}

// tileAccess selects a 16-bit descriptor for the LX object containing addr.
// A far thunk can start several tiles into a flat code object. The underlying
// Unicorn pages retain their own access rights regardless of the descriptor.
func (im *Image) tileAccess(addr int) int {
    if addr >= traps && addr < traps + trapPageBytes {
        return readableCode
    }

    for _, obj := range im.objects {
        if addr < obj.addr || addr >= obj.addr + len(obj.data) {
            continue
        }

        if obj.flags & executeAccess != 0 {
            return readableCode
        }

        if obj.flags & writeAccess == 0 {
            return readOnlyData
        }

        break
    }

    return writableData
}

// installAliases writes selectors for newly linked objects before guest
// initialization. Pass a nil previous table when starting a process.
func (c *cpu) installAliases(im *Image, previous map[int]int) {
    for base, slot := range im.aliases {
        if previous[base] != nullHandle {
            continue
        }

        c.descriptor(slot, base, im.tileAccess(base), tileMode)
    }
}

// setup maps LX objects and builds the initial OS/2 process environment.
// FS addresses the thread information block. The stack holds a return stub,
// module handle, reserved word, environment and command line pointers.
func (c *cpu) setup(im *Image, name, args string) {
    const (
        startupBytes    = 5 * dwordBytes // Return address and four LX entry arguments.
        initialUptimeMS = 0              // The private system starts with this process.
        noParent        = 0              // The sandbox root has no parent PID.
        noStatus        = 0              // Initial PIB status flags.
        pmSession       = 3              // PIB application type for a Presentation Manager process.
        reserved        = 0              // Reserved argument to the LX entry procedure.
        flatBase        = 0              // All linear guest addresses use a zero segment base.
        breakpoint      = 0xcc           // INT3 enters the runtime before the guest returns.
    )

    bindCPU()
    uc(openCPU(ucArchX86, ucMode32, &c.handle))
    uc(ctl(c.handle, ucSetCacheSize, translationBytes))

    for _, o := range im.objects {
        uc(memMap(c.handle, uint64(o.addr), uintptr(len(o.data)), uint32(o.flags & objectAccessMask)))
        c.write(o.addr, o.data)
    }

    uc(memMap(c.handle, gdt, processAreaBytes, dataPermissions))
    uc(memMap(c.handle, gis, page, readAccess))
    c.writeGlobalInfo(time.Now(), initialUptimeMS)

    uc(memMap(c.handle, traps, trapPageBytes, trapPermissions))
    c.write(traps, bytes.Repeat([]byte{breakpoint, nearReturn}, trapPageBytes / flatStubBytes))
    c.descriptor(flatCodeSelector, flatBase, readableCode, flatMode)
    c.descriptor(flatDataSelector, flatBase, writableData, flatMode)
    c.descriptor(threadInfoSlot, tib, threadInfoAccess, flatMode)

    c.installAliases(im, nil)

    c.segments = map[int]int{}
    //Unicorn's x86 memory register has a selector, base and inclusive limit
    table := [...]uint64{nullHandle, gdt, gdtBytes - 1}

    uc(regWrite(c.handle, gdtr, unsafe.Pointer(&table)))
    c.installTiles()
    c.set(cs, flatCodeSelector)
    c.set(ds, flatDataSelector)
    c.set(es, flatDataSelector)
    c.set(ss, flatDataSelector)
    c.set(fs, threadInfoSelector)
    c.initializeThread(tib, im.stackBottom(), im.stack, pmThreadID)

    path, err := os2text.Page850.NewEncoder().Bytes([]byte(name + "\x00"))

    must(err)

    arguments, err := os2text.Page850.NewEncoder().Bytes([]byte(args + "\x00\x00"))

    must(err)

    c.programBytes = len(path)
    c.startupTail = append(append(path, path...), arguments...)

    c.words(pib, pmProcessID, noParent, mainModule, nullPointer, env, noStatus, pmSession)
    c.words(im.stack - startupBytes, traps, mainModule, reserved, env, nullPointer)
    must(c.installEnvironment([]byte(initialEnvironment), im.stack))
    c.set(sp, im.stack - startupBytes)
    c.set(ip, im.entry)
}
