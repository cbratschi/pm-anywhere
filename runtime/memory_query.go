package pm

// OS/2 memory query flags describe the guest view of each 4 KiB page.
// The CPU backend always keeps the private heap non-executable.
const (
    pagGuard    = 0x08 // PAG_GUARD needs the process CPU to handle a first access.
    pagCommit   = 0x10
    pagDecommit = 0x20
    pagDefault  = 0x400
    pagShared   = 0x2000
    pagFree     = 0x4000
    pagBase     = 0x10000
)

// memoryPages holds the original allocation flags and optional per-page
// overrides. A uniform block needs no page array.
type memoryPages struct {
    initial   int
    values    []uint16
    committed int // Bytes backed after splitting the original uniform range.
    grant     int // Maximum access on a copied shared block, zero for the allocating process.
}

// effectivePageFlags accounts for x86 PAG_WRITE on OS/2 private memory.
// A writable page is readable, including a stack allocated with PAG_WRITE
// alone. Do not infer execution rights or widen a shared memory grant.
func effectivePageFlags(flags int) int {
    if flags & (writeAccess | pagShared) == writeAccess {
        flags |= readAccess
    }

    return flags
}

// recordAllocation saves effective access and commit state for DosAllocMem
// and DosAllocSharedMem. Internal buffers use the committed read/write default.
func (m *Machine) recordAllocation(base, flags int) {
    if m.process.pages == nil {
        m.process.pages = make(map[int]memoryPages)
    }

    m.process.pages[base] = memoryPages{initial: effectivePageFlags(flags)}
}

// allocationPages returns the OS/2 access flags for a known heap object.
func (m *Machine) allocationPages(base int) memoryPages {
    if block, ok := m.process.pages[base]; ok {
        return block
    }

    return memoryPages{initial: pagCommit | dataPermissions}
}

// setMemory validates a DosSetMem request before changing heap backing
// or the attributes of a reserved LX object tail.
func (m *Machine) setMemory(p params) int {
    if p[1] == 0 || p[2] & (pagCommit | pagDecommit) == pagCommit | pagDecommit {
        return rcInvalidParameter
    }

    if p[0] < 0 || p[1] < 0 || p[1] > m.addressLimit() - p[0] {
        return rcInvalidAddress
    }

    first := p[0] & -page
    end := (p[0] + p[1] + page - 1) & -page

    if m.Image != nil && first < imageLimit {
        for _, obj := range m.Image.objects {
            base := obj.addr + len(obj.data) - obj.reserved

            if obj.reserved > 0 && first >= base && end <= base + obj.reserved {
                if _, found := m.process.pages[base]; !found {
                    m.recordAllocation(base, dataPermissions)
                }

                return m.changePages(base, obj.reserved, first, end, p[2])
            }
        }

        return rcInvalidAddress
    }

    for base, size := range m.alloc {
        if first >= base && end <= base + size {
            return m.changePages(base, size, first, end, p[2])
        }
    }

    return rcInvalidAddress
}

// changePages applies a checked DosSetMem range to a heap allocation or
// to the reserved tail of a writable LX object. Initial permissions are
// restored by PAG_DEFAULT even when the previous state was decommitted.
func (m *Machine) changePages(base, size, first, end, options int) int {
    const protection = objectAccessMask | pagGuard // PAG_DEFAULT restores access and guard flags.

    block := m.allocationPages(base)

    if block.grant != 0 && options & objectAccessMask &^ block.grant != 0 {
        return rcAccessDenied
    }

    if m.alloc[base] != 0 {
        if options & pagDecommit != 0 {
            m.unmapCommitted(base, first, end)
        } else if options & pagCommit != 0 && !m.commitMissing(base, first, end, block) {
            return rcNotEnoughMemory
        }
    } else if options & pagDecommit != 0 {
        //LX tails share a mapping with initialized data and remain backed
        var blank [page]byte

        for at := first; at < end; at += page {
            m.write(at, blank[:])
        }
    }

    if block.values == nil {
        block.committed = block.committedBytes(size)
        block.values = make([]uint16, size / page)

        for i := range block.values {
            block.values[i] = uint16(block.initial)
        }

        if m.process.pages == nil {
            m.process.pages = make(map[int]memoryPages)
        }
    }

    for i := (first - base) / page; i < (end - base) / page; i++ {
        flags := int(block.values[i])
        wasCommitted := flags & pagCommit != 0

        switch {
            case options & pagDecommit != 0:
                flags &= pagShared

            case options & pagDefault != 0:
                flags = flags &^ protection | block.initial & protection

            case options & protection != 0:
                flags = flags &^ protection | options & protection

            case options & pagCommit != 0 && flags & protection == 0:
                flags |= block.initial & protection
        }

        flags |= options & pagCommit
        block.values[i] = uint16(effectivePageFlags(flags))

        if wasCommitted && flags & pagCommit == 0 {
            block.committed -= page
        } else if !wasCommitted && flags & pagCommit != 0 {
            block.committed += page
        }
    }

    m.process.pages[base] = block

    return rcOK
}

