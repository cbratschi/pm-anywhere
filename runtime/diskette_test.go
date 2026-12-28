package pm

import (
    "bytes"
    "testing"
)

// TestEmptyDiskettes checks the DOS drive map, the BPB reported for each
// empty drive and the distinction between absent media and an unknown drive.
func TestEmptyDiskettes(t *testing.T) {
    const (
        bpbSize       = 36 // Packed BIOSPARAMETERBLOCK.
        current       = rasterPage
        bitmap        = current + dwordBytes
        packet        = bitmap + dwordBytes
        size          = packet + dwordBytes
        buffer        = size + dwordBytes
        name          = buffer + bpbSize
        configFloppy  = 2    // DEVINFO_FLOPPY
        diskControl   = 0x08 // IOCTL_DISK
        queryParams   = 0x63 // DSK_GETDEVICEPARAMS
        queryDevice   = 0    // Device defaults.
        queryMedia    = 1    // Parameters for an inserted diskette.
        logicalDrive  = dwordMask
        unitBytes     = 2 // Command and zero-based unit.
        diskC         = 3
        diskD         = 4
        guestDrives   = 0b111 // Two diskette drives and the session drive.
        mediaSize     = 1     // FSIL_ALLOC
        standard      = 1     // FIL_STANDARD
        emptyFile     = 0     // DosOpen initial size.
        noAttributes  = 0
        expectedUnits = 2
    )

    m := newAPIMachine(t)

    if rc := callOrdinal(t, m, "DOSCALLS.231", buffer, configFloppy); rc != rcOK ||
        m.read(buffer, 1)[0] != expectedUnits {
        t.Fatalf("DosDevConfig returned %d, expected two drives", rc)
    }

    //independent FAT12 byte fixtures include the device type and attribute word
    formats := []struct {
        path string
        bpb  []byte
    }{{
        path: "A:\\EMPTY.BMP",
        bpb: []byte{
            0x00, 0x02, 1, 1, 0, 2, 224, 0, 0x40, 0x0b, 0xf0, 9, 0, 18, 0, 2, 0,
            0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 80, 0, 2, 0, 0,
        },
    }, {
        path: "b:EMPTY.BMP",
        bpb: []byte{
            0x00, 0x02, 1, 1, 0, 2, 224, 0, 0x60, 0x09, 0xf9, 7, 0, 15, 0, 2, 0,
            0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 80, 0, 1, 0, 0,
        },
    }}
    query := func(capacity int) int {
        return callOrdinal(
            t,
            m,
            "DOSCALLS.284",
            logicalDrive,
            diskControl,
            queryParams,
            packet,
            unitBytes,
            nullPointer,
            buffer,
            capacity,
            size,
        )
    }

    for index, drive := range formats {
        number := index + 1

        m.write(packet, []byte{queryDevice, byte(index)})

        if rc := query(bpbSize - 1); rc != rcInvalidParameter {
            t.Fatalf("short device buffer returned %d", rc)
        }

        if rc := query(bpbSize); rc != rcOK || m.word(size) != bpbSize ||
            !bytes.Equal(m.read(buffer, bpbSize), drive.bpb) {
            t.Fatalf("drive %d returned %d with BPB %x", number, rc, m.read(buffer, bpbSize))
        }

        m.write(packet, []byte{queryMedia, byte(index)})
        m.putText(name, drive.path, len(drive.path) + 1)

        checks := map[string]int{
            "device media": query(bpbSize),
            "default disk": callOrdinal(t, m, "DOSCALLS.220", number),
            "volume":       callOrdinal(t, m, "DOSCALLS.278", number, mediaSize, buffer, bpbSize),
            "directory":    callOrdinal(t, m, "DOSCALLS.255", name),
            "search": callOrdinal(
                t,
                m,
                "DOSCALLS.264",
                name,
                current,
                noAttributes,
                buffer,
                bpbSize,
                size,
                standard,
            ),
            "path status": callOrdinal(t, m, "DOSCALLS.223", name, standard, buffer, bpbSize),
            "file": callOrdinal(
                t,
                m,
                "DOSCALLS.273",
                name,
                current,
                size,
                emptyFile,
                noAttributes,
                openActionCreateIfNew,
                openShareDenyNone | openAccessReadWrite,
            ),
        }

        for operation, rc := range checks {
            if rc != rcNotReady {
                t.Errorf("%s on %s returned %d", operation, drive.path, rc)
            }
        }

        if m.Drive.resolve(drive.path) != "" || len(m.Drive.handles) != 0 || len(m.Drive.files) != 0 {
            t.Fatal("empty drive exposed guest storage")
        }
    }

    if rc := callOrdinal(t, m, "DOSCALLS.220", diskD); rc != rcInvalidDrive {
        t.Fatalf("unmounted D: returned %d", rc)
    }

    if rc := callOrdinal(t, m, "DOSCALLS.275", current, bitmap); rc != rcOK ||
        m.word(current) != diskC || m.word(bitmap) != guestDrives || m.Drive.Letters() != "C" {
        t.Fatalf("wrong current disk %d or mask %#x", m.word(current), m.word(bitmap))
    }
}
