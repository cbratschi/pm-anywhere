package pm

import (
    "runtime"
    "testing"
)

// TestNativeAPIFrameParity checks the actual original flat trap and a
// short stack tail against the authoritative Go argument decoder.
func TestNativeAPIFrameParity(t *testing.T) {
    if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
        t.Skip("Apple silicon fused API bridge")
    }

    m := newCallbackMachine(t, []byte{nearReturn})

    m.bindImports([]string{"LIBUNI.UniTolower"})

    if nativeAPITurn == nil {
        t.Fatal("native bridge unavailable")
    }

    const expectedCount = 6

    for _, words := range []int{0, expectedCount, maxArgumentWords} {
        stack := m.Image.stack - (words + 1) * dwordBytes

        m.set(sp, stack)
        m.words(stack, traps)

        for i := range words {
            m.words(stack + (i + 1) * dwordBytes, i + 1)
        }

        rc, frame := nativeAPITurn(m, trapAddress(0), untilTrap, 100)

        if rc != ucException || frame.valid == 0 || int(frame.pc) != trapAddress(0) + breakpointBytes || frame.decoded() != m.arguments() {
            t.Fatalf("stack words %d: stop=%d frame=%+v reference=%v", words, rc, frame, m.arguments())
        }
    }

    rc, frame := nativeAPITurn(m, traps, untilTrap, 100)

    if rc != ucException || frame.valid != 0 || int(frame.pc) != traps + breakpointBytes {
        t.Fatalf("return sentinel incorrectly classified: %d %+v", rc, frame)
    }
}
