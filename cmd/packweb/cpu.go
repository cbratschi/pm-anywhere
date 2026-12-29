package main

import (
    "bytes"
    "crypto/sha256"
    _ "embed"
    "fmt"
    "strconv"
)

// transfers shares a bounded scratch buffer across synchronous bridge calls.
//
//go:embed transfers.js
var transfers []byte

// splitCPU separates the pinned Emscripten single-file bundle into a loader
// and a binary module. The loader accepts the bytes through Module.wasmBinary.
// Verify both the upstream input and the decoded bytes before changing them.
// Publish only relative source names in diagnostics.
func splitCPU(bundle []byte) (loader, module []byte, err error) {
    if fmt.Sprintf("%x", sha256.Sum256(bundle)) != "643adbbb0c77eadb71182f116c9da0860814221a25194dac3ed561589929ef6d" {
        return nil, nil, fmt.Errorf("expected @alexaltea/unicorn-js 2.1.4, dist/unicorn_x86.js")
    }

    prefix, tail, ok := bytes.Cut(bundle, []byte("function findWasmBinary(){return binaryDecode('"))
    payload, suffix, end := bytes.Cut(tail, []byte("')}function getBinarySync"))

    if !ok || !end {
        return nil, nil, fmt.Errorf("unexpected Unicorn.js loader format")
    }

    // Emscripten stores one byte per character, with JS string escapes.
    module = make([]byte, 0, len(payload))

    for text := string(payload); len(text) > 0; {
        ch, _, next, e := strconv.UnquoteChar(text, '\'')

        if e != nil || ch > 255 {
            return nil, nil, fmt.Errorf("invalid inline CPU data")
        }

        module = append(module, byte(ch))
        text = next
    }

    if fmt.Sprintf("%x", sha256.Sum256(module)) != "5b74d1ccda36ef6c2239cebfb3e75ce689725c9e7b522f015269cf8fa094ef83" {
        return nil, nil, fmt.Errorf("unexpected x86 WebAssembly module")
    }

    if err := limitBlocks(module); err != nil {
        return nil, nil, err
    }

    if err := countBlocks(module); err != nil {
        return nil, nil, err
    }

    if err := relativeCPUPaths(module); err != nil {
        return nil, nil, err
    }

    module, err = instructionCounter(module)

    if err != nil {
        return nil, nil, err
    }

    //verify all instruction edits, Wasm section lengths and diagnostic paths
    const expectedCPU = "9e2085141c52db1f04a47db0c36bb5371f4dace0cd36b613393b6c30c2c70ab2"

    if fmt.Sprintf("%x", sha256.Sum256(module)) != expectedCPU {
        return nil, nil, fmt.Errorf("unexpected packaged x86 WebAssembly module")
    }

    loader = append(loader, prefix...)
    loader = append(loader, transfers...)
    loader = append(loader, "function findWasmBinary(){return wasmBinary}function getBinarySync"...)

    return append(loader, suffix...), module, nil
}

// limitBlocks applies the equivalent of capping max_insns at 16 instead
// of 512 in qemu/accel/tcg/translate-all.c, tb_gen_code. The Wasm TCI
// backend traps translating long basic blocks of Virtual Pascal stores.
// Keep the same two-byte signed LEB encoding length for each i32.const.
// Only the x86 engine changes. Guest code and execution budgets stay intact.
func limitBlocks(module []byte) error {
    const clamp = "\x41\x01\x41\x80\x04\x20\x04\x41\xff\xff\x01\x71\x22\x04\x20\x04\x41\x80\x04\x4f\x1b\x41\x80\x04\x20\x04\x1b\x20\x08\x1b"

    if bytes.Count(module, []byte(clamp)) != 1 {
        return fmt.Errorf("unexpected TCG translation limit")
    }

    base := bytes.Index(module, []byte(clamp))

    for _, at := range []int{3, 17, 22} {
        module[base + at], module[base + at + 1] = 0x90, 0x00
    }

    return nil
}

// countBlocks selects UC_HOOK_BLOCK instead of UC_HOOK_CODE for Unicorn's
// built-in counter in uc_emu_start. The callback still stops the engine
// before the first block over budget. The private counter can charge each
// translated block by its instruction count or as a single whole block.
func countBlocks(module []byte) error {
    //the pinned module passes hook type 4, callback 1448 and the full address range
    const hook = "\x41\x04\x41\xa8\x0b\x41\x00\x42\x01\x42\x00\x41\x00\x10\x84\x03"

    if bytes.Count(module, []byte(hook)) != 1 {
        return fmt.Errorf("unexpected Unicorn execution counter")
    }

    offset := bytes.Index(module, []byte(hook))
    module[offset + 1] = 8

    return nil
}

// relativeCPUPaths shortens the pinned engine's nine diagnostic strings
// in place. Keep each original offset and zero the unused bytes. The caller
// discards the module if a path has an unexpected layout.
func relativeCPUPaths(module []byte) error {
    const (
        pathCount = 9 // Number of absolute source file names in the verified x86 build.
        home      = "\x00/home/"
    )

    for range pathCount {
        start := bytes.Index(module, []byte(home))

        if start < 0 {
            return fmt.Errorf("missing Unicorn source path")
        }

        path, _, terminated := bytes.Cut(module[start + 1:], []byte{0})
        _, relative, found := bytes.Cut(path, []byte("/unicorn.js/"))

        if !terminated || !found || !bytes.HasPrefix(relative, []byte("unicorn/qemu/")) {
            return fmt.Errorf("unexpected Unicorn source path")
        }

        size := copy(path, relative)

        clear(path[size:])

        //adjacent strings share the delimiter used in the next search
        module = module[start + 1 + len(path):]
    }

    if bytes.Contains(module, []byte(home)) {
        return fmt.Errorf("extra Unicorn source path")
    }

    return nil
}
