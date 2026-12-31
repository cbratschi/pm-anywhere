package main

import (
    "slices"
    "syscall/js"
    "testing"

    pm "pmanywhere/runtime"
)

// TestObjectSearchTransfer uses the desktop's Wasm entry points to check
// name-only transfers, folder selection, keyboard submission and rejection
// of a malformed request without replacing the active shell window.
func TestObjectSearchTransfer(t *testing.T) {
    const (
        folder      = "D:\\DOCS"
        document    = folder + "\\ÉTÉ.TXT"
        sample      = "C:\\BASE.TXT"
        mask        = "*.txt"
        enter       = 30 // VK_ENTER from PMWIN.H.
        noModifiers = 0  // No PM KC_* modifier flags.
    )

    previous := guest

    guest = nil

    t.Cleanup(func() {
        if guest != nil {
            guest.Close()
        }

        guest = previous
    })

    request := &pm.SessionStart{
        Find: &pm.ObjectSearch{
            Folder:  folder,
            Folders: []string{"C:\\", "D:\\", folder},
            Files:   []string{sample, document},
        },
    }
    payload := js.ValueOf(sessionView([]*pm.SessionStart{request}))
    launch := payload.Get("launches").Index(0)
    find := launch.Get("find")

    if payload.Get("input").Length() != 0 || !launch.Get("image").IsUndefined() {
        t.Fatal("shell search received program inputs")
    }

    load := []js.Value{js.ValueOf("loadFind"), js.ValueOf("Find Objects"), find, js.ValueOf("")}

    if failure, failed := action(js.Undefined(), load).(string); failed {
        t.Fatal(failure)
    }

    if guest == nil || guest.Drive.HasPath(sample) || guest.Drive.HasPath(document) {
        t.Fatal("failed to isolate the shell drive")
    }

    key := []js.Value{
        js.ValueOf("desktopEntryKey"),
        js.ValueOf(guest.Canvas().Fields[0].Handle),
        js.ValueOf(mask),
        js.ValueOf(enter),
        js.ValueOf(noModifiers),
    }

    if failure, failed := action(js.Undefined(), key).(string); failed {
        t.Fatal(failure)
    }

    if got := guest.Canvas().Fields[0].Choices; !slices.Equal(got, []string{document}) {
        t.Fatalf("wrong selected folder or results after Return: %q", got)
    }

    active := guest

    find.Set("files", js.ValueOf([]any{"D:\\..\\ROOT.TXT"}))

    if _, failed := action(js.Undefined(), load).(string); !failed || guest != active || guest.Stopped() {
        t.Fatal("invalid request replaced the running search")
    }

    //a Find request may precede a program in the same desktop action
    program := &pm.SessionStart{
        ChildProgram: pm.ChildProgram{Name: "C:\\VIEW.EXE", Image: []byte("program")},
        Files:        map[string][]byte{sample: []byte("private")},
    }
    mixed := js.ValueOf(sessionView([]*pm.SessionStart{request, program}))
    inputs := mixed.Get("input")
    launches := mixed.Get("launches")

    if inputs.Length() != sessionStride || inputs.Index(0).String() != sample ||
        !launches.Index(0).Get("image").IsUndefined() || !launches.Index(1).Get("find").IsUndefined() {
        t.Fatal("mixed session launch crossed the shell and program inputs")
    }
}
