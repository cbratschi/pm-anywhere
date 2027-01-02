package main

import (
    "encoding/json"
    "fmt"
    "io"
    "os"
    "os/exec"
    "path/filepath"
    "slices"
    "strings"
    "sync/atomic"
    "unicode"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
)

// launcherApp maps a visible host selection to explicit launcher arguments.
// Diagnostic-only applications keep their original transient state.
type launcherApp struct {
    key, name, detail, archive, member, example string
    category, tags                              string // Optional search labels supplied by a local catalog.
    fileBrowser, transient, demo, zipFolder     bool
    terminal                                    bool             // Open an OS/2 VIO window for a text application.
    workspaceCommand                            bool             // Run PM Cmd on a private or shared volume.
    prompt                                      bool             // Build the bundled command prompt on a transient C: drive.
    starterFiles                                bool             // Supply the packaged documents and the selected ZIP's files.
    clientSize                                  string           // Optional initial client area in logical PM pels.
    forwarding                                  *launchPipe      // Optional pipe owned by the Workplace that started a live desktop.
    installed                                   *systemSelection // Revalidated on the shared guest drive.
    imports                                     []string
    importDir, guestArgs                        string
}

// launcherApps lists the bundled original applications and verified on-demand
// examples. Other original programs may be opened through the file chooser.
var launcherApps = []launcherApp{
    {key: "files", name: "File Browser", detail: "Browse and manage virtual drives", archive: "fbrowser.zip", member: "FBROWSER.EXE", fileBrowser: true},
    {key: "fbthumb", name: "File Browser Thumbnails", detail: "Browse the sample photographs", archive: "fbrowser.zip", member: "FBTHUMB.EXE", imports: []string{"JULIA.BMP", "SPIRAL.BMP"}, importDir: "PHOTOS", guestArgs: "C:\\PHOTOS"},
    {key: "fbcenter", name: "File Browser Center", detail: "Desktop and application controls", archive: "fbrowser.zip", member: "FBCENTER.EXE"},
    {key: "editor", name: "Editor+", detail: "Text editor", archive: "edp101b2.zip", guestArgs: "C:\\NOTES.TXT"},
    {key: "mdiedit", name: "MDI Editor", detail: "Multiple document editor", archive: "mdiedit.zip", guestArgs: "C:\\NOTES.TXT"},
    {key: "bitmap", name: "Bitmap Viewer", detail: "Display bitmap images", archive: "bitmap.zip", guestArgs: "C:\\GALLERY.BMP"},
    {key: "pmview", name: "PMView Pro", detail: "Image viewer and editor (verified trial)", example: "pmview", guestArgs: "C:\\SPIRAL.BMP"},
    {key: "mixomat", name: "Mixomat", detail: "Virtual sound mixer", archive: "mixom200.zip", member: "MIXOMAT.EXE"},
    {key: "doom", name: "DOOM", detail: "Original OS/2 shareware game", example: "doom"},
    {key: "sysbench", name: "SysBench", detail: "Transient system benchmark", example: "sysbench", transient: true},
}

// localLauncherApp describes an optional user-selected local catalog.
// All entries refer to guest program files, never host executable commands.
type localLauncherApp struct {
    Key, Name, Detail, Program, Member, ImportDir, Arguments string
    Category                                                 string
    Tags                                                     []string // Individual display labels in the order chosen by the user.
    Imports                                                  []string
    Transient, Demo, ZIPFolder                               bool
    VIO                                                      bool   // Use a windowed text session instead of PM.
    ClientSize                                               string // WIDTHxHEIGHT in logical PM pels, independent of host scaling.
}

