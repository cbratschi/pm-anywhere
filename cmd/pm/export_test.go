package main

import (
    "os"
    "path/filepath"
    pm "pmanywhere/runtime"
    "testing"
)

// TestExportCopy protects both an existing host destination and guest data.
func TestExportCopy(t *testing.T) {
    d := pm.NewDrive()

    if _, err := d.Put("INBOX", []byte("original")); err != nil {
        t.Fatal(err)
    }

    target := filepath.Join(t.TempDir(), "mail.mbox")

    if err := exportCopy(d, "C:\\MISSING=" + target); err == nil {
        t.Fatal("missing source")
    }

    data, err := d.CopyFile("INBOX")

    if err != nil {
        t.Fatal(err)
    }

    data[0] = 'X'

    if err = exportCopy(d, "C:\\INBOX=" + target); err != nil {
        t.Fatal(err)
    }

    if err = exportCopy(d, "C:\\INBOX=" + target); !os.IsExist(err) {
        t.Fatalf("overwrite: %v", err)
    }

    saved, err := os.ReadFile(target)

    if err != nil || string(saved) != "original" {
        t.Fatal(err, string(saved))
    }
}
