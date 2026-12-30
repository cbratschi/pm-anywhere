package pm

import (
    "bytes"
    "strings"
    "time"
)

// dosGetDateTime writes a packed local timestamp and minutes west of UTC.
func (m *Machine) dosGetDateTime(p params) int {
    const (
        centisecond = time.Second / 100 // DATETIME.hundredths
        clockReads  = 8                 // Repeated timestamp reads without other imports indicate a busy wait.
    )

    now := time.Now()

    if d := &m.display; m.atMainRoot() && m.renderingVideo() {
        if d.lastClockCall + 1 != m.Calls {
            d.polls = 0
        }

        d.lastClockCall = m.Calls

        d.polls++

        if d.polls >= clockReads {
            d.clockWake = now.Truncate(centisecond).Add(centisecond)
        }
    }

    now = m.wallClock.at(now)
    _, zone := now.Zone()
    year, month, day := now.Date()
    minutes := -zone / int(time.Minute / time.Second)

    m.write(p[0], []byte{
        byte(now.Hour()),
        byte(now.Minute()),
        byte(now.Second()),
        byte(time.Duration(now.Nanosecond()) / centisecond),
        byte(day),
        byte(month),
        byte(year),
        byte(year >> byteBits),
        byte(minutes),
        byte(minutes >> byteBits),
        byte(now.Weekday()),
    })

    return rcOK
}

// dosQueryDBCSEnv writes the empty lead-byte table for either prepared OEM page.
func (m *Machine) dosQueryDBCSEnv(p params) int {
    if p[0] < wordBytes {
        return rcBufferOverflow
    }

    m.putShort(p[2], 0)

    return rcOK
}

// processCodePage returns the active DOS encoding, initially CP850.
func (m *Machine) processCodePage() int {
    const initialPage = 0 // No explicit DosSetProcessCp call yet.

    if m.process.codePage == initialPage {
        return guestCodePage
    }

    return m.process.codePage
}

// dosSetProcessCp selects a prepared page without changing the keyboard,
// VIO display, PM message queue or names on the virtual volume.
func (m *Machine) dosSetProcessCp(p params) int {
    if _, installed := pathPages[p[0]]; !installed {
        return rcInvalidCodePage
    }

    m.process.codePage = p[0]

    return rcOK
}

// dosQueryCP returns the current page followed by the prepared pages.
// Capacity and returned length are bytes. Write only complete ULONGs.
func (m *Machine) dosQueryCP(p params) int {
    pages := [...]int{m.processCodePage(), guestCodePage, pcCodePage}
    count := min(len(pages), p[0] / dwordBytes)
    size := count * dwordBytes

    if count <= 0 {
        return rcCodePageListTooSmall
    }

    if !m.guestBuffer(p[1], size, writeAccess) || !m.guestBuffer(p[2], dwordBytes, writeAccess) {
        return rcCodePageNotMoved
    }

    m.words(p[1], pages[:count]...)
    m.words(p[2], size)

    return rcOK
}

// dosScanEnv returns a pointer into the guest environment or the missing-variable
// error.
func (m *Machine) dosScanEnv(p params) int {
    name := m.text(p[0])

    const terminatorBytes = 1 // Each CP850 entry ends with one NUL.

    for pos := env; pos < env + page; {
        entry := m.stringBytes(pos, env + page - pos)

        if len(entry) == 0 {
            break
        }

        separator := bytes.IndexByte(entry, '=')

        if separator >= 0 && strings.EqualFold(decode(entry[:separator]), name) {
            m.words(p[1], pos + separator + 1)

            return rcOK
        }

        pos += len(entry) + terminatorBytes
    }

    return rcEnvVarNotFound // ERROR_ENVVAR_NOT_FOUND
}

// dosTrueGetMessage returns an empty result when no message catalog is available.
func (m *Machine) dosTrueGetMessage(p params) int {
    if p[7] != nullPointer {
        m.words(p[7], 0)
    }

    return rcMessageUnavailable // ERROR_MR_UN_ACC_MSGF
}

