package pm

import (
    "reflect"
    "runtime"
    "strings"
    "testing"
)

// checkAdapter verifies the actual Go method selected for a published export.
// This catches swapped methods even when both have the right ABI signature.
func checkAdapter(t *testing.T, key, name string, call any) {
    t.Helper()

    entry := reflect.ValueOf(call)

    if name == "" || entry.IsNil() {
        t.Fatalf("%s has an incomplete binding for %q", key, name)
    }

    want := ".(*Machine)." + strings.ToLower(name[:1]) + name[1:]

    if suffix, ok := strings.CutPrefix(name, "SOM"); ok && strings.HasPrefix(key, "SOM.") {
        want = ".(*Machine).som" + suffix
    }

    if binding, ok := socketBindings[key]; ok {
        if binding.symbol != name {
            t.Errorf("%s exports %s, expected %s", key, name, binding.symbol)
        }

        want = ".(*Machine)." + binding.method
    }

    if ordinal, ok := glAttributeOrdinals[name]; ok {
        if key != "OPENGL." + ordinal {
            t.Errorf("%s exports %s, expected OPENGL.%s", key, name, ordinal)
        }

        //hot scalar forms retain their named Machine adapter
        switch name {
            case "glTexCoord2f", "glColor3f", "glColor4f", "glColor3ub", "glNormal3f",
                "glVertex2d", "glVertex3d", "glVertex2f", "glVertex3f", "glVertex4f", "glVertex3i":

            default:
                want = ".glImmediate.scalar-fm"

                if strings.HasSuffix(name, "v") {
                    want = ".glImmediate.vector-fm"
                }
        }
    }

    //the first Wasm instruction can belong to an inlined helper
    const endOfStack = uintptr(0) // Let CallersFrames expand the final inline chain.

    frames := runtime.CallersFrames([]uintptr{entry.Pointer(), endOfStack})
    frame, more := frames.Next()

    for frame.Func == nil && more {
        frame, more = frames.Next()
    }

    got := frame.Function

    if !strings.HasSuffix(got, want) {
        t.Errorf("%s (%s) invokes %s, expected %s", key, name, got, want)
    }
}

// TestOrdinalDispatch checks every adapter, the identity of named imports
// and the distinction between a 32-bit trap and a 16-bit Pascal call.
func TestOrdinalDispatch(t *testing.T) {
    for key, spec := range exports.byOrdinal {
        checkAdapter(t, key, spec.name, spec.call)

        module, _, _ := strings.Cut(key, ".")
        named := module + "." + strings.ToLower(spec.name)

        if exports.resolve(key) != spec || exports.resolve(named) != spec {
            t.Errorf("%s differs from %s", key, named)
        }
    }

    for key, spec := range segmented {
        checkAdapter(t, key, spec.name, spec.call)

        if spec.bytes < wordBytes || spec.bytes % wordBytes != 0 || exports.resolve(key) != nil {
            t.Errorf("invalid Pascal binding for %s (%s)", key, spec.name)
        }
    }
}

// TestImportIdentity uses literal LX keys independent of the registry.
// The alternate DOSCALL1 spelling shares the DOSCALLS callable.
func TestImportIdentity(t *testing.T) {
    cases := []struct {
        ordinal string
        named   string
        name    string
    }{{
        ordinal: "DOSCALLS.312",
        named:   "DOSCALLS.Dos32GetInfoBlocks",
        name:    "DosGetInfoBlocks",
    }, {
        ordinal: "PMWIN.829",
        named:   "PMWIN.WIN32QUERYSYSVALUE",
        name:    "WinQuerySysValue",
    }, {
        ordinal: "PMWIN.831",
        named:   "PMWIN.WinQueryUpdateRect",
        name:    "WinQueryUpdateRect",
    }, {
        ordinal: "PMWIN.840",
        named:   "PMWIN.WinQueryWindowRect",
        name:    "WinQueryWindowRect",
    }, {
        ordinal: "PMSHAPI.115",
        named:   "PMSHAPI.Prf32QueryProfileString",
        name:    "PrfQueryProfileString",
    }, {
        ordinal: "DOSCALLS.976",
        named:   "DOSCALL1.976",
        name:    "DosPerfSysCall",
    }}

    for _, test := range cases {
        spec := exports.resolve(test.ordinal)

        if spec == nil || spec.name != test.name || exports.resolve(test.named) != spec {
            t.Errorf("unresolved or ambiguous binding: %+v", test)
        }
    }

    unknown := []string{
        "PMWIN.DosSleep",
        "UNKNOWN.WinQuerySysValue",
        "PMWIN.0",
        "PMWIN.",
        "VIOCALLS.21",
    }

    for _, key := range unknown {
        if exports.resolve(key) != nil {
            t.Errorf("unexpected flat import %s", key)
        }
    }
}

