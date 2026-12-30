package main

import (
    "strings"
    "syscall/js"

    pm "pmanywhere/runtime"
)

// nextSessionID assigns independent desktop sessions identifiers outside
// the range of the guest's ordinary child tools.
var nextSessionID = 16

// desktopSessionSlots excludes the calling process from each reservation.
const desktopSessionSlots = pm.MaxSessions - 1

// loadInputStart follows the action, executable name, bytes and member.
// Ordinary inputs are name/data pairs. Independent sessions append a
// separate OS/2 status record to every pair, empty for program libraries.
const (
    loadInputStart      = 4
    loadPair            = 2
    sessionStatusOffset = loadPair
    sessionStride       = loadPair + 1
    galleryFirst        = loadInputStart + 1 // Contents of the first image in the gallery example.
    gallerySecond       = galleryFirst + loadPair
    galleryArgs         = gallerySecond + 1
)

// launchOption reads a string from an explicit host launch request.
// A missing property leaves the normal file-picker behavior unchanged.
func launchOption(options js.Value, name string) string {
    if value := options.Get(name); value.Type() == js.TypeString {
        return value.String()
    }

    return ""
}

// sessionBytes copies one application file out of the guest's Wasm heap.
func sessionBytes(data []byte) js.Value {
    out := js.Global().Get("Uint8Array").New(len(data))

    js.CopyBytesToJS(out, data)

    return out
}

// sessionResult consumes the successful reservations in one desktop action
// and includes the ordered guest launches with the parent's current frame.
func sessionResult(starts []*pm.SessionStart) map[string]any {
    nextSessionID += len(starts)

    result := view(false)
    result["newSession"] = sessionView(starts)

    return result
}

// sessionView copies each original image once. Documents and libraries
// share one snapshot, even when the command started different programs.
func sessionView(starts []*pm.SessionStart) map[string]any {
    start := starts[0]
    inputs := make([]any, 0, sessionStride * (len(start.Libraries) + len(start.Files)))
    launches := make([]any, len(starts))
    images := make(map[string]js.Value)

    for i, session := range starts {
        image, present := images[session.Name]

        if !present {
            image = sessionBytes(session.Image)
            images[session.Name] = image
        }

        launches[i] = map[string]any{
            "name":      strings.TrimPrefix(session.Name, "C:\\"),
            "image":     image,
            "arguments": session.Arguments(),
        }
    }

    for _, group := range []map[string][]byte{start.Libraries, start.Files} {
        for name, data := range group {
            inputs = append(inputs, name, sessionBytes(data), sessionBytes(start.Status[name]))
        }
    }

    return map[string]any{
        "input":    inputs,
        "launches": launches,
    }
}
