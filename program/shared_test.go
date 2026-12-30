package program

import (
    "errors"
    "os"
    "path/filepath"
    "reflect"
    "strings"
    "testing"
)

// testImports encodes a synthetic import table as a list of DLL names.
// Reading a DLL marked invalid detects even a transient load of a decoy.
func testImports(data []byte) ([]string, error) {
    if string(data) == "invalid" {
        return nil, errors.New("bad module")
    }

    return strings.Fields(string(data)), nil
}

// TestSharedLibraries exercises recursive imports, a cycle, local precedence
// and a missing import. The LX linker diagnoses unresolved imports later.
func TestSharedLibraries(t *testing.T) {
    const privateFile = 0600 // Only the current user may read or write the fixture.

    dir := t.TempDir()
    fixtures := map[string]string{
        "EmX.dLl":      "helper.dll",
        "HELPER.DLL":   "EMX.DLL",
        "APP.DLL":      "invalid",
        "DOSCALLS.DLL": "invalid",
        "IGNORED.DLL":  "invalid",
    }

    for name, value := range fixtures {
        if err := os.WriteFile(filepath.Join(dir, name), []byte(value), privateFile); err != nil {
            t.Fatal(err)
        }
    }

    local := Libraries{"app.dll": []byte("EmX.Dll")}
    start := []byte("app.dll DOSCALLS.DLL MISSING.DLL")

    got, err := SharedLibraries(dir, start, local, testImports)

    if err != nil {
        t.Fatal(err)
    }

    want := Libraries{
        "APP.DLL":    []byte("EmX.Dll"),
        "EMX.DLL":    []byte("helper.dll"),
        "HELPER.DLL": []byte("EMX.DLL"),
    }

    if !reflect.DeepEqual(got, want) || len(local) != 1 {
        t.Fatalf("shared resolution changed the executable's DLL set incorrectly: %q, local %q", got, local)
    }

    if _, err := SharedLibraries(dir, []byte("IGNORED.DLL"), nil, testImports); err == nil {
        t.Fatal("ignored an error scanning an imported module")
    }
}

// TestSharedPaths rejects redirected modules without following guest paths
// or exposing an unrelated file, even when that file has a DLL extension.
func TestSharedPaths(t *testing.T) {
    const (
        privateDir  = 0700 // Owner access for test directories only.
        privateFile = 0600 // The target must stay outside the guest.
    )

    base := t.TempDir()
    dir := filepath.Join(base, "lib")
    target := filepath.Join(base, "SECRET.DLL")

    if err := os.Mkdir(dir, privateDir); err != nil {
        t.Fatal(err)
    }

    if err := os.WriteFile(target, []byte("invalid"), privateFile); err != nil {
        t.Fatal(err)
    }

    if err := os.Mkdir(filepath.Join(dir, "FOLDER.DLL"), privateDir); err != nil {
        t.Fatal(err)
    }

    got, err := SharedLibraries(dir, []byte("../SECRET.DLL ..\\SECRET.DLL C:SECRET.DLL"), nil, testImports)

    if err != nil || len(got) != 0 {
        t.Fatal("searched outside the selected directory", got, err)
    }

    if _, err := SharedLibraries(dir, []byte("FOLDER.DLL"), nil, testImports); err == nil {
        t.Fatal("accepted a directory as a module")
    }

    if err := os.Symlink(target, filepath.Join(dir, "ALIAS.DLL")); err != nil {
        t.Skip("cannot create a test symlink", err)
    }

    if _, err := SharedLibraries(dir, []byte("ALIAS.DLL"), nil, testImports); err == nil ||
        !strings.Contains(err.Error(), "regular file") {
        t.Fatal("followed a redirected module", err)
    }
}