// TestRegistryConflicts requires immediate failure for ambiguous keys,
// normalized aliases and missing adapters, before running any guest.
func TestRegistryConflicts(t *testing.T) {
    const (
        original = 1 // First synthetic ordinal in the test module.
        other    = 2 // A different ordinal with an indistinguishable name.
    )

    cases := []struct {
        label   string
        ordinal int
        name    string
        call    importHandler
    }{{
        label:   "ordinal",
        ordinal: original,
        name:    "DosExit",
        call:    (*Machine).dosExit,
    }, {
        label:   "case",
        ordinal: other,
        name:    "dossleep",
        call:    (*Machine).dosSleep,
    }, {
        label:   "alias",
        ordinal: other,
        name:    "Dos32Sleep",
        call:    (*Machine).dosSleep,
    }, {
        label:   "nil",
        ordinal: other,
        name:    "DosExit",
    }}

    for _, test := range cases {
        t.Run(test.label, func(t *testing.T) {
            catalog := newExportCatalog()
            module := catalog.module("TEST")

            module.add(original, "DosSleep", (*Machine).dosSleep)

            defer func() {
                if recover() == nil {
                    t.Error("accepted an invalid binding")
                }
            }()

            module.add(test.ordinal, test.name, test.call)
        })
    }
}

// TestTrapBoundaries checks that the guest can reach only complete, assigned
// two-byte stubs. The return sentinel and the RET byte are not entry points.
func TestTrapBoundaries(t *testing.T) {
    var m Machine

    m.bindImports([]string{"DOSCALLS.229", "PMWIN.WinQuerySysValue"})

    invalid := []int{
        traps - flatStubBytes,
        traps,
        traps + 1,
        trapAddress(0) + 1,
        trapAddress(len(m.imports)),
    }

    for _, addr := range invalid {
        if m.importAt(addr) != nil {
            t.Errorf("accepted invalid trap %#x", addr)
        }
    }

    for index, name := range []string{"DosSleep", "WinQuerySysValue"} {
        slot := m.importAt(trapAddress(index))

        if slot == nil || slot.name != name {
            t.Errorf("wrong trap %d for %s", index, name)
        }
    }
}

// TestStartupTraits verifies the linker's startup decisions independently of
// the registered methods. Rebinding a machine must discard old guest addresses.
func TestStartupTraits(t *testing.T) {
    var m Machine

    modals := []string{
        "PMWIN.796",                   // WinProcessDlg.
        "PMWIN.890",                   // WinTrackRect.
        "PMWIN.923",                   // WinDlgBox.
        "PMCTLS.2",                    // WinFontDlg.
        "PMCTLS.4",                    // WinFileDlg.
        "DOSCALLS.Dos32QueryProcAddr", // Dynamic lookups may resolve a dialog.
    }

    for _, key := range modals {
        if flags := m.bindImports([]string{key}); flags & mayOpenModal == 0 {
            t.Errorf("lost modal startup flag for %s", key)
        }
    }

    flags := m.bindImports([]string{"SESMGR.37", "PMWIN.Win32DefWindowProc", "PMWIN.911"})

    if flags & startsSession == 0 || flags & mayOpenModal != 0 ||
        m.defaultProc != trapAddress(1) {
        t.Fatal("lost session startup or the first default procedure")
    }

    m.bindImports([]string{"PMWIN.829"})

    if m.defaultProc != nullPointer {
        t.Fatal("retained a previous guest address")
    }
}

// TestBoundSystemValue checks that sharing a method never caches guest
// state or a query result. Each machine owns its mutable PM settings.
func TestBoundSystemValue(t *testing.T) {
    const override = 13 // Guest-requested double-click width in pixels.

    var first, other Machine

    query := exports.resolve("PMWIN.829")
    arg := params{hwndDesktop, svCxDblClk}
    original := query.call(&first, arg)

    if first.winSetSysValue(params{hwndDesktop, svCxDblClk, override}) != pmTrue ||
        original == override || query.call(&first, arg) != override ||
        query.call(&other, arg) != original {
        t.Fatal("bound query lost its per-machine value")
    }
}

