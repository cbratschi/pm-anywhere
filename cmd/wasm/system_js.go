package main

import (
    "errors"
    "fmt"
    "io/fs"
    "maps"
    "slices"
    "strings"
    "syscall/js"

    "pmanywhere/internal/drivequota"
    pm "pmanywhere/runtime"
)

// saveSystem returns a structured-clone value for an explicit handoff to
// another WebAssembly instance. Paths are values rather than object keys.
// The host receives only C: and no open handles, host mappings or grants.
func saveSystem() any {
    image, err := guest.SnapshotSystem()

    if err != nil {
        return err.Error()
    }

    return systemImage(image)
}

// systemImage packs a deterministic sequence of guest-relative paths,
// bytes and status records. Copies remain independent of the guest heap.
func systemImage(image pm.VolumeImage) map[string]any {
    names := slices.Sorted(maps.Keys(image.Entries))
    entries := make([]any, 0, len(names) * sessionStride)

    for _, name := range names {
        entries = append(entries, name, sessionBytes(image.Entries[name]), sessionBytes(image.Status[name]))
    }

    return map[string]any{
        "entries":    entries,
        "rootStatus": sessionBytes(image.RootStatus),
    }
}

// transferBytes copies a single typed array only after checking its size.
// A forged length on a plain JavaScript object must not allocate guest space.
func transferBytes(value js.Value, limit int) ([]byte, error) {
    if value.Type() != js.TypeObject || !value.InstanceOf(js.Global().Get("Uint8Array")) ||
        value.Length() > limit {
        return nil, errors.New("invalid or oversized system drive data")
    }

    return bytesFrom(value), nil
}

// restoreSystem checks the transport bounds before handing the complete
// tree to the same workspace validator used by native programs.
func restoreSystem(drive *pm.Drive, snapshot js.Value) error {
    const maximumItems = drivequota.Files + drivequota.Directories

    if snapshot.Type() != js.TypeObject {
        return errors.New("expected a system drive snapshot")
    }

    entries := snapshot.Get("entries")

    if !js.Global().Get("Array").Call("isArray", entries).Bool() ||
        entries.Length() > maximumItems * sessionStride || entries.Length() % sessionStride != 0 {
        return errors.New("invalid system drive entries")
    }

    status, err := transferBytes(snapshot.Get("rootStatus"), pm.SessionStatusLimit)

    if err != nil {
        return err
    }

    image := pm.VolumeImage{
        Entries:    make(map[string][]byte),
        Status:     make(map[string][]byte),
        RootStatus: status,
    }
    remaining := drivequota.VolumeBytes

    for i := 0; i < entries.Length(); i += sessionStride {
        key := entries.Index(i)

        if key.Type() != js.TypeString {
            return errors.New("invalid system drive name")
        }

        name := key.String()

        if _, duplicate := image.Entries[name]; duplicate {
            return fmt.Errorf("duplicate system drive entry %q", name)
        }

        data, err := transferBytes(entries.Index(i + 1), min(remaining, drivequota.FileBytes))

        if err != nil {
            return err
        }

        record, err := transferBytes(entries.Index(i + sessionStatusOffset), pm.SessionStatusLimit)

        if err != nil {
            return err
        }

        remaining -= len(data)
        image.Entries[name] = data
        image.Status[name] = record
    }

    return drive.RestoreWorkspace(image)
}

// addSystemInputs accepts explicit relative names and original file bytes
// for C:. An import cannot replace an installed file, even by a case alias.
func addSystemInputs(drive *pm.Drive, inputs []js.Value) error {
    if len(inputs) % loadPair != 0 || len(inputs) / loadPair > drivequota.Files {
        return errors.New("expected name and data pairs for the system drive")
    }

    for i := 0; i < len(inputs); i += loadPair {
        if inputs[i].Type() != js.TypeString {
            return errors.New("expected a relative system drive path")
        }

        name := strings.ReplaceAll(inputs[i].String(), "\\", "/")

        if !fs.ValidPath(name) || strings.Contains(name, ":") || drive.HasPath(name) {
            return fmt.Errorf("invalid or duplicate system drive input %q", name)
        }

        data, err := transferBytes(inputs[i + 1], drivequota.FileBytes)

        if err != nil {
            return err
        }

        if _, err := drive.Put(name, data); err != nil {
            return err
        }
    }

    return nil
}

