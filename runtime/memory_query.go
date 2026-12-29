package pm

// virtualAddressLimit is the exclusive upper bound of the guest address
// space in bytes. DosQuerySysInfo reports the same limit in megabytes.
const virtualAddressLimit = 512 << 20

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
    initial int
    values  []uint16
}

// recordAllocation saves the access and commit state requested by DosAllocMem
// or DosAllocSharedMem. Internal PM buffers use the committed read/write default.
func (m *Machine) recordAllocation(base, flags int) {
    if m.process.pages == nil {
        m.process.pages = make(map[int]memoryPages)
    }

    m.process.pages[base] = memoryPages{initial: flags}
}

// allocationPages returns the OS/2 access flags for a known heap object.
func (m *Machine) allocationPages(base int) memoryPages {
    if block, ok := m.process.pages[base]; ok {
        return block
    }

    return memoryPages{initial: pagCommit | dataPermissions}
}

// setMemory records protection changes and clears discarded guest bytes.
// DosQueryMem observes page boundaries even though backing storage is resident.
func (m *Machine) setMemory(p params) int {
    if p[1] == 0 || p[2] & (pagCommit | pagDecommit) == pagCommit | pagDecommit {
        return rcInvalidParameter
    }

    first := p[0] & -page
    end := (p[0] + p[1] + page - 1) & -page

    for base, size := range m.alloc {
        if first < base || end > base + size {
            continue
        }

        block := m.allocationPages(base)

        if block.values == nil {
            block.values = make([]uint16, size / page)

            for i := range block.values {
                block.values[i] = uint16(block.initial)
            }

            if m.process.pages == nil {
                m.process.pages = make(map[int]memoryPages)
            }

            m.process.pages[base] = block
        }

        if p[2] & pagDecommit != 0 {
            m.write(first, make([]byte, end - first))
        }

        for i := (first - base) / page; i < (end - base) / page; i++ {
            flags := int(block.values[i])

            switch {
                case p[2] & pagDecommit != 0:
                    flags &= pagShared

                case p[2] & pagDefault != 0:
                    flags = flags &^ 15 | block.initial & 15

                case p[2] & 15 != 0:
                    flags = flags &^ 15 | p[2] & 15

                case p[2] & pagCommit != 0 && flags & 15 == 0:
                    flags |= block.initial & 15
            }

            block.values[i] = uint16(flags | p[2] & pagCommit)
        }

        return 0
    }

    return rcInvalidAddress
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
    if p[1] == 0 || p[2] == 0 || p[0] >= virtualAddressLimit {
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
        end:   min(virtualAddressLimit, address + count),
        flags: pagFree,
    }

    region.consider(gdt, processAreaBytes, pagCommit | dataPermissions)
    region.consider(gis, page, pagCommit | pagShared | readAccess)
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
            region.consider(obj.addr, len(obj.data), pagCommit | obj.flags & objectAccessMask)
        }
    }

    for base, size := range m.alloc {
        block := m.allocationPages(base)
        flags := block.initial

        if block.values != nil && address >= base && address < base + size {
            index := (address - base) / page
            flags = int(block.values[index])

            for i := index + 1; i < len(block.values); i++ {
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

    return region
}

// guestBuffer checks guest page permissions and CPU backing before a packet
// transfer. A direct CPU mapping can exist outside the DosQueryMem table.
// Probe every touched page, including the last byte of an unaligned ULONG.
func (m *Machine) guestBuffer(address, size, access int) bool {
    const probeBytes = 1 // One mapped byte proves the page has CPU backing.

    if address <= nullPointer || size <= 0 || size > virtualAddressLimit - address {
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
