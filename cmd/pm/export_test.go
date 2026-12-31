package main

import (
    "os"
    "path/filepath"
    "testing"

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

// TestExportZIP uses the same archive path as the native file manager.
// Explicit ZIP selection is required even when the host name ends in .zip.
func TestExportZIP(t *testing.T) {
    const (
        source = "C:\\DOCS\\INFO.TXT"
        leaf   = "INFO.TXT"
        text   = "Guest file"
        list   = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff" // Binary FEA2LIST for A.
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
