package pm

import (
    "testing"
    "time"
)

// TestDynamicSystemModules exercises the same ordinal and name probes
// used by File Browser. A virtual system DLL must never resolve a host path.
func TestDynamicSystemModules(t *testing.T) {
    const (
        name   = rasterPage
        output = name + 96
        symbol = output + 16
    )

    type probe struct {
        module  string
        api     string
        ordinal int
    }

    cases := []probe{{
        module:  "PMWIN",
        api:     "Win32OpenClipbrd",
        ordinal: 793,
    }, {
        module:  "PMSHAPI",
        api:     "PrfQueryProfileString",
        ordinal: 115,
    }, {
        module:  "DOSCALL1",
        api:     "Dos32PerfSysCall",
        ordinal: 976,
    }}

    m := newAPIMachine(t)

    for _, test := range cases {
        m.putText(name, test.module, 96)
        m.putText(symbol, test.api, 96)

        if callOrdinal(t, m, "DOSCALLS.318", 0, 0, name, output) != 0 {
            t.Fatal("module unavailable", test.module)
        }

        handle := m.word(output)
        path := "C:\\OS2\\DLL\\" + test.module + ".DLL"

        if callOrdinal(t, m, "DOSCALLS.320", handle, 96, name) != 0 ||
            m.text(name) != path ||
            callOrdinal(t, m, "DOSCALLS.586", handle, test.ordinal, 0, output) != 0 ||
            m.word(output) != 1 ||
            callOrdinal(t, m, "DOSCALLS.321", handle, test.ordinal, 0, output) != 0 {
            t.Fatal("incorrect system module or procedure type", test.module)
        }

        address := m.word(output)

        if address <= traps ||
            callOrdinal(t, m, "DOSCALLS.321", handle, 0, symbol, output) != 0 ||
            m.word(output) != address ||
            callOrdinal(t, m, "DOSCALLS.321", handle, 60000, 0, output) != 127 ||
            callOrdinal(t, m, "DOSCALLS.322", handle) != 0 {
            t.Fatal("incorrect system export lifetime", test.api)
        }
    }

    for _, path := range []string{"C:\\HOST\\PMWIN.DLL", "PMWP.DLL", "USER32.DLL"} {
        m.putText(name, path, 96)

        if callOrdinal(t, m, "DOSCALLS.318", 0, 0, name, output) != 126 {
            t.Fatal("unexpected module resolution", path)
        }
    }
}

// TestVirtualCPUCounters checks the single virtual CPU across a yield,
// including carry from the low half of a packed 64-bit time stamp.
func TestVirtualCPUCounters(t *testing.T) {
    const output = rasterPage + 64

    m := newCallbackMachine(t, nil)
    now := time.Now()
    m.usage.origin = now.Add(-2 * time.Hour)
    m.usage.active = 3 * time.Minute

    m.usage.begin(now.Add(-time.Minute))

    values := m.usage.counters(now)

    if values != ([4]int64{7200000000, 6960000000, 240000000, 0}) {
        t.Fatal("incorrect virtual processor accounting", values)
    }

    m.putText(rasterPage, "DOSCALL1", 32)

    if callOrdinal(t, m, "DOSCALLS.318", 0, 0, rasterPage, output) != 0 ||
        callOrdinal(t, m, "DOSCALLS.321", m.word(output), 976, 0, output) != 0 {
        t.Fatal("SysBench performance probe failed")
    }

    target := m.word(output)

    m.words(output + 32, 0xbadf00d)

    if m.invoke(target, 0x63, output, 0, 0) != 0 || m.word(output + 32) != 0xbadf00d {
        t.Fatal("invalid CPUUTIL block length")
    }

    data := m.read(output, 32)
    total := le.Uint64(data)
    idle := le.Uint64(data[8:])
    busy := le.Uint64(data[16:])

    if total < 7200000000 ||
        total != idle + busy ||
        busy < 240000000 ||
        le.Uint64(data[24:]) != 0 {
        t.Fatal("invalid CPUUTIL fields", total, idle, busy)
    }

    if callOrdinal(t, m, "DOSCALLS.976", 0x63, output, 0, 0) != 0 ||
        callOrdinal(t, m, "DOSCALL1.976", 0x63, 0, 0, 0) != 87 ||
        callOrdinal(t, m, "DOSCALL1.976", 0x42, output, 0, 0) != 87 {
        t.Fatal("invalid command or destination accepted")
    }
}

// TestCPUCounterTransfer checks the complete CPUUTIL destination before
// writing the first field. No bytes may change when the final field is
// on a read-only or reserved page, in either controller timing mode.
func TestCPUCounterTransfer(t *testing.T) {
    const (
        readCPU = 0x63 // DosPerfSysCall CPU utilization query.
        output  = rasterPage
        span    = 2 * page   // A separate page for the last counter.
        marker  = 0xcafefeed // Preserved on a rejected query.
    )

    m := newAPIMachine(t)

    if m.dosAllocMem(params{output, span, dataPermissions | pagCommit}) != rcOK {
        t.Fatal("could not allocate the CPU counter buffer")
    }

    boundary := m.word(output) + page
    start := boundary + cpuValueBytes - cpuCounterBytes * m.Processors()

    m.words(start, marker)

    for _, rights := range []int{readAccess, pagDecommit} {
        if m.dosSetMem(params{boundary, page, rights}) != rcOK {
            t.Fatal("could not change CPU counter buffer protection")
        }

        for _, paced := range []bool{false, true} {
            m.Profile.PaceMedia = paced

            if rc := m.dosPerfSysCall(params{readCPU, start}); rc != rcInvalidAddress ||
                m.word(start) != marker {
                t.Fatalf("partial CPU counter write, rights %#x, paced=%v: %d", rights, paced, rc)
            }
        }
    }
}
