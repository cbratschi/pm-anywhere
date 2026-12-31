package pm

import (
    "slices"
    "time"
)

// workerCPU owns one Unicorn engine and private copies of the pages accessed
// in a single turn. Only the scheduler may write to the original guest.
type workerCPU struct {
    replica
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

// finalInstruction reserves one counter unit for the process CPU. A unit is
// one native instruction or one bounded browser block. A zero counter would
// remove Unicorn's execution bound.
const finalInstruction = 1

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
            count == m.Processors() ||
            m.process.mustComplete[w.id] != 0 {
            break
        }

        count++
    }

    if count < minimumPeers || !m.canShareCPU() {
        return false
    }

    check(m.budget >= 0, "execution budget exceeded")

    if !time.Now().Before(m.deadline) {
        check(m.interactiveTurn(), "execution budget exceeded")

        //return to the owning CPU for a host yield before any speculative work
        return false
    }

    for len(pool.lanes) < count {
        pool.lanes = append(pool.lanes, &workerCPU{
            pool:    pool,
            scratch: new([page]byte),
        })
    }

    if !pool.compute(m, count) {
        return false
    }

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

// cpuBoundary describes a measured CPU call entering or leaving the engine.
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
