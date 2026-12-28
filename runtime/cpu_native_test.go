//go:build !js

package pm

import (
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
)

// TestCPULibraryPath keeps relative guest-supplied directories out of
// the native loader and verifies the default platform library name.
func TestCPULibraryPath(t *testing.T) {
    if _, err := cpuLibraryPath("relative/unicorn"); err == nil {
        t.Fatal("accepted a relative path")
    }

    path := filepath.Join(t.TempDir(), "unicorn")

    if got, err := cpuLibraryPath(path); err != nil || got != path {
        t.Fatalf("override %q: %v", got, err)
    }

    exe, err := os.Executable()

    if err != nil {
        t.Fatal(err)
    }

    want := "libunicorn.so.2"
    bundle := filepath.Join(filepath.Dir(exe), "lib", "pm-anywhere")

    switch runtime.GOOS {
        case "windows":
            want = filepath.Join(filepath.Dir(exe), "unicorn.dll")

        case "darwin":
            want = "libunicorn.2.dylib"
    }

    if _, err := os.Stat(bundle); err == nil && runtime.GOOS != "windows" {
        want = filepath.Join(bundle, want)
    }

    if got, err := cpuLibraryPath(""); err != nil || got != want {
        t.Fatalf("default %q, want %q: %v", got, want, err)
    }
}

// TestNativeCPU exercises the ABI without requiring an OS/2 program.
// Packaged tests use the adjacent engine without an environment override.
func TestNativeCPU(t *testing.T) {
    path, err := cpuLibraryPath(os.Getenv("PMANYWHERE_UNICORN"))

    if err != nil {
        t.Fatal(err)
    }

    if os.Getenv("PMANYWHERE_UNICORN") == "" {
        if _, err := os.Stat(path); !filepath.IsAbs(path) || os.IsNotExist(err) {
            t.Skip("provide the bundled engine or set PMANYWHERE_UNICORN")
        }
    }

    bindCPU()

    var c cpu

    uc(openCPU(4, 4, &c.handle))

    defer c.Close()

    uc(ctl(c.handle, 0x4400000d, 8 << 20))

    const addr = 0x1000000

    uc(memMap(c.handle, addr, 4096, 7))
    c.write(addr, []byte{0x40}) // INC EAX
    c.set(ax, 41)

    var ctx uintptr

    uc(ctxAlloc(c.handle, &ctx))

    defer freeContext(ctx)

    uc(ctxSave(c.handle, ctx))
    uc(emuStart(c.handle, addr, addr + 1, 0, 1))

    if c.reg(ax) != 42 {
        t.Fatal("unexpected EAX after execution")
    }

    uc(ctxRestore(c.handle, ctx))

    if c.reg(ax) != 41 || c.read(addr, 1)[0] != 0x40 {
        t.Fatal("register or memory transfer failed")
    }

    uc(memUnmap(c.handle, addr, 4096))

    var b byte

    rc := memRead(c.handle, addr, &b, 1)

    if rc == 0 || !strings.Contains(strings.ToLower(errorString(rc)), "unmapped") {
        t.Fatalf("unexpected library diagnostic %d: %q", rc, errorString(rc))
    }
}

// TestNativeSlices checks that both guest execution policies are bounded.
func TestNativeSlices(t *testing.T) {
    const instructions = 1000000

    timeout, count := cpuSlice(instructions, false)

    if count != instructions || timeout != 0 {
        t.Fatalf("interactive limits %d us, %d instructions", timeout, count)
    }

    timeout, count = cpuSlice(instructions, true)

    if timeout == 0 || timeout > 45000 || count != 0 {
        t.Fatalf("helper limits %d us, %d instructions", timeout, count)
    }
}

// TestNativeCountResume checks that a slice can end inside an already linked
// loop. The final branch uses the flags saved across the second boundary and
// must reach the import trap exactly once.
func TestNativeCountResume(t *testing.T) {
    const (
        iterations        = 3         // Complete the loop on the third DEC.
        started           = 2         // The first slice ends after INC in the second trip.
        remaining         = 2         // Only the first trip has decremented ECX.
        exhausted         = 0         // DEC sets ZF when no iterations remain.
        slice             = 4         // One trip plus one instruction splits a different pair on each turn.
        nextDEC           = traps + 1 // Byte after INC EAX in the fixture below.
        nextJNZ           = traps + 2 // Byte after DEC ECX.
        finalInstructions = 2         // JNZ falls through to INT3.
        noTimeout         = 0         // Use the instruction limit as the only stop condition.
    )

    m := newAPIMachine(t)
    code := []byte{
        0x40,       // INC EAX
        0x49,       // DEC ECX
        0x75, 0xfc, // JNZ back to INC
        0xcc, // INT3
    }

    uc(memMap(m.handle, traps, page, trapPermissions))
    m.write(traps, code)
    m.set(cx, iterations)

    uc(emuStart(m.handle, traps, untilTrap, noTimeout, slice))

    if m.reg(ip) != nextDEC || m.reg(ax) != started || m.reg(cx) != remaining {
        t.Fatalf("first stop at %#x with EAX=%d ECX=%d", m.reg(ip), m.reg(ax), m.reg(cx))
    }

    uc(emuStart(m.handle, nextDEC, untilTrap, noTimeout, slice))

    if m.reg(ip) != nextJNZ || m.reg(ax) != iterations || m.reg(cx) != exhausted {
        t.Fatalf("second stop at %#x with EAX=%d ECX=%d", m.reg(ip), m.reg(ax), m.reg(cx))
    }

    rc := emuStart(m.handle, nextJNZ, untilTrap, noTimeout, finalInstructions)

    if rc != ucException || m.reg(ip) != traps + len(code) {
        t.Fatalf("expected INT3, got status %d at %#x", rc, m.reg(ip))
    }
}
