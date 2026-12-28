package pm

import (
    "strings"
    "testing"
)

// TestLibraryBoundary validates the explicit guest name list before any
// CPU is opened, including ambiguous DOS names and recursive imports.
func TestLibraryBoundary(t *testing.T) {
    for _, name := range []string{"", "C:\\bad.dll", "dir/x.dll", ".dll", "a.dll\x00", "host.so"} {
        if _, err := link(nil, map[string][]byte{name: {1}}); err == nil ||
            !strings.Contains(err.Error(), "invalid guest library") {
            t.Fatal(name, err)
        }
    }

    l := linker{loaded: map[string]*Image{"A": nil}}

    var err error

    func() {
        defer fault(&err)

        l.loadLibrary("A")
    }()

    if err == nil {
        t.Fatal("accepted a cycle")
    }
}

// TestExportName checks that holes and call gates do not resolve as code.
func TestExportName(t *testing.T) {
    im := Image{
        names:   map[string]int{},
        objects: []object{{addr: 0x20000, data: make([]byte, 10)}},
        entries: []entryPoint{{}, {object: 1, offset: 2}, {object: 1, gate: true}},
    }

    im.readNames(reader{data: []byte{3, 'A', 'p', 'i', 2, 0, 0}})

    if im.export(im.names["Api"]) != 0x20002 ||
        im.export(1) != 0 ||
        im.export(3) != 0 ||
        im.export(4) != 0 {
        t.Fatal("incorrect export address")
    }
}

// TestPrivateRename verifies that renames and deletes stay on the writable private drive.
func TestPrivateRename(t *testing.T) {
    d := NewDrive()

    if _, err := d.Put("main.pas", []byte("demo")); err != nil {
        t.Fatal(err)
    }

    if err := d.Mount("D", map[string][]byte{"fixture": []byte("hello")}); err != nil {
        t.Fatal(err)
    }

    if d.changeFile("main.pas", "D:\\test", true) != 5 ||
        d.changeFile("D:\\fixture", "", false) != 5 {
        t.Fatal("modified read-only drive")
    }

    if d.changeFile("main.pas", "temp.pas", true) != 0 || d.changeFile("temp.pas", "", false) != 0 {
        t.Fatal("rename/delete")
    }
}