// TestFarInterruptBounds verifies the reserved byte inside each Pascal stub.
// Neither a return instruction nor an offset past the stub range can dispatch.
func TestFarInterruptBounds(t *testing.T) {
    if trapAddress(maxFlatImports - 1) + flatStubBytes > traps + farStubBase {
        t.Fatal("flat stubs overlap Pascal bindings")
    }

    for offset := farStubBase - 1; offset <= farStubEnd; offset++ {
        index, ok := farInterruptIndex(offset)
        valid := offset >= firstFarInterrupt && offset < farStubEnd &&
            (offset - farStubBase) % farStubBytes == farInterruptDelta

        if ok != valid || ok && firstFarInterrupt + index * farStubBytes != offset {
            t.Fatalf("incorrect far slot at %#x", offset)
        }
    }
}

// TestGuestExportPrecedence binds a supplied LX module with a name also
// present in the system registry. The guest code address takes precedence.
func TestGuestExportPrecedence(t *testing.T) {
    const (
        base               = 0x20000 // Synthetic LX object address.
        entry              = 2       // Code offset inside the fixture.
        ordinal            = 1       // First entry in the one-based LX table.
        gisSelectorOrdinal = 217     // DOSCALLS absolute global information selector.
        tibSelectorOrdinal = 419     // DOSCALLS absolute thread information selector.
        key                = "PMWIN.WinQuerySysValue"
    )

    image := &Image{
        names:   map[string]int{"WinQuerySysValue": ordinal},
        entries: []entryPoint{{object: ordinal, offset: entry}},
        objects: []object{{addr: base, data: make([]byte, page)}},
    }
    l := linker{
        files:     map[string][]byte{"PMWIN": {1}}, // Nonempty marker for the preloaded fixture.
        loaded:    map[string]*Image{"PMWIN": image},
        addresses: make(map[string]int),
    }

    addr := l.resolve("PMWIN", key, lookupByName)

    if addr != base + entry || len(l.imports) != 0 {
        t.Fatal("guest export was replaced by a host trap")
    }

    if l.resolve("DOSCALLS", "DOSCALLS.217", gisSelectorOrdinal) != globalInfoSelector ||
        l.resolve("DOSCALLS", "DOSCALLS.419", tibSelectorOrdinal) != threadInfoSelector ||
        len(l.imports) != 0 {
        t.Fatal("absolute selectors were turned into procedures")
    }
}

// TestDynamicProcedureBoundary checks a named type probe, the virtual module
// allowlist and reuse of the first static trap after an alternate spelling.
func TestDynamicProcedureBoundary(t *testing.T) {
    const (
        addr   = rasterPage + 64 // Output space after the lookup string.
        flat   = 1               // PT_32BIT, the documented result of DosQueryProcType.
        screen = 829             // PMWIN WinQuerySysValue.
    )

    m := newAPIMachine(t)
    keys := []string{"PMWIN.Win32QuerySysValue", "PMWIN.829"}

    m.bindImports(keys)
    m.write(rasterPage, []byte("WinQuerySysValue\x00"))

    lookup := params{pmwinModule, lookupByName, rasterPage, addr}

    if m.dosQueryProcType(lookup) != rcOK || m.word(addr) != flat ||
        m.procedures != nil || len(m.imports) != len(keys) {
        t.Fatal("a type-only query allocated a procedure")
    }

    if m.dosQueryProcAddr(lookup) != rcOK || m.word(addr) != trapAddress(0) ||
        m.dosQueryProcAddr(params{pmwinModule, screen, nullPointer, addr}) != rcOK ||
        m.word(addr) != trapAddress(0) || len(m.imports) != len(keys) {
        t.Fatal("dynamic lookup failed to reuse the first static slot")
    }

    m.write(rasterPage, []byte("PMGPI.DLL\x00"))

    if m.dosLoadModule(params{nullPointer, 0, rasterPage, addr}) != rcModuleNotFound ||
        m.dosQueryProcAddr(params{pmwinModule, lookupByName, rasterPage, addr}) != rcProcNotFound ||
        m.word(addr) != trapAddress(0) || len(m.imports) != len(keys) {
        t.Fatal("a failed lookup changed a binding or its output")
    }
}
