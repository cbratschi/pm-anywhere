// Command pm starts an OS/2 LX program or reads an OS/2 help book in a private session.
package main

import (
    "context"
    "crypto/sha256"
    "flag"
    "fmt"
    "image"
    "maps"
    "os"
    "path/filepath"
    "runtime"
    "slices"
    "strings"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/desktop"
    "pmanywhere/internal/diagnostic"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/hostlib"
    "pmanywhere/internal/pmfont"
    "pmanywhere/internal/vp"
    "pmanywhere/internal/vpcli"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// windowed selects Windows GUI error reporting unless the caller requests a console.
var windowed string

// launchSuccess and launchFailure are host exit statuses for operations
// completed without running a guest or terminated before guest startup.
const (
    launchSuccess = 0
    launchFailure = 1
)

// options separates host file selections from the command line seen by OS/2.
type options struct {
    desktop.Options
    storageOptions
    path, member, guestArgs, export string
    importDir                       string // Optional relative guest directory for the selected documents.
    exportZIP                       bool   // Explicit ZIP export including OS/2 extended attributes.
    zipFolder                       bool   // Include the selected EXE's complete ZIP subtree.
    imports, mounts                 []string
    rwMounts                        []string
    environment                     []string // Explicit guest-only environment entries.
    libraryDir                      string   // Explicit private OS/2 dependency store.
    workspaceDir                    string
    workspaceCommand                bool        // Run the bundled interpreter on the selected drive.
    systemDir                       string      // Opt-in persistent system shared by installed guest programs.
    workplace                       bool        // Revalidate an installed WPProgram under the shared profile lock.
    workplaceFile                   string      // Optional associated guest document, never a host path.
    guestCommands                   bool        // Explicit opt-in for an installed PM root to run guest commands.
    initialSize                     image.Point // Requested client extent in PM pels. The zero point preserves the guest's request.
    starterFiles                    bool        // Populate missing examples without replacing saved documents.
    headless, inspect, apis, trace  bool
    fileBrowser, stdin              bool
    bitmap                          bool // Start the bundled viewer and treat positional files as documents.
    terminal                        bool // Use the shared interactive OS/2 text display.
    internet                        bool // Per-process public IPv4 access for an explicitly selected guest.
    audit                           *assessment
    commands, example               string
    downloadProgress                func(catalog.Progress)
    processors                      *int // Optional override for independent native worker threads.
}

// main pins Tk to the startup thread, handles a Windows launch request
// and selects console or graphical errors.
func main() {
    runtime.LockOSThread()

    if windowed == "yes" && desktop.LaunchWindow() {
        return
    }

    if args, console := consumeMode(os.Args, "-console"); console {
        os.Args = args
        windowed = ""

        attachParentConsole()
    }

    if args, pascal := consumeMode(os.Args, "-vpc"); pascal {
        if err := vpcli.Run(args[1:]); err != nil {
            launchError(fmt.Errorf("vpc: %w", err))
        }

        return
    }

    var o options

    migrateWorkspace := flag.String("migrate-workspace", "", "convert one explicitly selected legacy workspace to native files and SQLite")
    download := flag.String("download", "", "save a verified example in apps or the Mac app's cache without running it")

    flag.StringVar(&o.example, "example", "", "get and run a verified example (doom, pmview or sysbench)")
    flag.BoolVar(&o.bitmap, "bitmap", false, "open Bitmap Viewer with the gallery or selected documents")
    flag.StringVar(&o.member, "member", "", "EXE member in a ZIP with multiple programs")
    flag.BoolVar(&o.zipFolder, "zip-folder", false, "load the selected program's ZIP folder into its private working directory")
    flag.StringVar(&o.libraryDir, "libpath", "", "search one private directory for imported OS/2 DLLs after application DLLs")
    flag.StringVar(&o.guestArgs, "args", "", "command line passed to the OS/2 program")
    flag.BoolVar(&o.starterFiles, "starter-files", false, "supply missing sample documents and a private copy of the ZIP folder under C:\\Apps")
    flag.Func("client-size", "initial drawing area of a resizable window, WIDTHxHEIGHT in PM pels", func(value string) error {
        size, err := parseClientSize(value)

        o.initialSize = size

        return err
    })
    flag.StringVar(&o.importDir, "import-dir", "", "relative virtual directory for imported documents")
    flag.StringVar(
        &o.export,
        "export",
        "",
        "copy C:\\guest-file=host-file after a successful exit (new host file only)",
    )
    flag.BoolVar(&o.exportZIP, "export-zip", false, "include OS/2 extended attributes in a ZIP with -export")
    flag.StringVar(&o.Language, "lang", "en", "host interface language (en or de)")
    flag.StringVar(&o.Theme, "theme", "warp4", "warp4, warp3, candybarz, ecs or native")

    native := flag.Bool("native", false, "shortcut for -theme native")

    flag.BoolVar(
        &o.fileBrowser,
        "file-browser",
        false,
        "start File Browser with sample files and the SDK tree",
    )

    o.processors = flag.Int(
        "cpus",
        pm.DefaultProcessors(),
        fmt.Sprintf(
            "guest processor count (%d to %d, defaults to host capacity)",
            pm.SingleProcessor,
            pm.MaxProcessors,
        ),
    )

    flag.BoolVar(&o.headless, "headless", false, "stop a PM application at its first idle state")
    flag.BoolVar(&o.inspect, "inspect", false, "print LX or IPF metadata without starting the CPU")

    audit := flag.Bool(
        "audit",
        false,
        "report imports as JSON, add -headless to observe execution",
    )

    flag.StringVar(
        &o.commands,
        "commands",
        "",
        "PM command IDs for -audit -headless, separated by commas",
    )
    flag.BoolVar(
        &o.apis,
        "apis",
        false,
        "list static host imports of the EXE and supplied guest DLLs",
    )
    flag.BoolVar(&o.trace, "trace", false, "write OS/2 calls to stderr")
    flag.BoolVar(&o.terminal, "vio", false, "use the OS/2 text display and keyboard, or print the screen with -headless")
    flag.BoolVar(&o.stdin, "stdin", false, "answer blocking console prompts from UTF-8 standard input")
    flag.BoolVar(&o.internet, "internet", false, "allow this guest to use DNS and outgoing public IPv4 TCP and UDP")

    prompt := flag.String("prompt", "", "run the selected OS/2 command interpreter EXE offline on a temporary C: drive")
    builtinPrompt := flag.Bool("cmd", false, "open PM Cmd on a temporary C:, an explicit -workspace or -system-drive")

    var tools []string

    flag.Func("tool", "allow one imported prompt tool to start a helper, e.g. CC.EXE=AS.EXE", func(value string) error {
        tools = append(tools, value)

        return nil
    })

    launcher := flag.Bool(
        "launcher",
        len(os.Args[1:]) == 0,
        "open the native PM Anywhere workplace (default without arguments)",
    )
    launcherCatalog := flag.String("launcher-catalog", "", "optional local guest catalog JSON for -launcher")

    flag.StringVar(&o.workspaceDir, "workspace", "", "persist guest C: and mount choices in an explicitly selected profile directory")
    flag.BoolVar(
        &o.guestCommands,
        "guest-commands",
        false,
        "let an installed PM program run guest commands on its virtual C: with -system-drive",
    )
    flag.BoolVar(&o.LiveDesktop, "live-desktop", false, "preview concurrent installed PM programs with -launcher or -wp-program")
    flag.BoolVar(&o.workplace, "wp-program", false, "resolve a Workplace key on -system-drive")
    flag.StringVar(&o.workplaceFile, "wp-document", "", "open a virtual document using -wp-program")
    flag.StringVar(&o.systemDir, "system-drive", "", "use a shared virtual C: in this directory, with a guest EXE name or -import to add files")

    parseMount := func(value string, rw bool) error {
        letter, folder, ok := strings.Cut(value, "=")
        letter = strings.ToUpper(strings.TrimSuffix(letter, ":"))

        if !ok || len(letter) != 1 || letter[0] < 'D' || letter[0] > 'Z' || folder == "" {
            return fmt.Errorf("expected D=folder with an available letter D through Z")
        }

        if rw {
            o.rwMounts = append(o.rwMounts, letter + "=" + folder)
        } else {
            o.mounts = append(o.mounts, letter + "=" + folder)
        }

        return nil
    }

    flag.Func("mount", "mount a read-only folder snapshot, e.g. D=folder (repeatable, D-Z)", func(value string) error { return parseMount(value, false) })
    flag.Func("mount-rw", "mount a writable folder snapshot and synchronize on clean exit (requires -workspace)", func(value string) error { return parseMount(value, true) })
    flag.Func("env", "set a guest variable NAME=value without inheriting the host environment (repeatable)", func(entry string) error {
        o.environment = append(o.environment, entry)

        return nil
    })
    flag.Func("import", "copy one file into the virtual C: drive (repeatable)", func(path string) error {
        o.imports = append(o.imports, path)

        return nil
    })

    flag.Usage = func() {
        fmt.Fprintln(
            flag.CommandLine.Output(),
            "Usage: pm [-console] [options] [program.exe | archive.zip | book.hlp | book.inf] [file ...]",
        )
        fmt.Fprintln(flag.CommandLine.Output(), "       pm [-console] -vpc [options] source.pas")
        flag.PrintDefaults()
    }

    var fonts pmfont.Options

    o.storageOptions.register(flag.CommandLine)
    fonts.Flags(flag.CommandLine)

    fontInfo := flag.Bool("font-info", false, "report the active PM screen font and exit")
    license := flag.Bool("font-license", false, "print the bundled Workplace Sans notice and exit")

    flag.Parse()

    if err := o.storageOptions.validate(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(launchFailure)
    }

    if o.exportZIP && o.export == "" {
        fmt.Fprintln(os.Stderr, "-export-zip requires -export")
        os.Exit(launchFailure)
    }

    o.workspaceCommand = *builtinPrompt && (o.workspaceDir != "" || o.systemDir != "")

    if *builtinPrompt && !o.workspaceCommand || *prompt != "" || len(tools) != 0 {
        name := filepath.Base(*prompt)

        if *builtinPrompt {
            name = "PM Cmd"
        }

        stopTracking := o.trackSession(name)

        err := runPrompt(*prompt, *builtinPrompt, o, tools)

        stopTracking()

        if err != nil {
            launchError(err)
        }

        return
    }

    if *migrateWorkspace != "" {
        const migrationOnly = 1

        if flag.NFlag() != migrationOnly || flag.NArg() != 0 {
            fmt.Fprintln(os.Stderr, "choose exactly one workspace directory to migrate")
            os.Exit(launchFailure)
        }

        if err := migrateSavedWorkspace(*migrateWorkspace); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(launchFailure)
        }

        return
    }

    if *download != "" {
        if err := saveExample(*download); err != nil {
            fmt.Fprintln(os.Stderr, err)

            os.Exit(launchFailure)
        }

        return
    }

    if *license {
        fmt.Print(pmfont.License)

        return
    }

    if _, err := fonts.Load(); err != nil {
        if fonts.Explicit() {
            fmt.Fprintln(os.Stderr, "Font selection:", err)

            if windowed == "yes" && !o.headless {
                desktop.Alert(err.Error())
            }

            os.Exit(1)
        }

        fmt.Fprintln(os.Stderr, "Cannot load WarpSans, using Workplace Sans:", err)
    }

    if *fontInfo {
        m := pmfont.Default.Metrics()

        fmt.Printf(
            "%s (9 pt, CP850, %d px cell, ascent %d, descent %d)\n",
            m.Source,
            m.Height(),
            m.Ascent,
            m.Descent,
        )

        return
    }

    if *native {
        o.Theme = "native"
    }

    o.Theme = strings.ToLower(o.Theme)

    if *launcher {
        if flag.NArg() != 0 || o.systemDir != "" || o.workplace || o.workplaceFile != "" || o.workspaceCommand ||
            o.guestCommands || o.example != "" || o.zipFolder || o.starterFiles ||
            o.initialSize != (image.Point{}) ||
            len(o.imports) != 0 || len(o.mounts) != 0 || len(o.rwMounts) != 0 || len(o.environment) != 0 ||
            o.headless || o.apis || o.inspect || o.fileBrowser || o.bitmap ||
            o.stdin || o.terminal || o.internet || o.trace || *audit ||
            o.libraryDir != "" || o.member != "" || o.guestArgs != "" ||
            o.export != "" || o.importDir != "" || o.commands != "" {
            fmt.Fprintln(os.Stderr, "choose a program in the launcher and omit guest arguments")
            os.Exit(launchFailure)
        }

        if err := runLauncher(o.Options, o.workspaceDir, *launcherCatalog, o.storageOptions); err != nil {
            launchError(err)
        }

        return
    }

    if *launcherCatalog != "" {
        fmt.Fprintln(os.Stderr, "-launcher-catalog requires -launcher")
        os.Exit(launchFailure)
    }

    o.selectProgram(flag.Args())

    label := o.applicationLabel()

    desktop.SetApplicationName(label)

    if *audit {
        o.audit = &assessment{
            Program:      filepath.Base(o.path),
            Stage:        "load",
            Observations: &pm.Observations{Imports: []pm.Import{}},
        }
    }

    o.downloadProgress = launcherDownloadProgress()
    stopTracking := o.trackSession(label)
    code, err := start(o)

    stopTracking()

    if o.audit != nil {
        if writeErr := o.audit.write(os.Stdout, err); writeErr != nil {
            fmt.Fprintln(os.Stderr, writeErr)

            os.Exit(1)
        }

        os.Exit(code)
    }

    if err != nil {
        name := filepath.Base(o.path)

        if o.member != "" {
            name = o.member
        } else if o.fileBrowser {
            name = "FBROWSER.EXE"
        } else if o.path == "" {
            name = "PM Anywhere"
        }

        report := diagnostic.Failure(name, err, o.Language)

        fmt.Fprintln(os.Stderr, report)

        if (windowed == "yes" || os.Getenv("PMANYWHERE_LAUNCHER_CHILD") == "1") && !o.headless {
            desktop.Alert(report)
        }

        os.Exit(1)
    }

    os.Exit(code)
}

