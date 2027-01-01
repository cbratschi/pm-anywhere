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

    profile, err := workspace.Open(o.systemDir, systemIdentity)

    if err != nil {
        return launchFailure, err
    }

    defer profile.Close()

    if len(profile.MountDescriptions()) != 0 {
        return launchFailure, fmt.Errorf("a shared system cannot inherit saved host mappings")
    }

    drive, err := pm.NewSystemDrive()

    if err != nil {
        return launchFailure, err
    }

    defer drive.Close()

    if err := o.storageOptions.apply(drive, o.systemDir); err != nil {
        return launchFailure, err
    }

    if err := profile.Restore(drive); err != nil {
        return launchFailure, err
    }

    if err := importSystemFiles(drive, o.imports, o.importDir, profile.Existing()); err != nil {
        return launchFailure, err
    }

    if o.path == "" {
        if err := profile.Checkpoint(drive, false); err != nil {
            return launchFailure, err
        }

        return launchSuccess, nil
    }

    m, err := drive.StartProgram(o.path, o.guestArgs)

    if err != nil {
        return launchFailure, err
    }

    defer m.Close()

    if o.trace {
        m.Trace = os.Stderr
    }

    return runGuest(o, m, profile)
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
