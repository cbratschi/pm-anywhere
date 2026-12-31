package pm

// sendCreate sends WM_CREATE with the caller's control data and a 32-bit
// CREATESTRUCT. PMWIN.H lays the fields out in reverse WinCreateWindow
// argument order, including both pointers after the window ID. The pair
// of SWPs for this callback depth is free until the positioning phase.
func (m *Machine) sendCreate(handle int, args params) {
    const (
        createWords   = 13           // CREATESTRUCT has 13 fixed-width ULONG fields.
        controlData   = 11           // pCtlData follows id and precedes pPresParams.
        positionSpace = 2 * swpBytes // Slot reserved by positionAddress.
        _             = uint(positionSpace - createWords * dwordBytes)
    )

    var record [createWords]int

    for i := range record {
        record[len(record) - 1 - i] = args[i]
    }

    address := m.positionAddress()

    m.words(address, record[:]...)
    m.send(handle, create, args[controlData], address)
}

// adjustCreatedPosition offers WinCreateWindow's original rectangle to a
// registered window after WM_CREATE. PM does not send WM_SIZE at creation.
// Preserve a placement made in WM_CREATE unless its procedure adjusts it.
func (m *Machine) adjustCreatedPosition(h int, p params) {
    change := m.trackPosition(h)

    if change.window == nullHandle {
        return
    }

    request := params{h, p[9], p[4], p[5], p[6], p[7], swpSize | swpMove}
    proposed, result := m.adjustPosition(request)

    if !m.liveWindow(h) {
        return
    }

    if proposed[1] != request[1] {
        m.stackWindow(h, proposed[1])
    }

    if proposed[2] != request[2] || proposed[3] != request[3] {
        m.origins[h] = pair{int(int32(proposed[2])), int(int32(proposed[3]))}
    }

    if proposed[4] != request[4] || proposed[5] != request[5] {
        m.sizes[h] = pair{proposed[4], proposed[5]}
    }

    change.result = result

    m.reportPosition(change)
}
