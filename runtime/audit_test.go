package pm

import (
    "os"
    "strings"
    "testing"
)

// TestAfterglowImports compares static imports with a real startup while
// ensuring profiling does not disturb the LX trap table.
func TestAfterglowImports(t *testing.T) {
    useTestEngine(t)

    data, err := os.ReadFile("../web/demos/pascal/COAST.EXE")
    if err != nil {
        t.Fatal(err)
    }

    imports, err := StaticImports(data, nil)
    if err != nil {
        t.Fatal(err)
    }

    m, err := New("COAST.EXE", data, "")
    if err != nil {
        t.Fatal(err)
    }
    defer m.Close()

    stats := m.ObserveImports()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if len(imports) == 0 || len(imports) != len(stats.Imports) || m.ExitCode >= 0 {
        t.Fatal("unexpected Afterglow startup", m.ExitCode)
    }

    var attempts uint64

    for i, entry := range stats.Imports {
        if entry.Key != imports[i].Key || imports[i].Calls != 0 || entry.Name == "" {
            t.Fatalf("static import %v differs from %v", imports[i], entry)
        }

        attempts += entry.Calls
    }

    if attempts == 0 || attempts != uint64(m.Calls) {
        t.Fatalf("observed %d of %d calls", attempts, m.Calls)
    }
}

// TestAuditAbort checks that an unimplemented import remains visible when
// dispatch stops the guest before returning a result.
func TestAuditAbort(t *testing.T) {
    const key = "UNKNOWN.1" // A deliberately unsupported LX procedure.

    m := newCallbackMachine(t, nil)
    m.Image.Imports = []string{key}

    m.bindImports(m.Image.Imports)
    m.set(ip, trapAddress(0))

    stats := m.ObserveImports()
    err := m.Run()

    if err == nil || !strings.Contains(err.Error(), "unsupported OS/2 API: " + key) ||
        m.LastAPI != key || m.Calls != 1 || stats.Imports[0].Calls != 1 {
        t.Fatalf("lost key or call count for an unsupported trap: %v, %+v", err, stats)
    }
}

// TestDialogTextAndWindowBits checks CP850 truncation, the terminator and
// preservation of parent window flags outside the requested mask.
func TestDialogTextAndWindowBits(t *testing.T) {
    const (
        id             = 42 // Existing and missing dialog item IDs.
        missingID      = 17
        capacity       = 4 // Three CP850 bytes plus the terminating NUL.
        initialStyle   = 0x8042
        requestedStyle = 0xff0d // Bits outside the low nibble must be ignored.
        lowNibble      = 0x0f
        expectedStyle  = 0x804d
    )

    m := newRasterMachine(t, 100, 60)
    parent, child := m.clientHWND, m.next()
    m.children[pair{parent, id}] = child
    m.parents[child] = parent
    m.titles[child] = "Größe"
    m.values[pair{child, qwlStyle}] = initialStyle

    count := m.winQueryDlgItemText(params{parent, id, capacity, rasterPage})
    ok := m.winSetWindowBits(params{child, qwlStyle, requestedStyle, lowNibble})

    if count != capacity - 1 || m.text(rasterPage) != "Grö" {
        t.Fatalf("copied %d bytes: %q", count, m.text(rasterPage))
    }

    if ok != pmTrue || m.values[pair{child, qwlStyle}] != expectedStyle {
        t.Fatal("changing masked bits affected unrelated flags")
    }

    if m.winQueryDlgItemText(params{parent, missingID, capacity, rasterPage}) != 0 ||
        m.text(rasterPage) != "Grö" {
        t.Fatal("missing item modified the output buffer")
    }
}
