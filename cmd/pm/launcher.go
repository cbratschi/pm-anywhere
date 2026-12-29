package main

import (
    "crypto/sha256"
    "encoding/json"
    "fmt"
    "io"
    "os"
    "os/exec"
    "path/filepath"
    "strings"

    "pmanywhere/internal/desktop"
    "pmanywhere/program"
)

// launcherApp maps a visible host selection to explicit launcher arguments.
// Diagnostic-only applications keep their original transient state.
type launcherApp struct {
    key, name, detail, archive, member, example string
    fileBrowser, transient                      bool
    imports                                     []string
    importDir, guestArgs                        string
}

// launcherApps lists the bundled original applications and verified on-demand
// examples. Other original programs may be opened through the file chooser.
var launcherApps = []launcherApp{
    {key: "files", name: "File Browser", detail: "Browse and manage virtual drives", archive: "fbrowser.zip", fileBrowser: true},
    {key: "fbthumb", name: "File Browser Thumbnails", detail: "Browse the sample photographs", archive: "fbrowser.zip", member: "FBTHUMB.EXE", imports: []string{"JULIA.BMP", "SPIRAL.BMP"}, importDir: "PHOTOS", guestArgs: "C:\\PHOTOS"},
    {key: "fbcenter", name: "File Browser Center", detail: "Desktop and application controls", archive: "fbrowser.zip", member: "FBCENTER.EXE"},
    {key: "editor", name: "Editor+", detail: "Text editor", archive: "edp101b2.zip"},
    {key: "mdiedit", name: "MDI Editor", detail: "Multiple document editor", archive: "mdiedit.zip"},
    {key: "bitmap", name: "Bitmap Viewer", detail: "Display bitmap images", archive: "bitmap.zip"},
    {key: "pmview", name: "PMView Pro", detail: "Image viewer and editor (verified trial)", example: "pmview"},
    {key: "mixomat", name: "Mixomat", detail: "Virtual sound mixer", archive: "mixom200.zip", member: "MIXOMAT.EXE"},
    {key: "doom", name: "DOOM", detail: "Original OS/2 shareware demo", example: "doom"},
    {key: "sysbench", name: "SysBench", detail: "Transient system benchmark", example: "sysbench", transient: true},
}

// localLauncherApp describes an optional user-selected local catalogue.
// All entries refer to guest program files, never host executable commands.
type localLauncherApp struct {
    Key, Name, Detail, Program, Member, ImportDir, Arguments string
    Imports                                                  []string
    Transient                                                bool
}

// loadLauncherCatalog validates a bounded JSON list and resolves paths
// relative to the catalogue. Only an explicit selection launches a row.
func loadLauncherCatalog(filename string) ([]launcherApp, error) {
    const maxCatalogBytes = 1 << 20
    const maxCatalogApps = 256

    if filename == "" {
        return nil, nil
    }

    f, err := os.Open(filename)

    if err != nil {
        return nil, err
    }

    defer f.Close()

    raw, err := io.ReadAll(io.LimitReader(f, maxCatalogBytes + 1))

    if err != nil {
        return nil, err
    }

    if len(raw) > maxCatalogBytes {
        return nil, fmt.Errorf("launcher catalogue exceeds size limit")
    }

    var entries []localLauncherApp

    if err = json.Unmarshal(raw, &entries); err != nil {
        return nil, err
    }

    if len(entries) > maxCatalogApps {
        return nil, fmt.Errorf("too many launcher entries")
    }

    base, err := filepath.Abs(filepath.Dir(filename))

    if err != nil {
        return nil, err
    }

    resolve := func(name string) string {
        if filepath.IsAbs(name) {
            return name
        }

        return filepath.Join(base, name)
    }

    var apps []launcherApp

    for _, row := range entries {
        if row.Key == "" || len(row.Key) > 64 || strings.ContainsAny(row.Key, "./\\:") || row.Name == "" || row.Program == "" {
            return nil, fmt.Errorf("invalid local launcher entry")
        }

        for _, ch := range row.Key {
            if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
                return nil, fmt.Errorf("invalid launcher key %q", row.Key)
            }
        }

        archive := resolve(row.Program)

        if !strings.EqualFold(filepath.Ext(archive), ".exe") && !strings.EqualFold(filepath.Ext(archive), ".zip") && !program.IsHelpFile(archive) {
            return nil, fmt.Errorf("invalid local guest program %q", row.Program)
        }

        app := launcherApp{key: "local-" + row.Key, name: row.Name, detail: row.Detail, archive: archive, member: row.Member, transient: row.Transient || program.IsHelpFile(archive), importDir: row.ImportDir, guestArgs: row.Arguments}

        for _, name := range row.Imports {
            app.imports = append(app.imports, resolve(name))
        }

        apps = append(apps, app)
    }

    return apps, nil
}

