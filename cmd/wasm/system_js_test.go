package main

import (
    "bytes"
    "os"
    "syscall/js"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestSystemTransfer verifies that a browser structured clone carries binary
// values, file status and EAs without borrowing memory from the previous boot.
func TestSystemTransfer(t *testing.T) {
    const (
        name    = "DOCS/INFO.BIN"
        content = "\xff\x00C:\x00"
        ea      = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff" // FEA2LIST with one binary attribute named A.
    )

    original, err := pm.NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer original.Close()

    if err := addSystemInputs(original, []js.Value{js.ValueOf(name), sessionBytes([]byte(content))}); err != nil {
        t.Fatal(err)
    }

    if err := original.ApplyArchiveAttributes(map[string][]byte{name: []byte(ea)}); err != nil {
        t.Fatal(err)
    }

    image, err := original.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    raw := js.ValueOf(systemImage(image))

    clear(image.Entries[name])
    clear(image.Status[name])

    saved := js.Global().Call("structuredClone", raw)
    next := pm.NewDrive()

    defer next.Close()

    if err := restoreSystem(next, saved); err != nil {
        t.Fatal(err)
    }

    data, err := next.CopyVolumeFile("C:\\DOCS\\INFO.BIN")

    if err != nil || string(data) != content || !bytes.Equal(next.ExtendedAttributes(name), []byte(ea)) {
        t.Fatal("lost file data or EA in transferred drive", err)
    }

    entries := saved.Get("entries")

    entries.Call("push", entries.Index(0), entries.Index(1), entries.Index(sessionStatusOffset))

    if err := restoreSystem(next, saved); err == nil {
        t.Fatal("accepted a duplicate snapshot entry")
    }

    entries.Call("pop")

    if err := restoreSystem(next, saved); err == nil {
        t.Fatal("accepted an incomplete snapshot entry")
    }

    if _, err := transferBytes(js.ValueOf(map[string]any{"length": len(content)}), len(content)); err == nil {
        t.Fatal("accepted an untyped buffer")
    }

    if _, err := transferBytes(sessionBytes([]byte(content)), len(content) - 1); err == nil {
        t.Fatal("accepted a payload larger than the remaining budget")
    }

    for _, path := range []string{"../ESCAPE", "D:/OTHER", "docs\\info.bin", "config.sys"} {
        if err := addSystemInputs(next, []js.Value{js.ValueOf(path), sessionBytes(nil)}); err == nil {
            t.Fatal("invalid or conflicting input", path)
        }
    }

    data, err = next.CopyVolumeFile("C:\\DOCS\\INFO.BIN")

    if err != nil || string(data) != content {
        t.Fatal("rejected import changed the existing drive", err)
    }
}

// TestBrowserSystemAllocation verifies that an HPFS boot can restore one
// short file and import a second at the quota boundary. Neither fits on JFS.
func TestBrowserSystemAllocation(t *testing.T) {
    const (
        sector = 512 // Bytes allocated to a one-byte HPFS file.
        budget = 2 * sector
    )

    original := pm.NewDrive()

    defer original.Close()

    if _, err := original.Put("OLD", []byte("A")); err != nil {
        t.Fatal(err)
    }

    image, err := original.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    saved := js.ValueOf(systemImage(image))
    inputs := []js.Value{js.ValueOf("NEW"), sessionBytes([]byte("B"))}

    for _, fs := range []string{pm.JFS, pm.HPFS} {
        t.Setenv("PMANYWHERE_FILESYSTEM", fs)

        drive := pm.NewDrive()

        defer drive.Close()

        if err := drive.SetDiskLimit(budget); err != nil {
            t.Fatal(err)
        }

        err := populateSystem(drive, saved, inputs)

        if fs == pm.JFS {
            if err == nil || drive.HasPath("OLD") || drive.HasPath("NEW") {
                t.Fatal("accepted an oversized JFS image")
            }

            continue
        }

        if err != nil || !drive.HasPath("OLD") || !drive.HasPath("NEW") {
            t.Fatal("failed to restore and fill the HPFS drive", err)
        }

        if _, err := drive.Put("EXTRA", []byte("C")); err == nil {
            t.Fatal("allowed a third file on a full HPFS drive")
        }
    }
}

// TestBrowserInstalledProgram opens the original Editor+ through the
// installed-program adapter twice. Only an explicit closed session can
// transfer the disk, and a failed boot preserves the last good drive.
func TestBrowserInstalledProgram(t *testing.T) {
    if !js.Global().Get("pmCPU").Truthy() {
        t.Skip("requires a WebAssembly CPU")
    }

    const (
        archive     = "../../apps/edp101b2.zip"
        programPath = "BIN/EDITOR.EXE"
        document    = "DATA/HELLO.TXT"
        contents    = "shared drive test"
        turns       = 100 // Bound browser startup resumes if the fixture never becomes interactive.
    )

    _, image, err := program.Read(archive, "editor.exe")

    if os.IsNotExist(err) {
        t.Skip("missing local fixture " + archive)
    }

    if err != nil {
        t.Fatal(err)
    }

    previous := guest

    guest = nil

    t.Cleanup(func() {
        if guest != nil {
            guest.Close()
        }

        guest = previous
    })

    selection := js.ValueOf(map[string]any{"program": programPath, "mode": "pm"})
    launch := []js.Value{js.ValueOf("loadInstalled"), selection}
    next := append(launch, js.ValueOf(programPath), sessionBytes(image), js.ValueOf(document), sessionBytes([]byte(contents)))

    for _, stage := range []string{"import", "reopen"} {
        result := action(js.Undefined(), next)

        for range turns {
            if _, failed := result.(string); failed || guest == nil || !guest.Busy() {
                break
            }

            result = action(js.Undefined(), []js.Value{js.ValueOf("resume")})
        }

        if failure, failed := result.(string); failed {
            t.Fatal(stage, failure)
        }

        if guest == nil || guest.Stopped() || guest.Busy() || guest.Name != "C:\\BIN\\EDITOR.EXE" {
            t.Fatal(stage, "installed Editor+ did not start")
        }

        if _, refused := saveSystem().(string); !refused {
            t.Fatal("exported an active system")
        }

        if _, refused := loadInstalled(launch).(string); !refused {
            t.Fatal("replaced a running guest")
        }

        data, err := guest.Drive.CopyVolumeFile("C:\\DATA\\HELLO.TXT")

        if err != nil || string(data) != contents {
            t.Fatal(stage, "missing shared document", err)
        }

        if err := guest.Quit(); err != nil {
            t.Fatal(err)
        }

        saved := js.ValueOf(saveSystem())

        if saved.Type() != js.TypeObject {
            t.Fatal("save failed", saved)
        }

        selection.Set("system", saved)

        //the same file in another case cannot replace the existing document
        conflict := append(launch, js.ValueOf("data/hello.txt"), sessionBytes(nil))

        if _, refused := loadInstalled(conflict).(string); !refused {
            t.Fatal("replaced an installed document")
        }

        if _, refused := saveSystem().(string); refused {
            t.Fatal("failed boot discarded the old drive")
        }

        action(js.Undefined(), []js.Value{js.ValueOf("release")})

        next = launch
    }
}
