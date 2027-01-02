package pm

import (
    "fmt"
    "runtime"
    "strings"
    "time"
)

// The block devices are immutable, zero-filled virtual media. Their handles
// are outside the DOS file table and never refer to physical host devices.
const (
    diskHandle      = 0x600
    diskCount       = 2
    diskCylinders   = 1024
    diskHeads       = 16
    sectorsPerTrack = 128
    sectorBytes     = 512

    diskRate = 32 * bytesPerMiB // Bytes per second transferred by a virtual disk.
    cdRate   = 8 * bytesPerMiB  // Bytes per second transferred by the optical drive.
    portRate = 64 * bytesPerMiB // Bytes per second on the programmed I/O bus.

    diskSeek         = 8 * time.Millisecond  // Modeled seek beyond the adjacent cylinder.
    adjacentCylinder = 1                     // No seek charge between neighbors in the optional model.
    opticalSeek      = 60 * time.Millisecond // Modeled nonsequential CD seek.

    opticalDisk   = 4 // One-based number of D: when no user volume occupies it.
    cdManager     = 0x610
    cdDrive       = 0x611
    cdSectors     = 320000
    cdSectorBytes = 2048
)

// MediaPacingNotice describes the simulated rates for both host adapters.
// Show it only when the host explicitly selects the compatibility model.
func MediaPacingNotice() string {
    return fmt.Sprintf(
        "Virtual media pacing enabled. Disk %d MiB/s, CD %d MiB/s, programmed I/O %d MiB/s, simulated seeks.",
        diskRate / bytesPerMiB,
        cdRate / bytesPerMiB,
        portRate / bytesPerMiB,
    )
}

// virtualMedia tracks per-process device opens and the optical byte offset.
// Reads share an empty extent. No guest writes can reach a mounted folder.
type virtualMedia struct {
    disks   [diskCount]bool
    warned  [diskCount]bool // The session owner reports each crossed boundary once.
    manager bool
    optical bool
    offset  int               // Byte offset in the read-only optical disc.
    track   [diskCount]int    // Last cylinder visited by each virtual head.
    nextCD  int               // Byte offset after the previous optical read.
    ready   map[int]time.Time // Pending read completion by guest thread ID.
}

// mediaChunkBytes bounds the reusable transfer buffer, never a CD read.
// Its size must cover at least one complete disk track.
const mediaChunkBytes = 128 << 10

// emptyExtent supplies read-only zero sectors for all virtual devices.
// Keep the buffer separate from the Go pointers in virtualMedia for cgo.
var emptyExtent [mediaChunkBytes]byte

// scheduleRead optionally models controller throughput and seek latency.
// Unpaced reads can wrap a timed reader's 32-bit byte count. Only the
// host can opt into pacing, and regular file transfers never use it.
func (m *Machine) scheduleRead(size, rate int, seek time.Duration) {
    if !m.Profile.PaceMedia || m.media == nil || !m.atThreadRoot() || (m.workerID == mainThreadID && m.toolUntil.IsZero()) {
        return
    }

    if m.media.ready == nil {
        m.media.ready = make(map[int]time.Time)
    }

    now := time.Now()
    transfer := time.Duration(size) * time.Second / time.Duration(rate)
    m.media.ready[m.workerID] = now.Add(seek + transfer)

    //programmed I/O occupies the CPU during the port transfer
    //other threads can run during the remaining device latency
    if m.workerID != 0 && len(m.workers) != 0 {
        occupied := time.Duration(size) * time.Second / portRate

        m.waitUntilReady(now.Add(occupied))
    }
}

// ResumeDelay returns the number of milliseconds before the next useful
// host resume. Zero requests an immediate turn on the event loop.
func (m *Machine) ResumeDelay() int {
    if m.resumeAt.IsZero() {
        return 0
    }

    remaining := max(0, time.Until(m.resumeAt))

    return int((remaining + time.Millisecond - 1) / time.Millisecond)
}

// waitUntilReady waits for a sleeping thread or device when no peers can run.
// Synchronous waits count as idle time. Interactive and browser hosts
// receive the first useful wakeup time and can keep servicing other windows.
func (m *Machine) waitUntilReady(ready time.Time) {
    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    if owner.yieldUI == nil || runtime.GOOS != "js" && !owner.interactiveTurn() {
        if !owner.usage.entered.IsZero() {
            owner.usage.end()

            defer func() {
                owner.usage.begin(time.Now())
            }()
        }

        time.Sleep(time.Until(ready))

        return
    }

    for time.Now().Before(ready) {
        owner.resumeAt = ready

        owner.yieldJob()

        owner.resumeAt = time.Time{}
    }
}

// pauseForRead yields a waiting thread to its siblings, or a waiting
// child to the parent scheduler.
func (m *Machine) pauseForRead(now time.Time) bool {
    ready, pending := m.media.ready[m.workerID]

    if !pending {
        return false
    }

    if now.Before(ready) {
        if m.workerID == 0 {
            return true
        }

        if len(m.workers) > 0 {
            m.preempted = true

            return true
        }

        m.waitUntilReady(ready)
    }

    delete(m.media.ready, m.workerID)

    return false
}

