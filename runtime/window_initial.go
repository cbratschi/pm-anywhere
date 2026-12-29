package pm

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
