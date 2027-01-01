package pm

import (
    "bytes"
    "slices"
    "strings"
    "testing"

    "pmanywhere/internal/drivequota"
)

// TestUnicodeVolumeNames distinguishes the 16-bit storage budget from
// UTF-8 byte counts and verifies that restore retains non-OEM names.
func TestUnicodeVolumeNames(t *testing.T) {
    const (
        pairUnits = 2 // A supplementary character occupies a surrogate pair.
        payload   = "contents"
    )

    long := strings.Repeat("海", maxRelativePathUnits - pairUnits) + "🌍"
    drive := NewDrive()

    for _, name := range []string{long, "東京/Κόσμος.txt", "Zu\u0308rich/文書.txt"} {
        if _, err := drive.Put(name, []byte(payload)); err != nil {
            t.Fatal(err)
        }
    }

    image, err := drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    restored := NewDrive()

    if err := restored.RestoreWorkspace(image); err != nil {
        t.Fatal(err)
    }

    for _, name := range []string{long, "東京\\κόσμοσ.TXT", "ZÜRICH\\文書.txt"} {
        data, err := restored.CopyFile(name)

        if err != nil || string(data) != payload {
            t.Fatalf("restored %q as %q, error %v", name, data, err)
        }
    }

    for _, name := range []string{long + "A", "invalid\xff.dat", "name\u202etxt.exe", "bad\u2028line"} {
        if _, err := restored.Put(name, nil); err == nil {
            t.Fatalf("accepted invalid volume name %q", name)
        }
    }

    for _, aliases := range []map[string][]byte{
        {"É.txt": nil, "e\u0301.TXT": nil},
        {"東京/Файл": nil, "東京/ФАЙЛ": nil},
        {"Zürich/": nil, "Zu\u0308rich/child": nil},
    } {
        if restored.Mount("D", aliases) == nil || restored.Letters() != "C" {
            t.Fatal("ambiguous mount changed the drive", aliases)
        }
    }
}

// TestGuestPathEncoding keeps the host Unicode view while DOS searches
// return only round-trippable names. FIL_QUERYFULLNAME, DosSearchPath
// and DosQueryCurrentDir must count CP850 bytes, including exact fits.
func TestGuestPathEncoding(t *testing.T) {
    const (
        mask           = rasterPage
        handle         = mask + guestPathBytes
        count          = handle + dwordBytes
        result         = count + dwordBytes
        leaf           = result + guestPathBytes
        fileAttributes = 0 // Normal files only.
        oneEntry       = 1
        folder         = "D:\\ZÜRICH"
        visible        = "GRÜSSE.TXT"
        hidden         = "D:\\ZÜRICH\\東京.TXT"
        full           = folder + "\\" + visible
        guestBytes     = "D:\\Z\x9aRICH\\GR\x9aSSE.TXT\x00" // CP850 capital U with diaeresis.
        dirBytes       = "Z\x9aRICH\x00"
        guard          = 0x61626364 // Detect even a partial overwrite on overflow.
        noSearchFlags  = 0
        driveD         = 'D' - 'A' + 1
    )

    m := newAPIMachine(t)
    entries := map[string][]byte{
        "Zu\u0308rich/A東京.TXT":    nil,
        "Zu\u0308rich/Grüsse.txt": nil,
        "Zu\u0308rich/東京.txt":     nil,
    }

    if err := m.Mount("D", entries); err != nil {
        t.Fatal(err)
    }

    if !slices.Contains(m.Documents(), hidden) {
        t.Fatal("host lost a Unicode document")
    }

    m.putText(mask, folder + "\\*.TXT", guestPathBytes)
    m.words(count, oneEntry)

    request := params{mask, handle, fileAttributes, result, guestPathBytes, count, filStandard}
    name := result + findStatus + fileStatusSize(filStandard)

    if rc := m.dosFindFirst(request); rc != rcOK || m.word(count) != oneEntry ||
        m.text(name + singleUnit) != visible || !m.Drive.HasPath(folder + "\\" + m.text(name + singleUnit)) {
        t.Fatalf("search returned %d with %q", rc, m.text(name + singleUnit))
    }

    if rc := m.dosFindNext(params{m.word(handle), result, guestPathBytes, count}); rc != rcNoMoreFiles {
        t.Fatal("search stopped on an unencodable file", rc)
    }

    m.putText(mask, full, guestPathBytes)
    m.words(result, guard)

    query := params{mask, filQueryFullName, result, len(guestBytes) - singleUnit}

    if m.dosQueryPathInfo(query) != rcBufferOverflow || m.word(result) != guard {
        t.Fatal("short ASCIIZ destination was modified")
    }

    query[3] = len(guestBytes)

    if m.dosQueryPathInfo(query) != rcOK || !bytes.Equal(m.read(result, len(guestBytes)), []byte(guestBytes)) {
        t.Fatal("exact-fit canonical path failed")
    }

    m.putText(mask, folder, guestPathBytes)
    m.putText(leaf, visible, guestPathBytes)

    if m.dosSearchPath(params{noSearchFlags, mask, leaf, result, len(guestBytes)}) != rcOK || m.text(result) != full {
        t.Fatal("search path did not fit the encoded result")
    }

    if m.dosSetCurrentDir(params{mask}) != rcOK {
        t.Fatal("cannot select Unicode directory")
    }

    m.words(count, len(dirBytes) - singleUnit)

    getDir := params{driveD, result, count}

    if m.dosQueryCurrentDir(getDir) != rcBufferOverflow || m.word(count) != len(dirBytes) ||
        m.dosQueryCurrentDir(getDir) != rcOK || m.word(count) != len(dirBytes) - singleUnit ||
        string(m.read(result, len(dirBytes))) != dirBytes {
        t.Fatal("current directory length must use guest bytes")
    }
}

