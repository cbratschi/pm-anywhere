package main

import (
    "strings"
    "syscall/js"

    pm "pmanywhere/runtime"
)

// nextSessionID assigns independent desktop sessions identifiers outside
// the range of the guest's ordinary child tools.
var nextSessionID = 16

// sessionBytes copies one application file out of the guest's Wasm heap.
func sessionBytes(data []byte) js.Value {
    out := js.Global().Get("Uint8Array").New(len(data))

    js.CopyBytesToJS(out, data)

    return out
}

// sessionView makes a separate desktop launch from the authorized program
// image and its private inputs. Only original DLLs can supply linked code.
func sessionView(start *pm.SessionStart) map[string]any {
    inputs := make([]any, 0, 2 * (len(start.Libraries) + len(start.Files)))

    for _, group := range []map[string][]byte{start.Libraries, start.Files} {
        for name, data := range group {
            inputs = append(inputs, name, sessionBytes(data))
        }
    }

    return map[string]any{
        "name":  strings.TrimPrefix(start.Name, "C:\\"),
        "image": sessionBytes(start.Image),
        "input": inputs,
    }
}
