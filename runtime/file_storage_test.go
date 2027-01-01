package pm

import (
    "bytes"
    "io"
    "testing"

    "pmanywhere/internal/hostfile"
)

// TestFileSystemSelection compares FSQBUFFER2 and FSALLOCATE with
// FILESTATUS3L. The guest sees the same logical bytes in either mode.
func TestFileSystemSelection(t *testing.T) {
    const (
        driveName       = rasterPage
        capacity        = driveName + guestPathBytes
        output          = capacity + dwordBytes
        available       = 128 // Room for both possible FSQBUFFER2 strings.
        driverOffset    = 4 * wordBytes + len("C:\x00")
        driverLength    = 2 * wordBytes
        defaultDrive    = 0 // The current drive in DosQueryFSInfo.
        allocationLevel = 1 // FSIL_ALLOC.
        sectorsOffset   = dwordBytes
        bytesOffset     = 4 * dwordBytes
        fileLength      = 513 // Two HPFS sectors or one JFS block.
        allocatedOffset = statusSize + 2 * dwordBytes
    )

    m := newAPIMachine(t)
    d := m.Drive
    file, err := d.Put("DATA", make([]byte, fileLength))

    if err != nil {
        t.Fatal(err)
    }

    m.putText(driveName, "C:", guestPathBytes)

    cases := []struct {
        driver     string
        unit       int
        allocation int
    }{{
        driver:     "JFS",
        unit:       4096,
        allocation: 4096,
    }, {
        driver:     "HPFS",
        unit:       512,
        allocation: 1024,
    }}

    for _, tc := range cases {
        if d.filesystem != tc.driver {
            t.Fatalf("unexpected driver %q", d.filesystem)
        }

        m.words(capacity, available)

        if m.dosQueryFSAttach(params{driveName, 0, 0, output, capacity}) != rcOK ||
            int(le.Uint16(m.read(output + driverLength, wordBytes))) != len(tc.driver) ||
            m.word(capacity) != driverOffset + len(tc.driver) + 1 ||
            string(m.read(output + driverOffset, len(tc.driver) + 1)) != tc.driver + "\x00" {
            t.Fatal("bad attachment", tc.driver)
        }

        if m.dosQueryFSInfo(params{defaultDrive, allocationLevel, output, available}) != rcOK ||
            m.word(output + sectorsOffset) * int(le.Uint16(m.read(output + bytesOffset, wordBytes))) != tc.unit {
            t.Fatal("wrong allocation unit", tc.driver)
        }

        if m.fileInfo(file, params{0, filStandardL, output, statusBytesL}) != rcOK ||
            m.word(output + statusSize) != fileLength || m.word(output + allocatedOffset) != tc.allocation {
            t.Fatal("wrong file allocation", tc.driver)
        }

        if err := d.SetFileSystem(HPFS); err != nil {
            t.Fatal(err)
        }
    }

    if d.SetFileSystem("unknown") == nil || d.filesystem != HPFS {
        t.Fatal("invalid selection changed drive identity")
    }
}

