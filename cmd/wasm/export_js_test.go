package main

import (
    "archive/zip"
    "bytes"
    "io"
    "strings"
    "syscall/js"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestExportSelection checks direct downloads, relative ZIP paths and
// distinct copies of a file with the same name in two guest directories.
func TestExportSelection(t *testing.T) {
    const (
        unicode   = "C:\\文書\\東京.TXT"
        original  = "C:\\NOTES.TXT"
        backup    = "C:\\BACKUP\\NOTES.TXT"
        script    = "C:\\START.CMD"
        emptyFile = "C:\\EMPTY.BIN"
        drawing   = "C:\\TREE.MET"
        text      = "Gr\x81ezi\r\n" // CP850 text must survive a browser round trip.
        binary    = "\x00\xff\x00"  // Neither a text conversion nor a terminating NUL is valid.
    )

    m := &pm.Machine{Drive: pm.NewDrive()}
    inputs := map[string]string{
        unicode:   binary,
        original:  text,
        backup:    binary,
        script:    "echo test",
        emptyFile: "",
        drawing:   binary,
    }

    for name, data := range inputs {
        if _, err := m.Drive.Put(name, []byte(data)); err != nil {
            t.Fatal(err)
        }
    }

    name, data, err := exportSelection(m, js.ValueOf([]any{original}), false)

    if err != nil || name != "NOTES.TXT" || string(data) != text {
        t.Fatalf("document %q, contents %q, error %v", name, data, err)
    }

    name, data, err = exportSelection(m, js.ValueOf([]any{drawing}), false)

    if err != nil || name != "TREE.MET" || string(data) != binary {
        t.Fatalf("metafile %q, contents %q, error %v", name, data, err)
    }

    name, data, err = exportSelection(m, js.ValueOf([]any{script}), false)

    if err != nil || name != "START.CMD.bin" || string(data) != inputs[script] {
        t.Fatalf("script %q, contents %q, error %v", name, data, err)
    }

    name, data, err = exportSelection(m, js.ValueOf([]any{unicode}), false)

    if err != nil || name != "東京.TXT" || string(data) != binary {
        t.Fatalf("Unicode document %q, contents %q, error %v", name, data, err)
    }

    name, data, err = exportSelection(m, js.ValueOf([]any{backup, emptyFile, original, unicode}), false)

    if err != nil || name != "PMAnywhere.zip" {
        t.Fatalf("archive %q, error %v", name, err)
    }

    archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

    if err != nil {
        t.Fatal(err)
    }

    expected := map[string]string{
        "文書/東京.TXT":        binary,
        "BACKUP/NOTES.TXT": binary,
        "EMPTY.BIN":        "",
        "NOTES.TXT":        text,
    }

    if len(archive.File) != len(expected) {
        t.Fatalf("ZIP contains %d files, want %d", len(archive.File), len(expected))
    }

    for _, file := range archive.File {
        stream, err := file.Open()

        if err != nil {
            t.Fatal(err)
        }

        saved, readErr := io.ReadAll(stream)
        closeErr := stream.Close()
        want, selected := expected[file.Name]

        if !selected || readErr != nil || closeErr != nil || string(saved) != want {
            t.Fatalf("entry %q, contents %q, errors %v, %v", file.Name, saved, readErr, closeErr)
        }

        delete(expected, file.Name)
    }
}

// TestInvalidExport rejects unlisted paths, repeated names, stale selections
// and mounted drives. No data may escape from a partially valid request.
func TestInvalidExport(t *testing.T) {
    const (
        program = "C:\\APP.EXE"
        valid   = "C:\\NOTES.TXT"
        other   = "C:\\OTHER.TXT"
        hidden  = "C:\\FILE\u202eTXT.BIN" // Right-to-left override hides the real extension.
    )

    m := &pm.Machine{Drive: pm.NewDrive(), Name: program}

    //the volume and download filter must independently reject this control
    if _, err := m.Drive.Put(hidden, []byte(hidden)); err == nil {
        t.Fatal("imported a right-to-left override in a guest filename")
    }

    if strings.IndexFunc(hidden, unsafeExportCharacter) < 0 {
        t.Fatal("export filter accepted a hidden extension")
    }

    for _, path := range []string{program, valid, other} {
        if _, err := m.Drive.Put(path, []byte(path)); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Drive.Mount("D", map[string][]byte{"README.TXT": []byte("mounted")}); err != nil {
        t.Fatal(err)
    }

    cases := [][]any{
        {},
        {valid, valid},
        {valid, "C:\\REMOVED.TXT"},
        {valid, "C:\\SUB\\..\\NOTES.TXT"},
        {valid, "D:\\README.TXT"},
        {program},
        {hidden},
    }

    for _, paths := range cases {
        name, data, err := exportSelection(m, js.ValueOf(paths), false)

        if err == nil || name != "" || data != nil {
            t.Fatalf("exported %v as %q, error %v", paths, name, err)
        }
    }
}

// TestExportZIPAttributes checks the optional single-file archive and
// automatic multi-file ZIP through the browser's virtual file selection.
func TestExportZIPAttributes(t *testing.T) {
    const (
        singleFile = 1 // ZIP output is optional only for this selection size.
        name       = "C:\\DOCS\\INFO.BIN"
        other      = "C:\\OTHER.TXT"
        relative   = "DOCS/INFO.BIN"
        text       = "OS/2"
        list       = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff" // One binary attribute called A.
    )

    m := &pm.Machine{Drive: pm.NewDrive()}

    for _, path := range []string{name, other} {
        if _, err := m.Drive.Put(path, []byte(text)); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Drive.ApplyArchiveAttributes(map[string][]byte{relative: []byte(list)}); err != nil {
        t.Fatal(err)
    }

    for _, selection := range [][]any{{name}, {other, name}} {
        asZIP := len(selection) == singleFile
        archive, data, err := exportSelection(m, js.ValueOf(selection), asZIP)

        if err != nil || archive != "PMAnywhere.zip" {
            t.Fatalf("archive %q: %v", archive, err)
        }

        target := pm.NewDrive()
        root, err := program.ImportZIP(target, archive, data)

        if err != nil {
            t.Fatal(err)
        }

        document := root + "\\DOCS\\INFO.BIN"
        saved, err := target.CopyFile(document)

        if err != nil || string(saved) != text || string(target.ExtendedAttributes(document)) != list {
            t.Fatalf("missing exported file or EA: %v", err)
        }
    }
}
