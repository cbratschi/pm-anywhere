package main

import (
    "fmt"
    "image"
    "os"
    "path/filepath"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// systemIdentity separates an explicitly shared guest installation from
// ordinary profiles bound to the hash of one executable and its libraries.
const systemIdentity = "PM Anywhere shared OS/2 system"

// startInstalled opens only the selected system directory. With no program,
// the command creates the initial C: tree or imports files for a later boot.
// The positional program name is always resolved by the guest loader.
func startInstalled(o options) (int, error) {
    if o.workspaceDir != "" || o.example != "" || o.fileBrowser || o.starterFiles ||
        o.member != "" || o.libraryDir != "" || o.zipFolder || o.inspect || o.apis || o.audit != nil {
        return launchFailure, fmt.Errorf("-system-drive requires an installed guest name and uses its own C: and LIBPATH")
    }

    if len(o.rwMounts) != 0 {
        return launchFailure, fmt.Errorf("writable mounts require an application-specific -workspace")
    }

    if o.path == "" && (o.terminal || o.internet || o.guestArgs != "" || o.export != "" ||
        len(o.environment) != 0 || len(o.mounts) != 0 || o.initialSize != (image.Point{}) || o.stdin || o.trace) {
        return launchFailure, fmt.Errorf("select a guest program to use launch options with -system-drive")
    }

    if o.workplace && (o.path == "" || o.terminal || o.guestArgs != "" || len(o.mounts) != 0 ||
        o.internet || len(o.imports) != 0 || len(o.environment) != 0 || o.stdin) {
        return launchFailure, fmt.Errorf("a Workplace launch requires just a selection and an optional guest document")
    }

    if o.LiveDesktop && (!o.workplace || o.guestCommands || o.workplaceFile != "" ||
        o.headless || o.export != "" || o.commands != "") {
        return launchFailure, fmt.Errorf("a live desktop requires an interactive registered PM program without command access")
    }

    profile, drive, err := openSystemDrive(o.systemDir, o.storageOptions)

    if err != nil {
        return launchFailure, err
    }

    defer profile.Close()
    defer drive.Close()

    if err := importSystemFiles(drive, o.imports, o.importDir, profile.Existing()); err != nil {
        return launchFailure, err
    }

    if o.workspaceCommand {
        o.SharedDrive = true

        return o.runWorkspacePrompt(drive, profile)
    }

    if o.path == "" {
        if err := profile.Checkpoint(drive, false); err != nil {
            return launchFailure, err
        }

        return launchSuccess, nil
    }

    var m *pm.Machine

    if o.workplace {
        var selected pm.WorkplaceProgram

        if o.LiveDesktop {
            m, selected, err = drive.StartDesktopProgram(o.path, o.workplaceFile)

            if err == nil && selected.Terminal {
                m.Close()

                return launchFailure, fmt.Errorf("the live desktop requires a graphical PM program")
            }

            if err == nil {
                o.Desktop = liveController()
            }
        } else {
            m, selected, err = drive.StartWorkplaceProgram(o.path, o.workplaceFile)
        }

        o.terminal = selected.Terminal
    } else {
        m, err = drive.StartProgram(o.path, o.guestArgs)
    }

    if err != nil {
        return launchFailure, err
    }

    defer m.Close()

    if o.trace {
        m.Trace = os.Stderr
    }

    o.SharedDrive = true

    return runGuest(o, m, profile)
}

// openSystemDrive locks a single shared guest profile and restores its C:
// files and attributes. The caller owns the drive and profile on success.
// Keep host mappings out of both file management and launch.
func openSystemDrive(directory string, storage storageOptions) (*workspace.Profile, *pm.Drive, error) {
    profile, err := workspace.Open(directory, systemIdentity)

    if err != nil {
        return nil, nil, err
    }

    if len(profile.MountDescriptions()) != 0 {
        profile.Close()

        return nil, nil, fmt.Errorf("a shared system cannot inherit saved host mappings")
    }

    drive, err := pm.NewSystemDrive()

    if err != nil {
        profile.Close()

        return nil, nil, err
    }

    if err = storage.apply(drive, directory); err == nil {
        err = profile.Restore(drive)
    }

    if err != nil {
        drive.Close()
        profile.Close()

        return nil, nil, err
    }

    return profile, drive, nil
}

// importSystemFiles adds only explicitly selected files. An identical
// repeat is harmless and keeps the guest metadata. Never replace an
// installed file or a prior import with different bytes.
func importSystemFiles(drive *pm.Drive, files []string, directory string, existing bool) error {
    imported := make(map[string]bool)

    for _, file := range files {
        name, err := program.ImportPath(directory, filepath.Base(file))

        if err != nil {
            return err
        }

        key := drivequota.PathKey(name)

        if (existing || imported[key]) && drive.HasPath(name) {
            if err := checkExistingFile(drive, name, file); err != nil {
                return err
            }

            continue
        }

        if _, err := program.ImportInto(drive, file, directory); err != nil {
            return err
        }

        imported[key] = true
    }

    return nil
}

// checkExistingFile compares a repeated selection in bounded chunks.
// Preserve the existing guest entry and metadata when the bytes match.
func checkExistingFile(drive *pm.Drive, name, path string) error {
    var views hostfile.Scope

    defer views.Close()

    previous, err := drive.SnapshotFileIn(name, &views)

    if err != nil {
        return err
    }

    file, err := os.Open(path)

    if err != nil {
        return err
    }

    defer file.Close()

    equal, err := hostfile.Equal(file, previous)

    if err != nil {
        return err
    }

    if !equal {
        return fmt.Errorf("a different guest file already exists at %s", name)
    }

    return nil
}