// memoryRange describes one DosQueryMem request. The first following block
// bounds a free range even if the object table is not in address order.
type memoryRange struct {
    start int
    end   int
    flags int
}

// consider narrows a free range or records the mapping covering its start.
func (r *memoryRange) consider(base, size, flags int) {
    if size == 0 || r.flags != pagFree {
        return
    }

    if base > r.start {
        r.end = min(r.end, base)

        return
    }

    if r.start < base + size {
        r.end = min(r.end, base + size)
        r.flags = flags

        if r.start == base {
            r.flags |= pagBase
        }
    }
}

// queryMemory reports contiguous virtual bytes with the same attributes.
// The result never includes host memory or crosses an allocation boundary.
func (m *Machine) queryMemory(p params) int {
    if p[1] == nullPointer || p[2] == nullPointer || p[0] < 0 || p[0] >= m.addressLimit() {
        return rcInvalidAddress
    }

    count := m.word(p[1])

    if count == 0 {
        return rcInvalidParameter
    }

    region := m.memorySpan(p[0], count)

    m.words(p[1], region.end - region.start)
    m.words(p[2], region.flags)

    return rcOK
}

// memorySpan describes at most count bytes starting at address, stopping at
// the first allocation or protection boundary recognized by DosQueryMem.
func (m *Machine) memorySpan(address, count int) memoryRange {
    region := memoryRange{
        start: address,
        end:   min(m.addressLimit(), address + count),
        flags: pagFree,
    }

    region.consider(gdt, processAreaBytes, pagCommit | dataPermissions)
    region.consider(ldtBase, ldtBytes, pagCommit | readAccess)
    region.consider(gis, page, pagCommit | pagShared | readAccess)

    if m.process.localInfo {
        region.consider(lis, page, pagCommit | readAccess)
    }

    region.consider(traps, trapPageBytes, pagCommit | trapPermissions)

    if m.apiThunk.mapped {
        region.consider(apiThunkBase, apiThunkCodeBytes, pagCommit | trapPermissions)
        region.consider(apiThunkTables, apiThunkTableCount * apiThunkTableBytes, pagCommit | readAccess)
        region.consider(apiThunkConfig, page, pagCommit | readAccess)
        region.consider(apiThunkRing, apiThunkRingBytes, pagCommit | dataPermissions)
    }

    region.consider(m.workerTIB, m.process.activeStack, pagCommit | dataPermissions)

    for _, list := range [][]worker{m.workers, m.blocked} {
        for _, w := range list {
            if w.base != 0 {
                region.consider(w.base, w.stack + workerOverhead, pagCommit | dataPermissions)
            }
        }
    }

    if m.Image != nil {
        for _, obj := range m.Image.objects {
            initialized := len(obj.data) - obj.reserved

            region.consider(obj.addr, initialized, pagCommit | obj.flags & objectAccessMask)

            if obj.reserved > 0 {
                base := obj.addr + initialized

                region.considerPages(base, obj.reserved, m.process.pages[base])
            }
        }
    }

    for base, size := range m.alloc {
        region.considerPages(base, size, m.allocationPages(base))
    }

    return region
}

// considerPages limits a memory query to contiguous pages with the same
// guest flags, hiding the default access bits on uncommitted pages.
func (region *memoryRange) considerPages(base, size int, block memoryPages) {
    address := region.start
    flags := block.initial

    if block.values != nil && address >= base && address < base + size {
        index := (address - base) / page
        flags = int(block.values[index])

        limit := min(len(block.values), (region.end - base + page - 1) / page)

        for i := index + 1; i < limit; i++ {
            if int(block.values[i]) != flags {
                size = i * page

                break
            }
        }
    }

    if flags & pagCommit == 0 {
        flags &= pagShared
    }

    region.consider(base, size, flags)
}

// guestBuffer checks guest page permissions and CPU backing before a packet
// transfer. A direct CPU mapping can exist outside the DosQueryMem table.
// Probe every touched page, including the last byte of an unaligned ULONG.
func (m *Machine) guestBuffer(address, size, access int) bool {
    const probeBytes = 1 // One mapped byte proves the page has CPU backing.

    if address <= nullPointer || size <= 0 || size > m.addressLimit() - address {
        return false
    }

    end := address + size

    for address < end {
        span := m.memorySpan(address, end - address)

        if span.end <= address || span.flags != pagFree &&
            span.flags & (pagGuard | pagCommit | access) != pagCommit | access {
            return false
        }

        var probe byte

        for at := address; at < span.end; at = (at & -page) + page {
            if memRead(m.handle, uint64(at), &probe, probeBytes) != ucSuccess {
                return false
            }
        }

        address = span.end
    }

    return true
}
