package pm

// disketteLetters reserves the first two DOS drive numbers for empty diskette
// drives. Only the guest sees these devices. Neither has a mounted directory.
const (
    disketteLetters = "AB"
    disketteCount   = len(disketteLetters)
    disketteMask    = (1 << disketteCount) - 1 // DosQueryCurrentDisk starts at bit A.
)

// currentDisk selects the active drive for queries only, never for changing drives.
const currentDisk = 0

// disketteNumber recognizes one-based DOS drive numbers. Zero refers to the
// current, mounted drive and must never refer to the empty A: drive.
func disketteNumber(number int) bool {
    return number > currentDisk && number <= disketteCount
}

// diskettePath recognizes both absolute and drive-relative floppy paths.
func diskettePath(name string) bool {
    const prefixBytes = len("A:")

    return len(name) >= prefixBytes && name[1] == ':' &&
        (name[0] == 'A' || name[0] == 'a' || name[0] == 'B' || name[0] == 'b')
}

// disketteParameters handles DSK_GETDEVICEPARAMS without opening a volume.
// The parameter packet starts with the command and a zero-based drive index.
// A device query returns the nominal geometry even with no medium inserted.
func (m *Machine) disketteParameters(p params) (int, bool) {
    const (
        logicalDrive = dwordMask // HFILE(-1) addresses a drive by index.
        ioctlDisk    = 0x08      // IOCTL_DISK
        deviceParams = 0x63      // DSK_GETDEVICEPARAMS
        packetBytes  = 2         // Command byte and logical unit.
        deviceBPB    = 0         // Return device defaults rather than media data.
    )

    if p[0] != logicalDrive || p[1] != ioctlDisk || p[2] != deviceParams {
        return rcOK, false
    }

    if p[3] == nullPointer || p[4] < packetBytes {
        return rcInvalidParameter, true
    }

    packet := m.read(p[3], packetBytes)

    if int(packet[1]) >= disketteCount {
        return rcOK, false
    }

    if packet[0] != deviceBPB {
        return rcNotReady, true
    }

    data := disketteBPB(packet[1])

    if p[6] == nullPointer || p[7] < len(data) {
        return rcInvalidParameter, true
    }

    m.write(p[6], data)

    if p[8] != nullPointer {
        m.words(p[8], len(data))
    }

    return rcOK, true
}

// disketteBPB returns a packed OS/2 BIOSPARAMETERBLOCK for the zero-based
// unit. A: is a 3.5-inch 1.44 MB drive and B: is a 5.25-inch 1.2 MB
// drive. Hidden sectors, large sectors, reserved bytes and
// fsDeviceAttr stay clear for this removable, unpartitioned device.
func disketteBPB(unit byte) []byte {
    const (
        bpbBytes     = 36 // BIOSPARAMETERBLOCK through fsDeviceAttr.
        cylindersAt  = 31 // cCylinders after abReserved.
        deviceTypeAt = cylindersAt + wordBytes
        devtype35    = 2 // DEVTYPE_35, 3.5-inch.
        devtype96TPI = 1 // DEVTYPE_96TPI, high-density 5.25-inch.
        cylinders    = 80
        heads        = 2
        clusterSize  = 1 // Sectors per FAT12 cluster.
        bootSectors  = 1
        fats         = 2
        rootEntries  = 224
    )

    //standard FAT12 device defaults for 1.44 MB and 1.2 MB diskettes
    type geometry struct {
        device, media            byte
        trackSectors, fatSectors uint16
    }

    formats := [disketteCount]geometry{
        {device: devtype35, media: 0xf0, trackSectors: 18, fatSectors: 9},
        {device: devtype96TPI, media: 0xf9, trackSectors: 15, fatSectors: 7},
    }
    format := formats[unit]
    sectors := cylinders * heads * format.trackSectors

    data := make([]byte, 0, bpbBytes)
    data = le.AppendUint16(data, sectorBytes)
    data = append(data, clusterSize)
    data = le.AppendUint16(data, bootSectors)
    data = append(data, fats)
    data = le.AppendUint16(data, rootEntries)
    data = le.AppendUint16(data, sectors)
    data = append(data, format.media)
    data = le.AppendUint16(data, format.fatSectors)
    data = le.AppendUint16(data, format.trackSectors)
    data = le.AppendUint16(data, heads)
    data = data[:bpbBytes]

    le.PutUint16(data[cylindersAt:], cylinders)

    data[deviceTypeAt] = format.device

    return data
}
