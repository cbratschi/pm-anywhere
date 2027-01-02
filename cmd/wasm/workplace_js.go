package main

import (
    "errors"
    "strings"
    "syscall/js"

    "pmanywhere/internal/installkit"
    pm "pmanywhere/runtime"
)

// workplaceRows exposes only display data and a key to the desktop. Neither
// arguments nor permissions come back from the browser's program list.
func workplaceRows(drive *pm.Drive, document string) ([]any, error) {
    programs, err := installkit.Programs(drive, document)

    if err != nil {
        return nil, err
    }

    rows := make([]any, 0, len(programs))

    for _, program := range programs {
        rows = append(rows, map[string]any{
            "key":        program.Key,
            "title":      program.Title,
            "folder":     program.Folder,
            "executable": program.Executable,
            "terminal":   program.Terminal,
        })
    }

    return rows, nil
}

// workplaceImage keeps the desktop catalog in the same transaction as the
// guest files. No guest handles, host paths or permissions are serialized.
func workplaceImage(drive *pm.Drive, image pm.VolumeImage) any {
    programs, err := workplaceRows(drive, "")

    if err != nil {
        return err.Error()
    }

    return map[string]any{"system": systemImage(image), "programs": programs}
}

// saveWorkplace returns a completed system drive only. A fault, abandoned
// window or active session must never replace the last desktop checkpoint.
func saveWorkplace() any {
    image, err := guest.SnapshotSystem()

    if err != nil {
        return err.Error()
    }

    return workplaceImage(guest.Drive, image)
}

// workplaceAction inspects a private copy without running a guest. Imports
// and explicit program registrations return a replacement only on success.
func workplaceAction(args []js.Value) any {
    const requestFields = 2 // Action and options precede optional file pairs.

    if len(args) < requestFields || args[1].Type() != js.TypeObject {
        return "missing Workplace options"
    }

    drive, err := pm.NewSystemDrive()

    if err != nil {
        return err.Error()
    }

    defer drive.Close()

    request := args[1]
    inputs := args[requestFields:]

    if err := populateSystem(drive, request.Get("system"), inputs); err != nil {
        return err.Error()
    }

    if key := launchOption(request, "installer"); key != "" {
        return stageInstaller(drive, key, request.Get("archive"))
    }

    register := launchOption(request, "register")

    if register != "" {
        if err := drive.RegisterWorkplaceProgram(register, launchOption(request, "title")); err != nil {
            return err.Error()
        }
    }

    if register != "" || len(inputs) != 0 {
        image, err := drive.SnapshotVolume("C")

        if err != nil {
            return err.Error()
        }

        return workplaceImage(drive, image)
    }

    if document := launchOption(request, "document"); document != "" {
        rows, err := workplaceRows(drive, document)

        if err != nil {
            return err.Error()
        }

        return map[string]any{"handlers": rows}
    }

    var files []any

    for _, name := range drive.Names() {
        if strings.HasPrefix(name, "C:\\") {
            files = append(files, name)
        }
    }

    listing := map[string]any{"files": files}

    if request.Get("catalog").Truthy() {
        item, err := installkit.Next(drive)

        if err != nil {
            return err.Error()
        }

        listing["installer"] = map[string]any{
            "key":    item.Key,
            "name":   item.Title,
            "file":   item.File,
            "bytes":  item.Size,
            "sha256": item.SHA256,
            "setup":  item.Setup(),
        }
    }

    return listing
}

// stageInstaller checks the bounded transfer against the current guest's
// associations and returns an uncommitted drive and the selected guest path.
func stageInstaller(drive *pm.Drive, key string, archive js.Value) any {
    item, ok := installkit.Lookup(key)

    if !ok {
        return "unknown installer"
    }

    data, err := transferBytes(archive, item.Size)

    if err != nil {
        return err.Error()
    }

    selected, err := installkit.Stage(drive, key, data)

    if err != nil {
        return err.Error()
    }

    image, err := drive.SnapshotVolume("C")

    if err != nil {
        return err.Error()
    }

    return map[string]any{"change": workplaceImage(drive, image), "selected": selected}
}

// workplaceLaunch resolves a selected object against the loaded profile.
// Only an explicit boolean from this launch can allow guest commands.
func workplaceLaunch(drive *pm.Drive, selection js.Value) (*pm.Machine, error) {
    key := launchOption(selection, "key")

    if key == "" {
        return nil, errors.New("expected a Workplace object key")
    }

    m, program, err := drive.StartWorkplaceProgram(key, launchOption(selection, "document"))

    if err != nil {
        return nil, err
    }

    commands := selection.Get("commands")

    return prepareInstalled(m, !program.Terminal, commands.Type() == js.TypeBoolean && commands.Bool(), selection)
}
