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

// bindThreadInfo gives an isolated CPU the calling worker's FS base.
// The GDT page stays read-only and is never copied back to the owner.
func (saved *workerPage) bindThreadInfo(base int) {
    if saved.address == threadInfoPage {
        copy(saved.bytes[threadInfoOffset:], segmentBytes(base, threadInfoAccess, flatMode))
    }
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

    if base >= gdt && base < gdt + gdtBytes {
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

    if base >= heap && base < heap + heapBytes || base >= tileAddressLimit && base < m.addressLimit() {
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
