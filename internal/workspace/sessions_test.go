package workspace

import (
    "os"
    "path/filepath"
    "testing"
)

// TestRunningSessions checks independent launch identities, including two
// identical program names and process IDs and an interrupted host cleanup.
func TestRunningSessions(t *testing.T) {
    base := t.TempDir()
    program := RunningSession{Name: "Sample", Key: "sample", Private: true}
    first, err := StartSession(base, program)

    if err != nil {
        t.Fatal(err)
    }

    defer first.Close()

    second, err := StartSession(base, program)

    if err != nil {
        t.Fatal(err)
    }

    rows, err := RunningSessions(base)

    if err != nil || len(rows) != 2 || rows[0].ID == rows[1].ID {
        second.Close()
        t.Fatalf("independent launches: %+v, %v", rows, err)
    }

    for _, row := range rows {
        if row.Name != program.Name || row.Key != program.Key || !row.Private ||
            row.Shared || row.Ending || row.PID != os.Getpid() || row.Started.IsZero() {
            second.Close()
            t.Fatalf("unexpected session: %+v", row)
        }
    }

    if err := RequestSessionEnd(base, second.id); err != nil {
        second.Close()
        t.Fatal(err)
    }

    if first.EndRequested() || !second.EndRequested() {
        second.Close()
        t.Fatal("the stop request did not identify exactly the selected launch")
    }

    //simulate a crashed process by dropping both handles without cleanup
    second.file.Close()
    second.folder.Close()

    rows, err = RunningSessions(base)

    if err != nil || len(rows) != 1 || rows[0].ID != first.id {
        t.Fatalf("stale launch: %+v, %v", rows, err)
    }

    for _, id := range []string{second.id, "../workspace.lock", "missing"} {
        if RequestSessionEnd(base, id) == nil {
            t.Errorf("accepted invalid or stale session %q", id)
        }
    }
}

// TestSessionReplacement verifies that neither a forged request link nor
// a replaced owner file can redirect a stop or delete an unrelated file.
func TestSessionReplacement(t *testing.T) {
    base := t.TempDir()
    lease, err := StartSession(base, RunningSession{Name: "Viewer"})

    if err != nil {
        t.Fatal(err)
    }

    record := filepath.Join(base, sessionFolder, lease.id)
    marker := record + endSuffix

    if err := os.Symlink("missing", marker); err != nil {
        lease.Close()
        t.Skipf("no symlink support: %v", err)
    }

    if lease.EndRequested() || RequestSessionEnd(base, lease.id) == nil {
        lease.Close()
        t.Fatal("a link was accepted as an end request")
    }

    if err := os.Rename(record, record + ".original"); err != nil {
        lease.Close()
        t.Skipf("host protects open files against replacement: %v", err)
    }

    if err := os.WriteFile(record, []byte("replacement"), privateFile); err != nil {
        lease.Close()
        t.Fatal(err)
    }

    lease.Close()

    if _, err := os.Lstat(marker); err != nil {
        t.Fatalf("unexpected request removal: %v", err)
    }

    if data, err := os.ReadFile(record); err != nil || string(data) != "replacement" {
        t.Fatalf("unrelated record changed: %q, %v", data, err)
    }
}
