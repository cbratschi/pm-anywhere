package pm

import (
    "bytes"
    "slices"
    "testing"
)

// TestArchiveAttributes checks atomic restoration, binary EA preservation,
// directory metadata, path confinement and conflicts with an existing tree.
func TestArchiveAttributes(t *testing.T) {
    const (
        directory = "DOCS"
        name      = "DOCS/FILE.BIN"
        archive   = "BACKUP"
        folder    = "C:\\BACKUP\\DOCS"
        file      = folder + "\\FILE.BIN"
    )

    d := NewDrive()
    entries := map[string][]byte{directory + "/": nil, name: []byte("saved")}
    list := packAttributes([]fileAttribute{{
        name:  ".TYPE",
        value: []byte{0xfd, 0xff, 1, 0, 'X'},
    }, {
        name:  "RAW",
        value: []byte{0, 0xff, 0x80, 0},
    }})
    expected := slices.Clone(list)

    for _, invalid := range []map[string][]byte{
        {directory: list, name: list[:len(list) - singleUnit]},
        {"../OLD.BIN": list},
        {"C:/OLD.BIN": list},
        {"OLD.BIN": list},
    } {
        if root, err := d.AddArchiveFolder(archive, entries, invalid); root != "" || err == nil ||
            d.HasPath(archive) || len(d.ea) != 0 {
            t.Fatal("invalid ZIP metadata created a partial tree")
        }
    }

    attributes := map[string][]byte{directory: list, name: list}

    if root, err := d.AddArchiveFolder(archive, entries, attributes); err != nil || root != "C:\\BACKUP" {
        t.Fatalf("restore: %s, %v", root, err)
    }

    if root, err := d.AddArchiveFolder(archive, entries, nil); err != nil || root != "" {
        t.Fatal("existing tree was replaced")
    }

    clear(list)
    clear(d.ExtendedAttributes(file))

    for _, path := range []string{file, folder} {
        if !bytes.Equal(d.ExtendedAttributes(path), expected) {
            t.Fatalf("changed FEA2LIST on %s", path)
        }
    }
}
