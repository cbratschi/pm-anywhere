package main

import (
    "syscall/js"
    "testing"

    pm "pmanywhere/runtime"
)

// TestSessionView checks the browser handoff for two distinct programs and
// a repeat launch. Executables have private arguments but share the document
// snapshot. The browser owns copies of the bytes after the Go action returns.
func TestSessionView(t *testing.T) {
    const (
        document = "C:\\IMAGES\\Two Words.bmp"
        command  = "\"" + document + "\""
        library  = "OUTPUT.DLL"
        metadata = "\x00\xff\x01" // Opaque status bytes, including a leading NUL.
    )

    first := &pm.SessionStart{
        ChildProgram: pm.ChildProgram{
            Name:      "C:\\VIEW.EXE",
            Image:     []byte("A"),
            Libraries: map[string][]byte{library: []byte("lib")},
        },
        Files:    map[string][]byte{document: []byte("picture")},
        Status:   map[string][]byte{document: []byte(metadata)},
        Document: document,
    }
    other := &pm.SessionStart{
        ChildProgram: pm.ChildProgram{Name: "C:\\SHOW.EXE", Image: []byte("B")},
    }
    repeat := *first
    repeat.Document = ""
    starts := []*pm.SessionStart{first, other, &repeat}

    payload := js.ValueOf(sessionView(starts))

    clear(first.Image)
    clear(other.Image)
    clear(first.Files[document])
    clear(first.Status[document])

    launches := payload.Get("launches")
    expected := []struct {
        name, image, arguments string
    }{
        {"VIEW.EXE", "A", command},
        {"SHOW.EXE", "B", ""},
        {"VIEW.EXE", "A", ""},
    }

    if launches.Length() != len(expected) {
        t.Fatalf("got %d launches", launches.Length())
    }

    for i, want := range expected {
        launch := launches.Index(i)

        if launch.Get("name").String() != want.name ||
            string(bytesFrom(launch.Get("image"))) != want.image ||
            launch.Get("arguments").String() != want.arguments {
            t.Errorf("lost image or arguments for launch %d", i)
        }
    }

    if !launches.Index(0).Get("image").Equal(launches.Index(len(starts) - 1).Get("image")) {
        t.Error("repeated launches duplicated their executable image")
    }

    inputs := payload.Get("input")
    files := []struct {
        name, data, status string
    }{
        {library, "lib", ""},
        {document, "picture", metadata},
    }

    if inputs.Length() != sessionStride * len(files) {
        t.Fatalf("unexpected input length %d", inputs.Length())
    }

    for i, want := range files {
        index := i * sessionStride

        if inputs.Index(index).String() != want.name ||
            string(bytesFrom(inputs.Index(index + 1))) != want.data ||
            string(bytesFrom(inputs.Index(index + sessionStatusOffset))) != want.status {
            t.Errorf("incomplete data or status for %s", want.name)
        }
    }
}