// dosQuerySysInfo copies a contiguous range of the one-based virtual system values.
func (m *Machine) dosQuerySysInfo(p params) int {
    const (
        mibShift          = 20                         // QSV_VIRTUALADDRESSLIMIT reports MiB.
        residentMemory    = physicalMemory - heapBytes // Virtual RAM reserved outside the allocation arena.
        noHighArena       = 0                          // This guest has no mappings above the 512 MiB boundary.
        textSessions      = 128                        // Virtual limit reported to VIO applications.
        pmSessions        = 32                         // Reported Presentation Manager session capacity.
        dosSessions       = 1                          // One advertised virtual DOS machine.
        bootDrive         = 3                          // QSV_BOOT_DRIVE numbers A through Z from one.
        dynamicPriority   = 1                          // Report dynamic priority variation enabled.
        maxWaitSeconds    = 32                         // QSV_MAX_WAIT before a priority boost.
        minSliceMS        = 1                          // Shortest advertised scheduler timeslice in milliseconds.
        maxSliceMS        = 16                         // Longest advertised scheduler timeslice in milliseconds.
        warpMajor         = 20                         // OS/2 2.x and Warp use major version 20.
        warpMinor         = 40                         // Warp 4 minor version.
        timerInterval     = pmTickUnits                // QSV_TIMER_INTERVAL in tenths of a millisecond.
        foregroundSession = 1                          // The guest's own foreground session.
        rootProcess       = 1                          // Account for the owner of the child process slots.
    )

    if p[0] < qsvMaxPathLength || p[1] > qsvInt10Enabled ||
        p[0] > p[1] || p[2] == nullPointer || p[3] < dwordBytes * (p[1] - p[0] + 1) {
        return rcInvalidParameter
    }

    //QSV values model one Warp 4 session independently of host resources
    info := [qsvInt10Enabled + 1]int{
        qsvMaxPathLength:       guestPathBytes,
        qsvMaxTextSessions:     textSessions,
        qsvMaxPMSessions:       pmSessions,
        qsvMaxVDMSessions:      dosSessions,
        qsvBootDrive:           bootDrive,
        qsvDynPriVariation:     dynamicPriority,
        qsvMaxWait:             maxWaitSeconds,
        qsvMinSlice:            minSliceMS,
        qsvMaxSlice:            maxSliceMS,
        qsvPageSize:            page,
        qsvVersionMajor:        warpMajor,
        qsvVersionMinor:        warpMinor,
        qsvTotPhysMem:          physicalMemory,
        qsvTotResMem:           residentMemory,
        qsvTimerInterval:       timerInterval,
        qsvMaxCompLength:       guestComponentBytes,
        qsvForegroundFSSession: foregroundSession,
        qsvForegroundProcess:   m.word(pib),
        qsvNumProcessors:       m.Processors(),
        qsvMaxHighPrMem:        noHighArena,
        qsvMaxHighShMem:        noHighArena,
        qsvMaxProcesses:        rootProcess + len(m.toolsRunning),
        qsvVirtualAddressLimit: virtualAddressLimit >> mibShift,
    }

    if p[0] <= qsvMaxShMem && p[1] >= qsvTotAvailMem {
        info[qsvTotAvailMem], info[qsvMaxPrMem] = m.availableMemory(false)
        info[qsvMaxShMem] = info[qsvMaxPrMem]

        if m.parent != nil {
            _, info[qsvMaxShMem] = m.availableMemory(true)
        }
    }

    now := time.Now()
    seconds := m.wallClock.at(now).Unix()
    info[qsvMSCount] = m.uptimeMS(now)
    info[qsvTimeLow] = int(uint32(seconds))
    info[qsvTimeHigh] = int(seconds >> dwordBits)

    m.words(p[2], info[p[0]:p[1] + 1]...)

    return rcOK
}

// dosQueryCollate returns the byte-order collation table.
func (m *Machine) dosQueryCollate(p params) int {
    const weightsCount = 1 << byteBits // One collation weight per OEM byte.

    // Provide byte-order weights for the single-byte guest code page.
    if p[0] < weightsCount {
        return rcBufferOverflow
    }

    var weights [weightsCount]byte

    for i := range weights {
        weights[i] = byte(i)
    }

    m.write(p[2], weights[:])
    m.words(p[3], len(weights))

    return rcOK
}

// dosMapCase translates exactly cb bytes, including embedded NULs. The
// optional COUNTRYCODE contains two guest ULONGs. The supported tables
// have the same one-byte uppercase mappings for all supported countries.
func (m *Machine) dosMapCase(p params) int {
    const countryBytes = 2 * dwordBytes // COUNTRYCODE.country and .codepage.

    count, country, address := p[0], p[1], p[2]
    cp := m.processCodePage()

    if country != nullPointer {
        if !m.guestBuffer(country, countryBytes, readAccess) {
            return rcInvalidParameter
        }

        cp = m.word(country + dwordBytes)
    }

    table := m.upperPage(cp)

    if table == nil {
        return rcCodePageNotFound
    }

    if count == 0 {
        return rcOK
    }

    if count < 0 || count > maxFile || !m.guestBuffer(address, count, readAccess | writeAccess) {
        return rcInvalidParameter
    }

    data := m.read(address, count)

    upperBytes(data, table)
    m.write(address, data)

    return rcOK
}

