package pm

import (
    "bytes"
    "encoding/binary"
    "fmt"
    "strings"

    "pmanywhere/internal/drivequota"
)

// page is the supported LX logical page size, in bytes.
const page = 4096

// maxFile bounds a portable virtual file and individual decoder buffers.
// Native guest files can be larger and transfer their contents in chunks.
const maxFile = drivequota.FileBytes

// le is the byte order used by the x86 LX header and guest structures.
var le = binary.LittleEndian

// check aborts a malformed record or unsupported guest operation. The public
// entry points recover these faults and return an error to the host.
func check(ok bool, format string, args ...any) {
    if !ok {
        panic(fmt.Errorf(format, args...))
    }
}

// must propagates a host error through the same boundary as a guest fault.
func must(err error) {
    if err != nil {
        panic(err)
    }
}

// Load and Run delimit guest faults. The host never continues a faulted process.
func fault(err *error) {
    if r := recover(); r != nil {
        *err = fmt.Errorf("%v", r)
    }
}

// reader holds a cursor into a bounded LX table, resource or packed page.
type reader struct {
    data []byte
    p    int
}

// take advances the cursor and returns a borrowed slice of the next n bytes.
func (r *reader) take(n int) []byte {
    check(n >= 0 && n <= len(r.data) - r.p, "short LX record at %#x", r.p)

    r.p += n

    return r.data[r.p - n : r.p]
}

// u8 consumes an unsigned byte, such as an LX name length.
func (r *reader) u8() int {
    return int(r.take(1)[0])
}

// u16 consumes an unsigned little-endian word.
func (r *reader) u16() int {
    return int(le.Uint16(r.take(2)))
}

// u32 consumes an unsigned little-endian double word.
func (r *reader) u32() int {
    return int(le.Uint32(r.take(4)))
}

// index decodes an 8- or 16-bit object or import module index.
func (r *reader) index(wide bool) int {
    if wide {
        return r.u16()
    }

    return r.u8()
}

// offset decodes a 16- or 32-bit relocation displacement or ordinal.
func (r *reader) offset(wide bool) int {
    if wide {
        return r.u32()
    }

    return r.u16()
}

// object holds a page-aligned LX segment before it is copied to the CPU.
// Its low three flag bits describe read, write and execute permissions.
type object struct {
    reserved int // Unbacked trailing OBJINVALID bytes, initially uncommitted.
    addr     int
    data     []byte
    flags    int
}

// resourceID identifies an OS/2 resource by type and numeric ID.
type resourceID struct{ kind, id int }

// Image describes a decoded LX program. The loader owns the expanded pages.
// Treat its tables and the slices returned by Resource as read-only.
type Image struct {
    entries            []entryPoint
    dataBindings       []dataBinding // Imported data awaits its process-local guest address.
    localInfo          bool          // DOSCALLS.216 imports the fixed LIS selector.
    names              map[string]int
    residentName       string // Original code-page bytes from the ordinal-zero LX module name.
    objects            []object
    resources          map[resourceID][]byte
    resourceAddr       map[resourceID]int // Mapped pointer returned by DosGetResource.
    aliases            map[int]int
    thunkMode          string // Optional generated flat ABI.
    farImports         []int  // Flat import indexes in the order of fixed 16:16 entry points.
    portIO             bool   // Image has IOPL call gates.
    entry, stack, kind int
    libraries          []library // Dependency order for DLL initialization.
    Pages              int       // Logical pages described by the LX page table.
    Modules            []string  // Imported module names in LX ordinal order.
    Imports            []string  // Distinct MODULE.ordinal or MODULE.name identifiers used by fixups.
}

// Resource returns the bytes for a given type and ID, or nil if absent.
// Common types include icons (1), bitmaps (2), menus (3) and string tables (5).
func (im *Image) Resource(kind, id int) []byte {
    return im.resources[resourceID{kind, id}]
}

// ResourceCount reports the number of distinct type and ID pairs.
func (im *Image) ResourceCount() int {
    return len(im.resources)
}