// physicalDisk counts the virtual disks, opens one by number or releases it.
// The OS/2 interface passes 16-bit handles even for 32-bit callers.
func (m *Machine) physicalDisk(p params) int {
    const (
        countPartitionableDisks = 1         // INFO_COUNT_PARTITIONABLE_DISKS
        getIOCTLHandle          = 2         // INFO_GETIOCTLHANDLE
        freeIOCTLHandle         = 3         // INFO_FREEIOCTLHANDLE
        diskNameBytes           = len("1:") // One-based drive number and colon.
        noDevices               = 0         // Ordinary sessions attach no disk controllers.
    )

    switch p[0] {
        case countPartitionableDisks:
            if p[1] == nullPointer || p[2] < wordBytes {
                return rcInvalidParameter
            }

            if !m.guestBuffer(p[1], wordBytes, writeAccess) {
                return rcInvalidAddress
            }

            count := noDevices

            if m.media != nil {
                count = diskCount
            }

            m.putShort(p[1], count)

        case getIOCTLHandle:
            if m.media == nil ||
                p[1] == nullPointer || p[2] < wordBytes ||
                p[3] == nullPointer || p[4] < diskNameBytes {
                return rcInvalidParameter
            }

            if !m.guestBuffer(p[3], diskNameBytes, readAccess) ||
                !m.guestBuffer(p[1], wordBytes, writeAccess) {
                return rcInvalidAddress
            }

            name := m.read(p[3], diskNameBytes)
            index := int(name[0]) - '1'

            if index < 0 || index >= diskCount || name[1] != ':' {
                return rcInvalidDrive
            }

            m.putShort(p[1], diskHandle + index)

            m.media.disks[index] = true

        case freeIOCTLHandle:
            if m.media == nil || p[3] == nullPointer || p[4] < wordBytes {
                return rcInvalidParameter
            }

            if !m.guestBuffer(p[3], wordBytes, readAccess) {
                return rcInvalidAddress
            }

            index := int(le.Uint16(m.read(p[3], wordBytes))) - diskHandle

            if index < 0 || index >= diskCount || !m.media.disks[index] {
                return rcInvalidHandle
            }

            m.media.disks[index] = false

        default:
            return rcInvalidParameter
    }

    return rcOK
}

// openDevice reserves the virtual CD manager and a direct-access D: handle
// only while no user snapshot occupies D:. Other opens go to the guest drive.
func (m *Machine) openDevice(name string, mode int) int {
    if m.media == nil ||
        m.Drive.disk(opticalDisk) != unmountedDrive ||
        mode & fileAccessBits != openAccessReadOnly {
        return nullHandle
    }

    switch strings.ToUpper(name) {
        case "\\DEV\\CD-ROM2$":
            m.media.manager = true

            return cdManager

        case "D:":
            if mode & openDASD != 0 {
                m.media.optical = true
                m.media.offset = 0

                return cdDrive
            }
    }

    return nullHandle
}

// warnDiskEnd reports an out-of-range cylinder to the host even when the
// child that requested it exits successfully. It never changes guest output.
func (m *Machine) warnDiskEnd(index int, cylinder uint16) {
    owner := m

    for owner.parent != nil {
        owner = owner.parent
    }

    if owner.MediaWarning == nil || owner.media == nil || owner.media.warned[index] {
        return
    }

    owner.media.warned[index] = true

    owner.MediaWarning(fmt.Sprintf(
        "Read past the end of virtual disk %d. Requested cylinder %d, last cylinder %d. The transfer failed.",
        index + 1,
        cylinder,
        diskCylinders - 1,
    ))
}