// classification validates the single-line category and joins nonempty
// search tags for display. All is reserved for clearing the page filter.
func (row localLauncherApp) classification() (string, string, error) {
    category := strings.TrimSpace(row.Category)

    if strings.EqualFold(category, "All") || strings.IndexFunc(row.Category, unicode.IsControl) >= 0 {
        return "", "", fmt.Errorf("invalid catalog category for %q", row.Key)
    }

    var tags []string

    for _, tag := range row.Tags {
        if strings.IndexFunc(tag, unicode.IsControl) >= 0 {
            return "", "", fmt.Errorf("invalid catalog tag for %q", row.Key)
        }

        if label := strings.TrimSpace(tag); label != "" {
            tags = append(tags, label)
        }
    }

    return category, strings.Join(tags, " · "), nil
}

// loadLauncherCatalog validates a bounded JSON list and resolves paths
// relative to the catalog. Only an explicit selection launches a row.
func loadLauncherCatalog(filename string) ([]launcherApp, error) {
    const (
        maxCatalogBytes    = 1 << 20 // Bound descriptor input to one MiB before parsing.
        maxCatalogApps     = 256     // Limit the number of icons retained by the launcher.
        maxCatalogKeyBytes = 64      // One short, portable workspace directory component.
    )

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
        return nil, fmt.Errorf("launcher catalog exceeds size limit")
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
        if row.Key == "" || len(row.Key) > maxCatalogKeyBytes || strings.ContainsAny(row.Key, "./\\:") ||
            row.Name == "" || row.Program == "" {
            return nil, fmt.Errorf("invalid local launcher entry")
        }

        for _, ch := range row.Key {
            if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
                return nil, fmt.Errorf("invalid launcher key %q", row.Key)
            }
        }

        category, tags, err := row.classification()

        if err != nil {
            return nil, err
        }

        archive := resolve(row.Program)

        if !strings.EqualFold(filepath.Ext(archive), ".exe") &&
            !strings.EqualFold(filepath.Ext(archive), ".zip") && !program.IsHelpFile(archive) {
            return nil, fmt.Errorf("invalid local guest program %q", row.Program)
        }

        if row.ZIPFolder && !strings.EqualFold(filepath.Ext(archive), ".zip") {
            return nil, fmt.Errorf("ZIPFolder requires a ZIP program")
        }

        if row.ClientSize != "" {
            if _, err := parseClientSize(row.ClientSize); err != nil {
                return nil, fmt.Errorf("%s: %w", row.Name, err)
            }
        }

        app := launcherApp{
            key:        "local-" + row.Key,
            name:       row.Name,
            detail:     row.Detail,
            category:   category,
            tags:       tags,
            archive:    archive,
            member:     row.Member,
            transient:  row.Transient || program.IsHelpFile(archive),
            demo:       row.Demo,
            zipFolder:  row.ZIPFolder,
            terminal:   row.VIO,
            importDir:  row.ImportDir,
            guestArgs:  row.Arguments,
            clientSize: row.ClientSize,
        }

        for _, name := range row.Imports {
            app.imports = append(app.imports, resolve(name))
        }

        apps = append(apps, app)
    }

    return apps, nil
}

