package pm

import (
    "bytes"
    "syscall/js"
    "time"
)

// processorPool coordinates isolated Wasm engines. Only the owner exchanges
// pages with the process. Workers never receive its memory or a Go pointer.
type processorPool struct {
    lanes    []*workerCPU
    bridge   js.Value
    disabled bool // A host without Worker support stays on its process CPU.
}

// replica holds a disposable turn. Page contents and x86 registers are
// copied across the worker boundary, including in file-mode desktops.
type replica struct {
    pagesJS []any
    result  js.Value
    count   uintptr // Unicorn translation blocks charged for this turn.
    waiting bool
}

// close terminates the session's Web Workers, even during a canceled yield.
func (pool *processorPool) close() {
    if pool.bridge.Truthy() {
        pool.bridge.Call("close")
    }

    pool.bridge = js.Undefined()
    pool.lanes = nil
}

// compute parks the guest while the browser runs an independent group. A
// worker that needs another page restarts from the same saved registers.
// The normal serial path handles unavailable workers and rejected snapshots.
func (pool *processorPool) compute(m *Machine, count int) bool {
    const workerLimit = 2 * time.Second // Keep a lost worker inside the ordinary input deadline.

    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    if owner.yieldUI == nil || pool.disabled {
        return false
    }

    if !pool.bridge.Truthy() {
        create := js.Global().Get("pmCreateProcessorPool")

        if create.Type() != js.TypeFunction {
            pool.disabled = true

            return false
        }

        pool.bridge = create.Invoke()
    }

    deadline := time.Now().Add(workerLimit)

    for index, lane := range pool.lanes[:count] {
        lane.thread = &m.workers[index]
        lane.machine = m
        lane.entry = lane.thread.turn.entry
        lane.waiting = lane.launch(index)
    }

    for {
        pending := false

        for index, lane := range pool.lanes[:count] {
            if lane.waiting {
                lane.waiting = lane.poll(index)
                pending = pending || lane.waiting
            }
        }

        if !pending {
            return true
        }

        if !time.Now().Before(deadline) {
            pool.close()

            pool.disabled = true

            return false
        }

        owner.yieldJob()
    }
}

// launch supplies pages for the instruction stream, stack, TIB and GDT.
// Subsequent page requests go through the same permission checks.
func (lane *workerCPU) launch(index int) bool {
    const maxBlocks = 64 << 10 // At most 1,048,576 guest instructions in the pinned engine.

    turn := lane.thread.turn
    lane.count = min(turn.remaining - finalInstruction, maxBlocks)

    for _, address := range [...]int{turn.entry, turn.stack, lane.thread.base, gdt, traps} {
        base := address &^ (page - 1)

        if !lane.hasPage(base) && !lane.snapshot(base) {
            return false
        }
    }

    return lane.submit(index)
}

// hasPage prevents a repeated fault or overlapping hints from mapping the
// same page twice.
func (lane *workerCPU) hasPage(base int) bool {
    for _, saved := range lane.pages[:lane.used] {
        if saved.address == uint64(base) {
            return true
        }
    }

    return false
}

// snapshot copies a permitted page from the parked owner. Only the local
// GDT copy receives this thread's FS descriptor.
func (lane *workerCPU) snapshot(base int) bool {
    if lane.used >= maxTurnPages {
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

    if memRead(lane.machine.handle, saved.address, &saved.bytes[0], page) != ucSuccess {
        return false
    }

    if base == gdt {
        descriptor := segmentBytes(lane.thread.base, writableData, flatMode)

        copy(saved.bytes[threadInfoSelector:], descriptor)
    }

    lane.pagesJS = append(lane.pagesJS, map[string]any{
        "base":        base,
        "permissions": permissions,
        "bytes":       toJS(saved.bytes[:]),
    })

    lane.used++

    return true
}

// submit requests one bounded run from the original thread context.
func (lane *workerCPU) submit(index int) bool {
    return lane.pool.bridge.Call("run", index, lane.thread.ctx, lane.count, lane.pagesJS).Bool()
}

// workerTime converts an absolute Web Performance timestamp in milliseconds
// to the time scale shared by all workers in a batch.
func workerTime(ms float64) time.Time {
    whole := int64(ms)
    fraction := time.Duration((ms - float64(whole)) * float64(time.Millisecond))

    return time.UnixMilli(whole).Add(fraction)
}

// poll consumes a completed turn or requests a new snapshot for an unmapped
// address. Only recognized INT3 import boundaries can shorten an allowance.
func (lane *workerCPU) poll(index int) bool {
    result := lane.pool.bridge.Call("take", index)

    if result.IsNull() {
        return true
    }

    if fault := result.Get("missing"); fault.Type() == js.TypeNumber {
        base := fault.Int() &^ (page - 1)

        return !lane.hasPage(base) && lane.snapshot(base) && lane.submit(index)
    }

    if !result.Get("ok").Truthy() {
        return false
    }

    pc := result.Get("pc").Int()

    if pc == nullPointer {
        return false
    }

    if result.Get("trap").Bool() {
        if pc != traps && lane.machine.importAt(pc) == nil {
            return false
        }

        lane.next = computeTurn{remaining: finalInstruction}
    } else {
        remaining := lane.thread.turn.remaining - lane.count
        lane.next = computeTurn{
            remaining: remaining,
            eligible:  remaining > finalInstruction,
            entry:     pc,
            stack:     result.Get("stack").Int(),
        }
    }

    written := result.Get("pages")

    if written.Length() != lane.used {
        return false
    }

    for i, saved := range lane.pages[:lane.used] {
        if saved.writable && written.Index(i).Length() != page {
            return false
        }
    }

    lane.start = workerTime(result.Get("start").Float())
    lane.end = workerTime(result.Get("end").Float())
    lane.result = result
    lane.valid = true

    return false
}

// publish installs only validated registers and changed writable pages.
// The worker cannot choose a destination address in the process.
func (lane *workerCPU) publish() {
    pages := lane.result.Get("pages")

    for i, saved := range lane.pages[:lane.used] {
        if saved.writable {
            js.CopyBytesToGo(lane.scratch[:], pages.Index(i))

            if !bytes.Equal(saved.bytes[:], lane.scratch[:]) {
                uc(memWrite(lane.machine.handle, saved.address, &lane.scratch[0], page))
            }
        }
    }

    lane.pool.bridge.Call("commit", lane.thread.ctx, lane.result)

    lane.thread.turn = lane.next
}

// reset releases cross-realm references while keeping the page storage.
func (lane *workerCPU) reset() {
    lane.replica = replica{}
    lane.used = 0
    lane.machine, lane.thread = nil, nil
    lane.valid = false
}