// deviceControl answers the disk geometry, track read and CD identification
// requests. Output lengths and pointers are checked before writing guest data.
func (m *Machine) deviceControl(p params) int {
    const (
        physicalDisk = 0x09 // IOCTL_PHYSICALDISK
        readTrack    = 0x64 // PDSK_READPHYSTRACK
    )

    media := m.media

    if media == nil {
        return rcInvalidFunction
    }

    var data []byte
    var track int

    switch p[1] {
        case physicalDisk:
            index := p[0] - diskHandle

            if index < 0 || index >= diskCount || !media.disks[index] {
                return rcInvalidHandle
            }

            switch p[2] {
                case 0, 1:
                    return 0

                case 0x63:
                    data = make([]byte, 16)

                    le.PutUint16(data[2:], diskCylinders)
                    le.PutUint16(data[4:], diskHeads)
                    le.PutUint16(data[6:], sectorsPerTrack)

                case readTrack:
                    //packed TRACKLAYOUT starts with a BYTE and four USHORTs
                    const (
                        headOffset     = 1 // Skip bCommand.
                        cylinderOffset = headOffset + wordBytes
                        firstOffset    = cylinderOffset + wordBytes
                        countOffset    = firstOffset + wordBytes
                        trackHeader    = countOffset + wordBytes
                        sectorEntry    = 2 * wordBytes // Sector number and size in TrackTable.
                    )

                    if p[3] == nullPointer || p[4] < trackHeader {
                        return rcInvalidParameter
                    }

                    if !m.guestBuffer(p[3], trackHeader, readAccess) {
                        return rcInvalidAddress
                    }

                    layout := m.read(p[3], trackHeader)
                    head := le.Uint16(layout[headOffset:])
                    cylinder := le.Uint16(layout[cylinderOffset:])
                    first := int(le.Uint16(layout[firstOffset:]))
                    count := int(le.Uint16(layout[countOffset:]))
                    required := trackHeader + sectorEntry * (first + count)

                    if cylinder >= diskCylinders {
                        m.warnDiskEnd(index, cylinder)

                        return rcInvalidParameter
                    }

                    if head >= diskHeads || count < 1 || first + count > sectorsPerTrack || p[4] < required {
                        return rcInvalidParameter
                    }

                    if !m.guestBuffer(p[3] + trackHeader, required - trackHeader, readAccess) {
                        return rcInvalidAddress
                    }

                    data = emptyExtent[:count * sectorBytes]
                    track = int(cylinder)

                default:
                    return 1
            }

        case 0x82:
            if p[0] != cdManager || !media.manager || p[2] != 0x60 {
                return 1
            }

            data = []byte{1, 0, 3, 0}

        case 0x80:
            if p[0] != cdDrive || !media.optical {
                return 1
            }

            switch p[2] {
                case 0x46:
                    return 0

                case 0x79:
                    data = make([]byte, 10)

                default:
                    return 1
            }

        default:
            return 1
    }

    if p[6] == nullPointer || p[7] < len(data) {
        return rcInvalidParameter
    }

    //a rejected read must neither move the virtual head nor consume time
    if !m.guestBuffer(p[6], len(data), writeAccess) ||
        p[8] != nullPointer && !m.guestBuffer(p[8], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if p[1] == physicalDisk && p[2] == readTrack {
        var seek time.Duration

        index := p[0] - diskHandle

        if delta := track - media.track[index]; delta < -adjacentCylinder || delta > adjacentCylinder {
            seek = diskSeek
        }

        media.track[index] = track

        m.scheduleRead(len(data), diskRate, seek)
    }

    m.write(p[6], data)

    if p[8] != nullPointer {
        m.words(p[8], len(data))
    }

    return rcOK
}

// opticalBytes is the total addressable size of the read-only CD in bytes.
const opticalBytes = cdSectors * cdSectorBytes

// opticalHandle identifies the reserved manager and drive in a media session.
func (m *Machine) opticalHandle(handle int) bool {
    return m.media != nil && (handle == cdManager || handle == cdDrive)
}

// validOptical checks that the CD handle refers to the open drive.
func (m *Machine) validOptical(handle int) bool {
    return handle == cdDrive && m.media.optical
}

// rejectOpticalWrite distinguishes a read-only disc from a closed device.
func (m *Machine) rejectOpticalWrite(handle int) int {
    if !m.validOptical(handle) {
        return rcInvalidHandle
    }

    return rcAccessDenied
}

// closeOptical releases the manager or the open CD handle without affecting the host.
func (m *Machine) closeOptical(handle int) int {
    if handle == cdManager && m.media.manager {
        m.media.manager = false

        return rcOK
    }

    if !m.validOptical(handle) {
        return rcInvalidHandle
    }

    m.media.optical = false

    return rcOK
}

// seekOptical moves the virtual CD offset relative to the start, current position or
// end.
func (m *Machine) seekOptical(p params) int {
    if !m.validOptical(p[0]) {
        return rcInvalidHandle
    }

    media := m.media

    if p[2] < 0 || p[2] > seekFromEnd || p[3] == nullPointer {
        return rcInvalidParameter
    }

    base := [...]int{0, media.offset, opticalBytes}
    offset := base[p[2]] + int(int32(p[1]))

    if offset < 0 || offset > opticalBytes {
        return rcInvalidParameter
    }

    media.offset = offset

    m.words(p[3], offset)

    return rcOK
}

// readOptical fills the guest buffer up to the end of the disc. One
// request schedules at most one optional delay, regardless of chunk count.
// Validate the whole destination before writing the first sector.
func (m *Machine) readOptical(p params) int {
    if !m.validOptical(p[0]) {
        return rcInvalidHandle
    }

    media := m.media

    count := min(p[2], opticalBytes - media.offset)

    if count < 0 || p[1] == nullPointer || !m.guestBuffer(p[3], dwordBytes, writeAccess) ||
        count > 0 && !m.guestBuffer(p[1], count, writeAccess) {
        return rcInvalidParameter
    }

    for offset := 0; offset < count; {
        size := min(len(emptyExtent), count - offset)

        m.write(p[1] + offset, emptyExtent[:size])

        offset += size
    }

    m.words(p[3], count)

    if count > 0 {
        var seek time.Duration

        if media.offset != media.nextCD {
            seek = opticalSeek
        }

        m.scheduleRead(count, cdRate, seek)
    }

    media.offset += count
    media.nextCD = media.offset

    return rcOK
}