// obj checks a one-based LX object reference and an offset within the mapping.
func (im *Image) obj(index, offset int) object {
    check(index >= 1 && index <= len(im.objects), "invalid object %d", index)

    o := im.objects[index - 1]

    check(offset >= 0 && offset <= len(o.data), "invalid object offset: object %d displacement %#x allocated %#x", index, offset, len(o.data))

    return o
}

// stackBottom locates the object containing the first push. OS/2 reports
// its low address in tib_pstack and the initial ESP in tib_pstacklimit.
// The stack pointer can point exactly one byte beyond the object's end.
func (im *Image) stackBottom() int {
    for _, obj := range im.objects {
        if im.stack > obj.addr && im.stack <= obj.addr + len(obj.data) {
            return obj.addr
        }
    }

    return im.stack
}

// mapping translates a page-table index into an object and byte offset.
type mapping struct {
    obj    object
    offset int
}

// Load decodes an LX image, its resources and its imports.
func Load(data []byte) (im *Image, err error) {
    return link(data, nil)
}

// lxHeader validates the common executable and DLL table dimensions
// before either an import scan or the full linker reads any records.
func lxHeader(data []byte) []byte {
    const (
        mzLXOffset     = 60 // e_lfanew DWORD in a DOS MZ stub.
        mzHeaderBytes  = mzLXOffset + dwordBytes
        minimumLXBytes = lxDataPages + dwordBytes
        maxPageShift   = 16 // Largest supported LX page offset multiplier is 64 KiB.
    )

    start := 0

    if bytes.HasPrefix(data, []byte("MZ")) {
        check(len(data) >= mzHeaderBytes, "short MZ header")

        start = int(le.Uint32(data[mzLXOffset:]))
    }

    check(start >= 0 && start <= len(data) - minimumLXBytes, "short LX header")

    hdr := data[start:]
    u := func(n int) int { return int(le.Uint32(hdr[n:])) }

    check(
        u(lxSignature) == lxLittleEndian &&
            u(lxPageSize) == page &&
            u(lxPageShift) <= maxPageShift,
        "expected a little-endian OS/2 LX with 4K pages",
    )
    check(
        u(lxPageCount) <= maxLXPages &&
            u(lxObjectCount) <= maxLXObjects &&
            u(lxResourceCount) <= maxLXResources &&
            u(lxImportCount) <= maxLXImports,
        "invalid LX dimensions",
    )

    return hdr
}

// lxWindowKind extracts the two OS/2 window compatibility bits from
// e32_mflags for both process startup and DosQueryAppType.
func lxWindowKind(flags int) int {
    const (
        windowShift = 8    // E32NOPMW / E32PMW / E32PMAPI in the LX header.
        windowMask  = 0x03 // FAPPTYP_EXETYPE in BSEDOS.H.
    )

    return flags >> windowShift & windowMask
}

// app32Bit is FAPPTYP_32BIT for both LX programs and virtual PM services.
const (
    app32Bit = 0x4000
    appDLL   = 0x0010 // FAPPTYP_DLL excludes DLLs from runnable Workplace entries.
)

// lxAppType reads the OS/2 application flags from a bounded LX header.
// A malformed file produces an error without faulting the calling guest.
func lxAppType(data []byte) (result int, err error) {
    defer fault(&err)

    flags := int(le.Uint32(lxHeader(data)[lxModuleFlags:]))
    result = app32Bit | lxWindowKind(flags)

    if flags & lxDLLFlag != 0 {
        result |= appDLL
    }

    return result, nil
}

// lxModules reads the counted names in the LX import module table.
func lxModules(hdr []byte) []string {
    u := func(n int) int { return int(le.Uint32(hdr[n:])) }
    modules := make([]string, 0, u(lxImportCount))
    mods := reader{hdr, u(lxImportModules)}

    for range u(lxImportCount) {
        modules = append(modules, strings.ToUpper(string(mods.take(mods.u8()))))
    }

    return modules
}