// populateSystem restores an optional completed boot and adds the requested
// files. Both steps must charge the same allocation units as the program.
func populateSystem(drive *pm.Drive, snapshot js.Value, inputs []js.Value) error {
    if err := configureFileSystem(drive); err != nil {
        return err
    }

    if !snapshot.IsUndefined() {
        if err := restoreSystem(drive, snapshot); err != nil {
            return err
        }
    }

    return addSystemInputs(drive, inputs)
}

// installedProgram prepares a new offline boot from an optional snapshot
// and user-supplied files. A PM launcher can hand its initial window to a
// related PM child. Guest commands require an explicit command mode.
// Each launch has fresh handles and permissions.
func installedProgram(selection js.Value, inputs []js.Value) (*pm.Machine, error) {
    name := launchOption(selection, "program")
    mode := launchOption(selection, "mode")

    graphical := mode == "pm" || mode == "pm-command"

    registered := !selection.Get("key").IsUndefined()

    prompt := mode == "prompt"

    if prompt && (registered || name != "" || len(inputs) != 0) {
        return nil, errors.New("open the shared command prompt without an application or imports")
    }

    if !prompt && !registered && (name == "" || !graphical && mode != "vio" && mode != "command") {
        return nil, errors.New("select an installed program and pm, pm-command, vio or command mode")
    }

    drive, err := pm.NewSystemDrive()

    if err != nil {
        return nil, err
    }

    defer drive.Close()

    if err := populateSystem(drive, selection.Get("system"), inputs); err != nil {
        return nil, err
    }

    if prompt {
        return startBrowserPrompt(drive, selection.Get("commandArchive"))
    }

    if registered {
        return workplaceLaunch(drive, selection)
    }

    m, err := drive.StartProgram(name, launchOption(selection, "arguments"))

    if err != nil {
        return nil, err
    }

    return prepareInstalled(m, graphical, mode == "command" || mode == "pm-command", selection)
}

// prepareInstalled applies the same media, terminal and guest command
// policy to direct and registered system launches. Close on setup failure.
func prepareInstalled(m *pm.Machine, graphical, commands bool, selection js.Value) (*pm.Machine, error) {
    var err error

    configureMedia(m)

    if !graphical {
        err = m.EnableWindowedTerminal()
    }

    if err == nil && commands {
        err = m.EnableCommandSession()

        if archive := selection.Get("commandArchive"); err == nil && !archive.IsUndefined() {
            err = attachCommandProcessor(m, archive)
        }
    }

    if err != nil {
        m.Close()

        return nil, err
    }

    return m, nil
}

// attachCommandProcessor builds PM Cmd from the bundled VP distribution.
// The archive and the executable never enter the saved virtual drive.
func attachCommandProcessor(m *pm.Machine, archive js.Value) error {
    image, err := browserCommandProcessor(archive)

    if err != nil {
        return err
    }

    return m.SetCommandProcessor(image)
}

// loadInstalled starts a new VIO or PM program in an otherwise idle engine.
// Preparing a failed launch leaves the previous completed drive available.
func loadInstalled(args []js.Value) any {
    const requestFields = 2 // Action and launch options precede the optional files.

    if len(args) < requestFields || args[1].Type() != js.TypeObject {
        return "missing system launch options"
    }

    if guest != nil && !guest.Stopped() {
        return "finish the current program before starting another"
    }

    next, err := installedProgram(args[1], args[requestFields:])

    if err != nil {
        return err.Error()
    }

    if guest != nil {
        guest.Close()
    }

    guest = next
    preparedKit, lastBitmap, lastPreview = nil, nil, nil
    editorLayout = pm.EditorLayout{}

    readMixer()

    if !guest.WindowedTerminal() {
        return startPresentation()
    }

    guest.EnableInteractiveScheduling()

    return advanceTerminal()
}

// advanceTerminal runs an installed VIO session until input, completion
// or a cooperative CPU yield. Return a VIO view on every resume.
func advanceTerminal() any {
    const idle = 0 // No key is injected by a continuation.

    if err := guest.TerminalKey(idle); err != nil {
        return err.Error()
    }

    view, err := terminalView()

    if err != nil {
        return err.Error()
    }

    return view
}
