package main

import (
    "context"
    "fmt"
    "path/filepath"
    "strings"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/installkit"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// systemSelection binds a launcher action to a guest object. The guest
// startup directory and arguments stay inside the OS/2 loader.
type systemSelection struct {
    key, document string
}

// sharedDirectory isolates the installed system from per-program workspaces.
func sharedDirectory(base string) string {
    return filepath.Join(base, workspace.SharedDirectory)
}

// installedApp maps a live WPProgram to a Programs entry. It has no
// application-specific workspace or host executable path.
func installedApp(program pm.WorkplaceProgram, document string) launcherApp {
    return launcherApp{
        key:       "installed-" + program.Key,
        name:      program.Title,
        detail:    program.Executable,
        transient: true,
        terminal:  program.Terminal,
        installed: &systemSelection{
            key:      program.Key,
            document: document,
        },
    }
}

// installedChoices rebuilds the dynamic part of the launcher after the
// guest releases its lock. Reading the catalog never creates a new drive.
func installedChoices(
    base string,
    storage storageOptions,
    available map[string]launcherApp,
) ([]desktop.ApplicationChoice, error) {
    const noPinnedPackage = 0 // Installed program sizes come from the guest executable itself.

    directory := sharedDirectory(base)

    if !workspace.ProfileInitialized(directory) {
        return nil, nil
    }

    profile, drive, err := openSystemDrive(directory, storage)

    if err != nil {
        return nil, err
    }

    defer profile.Close()
    defer drive.Close()

    programs, err := installkit.Programs(drive, "")

    if err != nil {
        return nil, err
    }

    var choices []desktop.ApplicationChoice

    for _, program := range programs {
        app := installedApp(program, "")

        if _, exists := available[app.key]; exists {
            continue
        }

        available[app.key] = app

        choice := desktop.ApplicationChoice{
            Key:      app.key,
            Name:     app.name,
            Detail:   app.detail,
            Shared:   true,
            Features: program.Folder,
            Status:   launcherWorkspaceStatus(app, base),
            Tags:     "Shared C:",
        }

        var files hostfile.Scope

        if data, err := drive.SnapshotFileIn(program.Executable, &files); err == nil {
            if guest, err := pm.Load(data); err == nil {
                choice.Icon = guest.OriginalApplicationIcon()
            }

            choice.Updated, choice.Size, choice.SizeBytes = launcherDateAndSize("", "", data, noPinnedPackage)
        }

        files.Close()

        choices = append(choices, choice)
    }

    return choices, nil
}

// installerOffer binds one button to the fixed archive the drive needs.
// Both setup and package installation use the normal guest Open action.
func installerOffer(item installkit.Archive) desktop.SystemOffer {
    offer := desktop.SystemOffer{
        Button: "Install 4OS/2…",
        Hint:   "WarpIN · " + item.Title,
        Load: func(ctx context.Context) ([]byte, error) {
            archive, err := catalog.Download(ctx, "", item.Key)

            return archive.Data, err
        },
    }

    if item.Setup() {
        offer.Button = "Set up WarpIN…"
        offer.Hint = "4OS/2 requires " + item.Title
    }

    return offer
}

// manageSystemDrive imports explicitly selected copies and resolves objects
// under the profile lock. Return before starting a separate guest process so
// it can reacquire the lock and validate the selected object. Request a
// catalog refresh only after an import or registration changes the drive.
func manageSystemDrive(base, theme string, storage storageOptions, changed func()) (launcherApp, error) {
    profile, drive, err := openSystemDrive(sharedDirectory(base), storage)

    if err != nil {
        return launcherApp{}, err
    }

    defer profile.Close()
    defer drive.Close()

    selected := ""

    for {
        var files []desktop.WorkspaceFile

        sizes := drive.FileSizes()

        for _, name := range drive.Names() {
            if strings.HasPrefix(name, "C:\\") {
                files = append(files, desktop.WorkspaceFile{Name: name, Size: sizes[name]})
            }
        }

        item, err := installkit.Next(drive)

        if err != nil {
            return launcherApp{}, err
        }

        offer := installerOffer(item)
        actions := desktop.FileActions{
            Export: func(names []string, target string, zip bool) error {
                return exportVolumeFiles(drive, names, target, zip)
            },
        }
        choice, err := desktop.SelectSystemFile(theme, "", selected, files, offer, actions)

        if err != nil {
            return launcherApp{}, err
        }

        switch choice.Action {
            case "cancel":
                return launcherApp{}, nil

            case "download":
                selected, err = installkit.Stage(drive, item.Key, choice.Archive)

                if err != nil {
                    desktop.Alert(err.Error())

                    continue
                }

                if err := profile.Checkpoint(drive, false); err != nil {
                    return launcherApp{}, err
                }

                return selectHandler(drive, theme, selected)

            case "import":
                if err := importSystemFiles(drive, choice.Files, "", true); err != nil {
                    return launcherApp{}, err
                }

                selected, _ = program.ImportPath("", filepath.Base(choice.Files[0]))

            case "register":
                selected = files[choice.Row].Name

                if err := drive.RegisterWorkplaceProgram(selected, choice.Title); err != nil {
                    desktop.Alert(err.Error())

                    continue
                }

            case "open":
                selected = files[choice.Row].Name
                app, err := selectHandler(drive, theme, selected)

                if err != nil {
                    desktop.Alert(err.Error())

                    continue
                }

                if app.installed == nil {
                    continue
                }

                return app, nil
        }

        if err := profile.Checkpoint(drive, false); err != nil {
            return launcherApp{}, err
        }

        changed()
    }
}

// selectHandler never guesses between multiple registered programs. A
// selected EXE needs no association, including on the first installation.
func selectHandler(drive *pm.Drive, theme, document string) (launcherApp, error) {
    programs, err := drive.WorkplacePrograms(document)

    if err != nil {
        return launcherApp{}, err
    }

    if len(programs) == 0 {
        return launcherApp{}, fmt.Errorf("no installed program is associated with %s", document)
    }

    program := programs[0]

    if len(programs) > 1 {
        var labels []desktop.WorkspaceFile

        for _, entry := range programs {
            labels = append(labels, desktop.WorkspaceFile{Name: entry.Title + " — " + entry.Executable})
        }

        choice, err := desktop.SelectSystemFile(theme, document, "", labels, desktop.SystemOffer{})

        if err != nil || choice.Action == "cancel" {
            return launcherApp{}, err
        }

        program = programs[choice.Row]
    }

    return installedApp(program, document), nil
}