// saveExample handles the standalone download command before any guest
// runtime or host fonts are initialized. Downloads stay outside signed apps.
func saveExample(key string) error {
    const downloadOnly = 1 // No launch options accompany a download.

    if flag.NFlag() != downloadOnly || flag.NArg() != 0 {
        return fmt.Errorf("use -download by itself with doom, pmview or sysbench")
    }

    exe, err := os.Executable()

    if err != nil {
        return err
    }

    apps := filepath.Join(program.DataRoot(exe), "apps")

    if hostlib.BundleContents(exe) != "" {
        apps = ""
    }

    saved, err := catalog.Save(context.Background(), apps, key)

    if err != nil {
        return err
    }

    fmt.Println("Verified", saved)

    return nil
}

// consumeMode consumes a leading host mode only. Guest arguments after a
// program name or option value are always passed through unchanged.
func consumeMode(args []string, mode string) ([]string, bool) {
    if len(args) < 2 || args[1] != mode {
        return args, false
    }

    return slices.Delete(args, 1, 2), true
}

// launchError presents startup errors to GUI users and exits unsuccessfully.
func launchError(err error) {
    fmt.Fprintln(os.Stderr, err)

    if windowed == "yes" || os.Getenv("PMANYWHERE_LAUNCHER_CHILD") == "1" {
        desktop.Alert(err.Error())
    }

    os.Exit(launchFailure)
}

