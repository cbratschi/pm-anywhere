package main

import (
    "slices"
    "strings"
    "testing"
)

// TestBitmapArguments verifies that an explicit viewer launch treats a
// selected bitmap as a document and still accepts an empty gallery launch.
func TestBitmapArguments(t *testing.T) {
    for _, files := range [][]string{nil, {"my bitmap.bmp"}} {
        o := options{bitmap: true}

        o.selectProgram(files)

        if o.path != "" || !slices.Equal(o.imports, files) {
            t.Fatal("viewer treated a document as its executable", o.path, o.imports)
        }
    }
}

// TestHostModes keeps console and compiler options out of the guest command
// line without treating arbitrary positional arguments as host switches.
func TestHostModes(t *testing.T) {
    args := []string{"PMAnywhere.exe", "-console", "-vpc", "-o", "hello.exe", "hello.pas"}
    args, console := consumeMode(args, "-console")
    args, compiler := consumeMode(args, "-vpc")
    want := []string{"PMAnywhere.exe", "-o", "hello.exe", "hello.pas"}

    if !console || !compiler || !slices.Equal(args, want) {
        t.Fatal("compiler command", args)
    }

    guest := []string{"PMAnywhere.exe", "-args", "-vpc", "program.exe"}

    if kept, selected := consumeMode(guest, "-vpc"); selected || !slices.Equal(kept, guest) {
        t.Fatal("consumed a guest argument", kept)
    }
}

// TestExampleArguments checks that an explicit example retains both sample
// images or a user path, while ordinary launches consume the program name.
func TestExampleArguments(t *testing.T) {
    samples := []string{"SPIRAL.BMP", "JULIA.BMP"}

    for _, tc := range []struct {
        example string
        args    []string
        path    string
        imports []string
    }{
        {"pmview", samples, "pmview", samples},
        {"pmview", []string{"my picture.bmp"}, "pmview", []string{"my picture.bmp"}},
        {"sysbench", nil, "sysbench", nil},
        {"", []string{"pmview", "image.bmp"}, "pmview", []string{"image.bmp"}},
        {"", nil, "", nil},
    } {
        o := options{example: tc.example}

        o.selectProgram(tc.args)

        if o.path != tc.path || !slices.Equal(o.imports, tc.imports) {
            t.Errorf("unexpected program %q and imports %v for %+v", o.path, o.imports, tc)
        }
    }
}

// TestInvalidExamples rejects unlisted keys and executable overrides before
// a network request or guest startup.
func TestInvalidExamples(t *testing.T) {
    for _, o := range []options{{
        example: "other",
    }, {
        example: "sysbench",
        member:  "OTHER.EXE",
    }} {
        if _, err := o.readArchive(nil); err == nil {
            t.Fatalf("accepted example %q with member %q", o.example, o.member)
        }
    }
}

// TestFolderSelection requires an explicit ZIP before opening a file,
// considering the default gallery or requesting a download.
func TestFolderSelection(t *testing.T) {
    for _, o := range []options{{
        zipFolder: true,
    }, {
        zipFolder: true,
        path:      "SAMPLE.EXE",
    }, {
        zipFolder: true,
        path:      "BOOK.HLP",
    }, {
        zipFolder:   true,
        fileBrowser: true,
    }, {
        zipFolder: true,
        example:   "unknown",
    }} {
        o.Language = "en"
        o.Theme = "warp4"
        o.headless = true

        code, err := start(o)

        if code != launchFailure || err == nil || !strings.Contains(err.Error(), "-zip-folder") {
            t.Errorf("accepted unrelated input %+v or opened it before validation: %d %v", o, code, err)
        }
    }
}
