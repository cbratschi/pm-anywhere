package main

import (
    "os"
    "syscall/js"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestSessionFolderLoad sends a nested executable through the browser's
// real session handoff. The fixture needs a bootstrapped WebAssembly CPU.
func TestSessionFolderLoad(t *testing.T) {
    if !js.Global().Get("pmCPU").Truthy() {
        t.Skip("requires a WebAssembly CPU")
    }

    const (
        archive  = "../../apps/edp101b2.zip"
        folder   = "C:\\TOOLS\\"
        document = "INPUT.TXT"
        contents = "private document"
    )

    name, image, err := program.Read(archive, "editor.exe")

    if os.IsNotExist(err) {
        t.Skip("missing local fixture " + archive)
    }

    if err != nil {
        t.Fatal(err)
    }

    previous := guest

    guest = nil

    t.Cleanup(func() {
        if guest != nil {
            guest.Close()
        }

        guest = previous
    })

    start := &pm.SessionStart{
        ChildProgram: pm.ChildProgram{Name: folder + name, Image: image},
        Files:        map[string][]byte{folder + document: []byte(contents)},
    }
    payload := js.ValueOf(sessionView([]*pm.SessionStart{start}))
    launch := payload.Get("launches").Index(0)
    input := payload.Get("input")
    args := []js.Value{
        js.ValueOf("loadSession"),
        launch.Get("name"),
        launch.Get("image"),
        launch.Get("arguments"),
    }

    for i := 0; i < input.Length(); i++ {
        args = append(args, input.Index(i))
    }

    result := action(js.Undefined(), args)

    if failure, ok := result.(string); ok {
        t.Fatal(failure)
    }

    if guest == nil || guest.Name != start.Name {
        t.Fatal("child opened outside the selected folder")
    }

    text, err := guest.Drive.CopyFile(document)

    if err != nil || string(text) != contents {
        t.Errorf("relative document read returned %q (%v)", text, err)
    }

    //a failed folder selection must not leave the old guest closed and referenced
    original := guest
    result = action(js.Undefined(), []js.Value{
        js.ValueOf("load"),
        js.ValueOf(name),
        sessionBytes(image),
        js.ValueOf(map[string]any{"zipFolder": true}),
    })

    if _, failed := result.(string); !failed || guest != original || guest.Stopped() {
        t.Errorf("invalid folder selection discarded the current process: %v", result)
    }
}
