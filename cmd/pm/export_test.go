package main

import (
    "archive/zip"
    "encoding/binary"
    "io"
    "os"
    "path/filepath"
    "testing"

    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestExportCopy protects both an existing host destination and guest data.
func TestExportCopy(t *testing.T) {
    d := pm.NewDrive()

    if _, err := d.Put("INBOX", []byte("original")); err != nil {
        t.Fatal(err)
    }

    target := filepath.Join(t.TempDir(), "mail.mbox")

    if err := exportCopy(d, "C:\\MISSING=" + target, false); err == nil {
        t.Fatal("missing source")
    }

    data, err := d.CopyFile("INBOX")

    if err != nil {
        t.Fatal(err)
    }

    data[0] = 'X'

    if err = exportCopy(d, "C:\\INBOX=" + target, false); err != nil {
        t.Fatal(err)
    }

    if err = exportCopy(d, "C:\\INBOX=" + target, false); !os.IsExist(err) {
        t.Fatalf("overwrite: %v", err)
    }

    saved, err := os.ReadFile(target)

    if err != nil || string(saved) != "original" {
        t.Fatal(err, string(saved))
    }
}

// exportAttributes holds a binary OS/2 FEA2LIST for attribute A.
const exportAttributes = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff"

// TestExportZIP uses the same archive path as the native file manager.
// Explicit ZIP selection is required even when the host name ends in .zip.
func TestExportZIP(t *testing.T) {
    const (
        source = "C:\\DOCS\\INFO.TXT"
        leaf   = "INFO.TXT"
        text   = "Guest file"
        list   = exportAttributes
    )

    drive := pm.NewDrive()
    target := filepath.Join(t.TempDir(), "test.zip")
    spec := source + "=" + target

    if _, err := drive.Put(source, []byte(text)); err != nil {
        t.Fatal(err)
    }

    if err := drive.ApplyArchiveAttributes(map[string][]byte{"DOCS/INFO.TXT": []byte(list)}); err != nil {
        t.Fatal(err)
    }

    if err := exportCopy(drive, spec, true); err != nil {
        t.Fatal(err)
    }

    if err := exportCopy(drive, spec, true); !os.IsExist(err) {
        t.Fatal("ZIP export overwrote an existing file")
    }

    data, err := os.ReadFile(target)

    if err != nil {
        t.Fatal(err)
    }

    tree, err := program.ReadZIPFolder(data)

    if err != nil || string(tree.Entries[leaf]) != text || string(tree.Attributes[leaf]) != list {
        t.Fatalf("invalid native export %v: %v", tree, err)
    }
}

// TestLargeExport checks a native file beyond the heap threshold in
// both export modes. ZIP verification reads to EOF so the CRC is checked.
func TestLargeExport(t *testing.T) {
    if !hostfile.Native {
        t.Skip("requires native file storage")
    }

    const (
        name          = "IMAGE.DAT"
        tail          = "End of guest image"
        length        = hostfile.MemoryBytes + len(tail)
        eaTag         = 0x0009 // OS/2 extended attribute extra field.
        centralHeader = 4      // Two USHORTs for tag and payload length.
        sizeField     = 4      // ULONG length of the uncompressed FEA2LIST.
    )

    f, err := hostfile.New(length)

    if err != nil {
        t.Fatal(err)
    }

    defer f.Close()

    if _, err := f.WriteAt([]byte(tail), hostfile.MemoryBytes); err != nil {
        t.Fatal(err)
    }

    drive := pm.NewDrive()

    defer drive.Close()

    if _, err := drive.PutReader(name, f, length); err != nil {
        t.Fatal(err)
    }

    if err := drive.ApplyArchiveAttributes(map[string][]byte{name: []byte(exportAttributes)}); err != nil {
        t.Fatal(err)
    }

    dir := t.TempDir()
    raw := filepath.Join(dir, name)
    packed := filepath.Join(dir, "export.zip")

    if err := exportVolumeFile(drive, name, raw, false); err != nil {
        t.Fatal(err)
    }

    if err := exportVolumeFile(drive, name, packed, true); err != nil {
        t.Fatal(err)
    }

    plain, err := os.Open(raw)

    if err != nil {
        t.Fatal(err)
    }

    defer plain.Close()

    archive, err := zip.OpenReader(packed)

    if err != nil {
        t.Fatal(err)
    }

    defer archive.Close()

    if len(archive.File) != 1 || archive.File[0].Name != name {
        t.Fatal("unexpected archive contents")
    }

    member := archive.File[0]
    extra := member.Extra
    le := binary.LittleEndian

    if len(extra) != centralHeader + sizeField || le.Uint16(extra) != eaTag ||
        le.Uint32(extra[centralHeader:]) != uint32(len(exportAttributes)) {
        t.Fatalf("missing or corrupt OS/2 attribute header %x", extra)
    }

    content, err := member.Open()

    if err != nil {
        t.Fatal(err)
    }

    defer content.Close()

    for _, reader := range []io.Reader{plain, content} {
        if _, err := io.CopyN(io.Discard, reader, hostfile.MemoryBytes); err != nil {
            t.Fatal(err)
        }

        end, err := io.ReadAll(reader)

        if err != nil || string(end) != tail {
            t.Fatalf("wrong export tail %q, %v", end, err)
        }
    }
}

// TestExportSelection verifies duplicate leaf names, stored OS/2 EAs,
// missing files, new-file-only export and cross-drive path collisions.
func TestExportSelection(t *testing.T) {
    const (
        first   = "C:\\DOCS\\A.TXT"
        second  = "C:\\OTHER\\A.TXT"
        mounted = "D:\\DOCS\\A.TXT"
    )

    drive := pm.NewDrive()

    defer drive.Close()

    files := []string{first, second}
    folder := t.TempDir()
    target := filepath.Join(folder, "Several documents.zip")

    for _, file := range files {
        if _, err := drive.Put(file, []byte(file)); err != nil {
            t.Fatal(err)
        }
    }

    if err := drive.ApplyArchiveAttributes(map[string][]byte{
        "OTHER/A.TXT": []byte(exportAttributes),
    }); err != nil {
        t.Fatal(err)
    }

    if err := exportVolumeFiles(drive, files, target, false); err != nil {
        t.Fatal(err)
    }

    if err := exportVolumeFiles(drive, files, target, true); !os.IsExist(err) {
        t.Fatal("overwrote the selection", err)
    }

    packed, err := os.ReadFile(target)

    if err != nil {
        t.Fatal(err)
    }

    tree, err := program.ReadZIPFolder(packed)

    if err != nil || len(tree.Entries) != len(files) ||
        string(tree.Entries["DOCS/A.TXT"]) != first ||
        string(tree.Entries["OTHER/A.TXT"]) != second ||
        len(tree.Attributes["DOCS/A.TXT"]) != 0 ||
        string(tree.Attributes["OTHER/A.TXT"]) != exportAttributes {
        t.Fatalf("invalid exported selection: %v, %v", tree, err)
    }

    members, err := exportMemberNames([]string{first, mounted})

    if err != nil || members[0] != "C/DOCS/A.TXT" || members[1] != "D/DOCS/A.TXT" {
        t.Fatal("ambiguous paths on different drives", members, err)
    }

    rejected := filepath.Join(folder, "Rejected.zip")

    for _, selection := range [][]string{
        nil,
        {first, first},
        {first, "C:\\MISSING"},
        {first, "C:\\..\\SECRET"},
        {first, "C:\\FILE\u202etxt"},
    } {
        if err := exportVolumeFiles(drive, selection, rejected, false); err == nil {
            t.Fatal("accepted invalid selection", selection)
        }

        if _, err := os.Stat(rejected); !os.IsNotExist(err) {
            t.Fatal("left a partial export", selection, err)
        }
    }
}
