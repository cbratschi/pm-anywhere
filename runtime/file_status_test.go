package pm

import (
    "bytes"
    "testing"
    "time"
)

// TestFileStamp checks independent FDATE and FTIME encodings. The local
// wall clock survives a non-UTC offset and odd seconds round down.
func TestFileStamp(t *testing.T) {
    const (
        leapDay     = 0x585d // 2024-02-29 in OS/2 FDATE.
        lastTick    = 0xbf7d // 23:59:58 in OS/2 FTIME.
        invalidDay  = 0x565d // 2023-02-29.
        invalidTime = 0xc000 // 24:00:00.
        zoneOffset  = 3600   // UTC+1 in seconds.
    )

    when := time.Date(2024, time.February, 29, 23, 59, 59, 0, time.FixedZone("local", zoneOffset))
    stamp := fileStamp(when)

    if stamp != leapDay | lastTick << wordBits || !validFileStamp(stamp) ||
        validFileStamp(invalidDay) || validFileStamp(leapDay | invalidTime << wordBits) {
        t.Fatal("bad date, leap year or two-second tick", stamp)
    }

    for _, year := range []int{fileEpoch - 1, fileEpoch, fileLastYear, fileLastYear + 1} {
        day := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
        packed := fileStamp(day)
        inRange := year >= fileEpoch && year <= fileLastYear

        if (packed != unchangedStamp) != inRange || !validFileStamp(packed) {
            t.Errorf("file year %d encoded as %#x", year, packed)
        }
    }
}

// TestFileStatusRoundTrip uses both the legacy and large file structures
// through handles and paths. Invalid writes must not change any field.
func TestFileStatusRoundTrip(t *testing.T) {
    const (
        file          = "C:\\STATE.TXT"
        name          = rasterPage
        out           = name + guestPathBytes
        length        = diskBlockBytes + 1 // A one-byte spill requires a second sector.
        written       = 0x24685021         // 2020-01-01 at 04:35:16.
        invalid       = 0x5020             // Day zero.
        expectedFlags = fileHidden | fileSystem
    )

    m := newAPIMachine(t)
    d := m.Drive

    if _, err := d.Put(file, make([]byte, length)); err != nil {
        t.Fatal(err)
    }

    m.putText(name, file, guestPathBytes)

    rc, handle, _ := d.open(file, openActionOpenIfExists, openAccessReadWrite)

    if rc != rcOK {
        t.Fatal(rc)
    }

    initial := d.metadata[file]

    m.words(out, unchangedStamp, unchangedStamp, written, 0, 0, expectedFlags)

    if rc := m.dosSetFileInfo(params{handle, filStandard, out, statusBytes}); rc != rcOK {
        t.Fatal(rc)
    }

    for _, level := range []int{filStandard, filQueryEASize, filStandardL, filQueryEASizeL} {
        size := fileStatusSize(level)
        query := params{name, level, out, size}
        allocated, flags := statusAllocated, statusAttributes

        if level == filStandardL || level == filQueryEASizeL {
            allocated += dwordBytes
            flags = statusAttributesL
        }

        if m.dosQueryPathInfo(query) != rcOK ||
            m.word(out + statusCreated) != initial.created || m.word(out + statusAccessed) != initial.accessed ||
            m.word(out + statusWritten) != written || m.word(out + statusSize) != length ||
            m.word(out + allocated) != 2 * diskBlockBytes || m.word(out + flags) != expectedFlags {
            t.Fatalf("incorrect FILESTATUS level %d", level)
        }

        snapshot := m.read(out, size)
        query[0] = handle

        m.write(out, make([]byte, size))

        if m.dosQueryFileInfo(query) != rcOK || !bytes.Equal(snapshot, m.read(out, size)) {
            t.Fatalf("path and handle differ at level %d", level)
        }
    }

    previous := d.metadata[file]

    m.words(out, written, invalid, unchangedStamp, 0, 0, 0, 0, fileReadOnly)

    if m.dosSetPathInfo(params{name, filStandardL, out, statusBytesL}) != rcInvalidParameter ||
        d.metadata[file] != previous {
        t.Fatal("partially applied an invalid timestamp")
    }

    m.words(out + statusAccessed, unchangedStamp)
    m.words(out + statusAttributesL, fileIgnore)

    if m.dosSetPathInfo(params{name, filStandardL, out, statusBytesL}) != rcOK ||
        d.metadata[file].created != written || d.metadata[file].attributes != expectedFlags ||
        len(d.files[file]) != length {
        t.Fatal("FILE_IGNORE changed the file attributes or size")
    }

    rc, reader, _ := d.open(file, openActionOpenIfExists, openAccessReadOnly)

    if rc != rcOK || m.dosSetFileInfo(params{reader, filStandardL, out, statusBytesL}) != rcAccessDenied {
        t.Fatal("a read-only handle changed file status")
    }
}

