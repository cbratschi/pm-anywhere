package pm

import (
    "bytes"
    "testing"

    "pmanywhere/internal/hostfile"
)

// TestSessionStorageLifetime starts an independent PM session after losing
// the original input view, closing the parent and dropping a sibling launch.
// Both program and document exceed the native in-memory threshold.
func TestSessionStorageLifetime(t *testing.T) {
    if !hostfile.Native {
        t.Skip("requires native file storage")
    }

    const (
        program      = "C:\\START.EXE"
        input        = "C:\\COPY.DAT"
        sessionCount = 2 // Close the first request before opening the second.
        size         = hostfile.MemoryBytes + page
        capacity     = 3 * size // Room for the program, a document and system files.
        command      = 42       // Synthetic host event identifier.
        tail         = "saved earlier"
    )

    m := newAPIMachine(t)
    d := m.Drive

    defer d.Close()

    file, err := hostfile.New(size)

    if err != nil {
        t.Fatal(err)
    }

    defer file.Close()

    header := addressTestLX("START", false)

    le.PutUint32(header[lxModuleFlags:], windowAPI << byteBits)

    if _, err := file.WriteAt(header, 0); err != nil {
        t.Fatal(err)
    }

    if _, err := file.WriteAt([]byte(tail), size - int64(len(tail))); err != nil {
        t.Fatal(err)
    }

    var inputs hostfile.Scope

    defer inputs.Close()

    original, err := inputs.Snapshot(file, size)

    if err != nil {
        t.Fatal(err)
    }

    m.Name = program

    if err := m.setSessionSource(program, original, nil); err != nil {
        t.Fatal(err)
    }

    if _, err := d.Put(input, original); err != nil {
        t.Fatal(err)
    }

    inputs.Close()

    if err := d.SetFileSystem(HPFS); err != nil {
        t.Fatal(err)
    }

    if err := d.SetDiskLimit(capacity); err != nil {
        t.Fatal(err)
    }

    request := func(int) error {
        for range sessionCount {
            m.reserveSession(&SessionStart{ChildProgram: *m.process.source})
        }

        return nil
    }

    starts, err := m.startFromControl(request, command, firstChildSession, sessionCount)

    if err != nil || len(starts) != sessionCount {
        t.Fatalf("independent sessions %d, %v", len(starts), err)
    }

    if _, err := d.Put(input, []byte("changed")); err != nil {
        t.Fatal(err)
    }

    m.Close()
    d.Close()
    starts[0].Close()

    child, err := starts[1].Open()

    starts[1].Close()

    if err != nil {
        t.Fatal(err)
    }

    defer child.Drive.Close()
    defer child.Close()

    if child.Drive.filesystem != HPFS || child.Drive.limit != capacity {
        t.Fatal("independent session lost the selected storage settings")
    }

    for _, name := range []string{program, input} {
        data, err := child.Drive.SnapshotFileIn(name, &inputs)

        if err != nil || len(data) != size || !bytes.HasPrefix(data, header) || !bytes.HasSuffix(data, []byte(tail)) {
            t.Fatalf("independent copy of %s has %d bytes, %v", name, len(data), err)
        }
    }
}