// upperCP850 preserves character positions by replacing only encoded
// single-byte uppercase equivalents in the virtual desktop code page.
func upperCP850(data []byte) {
    upperBytes(data, pmTextPages[guestCodePage])
}

// dosQueryCtryInfo returns a bounded prefix of the virtual US country record.
func (m *Machine) dosQueryCtryInfo(p params) int {
    const (
        prefix       = 3 * dwordBytes // COUNTRYINFO country, code page and date format.
        countryBytes = 44             // Packed COUNTRYINFO for the virtual US session.
        unitedStates = 1              // COUNTRY_USA
        monthFirst   = 0              // Date format MM/DD/YY.
        currency     = prefix         // szCurrency, five bytes including NUL.
        thousands    = 17             // szThousandsSeparator.
        decimal      = 19             // szDecimal.
        date         = 21             // szDateSeparator.
        clock        = 23             // szTimeSeparator.
        precision    = 26             // cDecimalPlace.
        list         = 28             // szDataSeparator.
        cents        = 2              // Two fractional digits in US currency.
    )

    if p[0] < prefix {
        return rcBufferOverflow
    }

    n := min(p[0], countryBytes)

    //COUNTRYINFO for the virtual US English session
    data := [countryBytes]byte{
        currency:  '$',
        thousands: ',',
        decimal:   '.',
        date:      '/',
        clock:     ':',
        precision: cents,
        list:      ',',
    }

    m.write(p[2], data[:n])
    m.words(p[2], unitedStates, m.processCodePage(), monthFirst)
    m.words(p[3], n)

    return rcOK
}

// dosPerfSysCall reads virtual CPU counters for either DOSCALLS module name.
func (m *Machine) dosPerfSysCall(p params) int {
    return m.cpuCounters(p)
}

// uptimeMS returns the unsigned OS/2 millisecond count since virtual boot.
// The monotonic subtraction tolerates host clock changes. A ULONG wraps
// naturally after about 49.7 days of continuous uptime.
func (m *Machine) uptimeMS(now time.Time) int {
    if m.timerOrigin.IsZero() {
        m.timerOrigin = now
    }

    return int(uint32(now.Sub(m.timerOrigin).Milliseconds()))
}

// dosTmrQueryFreq reports microsecond timer ticks per second.
func (m *Machine) dosTmrQueryFreq(p params) int {
    m.words(p[0], int(time.Second / time.Microsecond))

    return rcOK
}

// dosTmrQueryTime writes elapsed monotonic microseconds as a guest QWORD.
func (m *Machine) dosTmrQueryTime(p params) int {
    if m.timerOrigin.IsZero() {
        m.timerOrigin = time.Now()
    }

    ticks := time.Since(m.timerOrigin).Microseconds()

    m.words(p[0], int(uint32(ticks)), int(ticks >> dwordBits))

    return rcOK
}

// dosDevIOCtl routes a request by handle before interpreting the category.
// The configuration devices and virtual CD drive all use category 80h.
func (m *Machine) dosDevIOCtl(p params) int {
    if configHandleNumber(p[0]) {
        return m.configControl(p)
    }

    if rc, handled := m.disketteParameters(p); handled {
        return rc
    }

    return m.deviceControl(p)
}

// dosPhysicalDisk handles requests against read-only virtual disks.
func (m *Machine) dosPhysicalDisk(p params) int {
    return m.physicalDisk(p)
}

// dosDevConfig reports the installed diskette drives and other virtual devices.
func (m *Machine) dosDevConfig(p params) int {
    const (
        installed = 1 // The virtual device is present.
        floppy    = 2 // DEVINFO_FLOPPY
    )

    count := byte(installed)

    if p[1] == floppy {
        count = byte(disketteCount)
    }

    m.write(p[0], []byte{count})

    return rcOK
}

// dosError accepts the guest error mode without changing host settings.
func (m *Machine) dosError(_ params) int {
    return rcOK
}

// dosBeep acknowledges a tone request without playing host audio.
func (m *Machine) dosBeep(_ params) int {
    return rcOK
}

// splEnumQueue reports no installed virtual print queues.
func (m *Machine) splEnumQueue(p params) int {
    const (
        firstResult = 4 // pcReturned, pcTotal and pcbNeeded follow the buffer size.
        pastResults = 7
        empty       = 0 // No installed queues and no required output storage.
    )

    //the sandbox has no printer queues or remote spooler connections
    for _, out := range p[firstResult:pastResults] {
        if out != nullPointer {
            m.words(out, empty)
        }
    }

    return rcOK
}

// mciSendCommand forwards an MCI command to the session's virtual audio device.
func (m *Machine) mciSendCommand(p params) int {
    if p[1] == mciMasterAudio {
        return m.masterAudio(p)
    }

    return m.audioCommand(p)
}
