package pm

import (
    "bytes"
    "fmt"
    "time"
    "unsafe"

    "golang.org/x/text/encoding/charmap"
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
    cs     = 11
    ss     = 49
    ds     = 17
    es     = 28
    fs     = 32
    gdt    = 0x2000000
    gis    = 0x2080000 // Global information segment in a tiled, read-only page.
    tib    = gdt + 2 * page
    pib    = tib + page
    cmd    = pib + page
    env    = cmd + page
    traps  = 0x2100000
    heap   = 0x3000000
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

// descriptorBytes is the size of one x86 GDT entry. The null selector
// occupies the first entry. Static and dynamic aliases share the remaining
// lower table. The upper half is reserved for fixed system selectors.
const (
    descriptorBytes    = 8
    flatCodeSelector   = descriptorBytes
    flatDataSelector   = flatCodeSelector + descriptorBytes
    threadInfoSelector = flatDataSelector + descriptorBytes
    firstAliasSelector = threadInfoSelector + descriptorBytes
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

// aliasSelector returns a GDT offset shared by the LX loader and DosFlatToSel.
// A guest never receives an alias overlapping a reserved descriptor.
func aliasSelector(index int) int {
    selector := firstAliasSelector + index * descriptorBytes

    check(selector < aliasLimit, "out of selectors")

    return selector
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
    if rc != 0 {
        panic(fmt.Errorf("Unicorn: %s", errorString(rc)))
    }
}

// cpu owns a Unicorn engine and a per-guest table of tiled 16-bit selectors.
// All integer addresses passed to its memory methods are guest addresses.
type cpu struct {
    handle   uintptr
    segments map[int]int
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
    b := make([]byte, 4 * len(words))

    for i, v := range words {
        le.PutUint32(b[i * 4:], uint32(v))
    }

    c.write(addr, b)
}

// word reads one little-endian guest ULONG, including unaligned structure fields.
func (c *cpu) word(addr int) int {
    return int(le.Uint32(c.read(addr, 4)))
}

// decode converts guest code page 850 strings to UTF-8 for the host interface.
func decode(b []byte) string {
    text, _ := charmap.CodePage850.NewDecoder().Bytes(b)

    return string(text)
}

// text reads a bounded ASCIIZ string without crossing an unmapped page after
// its terminator. The OS/2 null pointer represents an omitted string.
func (c *cpu) text(p int) string {
    return c.textLimit(p, 1024)
}

// textLimit reads at most limit guest bytes up to the first NUL, even
// when the caller's field ends in the middle of a mapped page.
func (c *cpu) textLimit(p, limit int) string {
    if p == 0 {
        return ""
    }

    var data []byte

    for len(data) < limit {
        b := c.read(p, min(page - p % page, limit - len(data)))

        if i := bytes.IndexByte(b, 0); i >= 0 {
            return decode(append(data, b[:i]...))
        }

        data = append(data, b...)
        p += len(b)
    }

    return decode(data)
}

// putText writes a NUL-terminated CP850 string into a guest buffer.
// The capacity includes the terminator. The returned byte count excludes it.
func (c *cpu) putText(p int, s string, limit int) int {
    if limit == 0 {
        return 0
    }

    b, err := charmap.CodePage850.NewEncoder().Bytes([]byte(s))

    must(err)

    b = b[:min(len(b), limit - 1)]

    c.write(p, append(b, 0))

    return len(b)
}

// descriptor writes one eight-byte x86 segment descriptor to the guest GDT.
// Flat selectors use page granularity. Tiled aliases cover exactly 64 KiB.
func (c *cpu) descriptor(slot, base, access, mode int) {
    c.write(gdt + slot, []byte{
        255, 255, byte(base), byte(base >> 8),
        byte(base >> 16), byte(access), byte(mode), byte(base >> 24),
    })
}

// setup maps LX objects and builds the initial OS/2 process environment.
// FS addresses the thread information block. The stack holds a return stub,
// module handle, reserved word, environment and command line pointers.
func (c *cpu) setup(im *Image, name, args string) {
    bindCPU()
    uc(openCPU(4, 4, &c.handle)) // UC_ARCH_X86, UC_MODE_32
    // UC_CTL_WRITE(UC_CTL_TCG_BUFFER_SIZE, 1) limits the translation cache.
    uc(ctl(c.handle, 0x4400000d, 8 << 20))

    for _, o := range im.objects {
        uc(memMap(c.handle, uint64(o.addr), uintptr(len(o.data)), uint32(o.flags & 7)))
        c.write(o.addr, o.data)
    }

    uc(memMap(c.handle, gdt, 0x9000, 3))
    uc(memMap(c.handle, gis, page, 1))
    c.descriptor(gis >> 13, gis, 0x91, 0)

    now := time.Now()

    c.words(gis, int(now.Unix()), int(uint32(now.UnixMilli())), 310)
    uc(memMap(c.handle, traps, 0x10000, 5))
    c.write(traps, bytes.Repeat([]byte{0xcc, 0xc3}, 32768))
    c.descriptor(8, 0, 0x9b, 0xcf)
    c.descriptor(16, 0, 0x93, 0xcf)
    c.descriptor(24, tib, 0x93, 0xcf)

    for base, slot := range im.aliases {
        c.descriptor(slot, base, 0x9b, 0)
    }

    c.segments = map[int]int{}
    table := [3]uint64{0, gdt, 8191}

    uc(regWrite(c.handle, gdtr, unsafe.Pointer(&table)))
    c.set(cs, 8)
    c.set(ds, 16)
    c.set(es, 16)
    c.set(ss, 16)
    c.set(fs, 24)
    c.words(tib, -1, im.stack - 0x4000, im.stack, tib + 64, 0, 1)
    c.words(tib + 64, 1, 0x200, 1, 0)
    c.words(pib, 1, 0, 1, cmd, env, 0, 3)
    c.putText(cmd, name + "\x00" + args + "\x00", page)
    c.putText(env, "PATH=C:\\\x00\x00", page)
    c.words(im.stack - 20, traps, 1, 0, env, cmd)
    c.set(sp, im.stack - 20)
    c.set(ip, im.entry)
}