// TestFileTransferProtection checks short and unaligned transfers across
// page boundaries. A bad buffer must not change the file, data or offset.
func TestFileTransferProtection(t *testing.T) {
    const (
        name     = "C:\\DATA"
        content  = "file"
        marker   = "RAM!"
        result   = rasterPage
        actual   = result + dwordBytes
        zeroHigh = 0          // A small positive LONGLONG offset has no high bits.
        sentinel = 0xdeadbeef // An untouched ULONG cannot be mistaken for a short transfer.
        span     = 2 * page   // Only the first page is always writable.
    )

    m := newAPIMachine(t)

    if _, err := m.Drive.Put(name, []byte(content)); err != nil {
        t.Fatal(err)
    }

    rc, h, _ := m.Drive.open(name, openActionOpenIfExists, openAccessReadWrite)

    if rc != rcOK || m.dosAllocMem(params{result, span, dataPermissions | pagCommit}) != rcOK {
        t.Fatal("could not prepare file transfer")
    }

    base := m.word(result)
    boundary := base + page
    buffer := boundary - len(marker) / 2

    m.words(actual, sentinel)
    m.write(buffer, []byte(marker))

    if m.dosSetMem(params{boundary, page, readAccess}) != rcOK {
        t.Fatal("could not protect destination")
    }

    if rc := m.dosRead(params{h, buffer, len(content), actual}); rc != rcInvalidAddress ||
        string(m.read(buffer, len(marker))) != marker || m.word(actual) != sentinel {
        t.Fatal("read through a protected page", rc)
    }

    if m.dosSetMem(params{boundary, page, pagDecommit}) != rcOK {
        t.Fatal("could not release second page")
    }

    if rc := m.dosWrite(params{h, buffer, len(content), actual}); rc != rcInvalidAddress ||
        string(m.Drive.files[name]) != content || m.word(actual) != sentinel {
        t.Fatal("write from a partially uncommitted range", rc)
    }

    if m.dosWrite(params{h, base, len(marker), buffer}) != rcInvalidAddress ||
        m.dosRead(params{h, base, len(content), buffer}) != rcInvalidAddress ||
        m.dosSetFilePtrL(params{h, len(content), zeroHigh, seekFromStart, boundary - dwordBytes}) != rcInvalidAddress {
        t.Fatal("invalid output pointer accepted")
    }

    var replace params

    replace[1] = result
    replace[2] = buffer
    replace[5] = openActionReplaceIfExists
    replace[6] = openAccessReadWrite | openShareDenyNone

    if m.openRegularFile(name, replace) != rcInvalidAddress {
        t.Fatal("opened file for replacement with a bad action pointer")
    }

    if m.dosRead(params{h, base, len(content), actual}) != rcOK ||
        m.word(actual) != len(content) || string(m.read(base, len(content))) != content {
        t.Fatal("failed transfer moved the cursor or changed the file")
    }
}

// TestSparseFileCalls exercises both ULONGs across the 4 GiB boundary.
// Only a short payload is physically written. The portable path refuses
// the same request before allocating storage.
func TestSparseFileCalls(t *testing.T) {
    const (
        path       = rasterPage
        out        = path + guestPathBytes
        buffer     = out + statusBytesL
        filename   = "C:\\SPARSE.BIN"
        actions    = openActionCreateIfNew | openActionOpenIfExists
        mode       = openAccessReadWrite | openShareDenyNone
        upper      = 1 // First byte after the ULONG range.
        tail       = "after 4 GiB"
        low        = len(tail)
        highOffset = statusSize + dwordBytes
        negative   = dwordMask // Sign extension for -len(tail).
    )

    m := newAPIMachine(t)
    d := m.Drive

    defer d.Close()

    m.putText(path, filename, guestPathBytes)

    if hostfile.Native {
        d.space['C'] = largeTestVolume
    }

    rc := m.dosOpenL(params{path, out, out + dwordBytes, low, upper, 0, actions, mode})

    if !hostfile.Native {
        if rc != rcDiskFull || d.HasPath(filename) {
            t.Fatal("an oversized file reached portable storage")
        }

        return
    }

    h := m.word(out)

    if rc != rcOK || d.large[filename] == nil || len(d.files[filename]) != 0 {
        t.Fatal("large file retained in memory", rc)
    }

    seek := params{h, uint32Displacement(-low), negative, seekFromEnd, out}

    if m.dosSetFilePtrL(seek) != rcOK || m.word(out) != 0 || m.word(out + dwordBytes) != upper {
        t.Fatal("incorrect seek into a large file")
    }

    m.write(buffer, []byte(tail))

    m.process.verifyWrites = true
    transfer := params{h, buffer, low, out}

    if m.dosWrite(transfer) != rcOK || m.word(out) != low {
        t.Fatal("64-bit write failed")
    }

    m.write(buffer, make([]byte, low))

    if m.dosSetFilePtrL(seek) != rcOK || m.dosRead(transfer) != rcOK ||
        !bytes.Equal(m.read(buffer, low), []byte(tail)) {
        t.Fatal("64-bit transfer failed")
    }

    if m.dosQueryPathInfo(params{path, filStandardL, out, statusBytesL}) != rcOK ||
        m.word(out + statusSize) != low || m.word(out + highOffset) != upper ||
        m.word(out + highOffset + 2 * dwordBytes) != upper {
        t.Fatal("FILESTATUS3L lost high bits")
    }

    const emptyTail = 0 // Truncate at the boundary and then restore the logical size.

    if m.dosSetFileSizeL(params{h, emptyTail, upper}) != rcOK ||
        m.dosSetFileSizeL(params{h, low, upper}) != rcOK || m.dosSetFilePtrL(seek) != rcOK ||
        m.dosRead(transfer) != rcOK || !bytes.Equal(m.read(buffer, low), make([]byte, low)) {
        t.Fatal("regrowth exposed truncated data")
    }
}

