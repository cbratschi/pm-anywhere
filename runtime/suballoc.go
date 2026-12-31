package pm

import "slices"

// subInit and the other DOSSUB flags follow BSEMEMF.H. DosSubSetMem
// reserves the pool prefix. The machine serializes calls on the owner thread.
const (
    subInit      = 0x01
    subGrow      = 0x02
    subSparse    = 0x04
    subSerialize = 0x08
    subHeader    = 64 // Bytes reserved at the start of a pool.
    subAlignment = 8  // Allocation granularity in guest bytes.
)

// rcSubShrink and related memory suballocator errors follow BSEERR.H.
const (
    rcSubShrink      = 310
    rcSubNoMem       = 311
    rcSubOverlap     = 312
    rcSubBadSize     = 313
    rcSubBadFlag     = 314
    rcSubBadSelector = 315
)

// subRange holds a half-open byte interval in the virtual address space.
type subRange struct {
    start, end int
}

// subPool tracks free extents outside guest memory. Their size is bounded
// by the guest allocation. Consecutive free ranges always coalesce.
type subPool struct {
    end    int
    sparse bool
    free   []subRange
}

// commitPoolPages commits only the uncommitted pages touched by a sparse
// suballocation. DOSSUB_SPARSE_OBJ gives the allocator responsibility for
// the first access. Use the reservation's access rights without installing
// a guard on the storage it just made writable. Never replace a protection
// or a guard the guest set on an already committed page.
func (m *Machine) commitPoolPages(base, start, size int) int {
    capacity := m.alloc[base]

    if start < base || size <= 0 || size > capacity - (start - base) {
        return rcInvalidAddress
    }

    block := m.allocationPages(base)
    access := block.initial & objectAccessMask
    first := (start - base) / page
    limit := (start - base + size + page - 1) / page
    committed := func(i int) int {
        if block.values == nil {
            return block.initial
        }

        return int(block.values[i])
    }

    //validate the whole extent before changing the first page
    for i := first; i < limit; i++ {
        flags := committed(i)

        if flags & pagCommit == 0 {
            if access & writeAccess == 0 {
                return rcInvalidAddress
            }
        } else if flags & (pagGuard | writeAccess) != writeAccess {
            return rcInvalidAddress
        }
    }

    for i := first; i < limit; {
        if committed(i) & pagCommit != 0 {
            i++

            continue
        }

        begin := base + i * page

        for i < limit && committed(i) & pagCommit == 0 {
            i++
        }

        if rc := m.changePages(base, capacity, begin, base + i * page, pagCommit | access); rc != rcOK {
            return rc
        }
    }

    return rcOK
}

// dosSubSetMem initializes or grows a pool in a reserved OS/2 allocation.
// Sparse objects commit the header first and data pages on demand.
func (m *Machine) dosSubSetMem(p params) int {
    base, flags, size := p[0], p[1], p[2]
    action := flags & (subInit | subGrow)

    if flags &^ (subInit | subGrow | subSparse | subSerialize) != 0 ||
        action != subInit && action != subGrow {
        return rcSubBadFlag
    }

    if m.alloc[base] == 0 {
        return rcSubBadSelector
    }

    if size <= subHeader || size > m.alloc[base] {
        return rcSubBadSize
    }

    end := base + (size & -subAlignment)

    if action == subGrow {
        pool := m.process.pools[base]

        if pool == nil {
            return rcSubBadSelector
        }

        if end < pool.end {
            return rcSubShrink
        }

        if end > pool.end {
            if !pool.sparse && !m.guestBuffer(pool.end, end - pool.end, writeAccess) {
                return rcInvalidAddress
            }

            pool.release(pool.end, end)

            pool.end = end
        }

        return rcOK
    }

    sparse := flags & subSparse != 0

    if sparse {
        if code := m.commitPoolPages(base, base, subHeader); code != rcOK {
            return code
        }
    } else if !m.guestBuffer(base, size, writeAccess) {
        return rcInvalidAddress
    }

    if m.process.pools == nil {
        m.process.pools = make(map[int]*subPool)
    }

    m.process.pools[base] = &subPool{
        end:    end,
        sparse: sparse,
        free:   []subRange{{base + subHeader, end}},
    }

    return rcOK
}

// dosSubAllocMem returns an aligned guest pointer from the first fitting
// extent. A failed commit or output validation leaves the free list intact.
func (m *Machine) dosSubAllocMem(p params) int {
    base, out, size := p[0], p[1], p[2]
    pool := m.process.pools[base]

    if pool == nil {
        return rcSubBadSelector
    }

    if size <= 0 || size > pool.end - base - subHeader {
        return rcSubBadSize
    }

    if !m.guestBuffer(out, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    size = (size + subAlignment - 1) & -subAlignment

    for i, block := range pool.free {
        if block.end - block.start < size {
            continue
        }

        if pool.sparse {
            if rc := m.commitPoolPages(base, block.start, size); rc != rcOK {
                return rc
            }
        }

        if !m.guestBuffer(block.start, size, writeAccess) {
            return rcInvalidAddress
        }

        pool.free[i].start += size

        if pool.free[i].start == block.end {
            pool.free = slices.Delete(pool.free, i, i + 1)
        }

        m.words(out, block.start)

        return rcOK
    }

    return rcSubNoMem
}

// dosSubFreeMem accepts only aligned, allocated bytes within this pool.
func (m *Machine) dosSubFreeMem(p params) int {
    base, address, size := p[0], p[1], p[2]
    pool := m.process.pools[base]

    if pool == nil {
        return rcSubBadSelector
    }

    if address < base + subHeader || address > pool.end || address % subAlignment != 0 ||
        size <= 0 || size > pool.end - address {
        return rcSubBadSize
    }

    end := address + ((size + subAlignment - 1) & -subAlignment)
    span, rc := pool.release(address, end)

    if rc != rcOK || !pool.sparse {
        return rc
    }

    //only newly empty pages can be discarded. A neighboring allocation
    //or the pool header may still occupy either partial boundary page
    first := max((span.start + page - 1) & -page, address & -page)
    last := min(span.end & -page, (end + page - 1) & -page)

    if first < last {
        return m.setMemory(params{first, last - first, pagDecommit})
    }

    return rcOK
}

// release merges an extent with adjacent free bytes and returns the new
// free span. An overlap leaves the original free list unchanged.
func (pool *subPool) release(start, end int) (subRange, int) {
    i := 0

    for i < len(pool.free) && pool.free[i].end < start {
        i++
    }

    first := i

    if i < len(pool.free) && pool.free[i].end == start {
        start = pool.free[i].start

        i++
    }

    if i < len(pool.free) {
        next := pool.free[i]

        if next.start < end {
            return subRange{}, rcSubOverlap
        }

        if next.start == end {
            end = next.end

            i++
        }
    }

    span := subRange{start, end}
    pool.free = slices.Replace(pool.free, first, i, span)

    return span, rcOK
}

// dosSubUnsetMem releases pool metadata without unmapping the backing object.
func (m *Machine) dosSubUnsetMem(p params) int {
    if m.process.pools[p[0]] == nil {
        return rcSubBadSelector
    }

    delete(m.process.pools, p[0])

    return rcOK
}
