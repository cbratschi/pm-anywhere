package main

import (
    "os"
    "path/filepath"
    "testing"
)

// TestLocalLauncherCatalog checks guest path resolution and forbids keys
// which could redirect a private workspace outside its catalogue profiles.
func TestLocalLauncherCatalog(t *testing.T) {
    file := filepath.Join(t.TempDir(), "catalog.json")

    if err := os.WriteFile(file, []byte(`[{"Key":"pm-list","Name":"PMList","Detail":"List test","Program":"PMLIST.EXE","Transient":true}]`), 0600); err != nil {
        t.Fatal(err)
    }

    entries, err := loadLauncherCatalog(file)

    if err != nil || len(entries) != 1 || entries[0].key != "local-pm-list" ||
        entries[0].archive != filepath.Join(filepath.Dir(file), "PMLIST.EXE") || !entries[0].transient {
        t.Fatal(entries, err)
    }

    if err = os.WriteFile(file, []byte(`[{"Key":"../other","Name":"Unsafe","Program":"a.exe"}]`), 0600); err != nil {
        t.Fatal(err)
    }

    if _, err = loadLauncherCatalog(file); err == nil {
        t.Fatal("unsafe profile key accepted")
    }
}
