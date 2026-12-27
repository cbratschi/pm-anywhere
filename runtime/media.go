package pm

import (
    "runtime"
    "strings"
    "time"
)

// physicalMemory is the guest's reported RAM in bytes, independent of host memory.
const physicalMemory = 64 << 20

// The block devices are immutable, zero-filled virtual media. Their handles
// are outside the DOS file table and never refer to physical host devices.
const (
    diskHandle      = 0x600
    diskCount       = 2
    diskCylinders   = 1024
    diskHeads       = 16
    sectorsPerTrack = 128
    sectorBytes     = 512

    diskRate = 32 << 20 // Bytes per second transferred by a virtual disk.
    cdRate   = 8 << 20  // Bytes per second transferred by the optical drive.
    portRate = 64 << 20 // Bytes per second on the programmed I/O bus.

    opticalDisk   = 4 // One-based number of D: when no user volume occupies it.
    cdManager     = 0x610
    cdDrive       = 0x611
    cdSectors     = 320000
    cdSectorBytes = 2048
)

// virtualMedia tracks per-process device opens and the optical byte offset.
// Reads share an empty extent. No guest writes can reach a mounted folder.
type virtualMedia struct {
    disks   [diskCount]bool
    manager bool
    optical bool
    offset  int               // Byte offset in the read-only optical disc.
    track   [diskCount]int    // Last cylinder visited by each virtual head.
    nextCD  int               // Byte offset after the previous optical read.
    ready   map[int]time.Time // Pending read completion by guest thread ID.
}

// emptyExtent supplies read-only zero sectors for all virtual devices.
// Keep the buffer separate from the Go pointers in virtualMedia for cgo.
var emptyExtent [128 * 1024]byte

// scheduleRead paces guest transfers at virtual controller speeds. Without
// device latency, memory copies can wrap a timed reader's 32-bit byte count.
func (m *Machine) scheduleRead(size, rate int, seek time.Duration) {
    if !m.atThreadRoot() || (m.workerID == 0 && m.toolUntil.IsZero()) {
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

        m.waitForMedia(now.Add(occupied))
    }
}

// ResumeDelay returns the number of milliseconds before the next useful
// browser resume. Zero requests an immediate turn on the host event loop.
func (m *Machine) ResumeDelay() int {
    if m.resumeAt.IsZero() {
        return 0
    }

    remaining := max(0, time.Until(m.resumeAt))

    return int((remaining + time.Millisecond - 1) / time.Millisecond)
}

// waitForMedia waits until the next device completion while all guests are
// blocked. Native waits count as idle time. The browser yields to JavaScript,
// which closes the active interval until the host resumes the job.
func (m *Machine) waitForMedia(ready time.Time) {
    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    if runtime.GOOS != "js" {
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

        m.waitForMedia(ready)
    }

    delete(m.media.ready, m.workerID)

    return false
}

// physicalDisk counts the virtual disks, opens one by number or releases it.
// The OS/2 interface passes 16-bit handles even for 32-bit callers.
func (m *Machine) physicalDisk(p params) int {
    switch p[0] {
        case 1:
            if p[1] == 0 || p[2] < 2 {
                return rcInvalidParameter
            }

            count := byte(0)

            if m.media != nil {
                count = diskCount
            }

            m.write(p[1], []byte{count, 0})

        case 2:
            if m.media == nil || p[1] == 0 || p[2] < 2 || p[3] == 0 || p[4] < 2 {
                return rcInvalidParameter
            }

            name := m.read(p[3], 2)
            index := int(name[0]) - '1'

            if index < 0 || index >= diskCount || name[1] != ':' {
                return rcInvalidDrive
            }

            handle := diskHandle + index
            m.media.disks[index] = true

            m.write(p[1], []byte{byte(handle), byte(handle >> 8)})

        case 3:
            if m.media == nil || p[3] == 0 || p[4] < 2 {
                return rcInvalidParameter
            }

            index := int(le.Uint16(m.read(p[3], 2))) - diskHandle

            if index < 0 || index >= diskCount || !m.media.disks[index] {
                return rcInvalidHandle
            }

            m.media.disks[index] = false

        default:
            return rcInvalidParameter
    }

    return 0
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

// deviceControl answers the disk geometry, track read and CD identification
// requests. Output lengths and pointers are checked before writing guest data.
func (m *Machine) deviceControl(p params) int {
    media := m.media

    if media == nil {
        return 1
    }

    var data []byte
    var track int

    switch p[1] {
        case 9:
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

                case 0x64:
                    if p[3] == 0 || p[4] < 9 {
                        return rcInvalidParameter
                    }

                    layout := m.read(p[3], 9)
                    head := le.Uint16(layout[1:])
                    cylinder := le.Uint16(layout[3:])
                    first := int(le.Uint16(layout[5:]))
                    count := int(le.Uint16(layout[7:]))

                    if head >= diskHeads || cylinder >= diskCylinders ||
                        count < 1 || first + count > sectorsPerTrack || p[4] < 9 + 4 * (first + count) {
                        return rcInvalidParameter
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

    if p[6] == 0 || p[7] < len(data) {
        return rcInvalidParameter
    }

    if p[1] == 9 && p[2] == 0x64 {
        var seek time.Duration

        index := p[0] - diskHandle

        if delta := track - media.track[index]; delta < -1 || delta > 1 {
            seek = 8 * time.Millisecond
        }

        media.track[index] = track

        m.scheduleRead(len(data), diskRate, seek)
    }

    m.write(p[6], data)

    if p[8] != 0 {
        m.words(p[8], len(data))
    }

    return 0
}

// opticalIO supports seeking, reading and closing the virtual CD. Reads
// stop at the end of the disc and reject transfers larger than one extent.
func (m *Machine) opticalIO(api string, p params) int {
    const size = cdSectors * cdSectorBytes

    media := m.media

    if p[0] == cdManager && api == "DosClose" && media.manager {
        media.manager = false

        return 0
    }

    if p[0] != cdDrive || !media.optical {
        return rcInvalidHandle
    }

    switch api {
        case "DosClose":
            media.optical = false

        case "DosSetFilePtr":
            if p[2] < 0 || p[2] > 2 || p[3] == 0 {
                return rcInvalidParameter
            }

            base := [3]int{0, media.offset, size}
            offset := base[p[2]] + int(int32(p[1]))

            if offset < 0 || offset > size {
                return rcInvalidParameter
            }

            media.offset = offset

            m.words(p[3], offset)

        case "DosRead":
            count := min(p[2], size - media.offset)

            if count < 0 || count > len(emptyExtent) || p[1] == 0 || p[3] == 0 {
                return rcInvalidParameter
            }

            m.write(p[1], emptyExtent[:count])
            m.words(p[3], count)

            if count > 0 {
                var seek time.Duration

                if media.offset != media.nextCD {
                    seek = 60 * time.Millisecond
                }

                m.scheduleRead(count, cdRate, seek)
            }

            media.offset += count
            media.nextCD = media.offset

        default:
            return rcAccessDenied
    }

    return 0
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

// readOptical reads at most one extent, stopping at the end of the disc and
// scheduling the modeled transfer delay.
func (m *Machine) readOptical(p params) int {
    if !m.validOptical(p[0]) {
        return rcInvalidHandle
    }

    media := m.media

    const opticalSeek = 60 * time.Millisecond // Simulated nonsequential CD seek.

    count := min(p[2], opticalBytes - media.offset)

    if count < 0 || count > len(emptyExtent) || p[1] == nullPointer || p[3] == nullPointer {
        return rcInvalidParameter
    }

    m.write(p[1], emptyExtent[:count])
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