// selectProgram treats all positional arguments as guest files when an
// explicit example supplies the program. A normal run still uses the first
// argument as the executable, even when its name matches a catalog key.
func (o *options) selectProgram(args []string) {
    if o.example != "" {
        o.path = o.example
    } else if !o.bitmap && len(args) > 0 {
        o.path = args[0]
        args = args[1:]
    }

    o.imports = append(o.imports, args...)
}

// readProgramSource gives the launcher and loader the same snapshot of
// a selected local file. Raw EXEs and books may use native mappings. ZIP
// archives retain the separate compressed and expanded input budgets.
func readProgramSource(path string, views *hostfile.Scope) ([]byte, error) {
    if strings.EqualFold(filepath.Ext(path), ".zip") {
        return program.ReadFile(path)
    }

    return views.Open(path)
}

// readArchive reads a local program by default. An explicit example instead
// supplies verified archive bytes and selects its original executable.
// Lookup and verification failures stop the launch before guest creation.
func (o *options) readArchive(views *hostfile.Scope) ([]byte, error) {
    if o.example == "" {
        return readProgramSource(o.path, views)
    }

    if o.member != "" {
        return nil, fmt.Errorf("-example already selects the executable, omit -member")
    }

    var apps string

    if exe, err := os.Executable(); err == nil {
        apps = filepath.Join(program.DataRoot(exe), "apps")
    }

    if archive, err := catalog.LoadWithProgress(context.Background(), apps, o.example, o.downloadProgress); err != nil {
        return nil, err
    } else {
        o.path = archive.Name
        o.member = archive.Member

        return archive.Data, nil
    }
}

