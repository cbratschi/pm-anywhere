package pm

import "time"

// writeGlobalInfo packs the two counters, local calendar, OS/2 clock
// resolution and version into the read-only GINFOSEG in one operation.
func (c *cpu) writeGlobalInfo(now time.Time, uptimeMS int) {
    const (
        fieldByte   = 1          // Width of each UCHAR in the packed GINFOSEG.
        elapsed     = dwordBytes // ULONG msecs follows the Unix seconds.
        hour        = elapsed + dwordBytes
        minute      = hour + fieldByte
        second      = minute + fieldByte
        hundredths  = second + fieldByte
        zone        = hundredths + fieldByte // Minutes west of UTC as a signed short.
        interval    = zone + wordBytes
        day         = interval + wordBytes
        month       = day + fieldByte
        year        = month + fieldByte
        weekday     = year + wordBytes
        major       = weekday + fieldByte
        minor       = major + fieldByte
        infoBytes   = minor + fieldByte
        centisecond = time.Second / 100 // GINFOSEG.hundredths
    )

    var data [infoBytes]byte

    _, offset := now.Zone()
    west := -offset / int(time.Minute / time.Second)

    le.PutUint32(data[:], uint32(now.Unix()))
    le.PutUint32(data[elapsed:], uint32(uptimeMS))

    data[hour] = byte(now.Hour())
    data[minute] = byte(now.Minute())
    data[second] = byte(now.Second())
    data[hundredths] = byte(time.Duration(now.Nanosecond()) / centisecond)

    le.PutUint16(data[zone:], uint16(west))
    le.PutUint16(data[interval:], uint16(pmTickUnits))

    data[day] = byte(now.Day())
    data[month] = byte(now.Month())

    le.PutUint16(data[year:], uint16(now.Year()))

    data[weekday] = byte(now.Weekday())
    data[major] = warpMajor
    data[minor] = warpMinor

    c.write(gis, data[:])
}

// dosGetInfoSeg returns the read-only system clock and the active thread's
// local information segment to 16-bit callers in Pascal argument order.
// The process and thread fields mirror the PIB and TIB2. The unused
// 16-bit program layout fields stay zero for flat LX executables.
func (m *Machine) dosGetInfoSeg(a farArgs) int {
    local := m.popPointer(&a)
    global := m.popPointer(&a)

    if !m.guestBuffer(local, wordBytes, writeAccess) ||
        !m.guestBuffer(global, wordBytes, writeAccess) {
        return rcInvalidAddress
    }

    m.enableLocalInfo()
    m.putShort(global, globalInfoSelector)
    m.putShort(local, localInfoSelector)

    return rcOK
}

// enableLocalInfo installs the LIS on demand for both DosGetInfoSeg
// and static DosLocalInfo imports. The LDT selector remains stable.
func (m *Machine) enableLocalInfo() {
    if !m.process.localInfo {
        uc(memMap(m.handle, lis, page, readAccess))

        m.process.localInfo = true
    }

    m.refreshLocalInfo()
}

// refreshLocalInfo mirrors the PIB and active TIB2 into the guest's
// fixed LINFOSEG tile after a thread, session or priority change.
func (m *Machine) refreshLocalInfo() {
    if !m.process.localInfo {
        return
    }

    const (
        localPriority     = 2 * wordBytes  // LINFOSEG.prtyCurrent.
        localTID          = 3 * wordBytes  // LINFOSEG.tidCurrent.
        localSession      = 4 * wordBytes  // LINFOSEG.sgCurrent.
        foregroundSession = 1              // Same private foreground session as DosQuerySysInfo.
        localFocus        = 6 * wordBytes  // LINFOSEG.fForeground.
        localType         = 7 * wordBytes  // LINFOSEG.typeProcess is one byte followed by padding.
        localModule       = 13 * wordBytes // LINFOSEG.hmod.
        focusGranted      = -1             // OS/2 foreground session.
        processModule     = 2 * dwordBytes // PIB.pib_hmte.
        processType       = 6 * dwordBytes // PIB.pib_ultype.
        threadPriority    = dwordBytes     // TIB2.tib2_ulpri follows the thread ID.
        threadBytes       = threadPriority + dwordBytes
    )

    var data [localModule + wordBytes]byte

    thread := m.read(m.currentTIB() + tib2Offset, threadBytes)
    process := m.read(pib, processType + dwordBytes)

    le.PutUint16(data[:], le.Uint16(process))
    le.PutUint16(data[wordBytes:], le.Uint16(process[dwordBytes:]))
    le.PutUint16(data[localPriority:], le.Uint16(thread[threadPriority:]))
    le.PutUint16(data[localTID:], le.Uint16(thread))
    le.PutUint16(data[localSession:], foregroundSession)
    le.PutUint16(data[localFocus:], focusGranted & wordMask)

    data[localType] = process[processType]

    le.PutUint16(data[localModule:], le.Uint16(process[processModule:]))
    m.write(lis, data[:])
}