// TestDirectoryFileStatus verifies a find handle keeps its original status
// even when the file changes before the following DosFindNext.
func TestDirectoryFileStatus(t *testing.T) {
    const (
        mask      = "C:\\*.TXT"
        first     = "C:\\A.TXT"
        second    = "C:\\B.TXT"
        name      = rasterPage
        handle    = name + guestPathBytes
        count     = handle + dwordBytes
        out       = count + dwordBytes
        available = findStatus + statusBytes + guestPathBytes
        normal    = 0 // FILE_NORMAL, no hidden or system files.
        allHidden = fileHidden | fileHidden << mustHaveShift
    )

    m := newAPIMachine(t)
    d := m.Drive

    for _, key := range []string{first, second} {
        if _, err := d.Put(key, []byte(key)); err != nil {
            t.Fatal(err)
        }
    }

    m.putText(name, mask, guestPathBytes)
    m.words(count, 1)

    find := params{name, handle, normal, out, available, count, filStandard}

    if rc := m.findFirst(find); rc != rcOK {
        t.Fatal(rc)
    }

    old := d.metadata[second]
    hidden := old
    hidden.attributes |= fileHidden
    hidden.written = fileStamp(time.Date(2001, time.February, 10, 17, 47, 48, 0, time.UTC))
    d.metadata[second] = hidden

    if m.findNext(m.word(handle), out, available, count) != rcOK ||
        m.word(out + findStatus + statusWritten) != old.written ||
        m.word(out + findStatus + statusAttributes) != old.attributes {
        t.Fatal("a pending search result followed a metadata change")
    }

    find[2] = allHidden

    if m.findFirst(find) != rcOK ||
        m.word(out + findStatus + statusWritten) != hidden.written ||
        m.word(out + findStatus + statusAttributes) != hidden.attributes ||
        m.findNext(m.word(handle), out, available, count) != rcNoMoreFiles {
        t.Fatal("MUST_HAVE_HIDDEN did not restrict the result")
    }
}

// TestSessionFileStatus verifies independent copies across process launches,
// including binary extended attributes and malformed transfer rejection.
func TestSessionFileStatus(t *testing.T) {
    const (
        name     = "C:\\ALBUM\\FRAME.BMP"
        copyName = "C:\\ALBUM\\COPY.BMP"
        moved    = "C:\\MOVED.BMP"
    )

    parent, child := NewDrive(), NewDrive()
    data := []byte("picture")

    if _, err := parent.Put(name, data); err != nil {
        t.Fatal(err)
    }

    parent.SetModified(name, time.Date(2001, time.February, 10, 17, 47, 48, 0, time.UTC))

    icon := packAttributes([]fileAttribute{{
        name:  ".ICON",
        value: []byte{1, 0, 2},
    }})
    parent.ea = map[string][]byte{name: bytes.Clone(icon)}
    status := parent.sessionStatus(name)

    if err := child.PutSessionFile(name, data, status); err != nil {
        t.Fatal(err)
    }

    status[len(status) - 1]++
    parent.ea[name][len(icon) - 1]++

    if child.metadata[name] != parent.metadata[name] || !bytes.Equal(child.ea[name], icon) ||
        child.copyVirtualFile(name, copyName, copyFailEAs) != rcOK ||
        child.changeFile(copyName, moved, true) != rcOK || child.metadata[moved] != parent.metadata[name] ||
        !bytes.Equal(child.ea[moved], icon) {
        t.Fatal("lost or shared a document timestamp or EA")
    }

    for _, invalid := range [][]byte{status[:sessionEA - 1], status[:len(status) - 1]} {
        if err := child.PutSessionFile(name, nil, invalid); err == nil ||
            !bytes.Equal(child.files[name], data) || !bytes.Equal(child.ea[name], icon) {
            t.Fatal("a malformed transfer replaced the original file")
        }
    }

    if child.changeFile(moved, "", false) != rcOK || child.ea[moved] != nil ||
        child.metadata[moved] != (fileMetadata{}) {
        t.Fatal("metadata outlived its file")
    }
}
