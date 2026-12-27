package pm

// pmErrorState retains a pending ERRORID per guest thread and tracks the
// ERRINFO blocks that the application can release with WinFreeErrorInfo.
type pmErrorState struct {
    pending map[int]int
    blocks  map[int]bool
}

// pmFailure records an error with SEVERITY_ERROR and returns FALSE to PM.
func (m *Machine) pmFailure(code int) int {
    if m.pmErrors.pending == nil {
        m.pmErrors.pending = make(map[int]int)
    }

    m.pmErrors.pending[m.workerID] = 2 << 16 | code

    return 0
}

// takePMError consumes the current thread's error. WinGetErrorInfo requests
// an ERRINFO header with no optional catalog strings or binary data.
func (m *Machine) takePMError(details bool) int {
    id := m.pmErrors.pending[m.workerID]

    if id == 0 {
        return 0
    }

    if !details {
        delete(m.pmErrors.pending, m.workerID)

        return id
    }

    address := m.allocatePMBlock(20)

    if address == 0 {
        return 0
    }

    if m.pmErrors.blocks == nil {
        m.pmErrors.blocks = make(map[int]bool)
    }

    m.words(address, 20, id, 0, 0, 0)

    m.pmErrors.blocks[address] = true

    delete(m.pmErrors.pending, m.workerID)

    return address
}

// allocatePMBlock reserves a private guest buffer for a PM return value.
// The temporary output pointer lives on the guest stack for this call only.
func (m *Machine) allocatePMBlock(size int) int {
    oldSP := m.reg(sp)
    slot := oldSP - 4

    m.set(sp, slot)

    defer m.set(sp, oldSP)

    if m.memoryAPI("DosAllocMem", slot, size, 0) != 0 {
        return 0
    }

    return m.word(slot)
}