// runLauncher presents a native catalogue and starts the selected program
// with its own durable profile. Only host UI selections can start a process;
// guest DosStartSession cannot invoke this route.
func runLauncher(opts desktop.Options, base, catalogFile string) error {
    executable, err := os.Executable()

    if err != nil {
        return err
    }

    if base == "" {
        config, err := os.UserConfigDir()

        if err != nil {
            return err
        }

        base = filepath.Join(config, "PM Anywhere", "workspaces")
    }

    apps := filepath.Join(program.DataRoot(executable), "apps")
    available := make(map[string]launcherApp)

    var choices []desktop.ApplicationChoice

    local, err := loadLauncherCatalog(catalogFile)

    if err != nil {
        return err
    }

    catalog := append(append([]launcherApp(nil), launcherApps...), local...)

    for _, app := range catalog {
        if app.archive != "" {
            if !filepath.IsAbs(app.archive) {
                app.archive = filepath.Join(apps, app.archive)
            }

            if info, err := os.Stat(app.archive); err != nil || !info.Mode().IsRegular() {
                continue
            }
        }

        if _, duplicate := available[app.key]; duplicate {
            return fmt.Errorf("duplicate launcher key %q", app.key)
        }

        for i, name := range app.imports {
            if !filepath.IsAbs(name) {
                app.imports[i] = filepath.Join(apps, name)
            }
        }

        available[app.key] = app
        choices = append(choices, desktop.ApplicationChoice{Key: app.key, Name: app.name, Detail: app.detail})
    }

    for {
        key, file, err := desktop.SelectApplication(choices)

        if err != nil {
            return err
        }

        if key == "" && file == "" {
            return nil
        }

        args := []string{"-lang", opts.Language, "-theme", opts.Theme}

        var programArgs []string

        profileKey := key
        transient := false

        var attachments []string

        if file != "" {
            file, err = filepath.Abs(file)

            if err != nil {
                return err
            }

            profileKey = fmt.Sprintf("program-%x", sha256.Sum256([]byte(file)))
            transient = program.IsHelpFile(file)
            programArgs = []string{file}
        } else {
            app, ok := available[key]

            if !ok {
                return fmt.Errorf("application unavailable")
            }

            transient = app.transient

            if app.fileBrowser {
                args = append(args, "-file-browser")
            } else if app.example != "" {
                args = append(args, "-example", app.example)
            } else {
                if app.member != "" {
                    args = append(args, "-member", app.member)
                }

                programArgs = []string{app.archive}
            }

            attachments = app.imports

            if app.importDir != "" {
                args = append(args, "-import-dir", app.importDir)
            }

            if app.guestArgs != "" {
                args = append(args, "-args", app.guestArgs)
            }
        }

        if !transient {
            args = append(args, "-workspace", filepath.Join(base, profileKey))
        }

        args = append(args, programArgs...)
        firstLaunch := true

        if !transient {
            if _, err := os.Stat(filepath.Join(base, profileKey, "workspace.json")); err == nil {
                firstLaunch = false
            }
        }

        for _, name := range attachments {
            if firstLaunch || strings.EqualFold(filepath.Ext(name), ".dll") {
                args = append(args, name)
            }
        }

        child := exec.Command(executable, args...)
        child.Stdout, child.Stderr = os.Stdout, os.Stderr
        child.Env = append(os.Environ(), "PMANYWHERE_LAUNCHER_CHILD=1")

        // Spawn only the already-running trusted native launcher. Do not
        // interpret file names, guest arguments or shell metacharacters.
        if err = child.Start(); err != nil {
            desktop.Alert(err.Error())

            continue
        }

        go func() {
            if err := child.Wait(); err != nil {
                fmt.Fprintln(os.Stderr, "Application:", strings.TrimSpace(err.Error()))
            }
        }()
    }
}
