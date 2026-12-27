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
