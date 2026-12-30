package pm

// dosGetInfoSeg returns the read-only system clock and the active thread's
// local information segment to 16-bit callers in Pascal argument order.
// The process and thread fields mirror the PIB and TIB2. The unused
// 16-bit program layout fields stay zero for flat LX executables.
func (m *Machine) dosGetInfoSeg(a farArgs) int {
    const (
        localOffset       = 128            // Reserved space following TIB2 in each thread page.
        localPriority     = 2 * wordBytes  // LINFOSEG.prtyCurrent.
        localTID          = 3 * wordBytes  // LINFOSEG.tidCurrent.
        localSession      = 4 * wordBytes  // LINFOSEG.sgCurrent.
        foregroundSession = 1              // Same private foreground session as DosQuerySysInfo.
        localFocus        = 6 * wordBytes  // LINFOSEG.fForeground.
        localType         = 7 * wordBytes  // LINFOSEG.typeProcess.
        localModule       = 13 * wordBytes // LINFOSEG.hmod.
        focusGranted      = -1             // OS/2 foreground session.
        processModule     = 2 * dwordBytes // PIB.pib_hmte.
        processType       = 6 * dwordBytes // PIB.pib_ultype.
    )

    local := m.popPointer(&a)
    global := m.popPointer(&a)

    if !m.guestBuffer(local, wordBytes, writeAccess) ||
        !m.guestBuffer(global, wordBytes, writeAccess) {
        return rcInvalidAddress
    }

    base := m.currentTIB() + localOffset
    thread := m.currentTIB() + tib2Offset

    if m.segments[base] == nullHandle {
        slot := aliasSelector(len(m.Image.aliases) + len(m.segments))

        m.segments[base] = slot

        m.descriptor(slot, base, readOnlyData, tileMode)
    }

    m.putShort(base, m.word(pib))
    m.putShort(base + wordBytes, m.word(pib + dwordBytes))
    m.putShort(base + localPriority, m.word(thread + dwordBytes))
    m.putShort(base + localTID, m.word(thread))
    m.putShort(base + localSession, foregroundSession)
    m.putShort(base + localFocus, focusGranted)
    m.putShort(base + localType, m.word(pib + processType))
    m.putShort(base + localModule, m.word(pib + processModule))
    m.putShort(global, gis >> tileSelectorShift)
    m.putShort(local, m.segments[base])

    return rcOK
}
