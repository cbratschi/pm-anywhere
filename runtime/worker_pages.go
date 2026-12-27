//go:build !js

package pm

import "bytes"

// maxTurnPages caps private snapshots at 256 KiB per turn. Larger working
// sets run on the original CPU within the same instruction allowance.
const maxTurnPages = (256 << 10) / page

// workerPage holds one immutable process snapshot until the group rejoins.
// A later CPU may read the same page but cannot observe a partial write.
type workerPage struct {
    address  uint64
    writable bool
    bytes    [page]byte
}

// pageAccess admits only flat LX pages, a thread's own stack and TIB,
// normal private heap allocations, read-only segment descriptors and import
// stubs. Shared memory, TLS slots and devices run on the process CPU.
func (lane *workerCPU) pageAccess(base int) int {
    m := lane.machine
    w := lane.thread

    if w.base != nullPointer && base >= w.base && base < w.base + w.stack + workerOverhead {
        return dataPermissions
    }

    if base == gdt {
        return readAccess
    }

    if base >= traps && base < traps + trapPageBytes {
        return trapPermissions
    }

    for _, object := range m.Image.objects {
        if base >= object.addr && base + page <= object.addr + len(object.data) {
            return object.flags & objectAccessMask
        }
    }

    if base >= heap && base < heap + heapBytes {
        for start, size := range m.alloc {
            if base >= start && base + page <= start + size {
                block := m.allocationPages(start)
                flags := block.initial

                if block.values != nil {
                    flags = int(block.values[(base - start) / page])
                }

                //the guest can commit a small part of a larger reservation
                if flags & (pagShared | pagGuard | pagCommit) != pagCommit {
                    return noPageAccess
                }

                return flags & heapPermissions
            }
        }
    }

    return noPageAccess
}

// noPageAccess forces a retry on the process CPU without mapping guest memory.
const noPageAccess = 0

// mapPage copies one page while the process CPU is parked. Only one goroutine
// at a time may call Unicorn with that engine's handle.
func (lane *workerCPU) mapPage(base int) bool {
    if lane.used == maxTurnPages {
        return false
    }

    permissions := lane.pageAccess(base)

    if permissions == noPageAccess {
        return false
    }

    if lane.used == len(lane.pages) {
        lane.pages = append(lane.pages, new(workerPage))
    }

    saved := lane.pages[lane.used]
    saved.address = uint64(base)
    saved.writable = permissions & writeAccess != 0

    lane.pool.read.Lock()

    rc := memRead(lane.machine.handle, saved.address, &saved.bytes[0], page)

    lane.pool.read.Unlock()

    if rc != ucSuccess || memMap(lane.handle, saved.address, page, uint32(permissions)) != ucSuccess {
        return false
    }

    lane.used++

    if memWrite(lane.handle, saved.address, &saved.bytes[0], page) != ucSuccess {
        return false
    }

    if base == gdt {
        //an explicit FS reload needs this worker's TIB instead of the parked owner's TIB
        lane.descriptor(threadInfoSelector, lane.thread.base, writableData, flatMode)
    }

    return true
}

// stillCurrent validates every writable page, including pages this worker
// only read. Read-only mappings cannot change while the process CPU is parked.
func (lane *workerCPU) stillCurrent() bool {
    for _, saved := range lane.pages[:lane.used] {
        if !saved.writable {
            continue
        }

        uc(memRead(lane.machine.handle, saved.address, &lane.scratch[0], page))

        if !bytes.Equal(saved.bytes[:], lane.scratch[:]) {
            return false
        }
    }

    return true
}

// publish saves the CPU state and commits only pages changed by this thread.
// All lanes have stopped, so a guest cannot race validation or another write.
func (lane *workerCPU) publish() {
    for _, saved := range lane.pages[:lane.used] {
        if !saved.writable {
            continue
        }

        uc(memRead(lane.handle, saved.address, &lane.scratch[0], page))

        if !bytes.Equal(saved.bytes[:], lane.scratch[:]) {
            uc(memWrite(lane.machine.handle, saved.address, &lane.scratch[0], page))
        }
    }

    uc(ctxSave(lane.handle, lane.thread.ctx))

    lane.thread.turn = lane.next
}

// reset unmaps the prior turn before the CPU can serve another guest thread.
// A failed cleanup discards the engine and all remaining mappings.
func (lane *workerCPU) reset() {
    for _, saved := range lane.pages[:lane.used] {
        if memUnmap(lane.handle, saved.address, page) != ucSuccess {
            lane.close()

            break
        }
    }

    lane.used = 0
    lane.thread = nil
    lane.machine = nil
}
