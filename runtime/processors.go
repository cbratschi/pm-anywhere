package pm

import (
    "fmt"
    "time"
)

// SingleProcessor is the explicit serial mode and fallback on single-core hosts.
// A guest can have many threads even on a single processor.
const SingleProcessor = 1

// MaxProcessors caps the CPU pool at one engine per guest worker slot.
const MaxProcessors = maxWorkerThreads

// ParallelStats reports completed compute turns for one guest. The
// host thread dispatching DOS and PM calls is never counted as a second CPU.
type ParallelStats struct {
    Batches   uint64        // Groups of at least two concurrently dispatched x86 calls.
    Committed uint64        // Turns whose register and memory changes passed validation.
    Replayed  uint64        // Turns retried on the process CPU, including conflicting writes.
    Peak      int           // Largest number of accepted x86 calls with overlapping wall times.
    Overlap   time.Duration // Wall time with at least two accepted calls in flight.
}

// ParallelStats returns a snapshot between Run calls. A serial machine has
// zero counters. Intervals include host scheduler and memory fault time.
func (m *Machine) ParallelStats() ParallelStats {
    if m.parallel == nil {
        return ParallelStats{}
    }

    return m.parallel.stats
}

// Processors returns the DOSCALLS processor count for this guest.
func (m *Machine) Processors() int {
    if m.parallel == nil {
        return SingleProcessor
    }

    return SingleProcessor + len(m.parallel.extra)
}

// computeTurn retains the unused part of one already charged instruction
// budget. A replay must resume on the process CPU without a second probe.
type computeTurn struct {
    remaining    uintptr
    eligible     bool
    entry, stack int // Wasm page hints from EIP and ESP at the end of a probe.
}

// processorGroup owns secondary CPU state. Only the machine's calling
// goroutine publishes writes and invokes guest API handlers.
type processorGroup struct {
    critical  int  // DosEnterCritSec nesting while a guest thread has exclusive execution.
    pending   bool // A native owner returned to the host with ready background threads.
    ranWorker bool // At least one worker ran during this host turn.
    current   computeTurn
    extra     []cpuUsage
    stats     ParallelStats
    pool      processorPool
}

// DefaultProcessors returns the host's available parallelism, bounded by
// the guest thread arena. Engines are allocated only for runnable peers.
func DefaultProcessors() int {
    return min(MaxProcessors, max(SingleProcessor, hostProcessors()))
}

// SetProcessors selects how many independent worker threads can compute
// together. Call it before Run. Unsupported counts leave the machine unchanged.
func (m *Machine) SetProcessors(count int) error {
    if m.initialized || m.stopped || m.parent != nil {
        return fmt.Errorf("select processors before starting a root process")
    }

    if count < SingleProcessor || count > MaxProcessors {
        return fmt.Errorf("processor count must be between %d and %d", SingleProcessor, MaxProcessors)
    }

    if count == SingleProcessor {
        m.parallel = nil

        return nil
    }

    m.parallel = &processorGroup{
        extra: make([]cpuUsage, count - SingleProcessor),
    }

    return nil
}

// probeInstructions lets short API calls stay on the process CPU. Once a
// thread has run this many x86 instructions without a trap, its remaining
// allowance can run alongside a peer with no extra guest call charge.
const (
    probeInstructions      = 2 * 1024             // Small enough to distribute repeated arithmetic bursts.
    frameProbeInstructions = 64 * 1024            // Keep ordinary PM layout and paint loops on the owner CPU.
    inputSlice             = 8 * time.Millisecond // Leave part of a 60 Hz display interval for host input and drawing.
)

// canShareCPU keeps a guest inside its critical section or recursive mutex
// on the original processor. Other workers cannot enter the protected code
// during a probe, even when an application holds a lock across an import.
func (m *Machine) canShareCPU() bool {
    if m.parallel.critical != 0 ||
        m.nestedWorkers != 0 ||
        m.process.mustComplete[m.workerID] != 0 {
        return false
    }

    for _, mutex := range m.mutex {
        if mutex.owned() {
            return false
        }
    }

    return true
}

// turnSize selects a resumed allowance or probes a new compute burst if
// another worker could run. Both the probe and the remaining budget use
// the backend's counter units (instructions or bounded translation blocks).
func (m *Machine) turnSize(count uintptr) (uintptr, bool) {
    g := m.parallel

    if g.current.remaining != 0 {
        remaining := g.current.remaining
        g.current = computeTurn{}

        return remaining, false
    }

    instructions := uintptr(probeInstructions)

    if m.manualFrame {
        instructions = frameProbeInstructions
    }

    _, probe := cpuSlice(instructions, false)

    if len(m.workers) > 0 && count > probe && m.canShareCPU() {
        return probe, true
    }

    return count, false
}

// hasUnstartedWorker checks the runnable queue for a thread that has not
// entered the guest. Blocked and suspended threads cannot take a turn.
func (m *Machine) hasUnstartedWorker() bool {
    for i := range m.workers {
        if m.workers[i].base == nullPointer {
            return true
        }
    }

    return false
}

// yieldWorkers lets the host service input between compute groups.
// Only an empty owner queue can yield. A synchronous sender or a modal
// callback must return to its caller before a host event can run.
//
// Newly runnable threads need their first turn before host input can change
// the frame they are initializing. Even if the owner used the entire slice,
// a wake must advance at least one worker.
func (m *Machine) yieldWorkers() {
    if len(m.workers) == 0 || !m.parallel.ranWorker ||
        m.frameHWND == nullHandle || m.modal != nil || m.depth != rootDepth ||
        m.workerID != mainThreadID || m.workerTIB != nullPointer ||
        m.manualFrame && m.pump.driving {
        return
    }

    if !time.Now().After(m.sliceEnd) || m.hasUnstartedWorker() {
        return
    }

    m.parallel.pending = true
}
