//go:build !js

package pm

import (
    "bytes"
    "sync"
    "time"
)

// processorPool lends isolated x86 engines to ready guest threads. The process
// CPU stays parked until all engines have returned to the scheduler.
type processorPool struct {
    read  sync.Mutex // Serialize reads from the parked process CPU.
    lanes []*workerCPU
}

// replica holds native engine resources that never enter the process CPU.
type replica struct {
    cpu
    ports        soundBlaster // Isolated, discarded device state for speculative I/O.
    releasePorts func()
}

// open prepares a native x86 engine on demand. A missing hook or insufficient
// memory falls back to the original serial CPU.
func (lane *workerCPU) open() bool {
    if lane.handle != nullHandle {
        return true
    }

    var handle uintptr

    if installPageHandler == nil || openCPU(ucArchX86, ucMode32, &handle) != ucSuccess {
        return false
    }

    if ctl(handle, ucSetCacheSize, translationBytes) != ucSuccess ||
        installPageHandler(handle) != ucSuccess {
        closeCPU(handle)

        return false
    }

    if lane.machine.releasePorts != nil {
        defer func() {
            if lane.handle == nullHandle {
                closeCPU(handle)
            }
        }()

        lane.releasePorts = attachPorts(handle, &lane.ports)
    }

    lane.handle = handle

    pageHandlers.Store(handle, lane.mapPage)

    return true
}

// close unregisters the memory hook and disposes of the native CPU.
func (lane *workerCPU) close() {
    pageHandlers.Delete(lane.handle)

    if lane.releasePorts != nil {
        lane.releasePorts()

        lane.releasePorts = nil
    }

    lane.cpu.Close()
}

// close releases every engine after the last synchronous group has joined.
func (pool *processorPool) close() {
    for _, lane := range pool.lanes {
        lane.close()
    }

    pool.lanes = nil
}

// compute executes a bounded part of a single worker's x86 allowance. Leave
// the final instruction or INT3 to the process CPU so its normal checks,
// return handling and API dispatch still apply.
func (lane *workerCPU) compute() {
    const (
        maxBurst  = 1_000_000 // Poll the shared wall deadline between long filters.
        countOnly = 0         // Bound execution by instructions without a timeout thread.
    )

    lane.valid = false
    lane.entry = nullPointer

    if !lane.open() || ctxRestore(lane.handle, lane.thread.ctx) != ucSuccess {
        return
    }

    if lane.reg(cs) != flatCodeSelector {
        return
    }

    lane.entry = lane.reg(ip)
    remaining := lane.thread.turn.remaining
    count := min(remaining - finalInstruction, maxBurst)

    if lane.machine.AsyncWorkers {
        //limit the interval between opportunities to service the PM queue
        count = min(count, frameInstructions)
    }

    lane.ports.accessed = false
    lane.start = time.Now()

    rc := emuStart(lane.handle, uint64(lane.entry), untilTrap, countOnly, count)

    lane.end = time.Now()

    if lane.ports.accessed {
        //only the process CPU may consume input or commit device writes
        return
    }

    pc := lane.reg(ip)

    switch rc {
        case ucSuccess:
            if pc == nullPointer {
                return
            }

            lane.next = computeTurn{
                remaining: remaining - count,
                eligible:  remaining - count > finalInstruction,
            }

        case ucException:
            address := pc - breakpointBytes

            if address != traps && lane.machine.importAt(address) == nil {
                return
            }

            lane.set(ip, address)

            lane.next = computeTurn{remaining: finalInstruction}

        default:
            return
    }

    lane.valid = true
}

// runSafely confines a failed replica to its own disposable turn. The process
// CPU will reproduce a genuine guest error with the normal diagnostics.
func (lane *workerCPU) runSafely() {
    defer func() {
        if recover() != nil {
            lane.valid = false
        }
    }()

    lane.compute()
}

// compute joins all native x86 calls before validating any shared pages.
func (pool *processorPool) compute(m *Machine, count int) bool {
    var jobs sync.WaitGroup

    for index, lane := range pool.lanes[:count] {
        lane.thread = &m.workers[index]
        lane.machine = m

        jobs.Go(lane.runSafely)
    }

    jobs.Wait()

    return true
}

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
