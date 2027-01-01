package main

import (
    "encoding/json"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
)

// launcherSettingsFile stores native preferences separately from guest profiles.
const (
    launcherSettingsFile  = "launcher-settings.json"
    launcherProgramsFile  = "launcher-programs.json"
    maxRegisteredPrograms = 256 // Bounded local program catalog.
)

// Create private storage and exports with access limited to the owner.
const (
    launcherFolderMode = 0700 // Searchable settings and cache directories.
    exportFileMode     = 0600 // User-selected copies of saved guest files.
)

// launcherSettings holds only supported persistent display preferences.
type launcherSettings struct {
    Theme, Language string
}

// loadLauncherSettings reads saved preferences; an invalid file is reported,
// never silently replaced.
func loadLauncherSettings(base string, defaults desktop.Options) (desktop.Options, error) {
    raw, err := program.ReadFileInRoot(base, launcherSettingsFile)

    if os.IsNotExist(err) {
        return defaults, nil
    }

    if err != nil {
        return defaults, err
    }

    var saved launcherSettings

    if err = json.Unmarshal(raw, &saved); err != nil {
        return defaults, err
    }

    defaults.Theme, defaults.Language = saved.Theme, saved.Language

    return defaults, defaults.Validate()
}

// saveLauncherSettings writes validated settings using an atomic replacement.
func saveLauncherSettings(base string, opts desktop.Options) error {
    if err := opts.Validate(); err != nil {
        return err
    }

    return saveLauncherJSON(base, launcherSettingsFile, launcherSettings{Theme: opts.Theme, Language: opts.Language})
}

// saveLauncherJSON atomically replaces host-only launcher metadata.
func saveLauncherJSON(base, filename string, value any) error {
    if err := os.MkdirAll(base, launcherFolderMode); err != nil {
        return err
    }

    raw, err := json.Marshal(value)

    if err != nil {
        return err
    }

    f, err := os.CreateTemp(base, ".launcher-")

    if err != nil {
        return err
    }

    defer os.Remove(f.Name())

    if _, err = f.Write(raw); err == nil {
        err = f.Sync()
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return err
    }

    return os.Rename(f.Name(), filepath.Join(base, filename))
}

// manageLauncherWorkspace holds the guest's existing profile lock while
// managing saved documents and mount choices. Never syncs backing host files.
func manageLauncherWorkspace(dir, name, action, theme string) error {
    profile, err := workspace.OpenPrepared(dir)

    if os.IsNotExist(err) {
        return fmt.Errorf("launch %s once and close it to create its saved workspace", name)
    }

    if err != nil {
        return err
    }

    defer profile.Close()

    var views hostfile.Scope

    defer views.Close()

    for {
        drive, warnings, err := profile.Preview()

        if err != nil {
            return err
        }

        files := drive.Names()
        sizes := drive.FileSizes()

        var rows []desktop.WorkspaceFile

        for _, file := range files {
            rows = append(rows, desktop.WorkspaceFile{Name: file, Size: sizes[file]})
        }

        var mounts []desktop.LauncherMount

        for _, m := range profile.MountDescriptions() {
            mounts = append(mounts, desktop.LauncherMount{
                Letter:    m.Letter,
                Folder:    m.Folder,
                ReadWrite: m.ReadWrite,
                Pending:   m.Pending,
            })
        }

        notices := make([]string, len(warnings))

        for i, warning := range warnings {
            notices[i] = warning.Error()
        }

        action, err := desktop.ManageWorkspace(
            name,
            rows,
            mounts,
            profile.NeedsNativeMigration(),
            profile.Prepared(),
            action == "mount-workspace",
            strings.Join(notices, "\n"),
            theme,
        )

        if err != nil {
            drive.Close()

            return err
        }

        if action == "cancel" {
            drive.Close()

            return nil
        }

        kind, remainder, _ := strings.Cut(action, " ")

        switch kind {
            case "import", "importZIP":
                var data []byte

                basename := filepath.Base(remainder)

                if strings.ContainsAny(basename, "\\/:") || basename == "." || basename == ".." {
                    err = fmt.Errorf("file name is not a valid OS/2 import name")

                    break
                }

                if kind == "importZIP" {
                    data, err = program.ReadFile(remainder)
                } else {
                    data, err = views.Open(remainder)
                }

                if err != nil {
                    break
                }

                if kind == "importZIP" {
                    err = profile.ImportZIP(basename, data)
                } else {
                    err = profile.ImportFile("C:\\IMPORT\\" + basename, data)
                }

            case "export", "exportZIP":
                index, dest, _ := strings.Cut(remainder, " ")

                var row int

                if _, err = fmt.Sscanf(index, "%d", &row); err == nil && row >= 0 && row < len(files) {
                    err = exportVolumeFile(drive, files[row], dest, kind == "exportZIP")
                } else {
                    err = fmt.Errorf("invalid file selection")
                }

            case "view":
                var row int

                if _, err = fmt.Sscanf(remainder, "%d", &row); err == nil && row >= 0 && row < len(files) {
                    var data []byte

                    data, err = drive.SnapshotFileIn(files[row], &views)

                    if err == nil {
                        err = desktop.ViewWorkspaceFile(files[row], data, theme)
                    }
                } else {
                    err = fmt.Errorf("invalid file selection")
                }

            case "mount":
                letter, modePath, _ := strings.Cut(remainder, " ")
                mode, folder, _ := strings.Cut(modePath, " ")
                err = profile.RememberMount(letter, folder, mode == "rw")

            case "forget":
                err = profile.ForgetMount(remainder)

            case "migrate":
                if err = profile.MigrateNative(); err == nil {
                    var folder string

                    folder, err = profile.NativeDirectory()

                    if err == nil {
                        err = showHostFolder(folder)
                    }
                }

            case "show":
                var folder string

                folder, err = profile.NativeDirectory()

                if err == nil {
                    err = showHostFolder(folder)
                }

            case "showMount":
                var folder string

                folder, err = profile.MountDirectory(remainder)

                if err == nil {
                    err = showHostFolder(folder)
                }

            default:
                err = fmt.Errorf("unknown workspace action")
        }

        drive.Close()
        views.Close()

        if err != nil {
            desktop.Alert(err.Error())
        }
    }
}

