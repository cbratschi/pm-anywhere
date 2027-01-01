package main

import (
    "os"
    "path/filepath"
    "slices"
    "testing"

    "pmanywhere/internal/desktop"
)

// TestLauncherTerminals verifies bundled and optional VIO launches from a checkout,
// including spaces in paths and the absence of implicit host tool grants.
func TestLauncherTerminals(t *testing.T) {
    root := filepath.Join(t.TempDir(), "OS2 tests")
    bin := filepath.Join(root, "release")
    executable := filepath.Join(bin, "pm")
    settings := filepath.Join(root, "examples", "text", "4OS2.INI")

    if err := os.MkdirAll(filepath.Dir(settings), os.ModePerm); err != nil {
        t.Fatal(err)
    }

    for _, file := range []string{filepath.Join(root, "go.mod"), settings} {
        if err := os.WriteFile(file, nil, catalogFixtureMode); err != nil {
            t.Fatal(err)
        }
    }

    terminals := launcherTerminals(executable)
    options := desktop.Options{Language: "de", Theme: "warp4"}

    for _, app := range terminals {
        if !app.transient || app.demo {
            t.Fatal("expected a temporary program", app)
        }
    }

    prompt, shell := terminals[0], terminals[1]
    expected := []string{"-cmd"}

    if prompt.archive != filepath.Join(root, "examples", "pascal", "PMCMD.PAS") {
        t.Fatal("missing packaged PM Cmd source", prompt.archive)
    }

    if args := prompt.arguments(root, options); prompt.name != "PM Cmd" ||
        prompt.category != "Development" || !slices.Equal(args, expected) {
        t.Fatal("command prompt", prompt.name, prompt.category, args)
    }

    expected = []string{
        "-lang", "de", "-theme", "warp4", "-member", "4OS2.EXE", "-zip-folder",
        "-vio", "-args", "@4OS2.INI", filepath.Join(bin, "guest", "4os2", "4os2.zip"), settings,
    }

    if args := shell.arguments(root, options); shell.category != "System" || !slices.Equal(args, expected) {
        t.Fatal("original shell", args)
    }

    bare := launcherTerminals(filepath.Join(t.TempDir(), "pm"))[1]

    if bare.guestArgs != "" || len(bare.imports) != 0 || !bare.terminal {
        t.Fatal("missing settings must not prevent a VIO start", bare)
    }
}

// TestCatalogVIO enables a text window without interpreter privileges.
func TestCatalogVIO(t *testing.T) {
    path := filepath.Join(t.TempDir(), "local.json")
    rows := []byte(`[{"Key":"text","Name":"Example","Program":"TEXT.EXE","VIO":true}]`)

    if err := os.WriteFile(path, rows, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    apps, err := loadLauncherCatalog(path)

    if err != nil || len(apps) != 1 {
        t.Fatal(apps, err)
    }

    args := apps[0].arguments(t.TempDir(), desktop.Options{})

    if !slices.Contains(args, "-vio") || slices.Contains(args, "-prompt") {
        t.Fatal(args)
    }
}
