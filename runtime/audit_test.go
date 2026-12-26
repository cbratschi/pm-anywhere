package pm

import (
    "os"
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
    stats := &Observations{}
    entry := Import{Key: "UNKNOWN.1"}
    call := stats.observer(&entry, handlerFor(entry.Key))

    defer func() {
        if recover() == nil || entry.Calls != 1 {
            t.Errorf("unrecorded or ignored unsupported call: %+v", entry)
        }
    }()

    call(&Machine{}, entry.Key, params{})
}

// TestDialogTextAndWindowBits checks CP850 truncation, the terminator and
// preservation of parent window flags outside the requested mask.
func TestDialogTextAndWindowBits(t *testing.T) {
    const (
        id    = 42
        style = 0xfffffffe
    )

    m := newRasterMachine(t, 100, 60)
    parent, child := m.clientHWND, m.next()
    m.children[pair{parent, id}] = child
    m.parents[child] = parent
    m.titles[child] = "Größe"
    m.values[pair{child, style}] = 0x8042

    count := m.pmAPI("WinQueryDlgItemText", params{parent, id, 4, rasterPage})
    ok := m.pmAPI("WinSetWindowBits", params{child, style, 0xff0d, 0x0f})

    if count != 3 || m.text(rasterPage) != "Grö" {
        t.Fatalf("copied %d bytes: %q", count, m.text(rasterPage))
    }

    if ok != 1 || m.values[pair{child, style}] != 0x804d {
        t.Fatal("changing masked bits affected unrelated flags")
    }

    if m.pmAPI("WinQueryDlgItemText", params{parent, 17, 4, rasterPage}) != 0 ||
        m.text(rasterPage) != "Grö" {
        t.Fatal("missing item modified the output buffer")
    }
}
