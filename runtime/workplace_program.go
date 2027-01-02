package pm

import (
    "crypto/sha256"
    "fmt"
    "slices"
    "strings"
    "unicode"

    "pmanywhere/internal/hostfile"
)

// WorkplaceProgram describes a guest launch on one system drive. The host
// may display these strings, but must launch by Key on the same drive.
// A program object never conveys command, network or host file permissions.
type WorkplaceProgram struct {
    Key        string
    Title      string
    Folder     string
    Executable string
    Directory  string
    Arguments  string
    Terminal   bool
}

// installedShell reads the current guest profile without starting a CPU.
// Reload on every request so an installer can replace or remove objects.
func (d *Drive) installedShell() (*Machine, error) {
    settings, err := d.bootSettings()

    if err != nil {
        return nil, err
    }

    shell := &Machine{Drive: d.processDrive(), Presentation: newPresentation()}
    shell.process.boot = &settings
    shell.process.profiles.user = settings.userINI
    shell.process.profiles.system = settings.systemINI

    values, rc := shell.loadProfile(settings.userINI)

    if rc != rcOK {
        return nil, fmt.Errorf("cannot read guest user profile %s", settings.userINI)
    }

    shell.restoreWorkplace(values)

    return shell, nil
}

// RegisterWorkplaceProgram creates a WPProgram for an explicitly selected
// LX file. Leave association setup and replacement of existing objects to
// the guest shell APIs. A second registration cannot overwrite an installer.
func (d *Drive) RegisterWorkplaceProgram(name, title string) error {
    m, err := d.installedShell()

    if err != nil {
        return err
    }

    executable := m.Drive.resolve(name)
    title = strings.TrimSpace(title)

    if title == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 ||
        strings.ContainsAny(executable, ";\"") || !guestPathFits(title) {
        return fmt.Errorf("invalid program title or executable path")
    }

    if _, err := m.Drive.programKind(executable); err != nil {
        return err
    }

    setup := "EXENAME=" + executable + ";STARTUPDIR=" + parentDir(executable)

    if m.createWorkplaceObject(wpProgram, title, setup, "<WP_APPSFOLDER>", coFailIfExists) == nullHandle {
        return fmt.Errorf("cannot register %q in Installed Software; check the title and guest profile", title)
    }

    return nil
}

// programKind checks the executable header only. Do not link libraries,
// allocate the LX image or start a program while building the catalog.
func (d *Drive) programKind(executable string) (int, error) {
    if !strings.HasPrefix(executable, "C:\\") || !strings.HasSuffix(executable, ".EXE") || d.fileSize(executable) == 0 {
        return 0, fmt.Errorf("select an installed OS/2 executable on C:")
    }

    var views hostfile.Scope

    defer views.Close()

    data, err := d.fileView(executable, &views)

    if err != nil {
        return 0, err
    }

    kind, err := lxAppType(data)

    if err != nil || kind & appDLL != 0 {
        return 0, fmt.Errorf("%s is not an OS/2 LX program", executable)
    }

    return kind, nil
}

// WorkplacePrograms lists distinct launches in stable shell order. Manual
// and installer-created shortcuts can point to the same program in different
// folders. Keep their original keys valid and preserve distinct arguments,
// startup directories, window modes and document associations.
func (d *Drive) WorkplacePrograms(document string) ([]WorkplaceProgram, error) {
    rows, err := d.workplaceObjects(document)

    if err != nil {
        return nil, err
    }

    seen := make(map[WorkplaceProgram]bool, len(rows))
    visible := rows[:0]

    for _, row := range rows {
        launch := row
        launch.Key = ""
        launch.Folder = ""

        if !seen[launch] {
            seen[launch] = true
            visible = append(visible, row)
        }
    }

    return visible, nil
}

// workplaceObjects resolves every live WPProgram, including aliases. A
// selected EXE needs no prior registration. A document requires a matching
// association. All paths are guest paths.
func (d *Drive) workplaceObjects(document string) ([]WorkplaceProgram, error) {
    m, err := d.installedShell()

    if err != nil {
        return nil, err
    }

    if document != "" {
        document = m.Drive.resolve(document)

        if !strings.HasPrefix(document, "C:\\") || !m.Drive.HasPath(document) || m.Drive.dirs[document] ||
            strings.ContainsRune(document, '"') || strings.IndexFunc(document, unicode.IsControl) >= 0 {
            return nil, fmt.Errorf("select a document on the shared C: drive")
        }

        if strings.HasSuffix(document, ".EXE") {
            kind, err := m.Drive.programKind(document)

            if err != nil {
                return nil, err
            }

            row := WorkplaceProgram{
                Title:      fileLeaf(document),
                Executable: document,
                Directory:  parentDir(document),
                Terminal:   kind != app32Bit | windowAPI,
            }
            row.Key = row.identity(nullHandle)

            return []WorkplaceProgram{row}, nil
        }
    }

    return m.associatedPrograms(document), nil
}