// rebaseLXObjects checks whether the preferred layout of a prelinked DLL
// would cross the end of the image area. IBM's LX format retains internal
// fixups for the case where the loader must place the objects separately.
func rebaseLXObjects(hdr []byte, bias int) bool {
    const flags = lxDLLFlag | lxInternalDone

    if le.Uint32(hdr[lxModuleFlags:]) & flags != flags {
        return false
    }

    table := int(le.Uint32(hdr[lxObjectTable:]))
    count := int(le.Uint32(hdr[lxObjectCount:]))

    for index := range count {
        record := reader{hdr, table + index * lxObjectBytes}
        length, base := record.u32(), record.u32()

        if base > imageLimit - bias - length {
            return true
        }
    }

    return false
}

// decode maps one LX into the guest address space. The EXE keeps its
// preferred base. DLLs normally receive a distinct 64 KiB aligned bias.
func (l *linker) decode(data []byte, dll bool) *Image {
    hdr := lxHeader(data)
    u := func(n int) int { return int(le.Uint32(hdr[n:])) }

    check(dll == (u(lxModuleFlags) & lxDLLFlag != 0), "expected LX executable or matching DLL type")

    bias := l.nextBase
    rebase := rebaseLXObjects(hdr, bias)
    im := &Image{
        resources:    make(map[resourceID][]byte, u(lxResourceCount)),
        resourceAddr: make(map[resourceID]int, u(lxResourceCount)),
        aliases:      l.aliases,
        Pages:        u(lxPageCount),
        kind:         lxWindowKind(u(lxModuleFlags)),
    }

    pages := make([]mapping, im.Pages)
    objects := reader{hdr, u(lxObjectTable)}

    for range u(lxObjectCount) {
        length, base, flags := objects.u32(), objects.u32(), objects.u32()
        first, count := objects.u32(), objects.u32()

        objects.u32()

        //resource-only objects may leave their load address to the loader
        if rebase {
            check(base % page == 0, "invalid LX preferred alignment")

            base = l.nextBase
        } else if base == nullPointer && flags & lxResourceObject != 0 && flags & executeAccess == 0 {
            base = max(tileBytes, l.nextBase)
        } else {
            base += bias
        }

        size := (length + page - 1) & -page
        l.nextBase = max(l.nextBase, (base + size + wordMask) & -tileBytes)

        check(size > 0 && count * page <= size, "invalid LX object size")
        //the application image must end before the reserved descriptor table
        check(base >= tileBytes && base % page == 0 && size <= imageLimit - base, "invalid LX object base")

        for _, o := range im.objects {
            check(base + size <= o.addr || base >= o.addr + len(o.data), "overlapping objects")
        }

        const invalidPages = 0x80 // OBJINVALID leaves uncovered pages reserved instead of zero-filled.

        o := object{addr: base, data: make([]byte, size), flags: flags}

        if flags & invalidPages != 0 && flags & objectAccessMask == dataPermissions {
            o.reserved = size - count * page
        }

        im.objects = append(im.objects, o)

        for j := range count {
            index := first - 1 + j

            check(pages[index].obj.data == nil, "duplicate LX page")

            pages[index] = mapping{o, j * page}
            rec := reader{hdr, u(lxPageTable) + index * lxPageEntryBytes}
            p, n, k := u(lxDataPages) + (rec.u32() << u(lxPageShift)), rec.u16(), rec.u16()

            if k == lxZeroPage {
                continue
            }

            expand(o.data[j * page:(j + 1) * page], data[p:p + n], k)
        }
    }

    if !dll || u(lxEntryObject) != 0 {
        im.entry = im.obj(u(lxEntryObject), u(lxEntryOffset)).addr + u(lxEntryOffset)
    }

    if !dll {
        im.stack = im.obj(u(lxStackObject), u(lxStackOffset)).addr + u(lxStackOffset)

        check(u(lxStackOffset) >= 20, "missing stack")
    }

    res := reader{hdr, u(lxResourceTable)}

    for range u(lxResourceCount) {
        k, id, n, idx, off := res.u16(), res.u16(), res.u32(), res.u16(), res.u32()
        obj := im.obj(idx, off + n)
        im.resources[resourceID{k, id}] = obj.data[off : off + n]
        im.resourceAddr[resourceID{k, id}] = obj.addr + off
    }

    im.Modules = lxModules(hdr)

    if table := u(lxResidentNames); table != 0 {
        im.residentName = lxModuleName(reader{hdr, table})
    }

    if dll {
        check(u(lxEntryTable) > 0, "missing DLL entry table")

        im.entries = readEntries(reader{hdr, u(lxEntryTable)})

        for _, entry := range im.entries {
            if entry.gate {
                im.portIO = true

                break
            }
        }

        im.names = map[string]int{}

        if u(lxResidentNames) != 0 {
            im.readNames(reader{hdr, u(lxResidentNames)})
        }

        if u(lxNonresidentNames) != 0 && u(lxNonresidentSize) != 0 {
            start := u(lxNonresidentNames)
            end := start + u(lxNonresidentSize)

            im.readNames(reader{data: data[start:end]})
        }
    }

    im.relocate(hdr, pages, l)

    return im
}