// TestFileDialogUnicodeVolume keeps the stock PM dialog usable alongside
// a Unicode-only import and rejects an unencodable host picker reply.
func TestFileDialogUnicodeVolume(t *testing.T) {
    const (
        other   = "C:\\東京.TXT"
        folder  = "C:\\東京"
        current = "C:\\A.TXT"
    )

    m := multipleFileDialog(t)
    picker := m.modal.files

    for _, path := range []string{other, folder + "\\A.TXT", "C:\\Zürich.txt"} {
        if _, err := m.Drive.Put(path, nil); err != nil {
            t.Fatal(err)
        }
    }

    picker.visit("C:\\")

    if slices.Contains(picker.files.items, fileLeaf(other)) || slices.Contains(picker.directories, folder) ||
        !slices.Contains(picker.files.items, "ZÜRICH.TXT") || m.SelectImportedFile(other) {
        t.Fatal("PM lists must offer paths the guest can reopen")
    }

    m.putText(testFileDialog + filePathOffset, current, guestPathBytes)

    if m.finishFileDialog(testFileDialog, didOK, false, other, nil) ||
        m.word(testFileDialog + fileResultOffset + dwordBytes) != fdsErrInvalidPathFile ||
        m.text(testFileDialog + filePathOffset) != current {
        t.Fatal("an unsupported host reply changed the caller's path")
    }
}

// TestProcessCodePageFiles opens two distinct Unicode files using the
// same ASCIIZ bytes. The queue, a second process and both files survive
// switching pages and rejecting an unsupported request.
func TestProcessCodePageFiles(t *testing.T) {
    const (
        setPage     = "DOSCALLS.289" // DosSetProcessCp.
        queryPages  = "DOSCALLS.291" // DosQueryCp.
        fullList    = 3 * dwordBytes // Current page and two prepared pages.
        address     = rasterPage
        output      = address + guestPathBytes
        count       = output + fullList
        handle      = count + dwordBytes
        action      = handle + dwordBytes
        guard       = 0x78563412         // Detect an overrun into the next ULONG.
        sameBytes   = "C:\\\xe3.TXT\x00" // CP850 O with grave or CP437 small pi.
        western     = "C:\\Ò.TXT"
        greek       = "C:\\Π.TXT"
        unavailable = 1208 // UTF-8 is not a prepared single-byte process page.
    )

    m := newAPIMachine(t)
    other := &Machine{Drive: m.Drive}
    documents := []string{western, greek}

    for _, name := range documents {
        if _, err := m.Drive.Put(name, []byte(name)); err != nil {
            t.Fatal(err)
        }
    }

    m.write(address, []byte(sameBytes))
    m.words(output, guard, guard)

    if callOrdinal(t, m, queryPages, dwordBytes, output, count) != rcOK ||
        m.word(output) != guestCodePage || m.word(count) != dwordBytes ||
        m.word(output + dwordBytes) != guard {
        t.Fatal("single-page query overran its output or changed the default")
    }

    if callOrdinal(t, m, queryPages, wordBytes, output, count) != rcCodePageListTooSmall ||
        callOrdinal(t, m, queryPages, fullList, output, nullPointer) != rcCodePageNotMoved ||
        m.word(output + dwordBytes) != guard {
        t.Fatal("invalid query wrote a partial list")
    }

    request := params{
        address,
        handle,
        action,
        unusedParam,
        unusedParam,
        openActionOpenIfExists,
        openAccessReadOnly | openShareDenyNone,
        nullPointer,
    }

    for _, cp := range []int{guestCodePage, pcCodePage, guestCodePage} {
        if callOrdinal(t, m, setPage, cp) != rcOK ||
            callOrdinal(t, m, setPage, unavailable) != rcInvalidCodePage ||
            callOrdinal(t, m, queryPages, fullList, output, count) != rcOK ||
            m.word(output) != cp || m.word(count) != fullList ||
            m.word(output + dwordBytes) != guestCodePage || m.word(output + 2 * dwordBytes) != pcCodePage {
            t.Fatalf("process code page %d not retained", cp)
        }

        expected := western
        available := []string{western}

        if cp == pcCodePage {
            expected = greek
            available = documents

            //CP437 also has small o with grave, which reopens the CP850 document
            const lower = "C:\\\x95.TXT\x00"

            if _, rc := m.writePath(output, len(lower), western); rc != rcOK ||
                string(m.read(output, len(lower))) != lower || m.Drive.resolve(m.pathText(output)) != western {
                t.Fatal("lost the other document's reversible case mapping")
            }
        }

        if rc := m.dosOpen(request); rc != rcOK {
            t.Fatalf("DosOpen on CP%d returned %d", cp, rc)
        }

        h := m.word(handle)

        if m.Drive.handles[h].key != expected || m.dosClose(params{h}) != rcOK ||
            m.queueEncoding() != guestCodePage || other.processCodePage() != guestCodePage {
            t.Fatalf("wrong process or file on CP%d", cp)
        }

        if _, rc := m.writePath(output, len(sameBytes), expected); rc != rcOK ||
            string(m.read(output, len(sameBytes))) != sameBytes {
            t.Fatalf("CP%d lost the reversible filename spelling", cp)
        }

        if got := m.GuestDocuments(); !slices.Equal(got, available) || !slices.Equal(m.Documents(), documents) {
            t.Fatalf("wrong picker contents on CP%d: %q", cp, got)
        }
    }
}