// arguments uses the same guest layout for an initial selection and
// later launches. Import samples only once. Linked libraries remain
// required on every launch and participate in the workspace fingerprint.
func (app launcherApp) arguments(base string, opts desktop.Options) []string {
    if app.prompt {
        return []string{"-cmd"}
    }

    args := []string{"-lang", opts.Language, "-theme", opts.Theme}

    if app.workspaceCommand {
        args = append(args, "-cmd")

        if app.installed != nil {
            return append(args, "-system-drive", sharedDirectory(base))
        }

        if folder := filepath.Join(base, app.key); workspace.ProfileInitialized(folder) {
            return append(args, "-workspace", folder)
        }
    }

    if selection := app.installed; selection != nil {
        args = append(args, "-system-drive", sharedDirectory(base), "-wp-program")

        if opts.LiveDesktop && app.liveSelection() {
            args = append(args, "-live-desktop")
        } else {
            //ordinary Shared C: programs can run OS/2 commands on their own drive
            args = append(args, "-guest-commands")
        }

        if selection.document != "" {
            args = append(args, "-wp-document", selection.document)
        }

        return append(args, selection.key)
    }

    profile := filepath.Join(base, app.key)

    switch {
        case app.fileBrowser:
            args = append(args, "-file-browser")

        case app.example != "":
            args = append(args, "-example", app.example)

        default:
            if app.member != "" {
                args = append(args, "-member", app.member)
            }

            if app.zipFolder {
                args = append(args, "-zip-folder")
            }
    }

    if app.terminal && !app.workspaceCommand {
        args = append(args, "-vio")
    }

    if app.importDir != "" {
        args = append(args, "-import-dir", app.importDir)
    }

    if app.guestArgs != "" && !app.workspaceCommand {
        args = append(args, "-args", app.guestArgs)
    }

    if app.clientSize != "" && !app.workspaceCommand {
        args = append(args, "-client-size", app.clientSize)
    }

    if app.starterFiles {
        args = append(args, "-starter-files")
    }

    if !app.transient {
        args = append(args, "-workspace", profile)
    }

    if !app.fileBrowser && app.example == "" {
        args = append(args, app.archive)
    }

    firstLaunch := app.transient || !workspace.ProfileInitialized(profile)

    for _, name := range app.imports {
        if firstLaunch || strings.EqualFold(filepath.Ext(name), ".dll") {
            args = append(args, name)
        }
    }

    return args
}