// HasWorkplaceHandler checks a proposed document name before a download.
// It requires a live registered program, but never creates a placeholder
// or grants a launch. WorkplacePrograms validates the actual file later.
func (d *Drive) HasWorkplaceHandler(document string) (bool, error) {
    document = d.resolve(document)

    if !strings.HasPrefix(document, "C:\\") || d.dirs[document] || strings.HasSuffix(document, ".EXE") ||
        strings.ContainsRune(document, '"') || strings.IndexFunc(document, unicode.IsControl) >= 0 {
        return false, fmt.Errorf("invalid shared drive document")
    }

    m, err := d.installedShell()

    if err != nil {
        return false, err
    }

    return len(m.associatedPrograms(document)) != 0, nil
}

// associatedPrograms resolves the shell's filters and types in display order.
// An empty name requests all installed program objects.
func (m *Machine) associatedPrograms(document string) []WorkplaceProgram {
    var programs []WorkplaceProgram

    kinds := make(map[string]int)
    types := m.Drive.workplaceTypes(document)

    for handle, obj := range m.workplace {
        if obj.class != wpProgram || document != "" && !obj.associates(document, types) {
            continue
        }

        program, ok := m.workplaceProgram(handle, obj, document, kinds)

        if ok {
            programs = append(programs, program)
        }
    }

    slices.SortFunc(programs, func(a, b WorkplaceProgram) int {
        if a.Title == b.Title {
            return strings.Compare(a.Key, b.Key)
        }

        return strings.Compare(a.Title, b.Title)
    })

    return programs
}

// identity binds a selection to the resolved target, arguments and metadata.
// Reuse of a deleted HOBJECT cannot silently redirect an old selection.
func (p WorkplaceProgram) identity(handle int) string {
    data := fmt.Sprintf(
        "%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%t",
        handle,
        p.Title,
        p.Folder,
        p.Executable,
        p.Directory,
        p.Arguments,
        p.Terminal,
    )

    return fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

// workplaceProgram resolves one program object using its own startup
// directory. A bad object must not disturb other programs on the drive.
func (m *Machine) workplaceProgram(
    handle int,
    obj *workplaceObject,
    document string,
    kinds map[string]int,
) (WorkplaceProgram, bool) {
    fields := obj.properties
    d := m.Drive
    cwd := d.cwd['C']

    defer func() {
        d.cwd['C'] = cwd
    }()

    dir := fields["STARTUPDIR"]

    if dir == "" {
        dir = "C:\\"
    }

    dir = d.resolve(dir)

    if !strings.HasPrefix(dir, "C:\\") || !d.dirs[dir] {
        return WorkplaceProgram{}, false
    }

    d.cwd['C'] = strings.ReplaceAll(strings.TrimPrefix(dir, "C:\\"), "\\", "/")
    name := fields["EXENAME"]

    if name == "" {
        return WorkplaceProgram{}, false
    }

    if !strings.HasSuffix(strings.ToUpper(name), ".EXE") {
        name += ".EXE"
    }

    executable := d.installedFile(name, ".;" + m.process.boot.path)

    if executable == "" {
        return WorkplaceProgram{}, false
    }

    kind, seen := kinds[executable]

    if !seen {
        kind, _ = d.programKind(executable)
        kinds[executable] = kind
    }

    if kind & app32Bit == 0 {
        return WorkplaceProgram{}, false
    }

    terminal := kind != app32Bit | windowAPI

    switch strings.ToUpper(fields["PROGTYPE"]) {
        case "", "DEFAULT":
            //use the executable's LX application type

        case "PM":
            terminal = false

        case "WINDOWABLEVIO", "FULLSCREEN":
            terminal = true

        default:
            return WorkplaceProgram{}, false
    }

    args, ok := workplaceArguments(fields["PARAMETERS"], document)

    if !ok {
        return WorkplaceProgram{}, false
    }

    row := WorkplaceProgram{
        Title:      strings.Join(strings.Fields(strings.ReplaceAll(fields["TITLE"], "^", " ")), " "),
        Folder:     obj.path,
        Executable: executable,
        Directory:  dir,
        Arguments:  args,
        Terminal:   terminal,
    }
    row.Key = row.identity(handle)

    return row, row.Title != ""
}

// StartWorkplaceProgram validates a selection against the current guest
// profile, then starts only that target. The returned descriptor tells the
// host which presentation to enable. No command interpreter is granted.
func (d *Drive) StartWorkplaceProgram(key, document string) (*Machine, WorkplaceProgram, error) {
    rows, err := d.workplaceObjects(document)

    if err != nil {
        return nil, WorkplaceProgram{}, err
    }

    for _, row := range rows {
        if row.Key != key {
            continue
        }

        drive := d.processDrive()
        drive.cwd['C'] = strings.ReplaceAll(strings.TrimPrefix(row.Directory, "C:\\"), "\\", "/")
        m, err := drive.StartProgram(row.Executable, row.Arguments)

        return m, row, err
    }

    return nil, WorkplaceProgram{}, fmt.Errorf("the Workplace selection changed or is unavailable")
}