// entryPoint identifies a local target of an entry-table fixup. A 286
// gate targets 16-bit code in the emulated address space.
type entryPoint struct {
    object, offset int
    gate           bool
}

// readEntries expands one-based LX bundles. Unused or forwarded entries
// have no local object and cannot serve as an internal call target.
func readEntries(r reader) []entryPoint {
    var entries []entryPoint

    for n := r.u8(); n != 0; n = r.u8() {
        check(len(entries) + n <= 65535, "oversized LX entry table")

        kind := r.u8()
        obj := 0

        if kind != 0 {
            obj = r.u16()
        }

        for range n {
            var e entryPoint

            switch kind {
                case 0:

                case 1, 2, 3:
                    r.u8() // flags

                    e = entryPoint{obj, r.offset(kind == 3), kind == 2}

                    if e.gate {
                        r.u16()
                    } // loader-reserved call gate selector

                case 4:
                    r.take(7)

                default:
                    panic(fmt.Sprintf("unsupported LX entry bundle %#x", kind))
            }

            entries = append(entries, e)
        }
    }

    return entries
}

// LX source record types from the linear executable fixup format. A split
// selector and offset must modify only the indicated word of the image.
const (
    lxSourceMask = 0x0f
    lxSelector   = 2
    lxPointer16  = 3
    lxOffset16   = 5
    lxPointer32  = 6
    lxOffset32   = 7
    lxRelative32 = 8
)

