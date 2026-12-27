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