// startHelp opens a standalone book using the normal PM host. Inspection and
// headless runs report the title and topic count without starting a desktop.
func startHelp(o options, data []byte) (int, error) {
    if o.member != "" || o.zipFolder || o.guestArgs != "" || o.apis || o.audit != nil || o.stdin ||
        len(o.imports) != 0 || len(o.mounts) != 0 || len(o.rwMounts) != 0 || o.workspaceDir != "" || o.export != "" || o.importDir != "" {
        return launchFailure, fmt.Errorf("open one OS/2 help file without program arguments or attachments")
    }

    viewer, err := pm.NewHelpViewer(filepath.Base(o.path), data)

    if err != nil {
        return launchFailure, err
    }

    defer viewer.Close()

    viewer.SystemLanguage = o.Language

    if err := viewer.Run(); err != nil {
        return launchFailure, err
    }

    finishActivity := beginLaunchActivity()

    defer finishActivity()

    const success = 0 // Normal command-line exit status.

    if o.headless || o.inspect {
        fmt.Printf("%s   IPF   %d topics\n", viewer.Title(), viewer.HelpTopicCount())

        return success, nil
    }

    if err := desktop.Run(viewer, o.Options); err != nil {
        return launchFailure, err
    }

    return success, nil
}

// start opens a local book or prepares the private drive and any companion files before running the guest.
// Console programs and inspection runs never enter the desktop event loop.
func start(o options) (int, error) {
    if err := o.Validate(); err != nil {
        return 1, err
    }

    if o.stdin && (o.audit != nil || o.apis || o.inspect || windowed == "yes") {
        return 1, fmt.Errorf("-stdin requires a console run without inspection or audit options")
    }

    if o.zipFolder && (o.example != "" || o.fileBrowser || !strings.EqualFold(filepath.Ext(o.path), ".zip")) {
        return launchFailure, fmt.Errorf("-zip-folder requires an explicit ZIP file")
    }

    if o.LiveDesktop && !o.workplace {
        return launchFailure, fmt.Errorf("-live-desktop requires -launcher or -wp-program")
    }

    if o.workplace && o.systemDir == "" || !o.workplace && o.workplaceFile != "" {
        return launchFailure, fmt.Errorf("use -wp-program with -system-drive and an optional -wp-document")
    }

    if o.guestCommands && (o.systemDir == "" || o.path == "" || o.terminal) {
        return launchFailure, fmt.Errorf("-guest-commands requires a PM program on -system-drive")
    }

    if o.terminal && o.stdin {
        return launchFailure, fmt.Errorf("-vio and -stdin require different keyboard devices")
    }

    if o.commands != "" && (o.audit == nil || !o.headless) {
        return 1, fmt.Errorf("-commands requires -audit -headless")
    }

    if o.bitmap && (o.example != "" || o.fileBrowser || o.systemDir != "" || o.member != "") {
        return launchFailure, fmt.Errorf("-bitmap selects its own program and archive member")
    }

    if o.workspaceCommand {
        if err := o.validateWorkspaceCommand(); err != nil {
            return launchFailure, err
        }

        if o.systemDir == "" && o.path == "" && !o.fileBrowser && !o.bitmap {
            return o.openSavedPrompt()
        }
    }

    if o.systemDir != "" {
        return startInstalled(o)
    }

    if o.audit != nil && (o.apis || o.inspect || o.export != "") {
        return 1, fmt.Errorf("-audit cannot be combined with -apis, -inspect or -export")
    }

    if o.example != "" && o.fileBrowser {
        return 1, fmt.Errorf("-example cannot be combined with -file-browser")
    }

    if len(o.rwMounts) != 0 && o.workspaceDir == "" {
        return launchFailure, fmt.Errorf("-mount-rw requires a persistent -workspace")
    }

    if o.workspaceDir != "" && (o.audit != nil || o.inspect || o.apis || strings.EqualFold(o.example, "sysbench")) {
        return launchFailure, fmt.Errorf("workspace requires an ordinary application launch")
    }

    explicitImports := slices.Clone(o.imports)

    var gallery []byte

    if o.fileBrowser {
        exe, err := os.Executable()

        if err != nil {
            return 1, err
        }

        if o.path != "" {
            return 1, fmt.Errorf("use -import before -file-browser to add files")
        }

        base := program.DataRoot(exe)
        o.path = filepath.Join(base, "apps", "fbrowser.zip")
        o.member = "FBROWSER.EXE"
        o.imports = append([]string{
            filepath.Join(base, "examples", "NOTES.TXT"),
            filepath.Join(base, "examples", "hello.xml"),
        }, o.imports...)
    }

    if o.path == "" {
        exe, err := os.Executable()

        if err != nil {
            return 1, err
        }

        apps := filepath.Join(program.DataRoot(exe), "apps")
        o.path = filepath.Join(apps, "bitmap.zip")
        demo := filepath.Join(apps, "SPIRAL.BMP")

        if _, err := os.Stat(demo); err == nil && len(o.imports) == 0 && o.guestArgs == "" {
            gallery, err = program.DemoGallery(demo, filepath.Join(apps, "JULIA.BMP"))

            if os.IsNotExist(err) {
                o.imports = append(o.imports, demo)
            } else if err != nil {
                return 1, err
            } else {
                o.guestArgs = "C:\\GALLERY.BMP"
                o.imports = append(o.imports, demo, filepath.Join(apps, "JULIA.BMP"))
            }
        }
    }

    var (
        archive []byte
        err     error
    )

    var views hostfile.Scope

    defer views.Close()

    if archive, err = o.readArchive(&views); err != nil {
        return 1, err
    }

    if program.IsHelpFile(o.path) {
        return startHelp(o, archive)
    }

    name, data, err := program.Decode(filepath.Base(o.path), archive, o.member)

    if err != nil {
        return 1, err
    }

    if o.inspect && !o.apis {
        im, err := pm.Load(data)

        if err != nil {
            return 1, err
        }

        fmt.Printf(
            "%s   LX   %d pages   %d resources   %d imports\n%s\n",
            name,
            im.Pages,
            im.ResourceCount(),
            len(im.Imports),
            strings.Join(im.Modules, " "),
        )

        return 0, nil
    }

    loadInputs := program.ArchiveInputs

    if o.zipFolder {
        loadInputs = program.ArchiveFolder
    }

    inputs, err := loadInputs(archive, o.member)

    if err != nil {
        return 1, err
    }

    documents := o.imports[:0]

    for _, file := range o.imports {
        if !strings.EqualFold(filepath.Ext(file), ".dll") {
            documents = append(documents, file)

            continue
        }

        content, err := views.Open(file)

        if err != nil {
            return 1, err
        }

        if err := inputs.Libraries.Add(filepath.Base(file), content); err != nil {
            return 1, err
        }
    }

    o.imports = documents

    if o.libraryDir != "" {
        inputs.Libraries, err = program.SharedLibrariesIn(o.libraryDir, data, inputs.Libraries, pm.LibraryImports, &views)

        if err != nil {
            return launchFailure, err
        }
    }

    if o.audit != nil {
        o.audit.Program = name
    }

    if o.apis || o.audit != nil && !o.headless {
        imports, err := pm.StaticImports(data, inputs.Libraries)

        if err != nil {
            return 1, err
        }

        if o.apis {
            listImports(name, imports)
        } else {
            o.audit.Imports = imports
            o.audit.Stage = "static"
        }

        return 0, nil
    }

    if o.fileBrowser && o.guestArgs == "" {
        o.guestArgs = "C:\\"

        if len(o.mounts) > 0 {
            o.guestArgs = o.mounts[0][:1] + ":\\"
        }
    }

    if o.guestArgs == "" && !o.stdin && len(o.imports) > 0 {
        //supply the path that the guest can open, including an imported subdirectory
        first, err := program.ImportPath(o.importDir, filepath.Base(o.imports[0]))

        if err != nil {
            return 1, err
        }

        o.guestArgs = inputs.DocumentArgument(first)
    }

    m, err := pm.NewWithDirectory(name, data, o.guestArgs, inputs.Libraries, inputs.Directory)

    if err != nil {
        return 1, err
    }

    defer m.Drive.Close()
    defer m.Close()

    if err := o.storageOptions.apply(m.Drive, ""); err != nil {
        return launchFailure, err
    }

    m.SetSessionPrograms(inputs.SessionImages)

    if err := inputs.ApplyMetadata(m.Drive); err != nil {
        return launchFailure, err
    }

    if strings.EqualFold(filepath.Base(o.path), program.PMViewInstaller) {
        if err := program.PMViewFiles(m.Drive, archive); err != nil {
            return 1, err
        }
    }

    if gallery != nil {
        if _, err := m.Drive.Put("GALLERY.BMP", gallery); err != nil {
            return 1, err
        }
    }

    if o.trace {
        m.Trace = os.Stderr
    }

    for _, path := range o.imports {
        if _, err := program.ImportInto(m.Drive, path, o.importDir); err != nil {
            return 1, err
        }
    }

    if strings.EqualFold(o.example, "sysbench") {
        m.Profile = pm.BenchmarkProfile()
        m.Tools, err = program.SysbenchFiles(m.Drive, archive)

        if err != nil {
            return 1, err
        }
    }

    if o.fileBrowser {
        if err := program.FileBrowserExamples(m.Drive, archive); err != nil {
            return 1, err
        }
    }

    var profile *workspace.Profile

    if o.workspaceDir != "" {
        fingerprint := sha256.New()

        fingerprint.Write(archive)

        for _, lib := range slices.Sorted(maps.Keys(inputs.Libraries)) {
            fmt.Fprintln(fingerprint, lib)
            fingerprint.Write(inputs.Libraries[lib])
        }

        if inputs.WorkspaceMember != "" {
            //same-named executables in one archive can own different resource trees
            fmt.Fprintf(fingerprint, "\x00member=%s", inputs.WorkspaceMember)
        }

        //a root install cannot restore its saved files over a folder install
        identityName := name

        if o.zipFolder {
            identityName = m.Name
        }

        identity := fmt.Sprintf("%s:%x", identityName, fingerprint.Sum(nil))
        profile, err = workspace.Open(o.workspaceDir, identity)

        if err != nil {
            return launchFailure, err
        }

        defer profile.Close()

        if err = m.Drive.SetVolumeDirectory("C", o.workspaceDir); err != nil {
            return launchFailure, err
        }

        if profile.Existing() {
            if err = profile.Restore(m.Drive); err != nil {
                return launchFailure, err
            }

            // An explicit attachment should replace its saved copy; sample
            // defaults must not overwrite the user's previous edits.
            for _, file := range explicitImports {
                if strings.EqualFold(filepath.Ext(file), ".dll") {
                    continue
                }

                if _, err = program.ImportInto(m.Drive, file, o.importDir); err != nil {
                    return launchFailure, err
                }
            }
        }

        var overrides []string

        for _, spec := range append(slices.Clone(o.mounts), o.rwMounts...) {
            letter, _, _ := strings.Cut(spec, "=")
            overrides = append(overrides, letter)
        }

        o.Options.Workspace = &desktop.WorkspaceOptions{MountFolder: profile.MountFolder, Sync: profile.Checkpoint}

        for _, failure := range profile.RestoreMounts(m.Drive, overrides...) {
            fmt.Fprintln(os.Stderr, failure)

            o.Options.Workspace.MountWarnings = append(o.Options.Workspace.MountWarnings, failure.Error())
        }
    }

    if o.starterFiles {
        exe, err := os.Executable()

        if err != nil {
            return launchFailure, err
        }

        if err := supplyStarterFiles(m.Drive, program.DataRoot(exe), archive, o.member); err != nil {
            return launchFailure, err
        }
    }

    if o.workspaceCommand {
        //initialize a new private workspace without running the selected application
        return o.runWorkspacePrompt(m.Drive, profile)
    }

    return runGuest(o, m, profile)
}

