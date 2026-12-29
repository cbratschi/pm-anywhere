package pm

import "testing"

// TestQueryModuleHandle distinguishes linked names from dynamic probes.
// A failed lookup neither loads a module nor writes its output parameter.
func TestQueryModuleHandle(t *testing.T) {
    const (
        load          = "DOSCALLS.318" // DosLoadModule.
        query         = "DOSCALLS.319" // DosQueryModuleHandle.
        noErrorBuffer = 0              // DosLoadModule does not need to write an error name.
        name          = rasterPage
        limit         = 96 // Room for a qualified guest module path.
        output        = name + limit
        guard         = 0xfedcba98 // Detect changes on a failed query.
        probe         = "DosQueryModuleHandle \"DIVE\" rc=123"
    )

    m := newAPIMachine(t)
    m.Image.Modules = []string{"DOSCALLS"}
    m.Image.Imports = []string{query}
    m.Image.libraries = []library{{
        name:   "C:\\EXAMPLE.DLL",
        image:  &Image{Modules: []string{"PMWIN"}},
        handle: firstDLLHandle,
    }}

    m.bindImports(m.Image.Imports)

    audit := m.ObserveImports()

    m.words(output, guard)
    m.putText(name, "DIVE", limit)

    if code := m.imports[0].invoke(m, params{name, output}); code != rcInvalidName ||
        m.word(output) != guard || audit.Lookups[probe] != 1 {
        t.Fatalf("unexpected optional module query %d, %v", code, audit.Lookups)
    }

    if callOrdinal(t, m, load, nullPointer, noErrorBuffer, name, output) != rcOK ||
        m.word(output) != diveModule {
        t.Fatal("failed to load the permitted virtual DIVE module")
    }

    modules := map[string]int{
        "dive.dll":                diveModule,
        "DOSCALLS":                dosModule,
        "C:\\OS2\\DLL\\PMWIN.DLL": pmwinModule,
        "example":                 firstDLLHandle,
        "C:\\EXAMPLE.DLL":         firstDLLHandle,
    }

    for label, handle := range modules {
        m.words(output, guard)
        m.putText(name, label, limit)

        if callOrdinal(t, m, query, name, output) != rcOK || m.word(output) != handle {
            t.Fatalf("lookup of %q returned %#x, want %#x", label, m.word(output), handle)
        }
    }

    m.putText(name, "Z:\\OTHER\\PMWIN.DLL", limit)
    m.words(output, guard)

    if callOrdinal(t, m, query, name, output) != rcInvalidName ||
        callOrdinal(t, m, query, name, nullPointer) != rcInvalidParameter ||
        m.word(output) != guard {
        t.Fatal("qualified query fell back to a different library or wrote a failed result")
    }
}
