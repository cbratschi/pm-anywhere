package main

import (
    "bytes"
    "testing"
)

// TestRelativeCPUPaths checks adjacent, null-terminated source names and
// rejects a different engine layout before its output can reach the demo.
func TestRelativeCPUPaths(t *testing.T) {
    const (
        original = "/home/builder/project/unicorn.js/unicorn/qemu/cpu.c"
        expected = "unicorn/qemu/cpu.c"
        count    = 9
    )

    path := []byte(original + "\x00")
    module := append([]byte{0}, bytes.Repeat(path, count)...)
    module = append(module, "next string"...)

    if err := relativeCPUPaths(module); err != nil {
        t.Fatal(err)
    }

    for i := range count {
        start := 1 + i * len(path)
        slot := module[start : start + len(path)]

        if string(bytes.TrimRight(slot, "\x00")) != expected {
            t.Fatalf("changed source name or offset at slot %d", i)
        }
    }

    if !bytes.HasSuffix(module, []byte("\x00next string")) {
        t.Fatal("changed data after the final diagnostic")
    }

    for _, n := range []int{count - 1, count + 1} {
        invalid := append([]byte{0}, bytes.Repeat(path, n)...)

        if err := relativeCPUPaths(invalid); err == nil {
            t.Fatalf("accepted %d diagnostic paths", n)
        }
    }
}
