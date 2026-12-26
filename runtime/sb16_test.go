package pm

import "testing"

// TestIsolatedPorts validates the bus even without any downloaded EXE.
func TestIsolatedPorts(t *testing.T) {
    var a, b soundBlaster

    a.resetMixer()
    b.resetMixer()

    for _, s := range []*soundBlaster{&a, &b} {
        s.output(0x224, 1, 0x30)
    }

    a.output(0x225, 1, 0x48)

    if a.input(0x225, 1) != 0x48 || b.input(0x225, 1) == 0x48 {
        t.Fatal("shared mixer registers")
    }

    a.output(0x245, 1, 0xff)

    if a.input(0x245, 1) != 0xff || a.input(0x225, 1) != 0x48 {
        t.Fatal("unexpected port alias")
    }

    a.output(0x226, 1, 1)
    a.output(0x226, 1, 0)

    if a.input(0x22e, 1) != 128 || a.input(0x22a, 1) != 0xaa || a.input(0x22e, 1) != 0 {
        t.Fatal("reset sequence")
    }

    a.output(0x22c, 1, 0xe1)

    if a.input(0x22a, 1) != 4 || a.input(0x22a, 1) != 5 || a.input(0x22e, 1) != 0 {
        t.Fatal("DSP version")
    }

    a.output(0x22c, 1, 0x20)

    if a.input(0x22e, 1) != 0x80 || a.input(0x22a, 1) != 0x80 ||
        a.input(0x22e, 1) != 0 || b.input(0x22e, 1) != 0 {
        t.Fatal("one private unsigned silence sample expected")
    }
}

// TestEntryBundles covers unused ordinals followed by a 286 call gate.
func TestEntryBundles(t *testing.T) {
    b := []byte{1, 0, 1, 2, 3, 0, 1, 0x34, 0x12, 0, 0, 0}
    entries := readEntries(reader{b, 0})

    if len(entries) != 2 || entries[0].object != 0 || entries[1] != (entryPoint{3, 0x1234, true}) {
        t.Fatal(entries)
    }
}
