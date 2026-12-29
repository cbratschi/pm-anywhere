package main

import (
    "bytes"
    "slices"
    "strings"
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

// TestInstructionCounter checks each signature independently. Any mismatched
// field or repeated pattern must reject the entire engine before it is staged.
func TestInstructionCounter(t *testing.T) {
    const (
        delimiter  = "\xff\xfe\xfd" // Separate stand-alone Wasm fragments.
        modeExport = "pmInstructions"
        modeCount  = 1 // Exactly one private counter export.
    )

    edits := counterEdits()
    parts := make([]string, len(edits))

    for i, edit := range edits {
        parts[i] = edit.before
    }

    input := []byte(strings.Join(parts, delimiter))
    original := bytes.Clone(input)
    output, err := instructionCounter(input)

    if err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(input, original) || bytes.Count(output, []byte(modeExport)) != modeCount {
        t.Fatal("counter installation changed its input or lost its export")
    }

    for i, edit := range edits {
        if !bytes.Contains(output, []byte(edit.after)) {
            t.Fatalf("missing %s in the generated engine", edit.field)
        }

        missing := slices.Clone(parts)
        missing[i] = ""
        invalid := []byte(strings.Join(missing, delimiter))
        repeated := append(bytes.Clone(input), edit.before...)

        for _, data := range [][]byte{invalid, repeated} {
            if module, err := instructionCounter(data); err == nil || module != nil {
                t.Fatalf("accepted a missing or repeated %s", edit.field)
            }
        }
    }
}