// uint32Displacement encodes the low word of a signed seek for the guest.
func uint32Displacement(delta int) int {
    return int(uint32(delta))
}

// largeTestVolume models a volume larger than 32-bit allocation counts
// can represent with one 4 KiB JFS block per unit.
func largeTestVolume() (hostfile.Space, error) {
    const (
        total = 32 << 40 // 32 TiB.
        free  = 20 << 40 // 20 TiB.
    )

    return hostfile.Space{Total: total, Free: free}, nil
}

// TestNativeFileCapacity verifies host allocation reporting, a tighter
// user quota, an atomic short import and growth across the disk threshold.
func TestNativeFileCapacity(t *testing.T) {
    if !hostfile.Native {
        return
    }

    const (
        output          = rasterPage
        defaultDrive    = 0 // Current drive.
        allocationLevel = 1 // FSIL_ALLOC.
        bufferBytes     = 4 * dwordBytes + wordBytes
        sectors         = dwordBytes
        units           = sectors + dwordBytes
        available       = units + dwordBytes
        label           = "data.bin"
        seed            = "preserve"
        limit           = fixedCapacity + diskBlockBytes
    )

    m := newAPIMachine(t)
    d := m.Drive

    defer d.Close()

    d.space['C'] = largeTestVolume

    if m.dosQueryFSInfo(params{defaultDrive, allocationLevel, output, bufferBytes}) != rcOK {
        t.Fatal("host space query failed")
    }

    unit := m.word(output + sectors) * sectorBytes
    expected, _ := largeTestVolume()

    if m.word(output + units) * unit != expected.Total || m.word(output + available) * unit != expected.Free {
        t.Fatal("truncated a large volume")
    }

    key, err := d.Put(label, []byte(seed))

    if err != nil {
        t.Fatal(err)
    }

    if err := d.SetDiskLimit(limit); err != nil {
        t.Fatal(err)
    }

    if _, err := d.PutReader(label, bytes.NewReader(nil), limit); err != io.ErrUnexpectedEOF {
        t.Fatal("accepted a short import", err)
    }

    if string(d.files[key]) != seed || d.resize(key, limit) != rcOK || d.large[key] == nil {
        t.Fatal("initial file changed or could not exceed the portable budget")
    }

    if d.resize(key, limit + 1) != rcDiskFull || d.fileSize(key) != limit {
        t.Fatal("failed resize changed the file")
    }

    if m.dosQueryFSInfo(params{defaultDrive, allocationLevel, output, bufferBytes}) != rcOK ||
        m.word(output + available) != 0 || m.word(output + units) != limit / diskBlockBytes {
        t.Fatal("quota not reflected in guest space")
    }

    if d.resize(key, len(seed)) != rcOK {
        t.Fatal("truncate on full volume failed")
    }

    var exported bytes.Buffer

    if err := d.WriteFileTo(label, &exported); err != nil || exported.String() != seed {
        t.Fatal(exported.String(), err)
    }
}