// exportLauncherFile creates a new host file only. The manager never
// overwrites an existing document or follows an existing symlink.
func exportLauncherFile(path string, data []byte) error {
    return createExport(path, func(file *os.File) error {
        return hostfile.WriteSnapshot(file, data)
    })
}

// createExport publishes to a new user-selected file. A failed transfer
// removes only the new file, never a replacement at the same path.
func createExport(path string, write func(*os.File) error) error {
    f, err := os.OpenFile(path, os.O_WRONLY | os.O_CREATE | os.O_EXCL, exportFileMode)

    if err != nil {
        return err
    }

    opened, err := f.Stat()

    if err == nil {
        err = write(f)
    }

    if err == nil {
        err = f.Sync()
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil && opened != nil {
        if current, statErr := os.Lstat(path); statErr == nil && os.SameFile(opened, current) {
            os.Remove(path)
        }
    }

    return err
}

// showHostFolder opens only an explicitly selected real host directory in
// the platform's file manager, never an arbitrary guest-supplied command.
func showHostFolder(folder string) error {
    info, err := os.Stat(folder)

    if err != nil || !info.IsDir() {
        return fmt.Errorf("folder unavailable: %s", folder)
    }

    switch runtime.GOOS {
        case "darwin":
            return exec.Command("/usr/bin/open", "-a", "Finder", folder).Run()

        case "windows":
            command := exec.Command("explorer.exe", folder)

            if err := command.Start(); err != nil {
                return err
            }

            go command.Wait()

            return nil

        default:
            command := exec.Command("xdg-open", folder)

            if err := command.Start(); err != nil {
                return err
            }

            go command.Wait()

            return nil
    }
}

// showLauncherStorage reveals the workspace directory or verified package
// cache, creating the private directory only on an explicit user action.
func showLauncherStorage(base, action string) error {
    folder := base

    if action == "show-cache" {
        var err error

        folder, err = catalog.CacheDirectory()

        if err != nil {
            return err
        }
    }

    if err := os.MkdirAll(folder, launcherFolderMode); err != nil {
        return err
    }

    return showHostFolder(folder)
}

// revealWorkspace asks the file manager to open the verified C directory
// without rebuilding or raising the launcher. No new profile is created.
func revealWorkspace(dir string) error {
    profile, err := workspace.OpenSaved(dir)

    if os.IsNotExist(err) {
        return fmt.Errorf("launch the program once and close it to create its C drive")
    }

    if err != nil {
        return err
    }

    folder, err := profile.NativeDirectory()

    profile.Close()

    if err != nil {
        return err
    }

    return showHostFolder(folder)
}

// migrateSavedWorkspace converts only the selected closed profile. The
// workspace implementation locks it and verifies the exact legacy backup.
func migrateSavedWorkspace(dir string) error {
    profile, err := workspace.OpenSaved(dir)

    if err != nil {
        return err
    }

    defer profile.Close()

    return profile.MigrateNative()
}