// runGuest runs an already loaded guest with the host options for this
// launch. A selected persistent profile stays locked until final save.
func runGuest(o options, m *pm.Machine, profile *workspace.Profile) (int, error) {
    var err error

    if m.Profile.VirtualMedia {
        m.MediaWarning = func(message string) {
            fmt.Fprintln(os.Stderr, message)
        }
    }

    if o.paceMedia && m.Profile.VirtualMedia {
        m.Profile.PaceMedia = true

        fmt.Fprintln(os.Stderr, pm.MediaPacingNotice())
    }

    for _, group := range []struct {
        specs []string
        rw    bool
    }{{o.mounts, false}, {o.rwMounts, true}} {
        for _, spec := range group.specs {
            letter, folder, _ := strings.Cut(spec, "=")

            if profile != nil && o.systemDir == "" {
                if err = profile.MountFolder(m.Drive, letter, folder, group.rw); err != nil {
                    return launchFailure, err
                }

                continue
            }

            if err = mountSnapshot(m.Drive, letter, folder); err != nil {
                return launchFailure, err
            }
        }
    }

    if profile != nil {
        if err = profile.Checkpoint(m.Drive, false); err != nil {
            return launchFailure, err
        }
    }

    if o.processors != nil && *o.processors != m.Processors() {
        if err := m.SetProcessors(*o.processors); err != nil {
            return launchFailure, err
        }
    }

    if o.audit != nil {
        o.audit.Processors = m.Processors()

        return o.audit.exercise(m, o.commands)
    }

    m.StandardDialogs = !o.headless && o.Theme != "native"
    m.SystemLanguage = o.Language

    if o.terminal && !m.WindowedTerminal() {
        if err := m.EnableWindowedTerminal(); err != nil {
            return launchFailure, err
        }
    }

    if o.systemDir != "" && !o.workspaceCommand && (o.terminal && !o.workplace || o.guestCommands) {
        if err := m.EnableCommandSession(); err != nil {
            return launchFailure, err
        }

        executable, err := os.Executable()

        if err != nil {
            return launchFailure, err
        }

        image, err := vp.LocalCommandProcessor(program.DataRoot(executable))

        if err != nil {
            return launchFailure, err
        }

        if err := m.SetCommandProcessor(image); err != nil {
            return launchFailure, err
        }
    }

    if len(o.environment) != 0 {
        if err := m.SetEnvironment(o.environment); err != nil {
            return launchFailure, err
        }
    }

    if o.internet {
        m.EnableInternet()
    }

    if !o.headless {
        desktop.InitializeMixer(m)

        if m.WindowedTerminal() {
            m.EnableInteractiveScheduling()
        }
    }

    if o.terminal && o.headless && o.systemDir != "" {
        const idle = 0 // No keyboard input while running a VIO command.

        err = m.TerminalKey(idle)
    } else {
        m, err = m.RunStartup()
    }

    if err != nil {
        return 1, err
    }

    if err := resumeNetwork(m); err != nil {
        return launchFailure, err
    }

    if o.initialSize != (image.Point{}) && m.ExitCode < 0 {
        if err := m.SetInitialClientSize(o.initialSize); err != nil {
            return launchFailure, err
        }
    }

    if !o.workspaceCommand {
        finishActivity := beginLaunchActivity()

        defer finishActivity()
    }

    printed := 0

    if m.ConsoleWaiting() {
        if !o.stdin {
            return 1, fmt.Errorf("guest is waiting for keyboard input. Pass -args or enable -stdin")
        }

        printed, err = answerPrompts(m, os.Stdin, os.Stdout)

        if err != nil {
            return 1, err
        }
    }

    interactive := m.ExitCode < 0
    sessionEnded := false
    o.SessionEnded = &sessionEnded

    //a short VIO command can finish before its first keyboard poll
    if o.terminal && (interactive || o.headless) {
        if o.headless {
            err = printTerminal(m, os.Stdout)
        } else {
            err = desktop.RunTerminalWithOptions(m, o.Options)
        }

        if sessionEnded {
            return launchSuccess, nil
        }

        if err != nil {
            return launchFailure, err
        }
    } else if interactive {
        if o.headless {
            if note := diagnostic.Notice(m, o.Language); note != "" {
                fmt.Fprintln(os.Stderr, note)
            }

            fmt.Printf("%s   %d menus   %d toolbar buttons\n", m.Title(), len(m.Menu), len(m.Buttons))

            if d := m.Drawing; d != nil {
                fmt.Printf("Bitmap %d x %d\n", d.W, d.H)
            }

            if view := m.Browser(); view != nil {
                fmt.Println(view.Address)

                for _, line := range view.Runs {
                    if line.X >= view.TreeWidth + view.Split {
                        fmt.Println(line.Text)
                    }
                }

                fmt.Println(strings.Join(view.Status, "  "))
            }

            if profile != nil {
                if err = profile.Checkpoint(m.Drive, true); err != nil {
                    return launchFailure, err
                }
            }

            return 0, nil
        }

        err = desktop.Run(m, o.Options)

        //a forced exit must not publish an unfinished save or sync a host mount
        if sessionEnded {
            return launchSuccess, nil
        }

        if err != nil {
            if profile != nil && !o.LiveDesktop {
                if saveErr := profile.Checkpoint(m.Drive, false); saveErr != nil {
                    return launchFailure, fmt.Errorf("%v; workspace checkpoint: %w", err, saveErr)
                }
            }

            return 1, err
        }
    }

    if output := m.Console()[printed:]; output != "" {
        fmt.Println(output)

        //a PM session can write diagnostics to stdout and still close successfully
        if windowed == "yes" && !o.headless && (!interactive || m.ExitCode > 0) {
            desktop.Alert(output)
        }
    }

    if profile != nil {
        if err = profile.Checkpoint(m.Drive, m.ExitCode == 0); err != nil {
            return launchFailure, err
        }
    }

    if m.ExitCode == 0 && o.export != "" {
        if err := exportCopy(m.Drive, o.export, o.exportZIP); err != nil {
            return 1, err
        }
    }

    return max(m.ExitCode, 0), nil
}

// exportCopy uses only the host-supplied destination. O_EXCL protects
// existing files, including input documents and symbolic links. With asZIP,
// the selected file and its original OS/2 EAs are saved in a ZIP archive.
func exportCopy(d *pm.Drive, spec string, asZIP bool) error {
    name, path, ok := strings.Cut(spec, "=")

    if !ok || name == "" || path == "" {
        return fmt.Errorf("expected -export C:\\guest-file=host-file")
    }

    key := d.VolumeFile(name)

    if !strings.HasPrefix(key, "C:\\") {
        return fmt.Errorf("file unavailable on virtual C: %q", name)
    }

    return exportVolumeFile(d, key, path, asZIP)
}
