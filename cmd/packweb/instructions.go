package main

import (
    "bytes"
    "encoding/binary"
    "fmt"
)

// counterEdit describes one exact Wasm pattern in Unicorn.js 2.1.4.
// Each pattern must occur once in the hash-verified x86 engine.
type counterEdit struct {
    field  string
    before string
    after  string
}

// wasmSize encodes a Wasm section size, vector length or function body size.
func wasmSize(n int) string {
    return string(binary.AppendUvarint(nil, uint64(n)))
}

// counterEdits adds instruction accounting to the existing block hook. All
// signatures describe the pinned Wasm32 build. Function indices, guest
// memory, table entries and the block limit stay unchanged.
func counterEdits() []counterEdit {
    const (
        globalBytes   = 13 // Original global section payload in bytes.
        globals       = 2  // Emscripten's mutable stack and exception globals.
        globalSection = "\x06"
        stackGlobal   = "\x7f\x01\x41\x80\xde\x0a\x0b"
        mutableZero   = "\x7f\x01\x41\x00\x0b" // Mutable i32 initialized to zero.

        exportBytes   = 207 // Original export section payload in bytes.
        exports       = 37  // Includes memory Q and the function table.
        exportSection = "\x07"
        firstExport   = "\x01Q\x02\x00"
        modeName      = "pmInstructions"
        modeExport    = "\x03\x02" // Global index 2, appended after both existing globals.

        codeBytes        = 630467 // Original code section payload in bytes.
        codeSection      = "\x0a"
        functions        = "\x9e\x0e" // Original function body count in unsigned LEB128.
        translatorBytes  = 27246      // Body containing translator_loop and the final block hook.
        translatorLocals = "\x02\x26\x7f\x04\x7e\x23\x00\x41\x10"
        callbackBytes    = 80                                     // Original hook_count_cb body.
        loadCounter      = "\x00\x20\x00\x20\x00\x28\x02\x94\x06" // uc->emu_counter.
        storeCounter     = "\x6a\x22\x02\x36\x02\x94\x06\x02\x40" // Add, store, then test the limit.

        //the translator stores byte length at +20 and decoded instruction count at +22
        storeFields  = "\x22\x2b\x3d\x01\x14\x20\x07\x20\x05\x28\x02\x1c\x3b\x01\x16"
        loadBlock    = "\x20\x05\x28\x02\x00" // db->tb, stable until this translation is published.
        byteLength   = loadBlock + "\x2f\x01\x14"
        instructions = loadBlock + "\x2f\x01\x16"
        hookSize     = "\x36\x02\x10\x0b\x20\x08\x41\x10" // Store the block hook's size argument.

        //Unicorn skips callbacks of size zero
        //charge a full block unless unsigned (icount - 1) < 16
        maximum = "\x41\x10" // Same 16-instruction cap enforced by limitBlocks.
        one     = "\x41\x01" // i32.const 1, the original cost of a block.
        guard   = maximum + instructions + one + "\x6b" + maximum + "\x49\x1b"

        //select the size argument (local 2) only when the private mode is set
        //DIVE and old loaders continue to count blocks
        cost           = "\x20\x02" + one + "\x23\x02\x1b"
        callbackGrowth = len(cost) - len(one)
    )

    globalTable := stackGlobal + mutableZero
    mode := wasmSize(len(modeName)) + modeName + modeExport

    return []counterEdit{{
        field:  "global section",
        before: globalSection + wasmSize(globalBytes) + wasmSize(globals) + globalTable,
        after: globalSection + wasmSize(globalBytes + len(mutableZero)) + wasmSize(globals + 1) +
            globalTable + mutableZero,
    }, {
        field:  "export section",
        before: exportSection + wasmSize(exportBytes) + wasmSize(exports) + firstExport,
        after: exportSection + wasmSize(exportBytes + len(mode)) + wasmSize(exports + 1) +
            mode + firstExport,
    }, {
        field:  "code section",
        before: codeSection + wasmSize(codeBytes) + functions,
        after:  codeSection + wasmSize(codeBytes + len(guard) + callbackGrowth) + functions,
    }, {
        field:  "translator body",
        before: wasmSize(translatorBytes) + translatorLocals,
        after:  wasmSize(translatorBytes + len(guard)) + translatorLocals,
    }, {
        field:  "translation block layout",
        before: storeFields,
        after:  storeFields,
    }, {
        field:  "block hook argument",
        before: byteLength + hookSize,
        after:  instructions + guard + hookSize,
    }, {
        field:  "execution counter",
        before: wasmSize(callbackBytes) + loadCounter + one + storeCounter,
        after:  wasmSize(callbackBytes + callbackGrowth) + loadCounter + cost + storeCounter,
    }}
}

// instructionCounter returns the rebuilt module or an error for a missing
// or ambiguous signature. The input remains intact on every path.
func instructionCounter(module []byte) ([]byte, error) {
    const unique = 1 // One definition in the verified x86 engine.

    for _, edit := range counterEdits() {
        pattern := []byte(edit.before)

        if bytes.Count(module, pattern) != unique {
            return nil, fmt.Errorf("unexpected Unicorn %s", edit.field)
        }

        if edit.before != edit.after {
            module = bytes.Replace(module, pattern, []byte(edit.after), unique)
        }
    }

    return module, nil
}
