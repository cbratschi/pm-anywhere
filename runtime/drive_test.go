package pm

import (
    "slices"
    "testing"
)

// TestDosOpenStatus compares OS/2 file-open results with the same operations
// on eComStation. An absent file can be created after ERROR_OPEN_FAILED.
// An absent parent must not be created as a side effect of a failed open.
func TestDosOpenStatus(t *testing.T) {
    const (
        name   = rasterPage
        handle = name + 128
        action = handle + 4
    )

    type openCase struct {
        path  string
        flags int
        mode  int
        want  int
    }

    cases := []openCase{{
        path:  "C:\\MISSING.LOG",
        flags: 1,
        mode:  0,
        want:  12,
    }, {
        path:  "C:\\MISSING.LOG",
        flags: 1,
        mode:  0x40,
        want:  110,
    }, {
        path:  "C:\\MISSING.LOG",
        flags: 1,
        mode:  0x142,
        want:  110,
    }, {
        path:  "C:\\MISSING.LOG",
        flags: 2,
        mode:  0x142,
        want:  110,
    }, {
        path:  "C:\\ABSENT\\MISSING.LOG",
        flags: 1,
        mode:  0x142,
        want:  3,
    }, {
        path:  "C:\\ABSENT\\MISSING.LOG",
        flags: 17,
        mode:  0x142,
        want:  3,
    }}

    m := newAPIMachine(t)

    for _, tc := range cases {
        m.putText(name, tc.path, 128)
        m.words(handle, 777, 888)

        rc := callOrdinal(t, m, "DOSCALLS.273", name, handle, action, 0, 0, tc.flags, tc.mode)

        if rc != tc.want || m.word(handle) != 0 || len(m.Drive.handles) != 0 {
            t.Fatalf("open %+v returned %d, handle %d", tc, rc, m.word(handle))
        }

        if tc.want != 12 && m.word(action) != 0xffff {
            t.Fatalf("failed open %+v reported action %d", tc, m.word(action))
        }
    }

    m.putText(name, "C:\\MISSING.LOG", 128)

    rc := callOrdinal(t, m, "DOSCALLS.273", name, handle, action, 0, 0, 16, 0x142)

    if rc != 0 || m.word(handle) != 3 || m.word(action) != 2 {
        t.Fatal("retry did not create a private file", rc)
    }
}

// TestDriveIsolation pins path resolution, ownership and per-session isolation.
func TestDriveIsolation(t *testing.T) {
    d := NewDrive()
    source := []byte("guest")
    name, err := d.Put("C:/data/Test.TxT", source)

    if err != nil || name != "C:\\DATA\\TEST.TXT" {
        t.Fatalf("guest name = %q, error = %v", name, err)
    }

    source[0] = 'X'

    if string(d.files[name]) != "guest" {
        t.Fatal("import aliases host buffer")
    }

    if !slices.Equal(d.Names(), []string{name}) {
        t.Fatal(d.Names())
    }

    if rc, _, _ := NewDrive().open(name, 1, 0); rc != 3 {
        t.Fatalf("other session returned %d", rc)
    }

    for _, path := range []string{
        "../secret",
        "C:/data/../secret",
        "D:/data",
        "//server/data",
        "C:foo:stream",
        "a\x00b",
        "",
    } {
        if _, err := d.Put(path, nil); err == nil {
            t.Errorf("accepted %q", path)
        }
    }

    if len(d.Names()) != 1 {
        t.Fatal("rejected paths changed the drive")
    }
}

// TestDriveHandles checks case folding and prevents mutation through readonly handles.
func TestDriveHandles(t *testing.T) {
    d := NewDrive()

    if _, err := d.Put("a.txt", []byte("original")); err != nil {
        t.Fatal(err)
    }

    rc, handle, action := d.open("c:\\A.txt", 1, 0)

    if rc != 0 || action != 1 || handle < 3 {
        t.Fatal(rc, handle, action)
    }

    if _, err := d.Put("A.TXT", nil); err == nil {
        t.Error("replaced a busy file")
    }

    m := Machine{Drive: d}

    const truncatedSize = 1 // The read-only file must reject a one-byte length.

    if rc := m.dosSetFileSize(params{handle, truncatedSize}); rc != rcAccessDenied {
        t.Fatal(rc)
    }

    if rc := m.dosClose(params{handle}); rc != rcOK {
        t.Fatal(rc)
    }

    if rc := m.dosClose(params{handle}); rc != rcInvalidHandle {
        t.Fatal(rc)
    }

    if err := d.SetDiskLimit(maxFile); err != nil {
        t.Fatal(err)
    }

    if d.fits("C:\\BIG.BIN", maxFile + 1) {
        t.Fatal("accepted oversized file")
    }
}
