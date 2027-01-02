package main

import (
    "errors"
    "strings"
    "syscall/js"

    "pmanywhere/internal/drivequota"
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
    for _, start := range starts {
        defer start.Close()
    }

    nextSessionID += len(starts)

    result := view(false)
    result["newSession"] = sessionView(starts)

    return result
}

// sessionView copies each original image once. Only program launches
// share the document and library inputs. A shell search has a separate
// snapshot of visible virtual names, even in a mixed launch sequence.
func sessionView(starts []*pm.SessionStart) map[string]any {
    inputs := make([]any, 0)
    launches := make([]any, len(starts))
    images := make(map[string]js.Value)

    var program *pm.SessionStart

    for i, session := range starts {
        if find := session.Find; find != nil {
            launches[i] = map[string]any{
                "find": map[string]any{
                    "folder":  find.Folder,
                    "folders": searchNames(find.Folders),
                    "files":   searchNames(find.Files),
                },
            }

            continue
        }

        if guest != nil && guest.DesktopDrive() != nil {
            launches[i] = desktopChild(session)

            continue
        }

        if program == nil {
            program = session
        }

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

    if program != nil {
        for _, group := range []map[string][]byte{program.Libraries, program.Files} {
            for name, data := range group {
                inputs = append(inputs, name, sessionBytes(data), sessionBytes(program.Status[name]))
            }
        }
    }

    return map[string]any{
        "input":    inputs,
        "launches": launches,
    }
}

// searchNames makes an ordinary structured-clone array of virtual paths.
func searchNames(names []string) []any {
    values := make([]any, len(names))

    for i, name := range names {
        values[i] = name
    }

    return values
}

// openObjectSearch checks the transfer bounds before allocating the list.
// The runtime validates the names, folder membership and initial selection.
func openObjectSearch(data js.Value) (*pm.Machine, error) {
    var scope pm.ObjectSearch

    folder := data.Get("folder")
    folders := data.Get("folders")
    files := data.Get("files")
    array := js.Global().Get("Array")

    if folder.Type() != js.TypeString || !array.Call("isArray", folders).Bool() ||
        !array.Call("isArray", files).Bool() || folders.Length() > drivequota.Directories ||
        files.Length() > drivequota.Files {
        return nil, errors.New("invalid Find Objects request")
    }

    scope.Folder = folder.String()

    for i := range folders.Length() {
        scope.Folders = append(scope.Folders, folders.Index(i).String())
    }

    for i := range files.Length() {
        scope.Files = append(scope.Files, files.Index(i).String())
    }

    return scope.Open()
}
