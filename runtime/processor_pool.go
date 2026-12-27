//go:build !js

package pm

import (
    "slices"
    "sync"
    "time"
)

// processorPool lends isolated x86 engines to ready guest threads. The process
// CPU stays parked until all engines have returned to the scheduler.
type processorPool struct {
    read  sync.Mutex // Serialize reads from the parked process CPU.
    lanes []*workerCPU
}

// workerCPU owns one Unicorn engine and private copies of the pages accessed
// in a single turn. Only the scheduler may write to the original guest.
type workerCPU struct {
    cpu
    pool    *processorPool
    machine *Machine
    thread  *worker
    pages   []*workerPage
    used    int         // Number of mapped pages in the current turn.
    scratch *[page]byte // Standalone buffer keeps Go pointers out of cgo memory calls.
    entry   int         // First guest instruction in this speculative turn.
    start   time.Time
    end     time.Time
    next    computeTurn
    valid   bool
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

    lane.handle = handle

    pageHandlers.Store(handle, lane.mapPage)

    return true
}

// close unregisters the memory hook and disposes of the native CPU.
func (lane *workerCPU) close() {
    pageHandlers.Delete(lane.handle)
    lane.cpu.Close()
}

// close releases every engine after the last synchronous group has joined.
func (pool *processorPool) close() {
    for _, lane := range pool.lanes {
        lane.close()
    }

    pool.lanes = nil
}

// finalInstruction keeps one instruction in the process CPU's allowance.
// A zero instruction count would remove Unicorn's execution bound.
const finalInstruction = 1

// compute executes a bounded part of a single worker's x86 allowance. Leave
// the final instruction or INT3 to the process CPU so its normal checks,
// return handling and API dispatch still apply.
func (lane *workerCPU) compute() {
    const (
        maxBurst  = 1_000_000 // Poll the shared wall deadline between long filters.
        untilTrap = 0         // Unicorn stops at the next trap or instruction bound.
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

    lane.start = time.Now()

    rc := emuStart(lane.handle, uint64(lane.entry), untilTrap, countOnly, count)

    lane.end = time.Now()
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

// advance runs the leading ready threads in queue order. A conflict replays
// only the affected turn. Checking whole pages also covers unaligned accesses
// and locked instructions without exposing a writable mapping to two engines.
func (pool *processorPool) advance(m *Machine) bool {
    const (
        minimumPeers      = 2 // Launching a group requires parallel work.
        boundariesPerTurn = 2 // Every timing interval contributes a start and a stop.
    )

    count := 0

    for _, w := range m.workers {
        if !w.turn.eligible ||
            w.turn.remaining <= finalInstruction ||
            count == m.processorCount() ||
            m.process.mustComplete[w.id] != 0 {
            break
        }

        count++
    }

    if count < minimumPeers || !m.canShareCPU() {
        return false
    }

    check(m.budget >= 0 && time.Now().Before(m.deadline), "execution budget exceeded")

    for len(pool.lanes) < count {
        pool.lanes = append(pool.lanes, &workerCPU{
            pool:    pool,
            scratch: new([page]byte),
        })
    }

    var jobs sync.WaitGroup

    for index, lane := range pool.lanes[:count] {
        lane.thread = &m.workers[index]
        lane.machine = m

        jobs.Go(lane.runSafely)
    }

    jobs.Wait()

    stats := &m.parallel.stats

    stats.Batches++

    var events [MaxProcessors * boundariesPerTurn]cpuBoundary

    times := events[:0]

    for index, lane := range pool.lanes[:count] {
        if lane.valid && lane.stillCurrent() {
            lane.publish()

            stats.Committed++

            times = append(times, cpuBoundary{lane.start, cpuStart}, cpuBoundary{lane.end, cpuStop})

            if index > 0 {
                m.parallel.extra[index - 1].active += lane.end.Sub(lane.start)
            }
        } else {
            //a repeated conflict would run the same loop twice on every pass
            lane.thread.serialAt = lane.entry
            lane.thread.turn.eligible = false

            stats.Replayed++
        }

        lane.reset()
    }

    stats.observe(times)

    //a long loop must not monopolize the first group when more peers are waiting
    if len(m.workers) > count && m.workers[0].turn.eligible {
        m.workers = append(m.workers[count:], m.workers[:count]...)
    }

    return true
}

// cpuBoundary describes a measured native call entering or leaving the engine.
type cpuBoundary struct {
    at     time.Time
    change int
}

// cpuStart and cpuStop adjust the number of active x86 calls by one.
const (
    cpuStart = 1
    cpuStop  = -1
)

// orderBoundaries places an ending call before a new one at the same instant.
func orderBoundaries(a, b cpuBoundary) int {
    if a.at.Equal(b.at) {
        return a.change - b.change
    }

    return a.at.Compare(b.at)
}

// observe integrates the union of periods with at least two accepted turns.
// It counts each instant once even when more processors are busy.
func (stats *ParallelStats) observe(events []cpuBoundary) {
    slices.SortFunc(events, orderBoundaries)

    var last time.Time

    active := 0

    for _, event := range events {
        if active > SingleProcessor {
            stats.Overlap += event.at.Sub(last)
        }

        last = event.at
        active += event.change
        stats.Peak = max(stats.Peak, active)
    }
}