// TestGuestPathAlphabet checks every valid single-byte leaf on each
// prepared page. A returned name may change case, never the file it opens.
func TestGuestPathAlphabet(t *testing.T) {
    for cp, codec := range pathPages {
        for i := 0; i <= byteMask; i++ {
            leaf := string(codec.table.DecodeByte(byte(i))) + ".TXT"

            if !validTreePath(leaf) || strings.Contains(leaf, "/") {
                continue
            }

            key := drivequota.PathKey(leaf)
            encoded, ok := codec.encode(key)

            if !ok {
                t.Fatalf("CP%d lost %q after case conversion", cp, leaf)
            }

            decoded, err := codec.table.NewDecoder().Bytes(encoded)

            if err != nil || drivequota.PathKey(string(decoded)) != key {
                t.Fatalf("CP%d entry %q reopened as %q, error %v", cp, leaf, decoded, err)
            }
        }
    }
}

// TestMissingSearchPath checks that a successful search followed by a
// miss never leaves the old pathname in a reusable ASCIIZ output buffer.
func TestMissingSearchPath(t *testing.T) {
    const (
        search    = "DOSCALLS.228"
        flags     = 0x07 // SEARCH_CUR_DIRECTORY | SEARCH_ENVIRONMENT | SEARCH_IGNORENETERRS.
        variable  = rasterPage
        filename  = variable + guestPathBytes
        result    = filename + guestPathBytes
        path      = "C:\\LIB\\SAMPLE.DLL"
        missing   = "OTHER.DLL"
        untouched = 0x41424344 // Marker for a zero-capacity buffer.
        noSpace   = 0
    )

    m := newAPIMachine(t)

    if _, err := m.Drive.Put(path, []byte("sample")); err != nil {
        t.Fatal(err)
    }

    m.write(env, []byte("SEARCH=C:\\LIB;\x00\x00"))
    m.putText(variable, "SEARCH", guestPathBytes)
    m.putText(filename, "SAMPLE.DLL", guestPathBytes)

    if callOrdinal(t, m, search, flags, variable, filename, result, guestPathBytes) != rcOK ||
        m.text(result) != path {
        t.Fatal("search did not find the installed file")
    }

    m.putText(filename, missing, guestPathBytes)

    if callOrdinal(t, m, search, flags, variable, filename, result, singleUnit) != rcFileNotFound ||
        m.text(result) != "" || m.text(result + singleUnit) != path[singleUnit:] {
        t.Fatal("failed search left the old name visible or exceeded the result capacity")
    }

    m.words(result, untouched)

    if callOrdinal(t, m, search, flags, variable, filename, result, noSpace) != rcFileNotFound ||
        m.word(result) != untouched {
        t.Fatal("failed search wrote to a zero-capacity result")
    }
}
