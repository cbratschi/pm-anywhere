package pm

import (
    "iter"
    "sort"
)

// maxGuestBlocks and the heap limits cap guest allocations independent of
// the host. No allocation receives execute permission from a DOS flag.
const (
    maxGuestBlocks     = 1024     // Bound the process-local allocation and page tables.
    residentHeapBytes  = 48 << 20 // Guest RAM available after the system reservation.
    maxAllocationBytes = 32 << 20 // Maximum byte count of one DosAllocMem request.

    //allow an extra maximum allocation for virtual pages beyond resident RAM
    heapBytes       = residentHeapBytes + maxAllocationBytes
    heapPermissions = dataPermissions // Unicorn read and write.
    allocationFlags = 0x1f            // Access, guard and commit bits of DosAllocMem.
    objGettable     = 0x100           // OBJ_GETTABLE
    objGiveable     = 0x200           // OBJ_GIVEABLE
)

// dosGetNamedSharedMem resolves a process-local name and writes its flat address.
func (m *Machine) dosGetNamedSharedMem(p params) int {
    addr := m.shared[m.text(p[1])]

    if addr == nullPointer {
        return rcFileNotFound
    }

    m.words(p[0], addr)

    return rcOK
}

// dosAllocMem allocates a private block and records the page attributes visible to
// DosQueryMem.
func (m *Machine) dosAllocMem(p params) int {
    code := m.allocatePages(p[0], p[1], false)

    if code == rcOK {
        m.recordAllocation(m.word(p[0]), p[2] & allocationFlags)
    }

    return code
}

// dosAllocSharedMem allocates a block in the virtual process tree and records its
// permitted sharing modes.
func (m *Machine) dosAllocSharedMem(p params) int {
    code := m.allocatePages(p[0], p[2], true)

    if code != rcOK {
        return code
    }

    addr := m.word(p[0])
    flags := p[3]

    if p[1] != nullPointer {
        m.shared[m.text(p[1])] = addr
    }

    m.recordAllocation(addr, flags & allocationFlags | pagShared)

    if flags & objGettable != 0 {
        if m.process.gettable == nil {
            m.process.gettable = make(map[int]bool)
        }

        m.process.gettable[addr] = true
    }

    if flags & objGiveable != 0 {
        if m.giveable == nil {
            m.giveable = make(map[int]bool)
        }

        m.giveable[addr] = true
    }

    return rcOK
}

// allocatePages maps a page-aligned guest heap block and writes the address. Shared
// blocks avoid existing parent allocations.
func (m *Machine) allocatePages(address, n int, shared bool) int {
    size := (n + page - 1) & -page

    if size <= 0 || size > maxAllocationBytes || len(m.alloc) >= maxGuestBlocks {
        return rcNotEnoughMemory
    }

    for start, free := range m.heapGaps(shared) {
        if size > free {
            continue
        }

        uc(memMap(m.handle, uint64(start), uintptr(size), heapPermissions))

        m.alloc[start] = size

        m.words(address, start)

        return rcOK
    }

    return rcNotEnoughMemory
}

// heapGaps yields the address and length of each free range in ascending
// order. Shared memory must fit at the same address in the parent process.
func (m *Machine) heapGaps(shared bool) iter.Seq2[int, int] {
    return func(yield func(int, int) bool) {
        keys := make([]int, 0, len(m.alloc))

        var parent map[int]int

        if shared && m.parent != nil {
            parent = m.parent.alloc
        }

        for key := range m.alloc {
            keys = append(keys, key)
        }

        for key := range parent {
            keys = append(keys, key)
        }

        sort.Ints(keys)

        start := heap

        for _, key := range keys {
            if key > start && !yield(start, key - start) {
                return
            }

            start = max(start, key + max(m.alloc[key], parent[key]))
        }

        if start < heap + heapBytes {
            yield(start, heap + heapBytes - start)
        }
    }
}

// availableMemory reports total free bytes and the largest allocation
// that can currently succeed in the requested OS/2 arena.
func (m *Machine) availableMemory(shared bool) (total, largest int) {
    if len(m.alloc) >= maxGuestBlocks {
        return 0, 0
    }

    for _, size := range m.heapGaps(shared) {
        total += size
        largest = max(largest, min(size, maxAllocationBytes))
    }

    return total, largest
}

// dosFreeMem unmaps an exact guest allocation and releases associated per-process
// state.
func (m *Machine) dosFreeMem(p params) int {
    return m.freePages(p[0])
}

// freePages releases a mapped guest heap block and its aliases. Internal PM buffers
// and DOS allocations follow the same cleanup path.
func (m *Machine) freePages(address int) int {
    size := m.alloc[address]

    if size == 0 {
        return rcInvalidAddress
    }

    uc(memUnmap(m.handle, uint64(address), uintptr(size)))
    delete(m.alloc, address)
    delete(m.process.pools, address)
    m.opengl.forgetVisuals(address)

    for _, thread := range m.network.threads {
        if thread.records == address {
            thread.records = nullPointer
        }
    }

    if address == m.audio.base {
        m.audio.clearBuffers()
    }

    //a stale MEM file must not overwrite a later allocation at the same address
    for id, file := range m.streams {
        if file.memory != nullPointer && file.memory < address + size && file.memory + file.end > address {
            delete(m.streams, id)
        }
    }

    //a guest can release an image directly and later reuse its address
    for id, buffer := range m.display.images {
        if buffer.address >= address && buffer.address < address + size {
            m.setDiveImage(id, nil)
        }
    }

    delete(m.process.pages, address)
    delete(m.process.gettable, address)
    delete(m.nls.blocks, address)
    delete(m.drag.blocks, address)

    if m.nls.types == address {
        m.nls.types = nullPointer
    }

    delete(m.pmErrors.blocks, address)
    delete(m.fileDialogLists, address)
    delete(m.giveable, address)

    for k, v := range m.shared {
        if v == address {
            delete(m.shared, k)
        }
    }

    return rcOK
}

// dosQueryMem reports a contiguous guest range with matching virtual page attributes.
func (m *Machine) dosQueryMem(p params) int {
    return m.queryMemory(p)
}

// dosGetSharedMem attaches an eligible parent block with the requested access.
func (m *Machine) dosGetSharedMem(p params) int {
    return m.getShared(p[0], p[1])
}

// dosGiveSharedMem grants an eligible process access to an allocated block.
func (m *Machine) dosGiveSharedMem(p params) int {
    return m.giveShared(p)
}

// dosSetMem changes virtual page attributes or decommits a range.
func (m *Machine) dosSetMem(p params) int {
    return m.setMemory(p)
}

// dosAllocThreadLocalMemory reserves per-thread words and writes the guest address.
func (m *Machine) dosAllocThreadLocalMemory(p params) int {
    return m.threadMemory(p[0], p[1])
}

// dosFreeThreadLocalMemory releases a previously allocated thread slot.
func (m *Machine) dosFreeThreadLocalMemory(p params) int {
    return m.freeThreadMemory(p[0])
}

// dosSelToFlat translates the packed selector and offset in EAX.
func (m *Machine) dosSelToFlat(_ params) int {
    a := m.reg(ax)

    if a == nullPointer {
        return nullPointer
    }

    return m.segment(a >> wordBits) + a & wordMask
}

// dosFlatToSel converts the flat EAX address into a tiled far pointer or Pascal call
// stub.
func (m *Machine) dosFlatToSel(_ params) int {
    return m.flatToSel(m.reg(ax))
}
