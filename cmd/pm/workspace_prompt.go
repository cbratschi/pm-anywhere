package main

import (
    "fmt"
    "os"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/vp"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// validateWorkspaceCommand keeps interpreter authority separate from the
// selected application. A first private launch can still supply its package
// and example files. Subsequent visits require only the profile directory.
func (o options) validateWorkspaceCommand() error {
    if (o.workspaceDir != "") == (o.systemDir != "") ||
        o.workplace || o.guestCommands || o.LiveDesktop || o.terminal || o.internet ||
        o.headless || o.stdin || o.apis || o.inspect || o.audit != nil ||
        o.export != "" || o.guestArgs != "" || o.libraryDir != "" ||
        len(o.mounts) != 0 || len(o.rwMounts) != 0 || len(o.environment) != 0 {
        return fmt.Errorf("use -cmd with one workspace or system drive and no extra permissions")
    }

    if o.systemDir != "" && o.path != "" {
        return fmt.Errorf("start the installed program from the command prompt")
    }

    if o.path == "" && !o.fileBrowser && !o.bitmap &&
        (len(o.imports) != 0 || o.importDir != "" || o.starterFiles || o.member != "") {
        return fmt.Errorf("open the workspace before adding files")
    }

    return nil
}

// openSavedPrompt reopens the selected profile under its normal lock. The
// user can inspect files even when the original package is unavailable.
func (o options) openSavedPrompt() (int, error) {
    profile, err := workspace.OpenSaved(o.workspaceDir)

    if err != nil {
        return launchFailure, err
    }

    defer profile.Close()

    if profile.Prepared() {
        return launchFailure, fmt.Errorf("choose the program in Files & Drives to initialize its workspace")
    }

    drive := pm.NewDrive()

    defer drive.Close()

    if err := o.storageOptions.apply(drive, o.workspaceDir); err != nil {
        return launchFailure, err
    }

    if err := profile.Restore(drive); err != nil {
        return launchFailure, err
    }

    o.Workspace = &desktop.WorkspaceOptions{MountFolder: profile.MountFolder, Sync: profile.Checkpoint}

    for _, failure := range profile.RestoreMounts(drive) {
        o.Workspace.MountWarnings = append(o.Workspace.MountWarnings, failure.Error())
    }

    return o.runWorkspacePrompt(drive, profile)
}

// runWorkspacePrompt opens the same protected command image on a saved
// or newly initialized drive. Only the outer session checkpoints it.
func (o options) runWorkspacePrompt(drive *pm.Drive, profile *workspace.Profile) (int, error) {
    executable, err := os.Executable()

    if err != nil {
        return launchFailure, err
    }

    image, err := vp.LocalCommandProcessor(program.DataRoot(executable))

    if err != nil {
        return launchFailure, err
    }

    prompt, err := drive.StartCommandPrompt(image)

    if err != nil {
        return launchFailure, err
    }

    defer prompt.Close()

    o.terminal = true

    return runGuest(o, prompt, profile)
}