// relocate patches internal fixups and imported functions. Flat imports
// target two-byte stubs. Far references retain their segmented calling
// convention, including those split across separate selector and offset records.
func (im *Image) relocate(hdr []byte, pages []mapping, l *linker) {
    u := func(n int) int { return int(le.Uint32(hdr[n:])) }

    var entries []entryPoint

    for pg, m := range pages {
        if m.obj.data == nil {
            continue
        }

        cursor := u(lxFixupPages) + pg * 4
        r := reader{hdr[u(lxFixupRecords) + u(cursor) : u(lxFixupRecords) + u(cursor + 4)], 0}

        for r.p < len(r.data) {
            src, flags := r.u8(), r.u8()
            mode := src & lxSourceMask
            segmentedTarget := mode == lxSelector || mode == lxPointer16 || mode == lxOffset16
            validMode := segmentedTarget || mode == lxPointer32 ||
                mode == lxOffset32 || mode == lxRelative32

            check(validMode && flags & 8 == 0, "unsupported LX relocation %#x/%#x", src, flags)

            repeats, pos := 1, 0

            if src & 32 != 0 {
                repeats = r.u8()
            } else {
                pos = int(int16(r.u16()))
            }

            index := r.index(flags & 64 != 0)

            var target int
            var data *flatExport

            switch flags & 3 {
                case 0, 3:
                    var disp int

                    if flags & 3 == 3 {
                        if entries == nil {
                            entries = readEntries(reader{hdr, u(lxEntryTable)})
                        }

                        check(index > 0 && index <= len(entries), "invalid LX entry ordinal %d", index)

                        entry := entries[index - 1]
                        index, disp = entry.object, entry.offset

                        if entry.gate {
                            im.portIO = true
                        }
                    } else if mode != lxSelector {
                        //a selector-only internal fixup has no target offset
                        disp = r.offset(flags & 16 != 0)
                    }

                    base, adjusted := im.internalFixupBase(index, disp, mode, flags)
                    target = base + adjusted

                    if segmentedTarget {
                        target = l.farAddress(base, disp)
                    }

                case 1, 2:
                    module := im.Modules[index - 1]

                    var key string
                    var ord int

                    if flags & 3 == 2 {
                        // Import names are length-prefixed and offsets are relative to
                        // the import procedure name table, independent of the module table.
                        names := reader{hdr, u(lxImportProcedures) + r.offset(flags & 16 != 0)}
                        name := names.take(names.u8())

                        check(len(name) > 0, "empty import name")

                        key = module + "." + string(name)
                    } else {
                        if flags & 128 != 0 {
                            ord = r.u8()
                        } else {
                            ord = r.offset(flags & 16 != 0)
                        }

                        key = fmt.Sprintf("%s.%d", module, ord)
                    }

                    if key == "DOSCALLS.216" {
                        im.localInfo = true
                    }

                    if segmentedTarget {
                        target = l.resolveFar(module, key, ord)
                    } else {
                        target = l.resolve(module, key, ord)

                        //guest DLL data already has a concrete address below the trap region
                        if target >= traps {
                            if spec := exports.resolve(key); spec != nil && spec.flags & exportedData != 0 {
                                check(mode == lxOffset32 || mode == lxRelative32, "unsupported data fixup %s", key)

                                data = spec
                                target = nullPointer
                            }
                        }
                    }

                default:
                    panic("unsupported LX target")
            }

            if flags & 4 != 0 {
                target += r.offset(flags & 32 != 0)
            }

            l.budget -= repeats + 1

            check(l.budget >= 0, "too many LX fixups")

            for range repeats {
                if src & 32 != 0 {
                    pos = int(int16(r.u16()))
                }

                off := m.offset + pos
                value := target

                if mode == lxRelative32 {
                    value -= m.obj.addr + off + dwordBytes
                }

                field := m.obj.data[off:]

                if data != nil {
                    check(len(field) >= dwordBytes, "short LX data fixup")

                    im.dataBindings = append(im.dataBindings, dataBinding{
                        destination: m.obj.addr + off,
                        addend:      value,
                        symbol:      data,
                    })
                }

                switch mode {
                    case lxSelector:
                        le.PutUint16(field, uint16(value >> wordBits))

                    case lxOffset16:
                        le.PutUint16(field, uint16(value))

                    case lxPointer32:
                        le.PutUint32(field, uint32(value))
                        le.PutUint16(field[dwordBytes:], flatCodeSelector)

                    default:
                        le.PutUint32(field, uint32(value))
                }
            }
        }
    }
}

// internalFixupBase calculates a guest relocation target. Watcom-generated
// flat internal OFFSET32 relocations can use a negative symbolic base bias
// (observed in the unmodified OGFViewer ILU.DLL). The rebased guest pointer
// is not dereferenced by the loader and the guest still has normal memory
// protection. Do not relax bounds on resource, export, segmented, or positive
// out-of-object offsets.
func (im *Image) internalFixupBase(index, displacement, mode, flags int) (int, int) {
    const wideInternalOffset = 0x10 // Internal reference, 32-bit target offset.

    if flags == wideInternalOffset && mode == lxOffset32 && int32(displacement) < 0 {
        base := im.obj(index, 0).addr
        adjusted := int(int32(displacement))

        check(base + adjusted >= tileBytes && base + adjusted < imageLimit, "invalid biased internal fixup")

        return base, adjusted
    }

    return im.obj(index, displacement).addr, displacement
}