// runLauncher presents a native catalog and starts the selected program
// with its own durable profile. Only host UI selections can start a process;
// guest DosStartSession cannot invoke this route.
func runLauncher(opts desktop.Options, base, catalogFile string, storage storageOptions) error {
    executable, err := os.Executable()

    if err != nil {
        return err
    }

    if base == "" {
        base, err = workplaceDirectory()

        if err != nil {
            return err
        }
    }

    opts, err = loadLauncherSettings(base, opts)

    if err != nil {
        return err
    }

    apps := filepath.Join(program.DataRoot(executable), "apps")
    available := make(map[string]launcherApp)

    var choices []desktop.ApplicationChoice

    local, err := loadLauncherCatalog(catalogFile)

    if err != nil {
        return err
    }

    registered, err := loadRegisteredPrograms(base)

    if err != nil {
        return err
    }

    catalog := append(append([]launcherApp(nil), launcherApps...), launcherTerminals(executable)...)

    catalog = append(catalog, local...)

    for _, source := range registered {
        catalog = append(catalog, source.application())
    }

    for index, app := range catalog {
        //only the built-in catalog opts into supplying the packaged documents
        app.starterFiles = index < len(launcherApps) && !app.transient

        if app.archive != "" {
            if !filepath.IsAbs(app.archive) {
                app.archive = filepath.Join(apps, app.archive)
            }

            if info, err := os.Stat(app.archive); err != nil || !info.Mode().IsRegular() {
                if !strings.HasPrefix(app.key, "program-") {
                    continue
                }

                app.detail = "Original program unavailable; saved workspace remains accessible"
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

        choices = append(choices, launcherChoice(app, base, apps))
    }

    choices = append(choices, discoveryChoices()...)

    refresh := func() error {
        activity, err := workspace.ReadLauncherActivity(base)

        if err != nil {
            return err
        }

        for i := range choices {
            applyLauncherActivity(&choices[i], activity[choices[i].Key])

            if app, ok := available[choices[i].Key]; ok {
                choices[i].Live = opts.LiveDesktop && app.liveSelection()
                choices[i].Status = launcherWorkspaceStatus(app, base)

                if choices[i].Live {
                    choices[i].Status = "Live C: · Shares files, settings, text and the task list with other live programs."
                }
            }
        }

        return nil
    }

    var sharedRunning, reload atomic.Bool
    var forwarding *launchPipe

    launch := func(app launcherApp) error {
        if app.installed == nil {
            return app.launch(executable, base, opts, storage, nil)
        }

        if !sharedRunning.CompareAndSwap(false, true) {
            if forwarding != nil && app.liveSelection() {
                return forwarding.send(app.installed.key)
            }

            return fmt.Errorf("close the current shared C: program first")
        }

        forwarding = nil

        if opts.LiveDesktop && app.liveSelection() {
            forwarding = newLaunchPipe()
            app.forwarding = forwarding
        }

        finished := func() {
            sharedRunning.Store(false)
            reload.Store(true)
        }

        if err := app.launch(executable, base, opts, storage, finished); err != nil {
            finished()

            return err
        }

        return nil
    }

    open := func(action, key string) error {
        if action == "end-session" {
            return workspace.RequestSessionEnd(base, key)
        }

        if action == "show-base" || action == "show-cache" {
            return showLauncherStorage(base, action)
        }

        if action == "system-prompt" {
            return launch(launcherApp{
                key:              "shared-prompt",
                name:             "PM Cmd — Shared C:",
                workspaceCommand: true,
                terminal:         true,
                installed:        &systemSelection{},
            })
        }

        if action == "system" {
            if sharedRunning.Load() {
                return fmt.Errorf("close the current shared C: program first")
            }

            app, err := manageSystemDrive(base, opts.Theme, storage, func() { reload.Store(true) })

            if err == nil && app.installed != nil {
                return launch(app)
            }

            return err
        }

        app, known := available[key]

        if !known {
            return fmt.Errorf("application unavailable")
        }

        if action == "launch" {
            return launch(app)
        }

        if app.transient || app.installed != nil {
            return fmt.Errorf("no private workspace for %s", app.name)
        }

        switch action {
            case "workspace-prompt":
                app.workspaceCommand = true
                app.name = "PM Cmd — " + app.name

                return launch(app)

            case "show-workspace":
                return revealWorkspace(filepath.Join(base, key))

            case "manage", "mount-workspace":
                return manageLauncherWorkspace(filepath.Join(base, key), app.name, action, opts.Theme)

            case "recover":
                return recoverLauncherWorkspace(base, app, opts.Theme)

            default:
                return fmt.Errorf("unknown Workplace action")
        }
    }

    //a different Workplace may already own this shared volume at startup
    waitingForOwner := false
    running := func(base string) ([]desktop.SessionRow, error) {
        rows, err := launcherSessions(base)

        if waitingForOwner && err == nil && !sharedSessionActive(rows) {
            waitingForOwner = false

            reload.Store(true)
        }

        return rows, err
    }

    //only the launcher thread replaces rows, so selected keys and the
    //launch table always describe the same version of the guest drive
    reloadPrograms := func() ([]desktop.ApplicationChoice, bool) {
        if sharedRunning.Load() || !reload.Swap(false) {
            return nil, false
        }

        rows, err := launcherSessions(base)
        waitingForOwner = err == nil && sharedSessionActive(rows)

        if waitingForOwner {
            return nil, false
        }

        choices = slices.DeleteFunc(choices, func(choice desktop.ApplicationChoice) bool {
            if available[choice.Key].installed == nil {
                return false
            }

            delete(available, choice.Key)

            return true
        })

        installed, err := installedChoices(base, storage, available)

        if err != nil {
            desktop.Alert(err.Error())
        } else {
            choices = append(choices, installed...)
        }

        return choices, true
    }

    reload.Store(true)

    for {
        reloadPrograms()

        if err = refresh(); err != nil {
            return err
        }

        action, key, file, err := desktop.SelectLauncher(
            choices,
            opts,
            base,
            desktop.LauncherEvents{Refresh: refresh, Open: open, Reload: reloadPrograms, Running: running},
        )

        if err != nil {
            return err
        }

        if action == "cancel" {
            return nil
        }

        if action == "settings" {
            updated := opts
            updated.Theme, updated.Language = key, file

            if err = saveLauncherSettings(base, updated); err != nil {
                desktop.Alert(err.Error())
            } else {
                opts = updated
            }

            continue
        }

        if action == "favorite" {
            if key != "" {
                err = workspace.UpdateLauncherActivity(base, key, func(record workspace.ApplicationActivity) workspace.ApplicationActivity {
                    record.Favorite = !record.Favorite

                    return record
                })

                if err != nil {
                    desktop.Alert(err.Error())
                }
            }

            continue
        }

        app, known := available[key]

        var selection programLocation

        if file != "" {
            selection, err = chooseProgram(file, opts.Theme)

            if err != nil {
                desktop.Alert(err.Error())

                continue
            }

            if selection.Path == "" {
                continue
            }

            app = selection.application()
        } else if !known {
            return fmt.Errorf("application unavailable")
        }

        if app.archive != "" {
            if info, err := os.Stat(app.archive); err != nil || !info.Mode().IsRegular() {
                desktop.Alert("Original program unavailable. Its saved workspace is unchanged.")

                continue
            }
        }

        if _, exists := available[app.key]; !exists && !app.transient {
            if err = rememberProgram(base, selection); err != nil {
                desktop.Alert(err.Error())

                continue
            }

            available[app.key] = app
            choices = append(choices, launcherChoice(app, base, apps))
        }

        if err := launch(app); err != nil {
            desktop.Alert(err.Error())
        }
    }
}

// launcherDisplayName carries the selected catalog label into one host process.
const launcherDisplayName = "PMANYWHERE_LAUNCHER_NAME"

// applicationLabel resolves a stable name from a Workplace selection or the
// packaged catalog. It removes the selected label from the environment so
// child processes cannot inherit it. Unknown guests keep the host menu title.
func (o options) applicationLabel() string {
    if os.Getenv("PMANYWHERE_LAUNCHER_CHILD") == "1" {
        if name := os.Getenv(launcherDisplayName); name != "" {
            os.Unsetenv(launcherDisplayName)

            return name
        }
    }

    if o.workspaceCommand {
        return "PM Cmd"
    }

    archive := filepath.Base(o.path)

    for _, app := range launcherApps {
        if o.fileBrowser && app.fileBrowser || o.bitmap && app.key == "bitmap" ||
            o.example != "" && strings.EqualFold(o.example, app.example) {
            return app.name
        }

        if strings.EqualFold(archive, app.archive) && strings.EqualFold(o.member, app.member) {
            return app.name
        }
    }

    return ""
}

// launch starts only the trusted PM Anywhere executable. Its arguments
// are separate strings and the guest never supplies a host command.
func (app launcherApp) launch(
    executable, base string,
    opts desktop.Options,
    storage storageOptions,
    finished func(),
) error {
    if app.archive != "" && !(app.workspaceCommand && workspace.ProfileInitialized(filepath.Join(base, app.key))) {
        if info, err := os.Stat(app.archive); err != nil || !info.Mode().IsRegular() {
            return fmt.Errorf("original program unavailable. Its saved workspace is unchanged")
        }
    }

    args := append(storage.arguments(), app.arguments(base, opts)...)
    child := exec.Command(executable, args...)
    child.Stdout, child.Stderr = os.Stdout, os.Stderr
    child.Env = append(
        os.Environ(),
        "PMANYWHERE_LAUNCHER_CHILD=1",
        launcherDisplayName + "=" + app.name,
        launchActivityBase + "=" + base,
        launchActivityKey + "=" + app.key,
    )

    var pipe io.WriteCloser

    if app.forwarding != nil {
        var err error

        pipe, err = child.StdinPipe()

        if err != nil {
            return err
        }
    }

    // Spawn only the already-running trusted native launcher. Do not
    // interpret file names, guest arguments or shell metacharacters.
    if err := child.Start(); err != nil {
        if pipe != nil {
            pipe.Close()
        }

        return err
    }

    go func() {
        if pipe != nil {
            exited := make(chan struct{})

            defer close(exited)

            go app.forwarding.forward(pipe, exited)
        }

        if finished != nil {
            defer finished()
        }

        if err := child.Wait(); err != nil {
            fmt.Fprintln(os.Stderr, "Application:", strings.TrimSpace(err.Error()))
        }
    }()

    return nil
}
