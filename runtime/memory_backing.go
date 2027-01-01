package pm

import "iter"

// mapHeap backs a contiguous committed range. Unicorn 2.1.4 copies an
// entire region when splitting it for a partial unmap. Use 16 MiB regions
// so discarding one page of a large object cannot duplicate the whole
// allocation. Undo any new regions on an allocation failure.
func (m *Machine) mapHeap(start, size int, permissions uint32) bool {
    const regionBytes = 16 * bytesPerMiB

    for offset := 0; offset < size; offset += regionBytes {
        length := min(regionBytes, size - offset)
        rc := memMap(m.handle, uint64(start + offset), uintptr(length), permissions)

        if rc != ucSuccess {
            if offset != 0 {
                uc(memUnmap(m.handle, uint64(start), uintptr(offset)))
            }

            return false
        }
    }

    return true
}

// committedBytes counts the current backing of a uniform or split object.
func (block memoryPages) committedBytes(size int) int {
    if block.values != nil {
        return block.committed
    }

    if block.initial & pagCommit != 0 {
        return size
    }

    return 0
}

// pageRuns visits contiguous ranges with the requested commitment state.
// All inputs and the returned half-open intervals are page-aligned guest
// addresses. The flags stay unchanged during backing and rollback.
func (block memoryPages) pageRuns(base, first, end int, committed bool) iter.Seq2[int, int] {
    return func(yield func(int, int) bool) {
        if block.values == nil {
            if first < end && (block.initial & pagCommit != 0) == committed {
                yield(first, end)
            }

            return
        }

        start := first

        for address := first; address < end; address += page {
            flags := block.values[(address - base) / page]

            if (flags & pagCommit != 0) == committed {
                continue
            }

            if start < address && !yield(start, address) {
                return
            }

            start = address + page
        }

        if start < end {
            yield(start, end)
        }
    }
}

// unmapCommitted removes only backed pages of a possibly sparse object.
func (m *Machine) unmapCommitted(base, first, end int) {
    block := m.allocationPages(base)

    for start, stop := range block.pageRuns(base, first, end, true) {
        uc(memUnmap(m.handle, uint64(start), uintptr(stop - start)))
    }
}

// commitMissing backs each new run without changing previously committed
// bytes. If a mapping fails, the old page table identifies exactly which
// mappings this request must undo.
func (m *Machine) commitMissing(base, first, end int, block memoryPages) bool {
    needed := 0

    for start, stop := range block.pageRuns(base, first, end, false) {
        needed += stop - start
    }

    if !m.mayCommit(needed) {
        return false
    }

    permissions := uint32(heapPermissions)

    if block.grant != 0 {
        permissions = uint32(block.grant)
    }

    for start, stop := range block.pageRuns(base, first, end, false) {
        if m.mapHeap(start, stop - start, permissions) {
            continue
        }

        for old, limit := range block.pageRuns(base, first, start, false) {
            uc(memUnmap(m.handle, uint64(old), uintptr(limit - old)))
        }

        return false
    }

    return true
}

// attachShared takes a same-address snapshot for DosGetSharedMem or
// DosGiveSharedMem. Sparse ranges stay sparse and the receiving guest
// cannot use DosSetMem to acquire permissions outside the grant.
func (m *Machine) attachShared(owner *Machine, base, access int) int {
    size := owner.alloc[base]
    source := owner.allocationPages(base)

    if size == 0 || source.initial & pagShared == 0 {
        return rcInvalidAddress
    }

    if access &^ source.initial != 0 {
        return rcAccessDenied
    }

    if size > m.addressLimit() - base || len(m.alloc) >= maxGuestBlocks ||
        !m.mayCommit(source.committedBytes(size)) {
        return rcNotEnoughMemory
    }

    for address, length := range m.alloc {
        if address < base + size && address + length > base {
            return rcNotEnoughMemory
        }
    }

    mask := access | pagCommit | pagShared | pagGuard
    attached := memoryPages{
        initial:   source.initial & mask,
        committed: source.committed,
        grant:     access,
    }

    if source.values != nil {
        attached.values = make([]uint16, len(source.values))

        for i, flags := range source.values {
            attached.values[i] = flags & uint16(mask)
        }
    }

    scratch := make([]byte, min(size, tileBytes))

    for start, end := range attached.pageRuns(base, base, base + size, true) {
        if !m.mapHeap(start, end - start, uint32(access)) {
            for prior, limit := range attached.pageRuns(base, base, start, true) {
                uc(memUnmap(m.handle, uint64(prior), uintptr(limit - prior)))
            }

            return rcNotEnoughMemory
        }

        for address := start; address < end; address += len(scratch) {
            part := scratch[:min(len(scratch), end - address)]

            uc(memRead(owner.handle, uint64(address), &part[0], uintptr(len(part))))
            m.write(address, part)
        }
    }

    if m.process.pages == nil {
        m.process.pages = make(map[int]memoryPages)
    }

    m.process.pages[base] = attached
    m.alloc[base] = size

    return rcOK
}
