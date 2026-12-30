package main

import (
    "crypto/sha256"
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "slices"
    "strings"

    "pmanywhere/internal/desktop"
    "pmanywhere/program"
)

// programLocation records an explicitly selected host path and, for a
// multi-program ZIP or a folder installation, its exact archive entry.
// No executable, guest data or extended attributes belong in this file.
type programLocation struct {
    Path      string
    Member    string
    ZIPFolder bool
}

// valid checks the saved selection without requiring an external volume
// to be attached. Missing originals retain access to their saved files.
func (p programLocation) valid() bool {
    if !filepath.IsAbs(p.Path) || strings.Contains(p.Path, "\x00") {
        return false
    }

    switch strings.ToLower(filepath.Ext(p.Path)) {
        case ".exe":
            return p.Member == "" && !p.ZIPFolder

        case ".zip":
            if p.Member == "" {
                return !p.ZIPFolder
            }

            return program.ValidArchiveProgram(p.Member)
    }

    return false
}

// application preserves path-only workspace keys. The NUL separator
// cannot occur in a host path or a valid archive member. Distinct members
// and folder installations get independent drives, favorites and usage.
func (p programLocation) application() launcherApp {
    identity := p.Path
    name := filepath.Base(p.Path)
    detail := "Locally added OS/2 program"

    if p.Member != "" {
        identity += fmt.Sprintf("\x00%s\x00%t", p.Member, p.ZIPFolder)
        detail = name + " · " + p.Member
        name = filepath.Base(strings.ReplaceAll(p.Member, "\\", "/"))

        if p.ZIPFolder {
            detail += " · ZIP folder"
        }
    }

    return launcherApp{
        key:       fmt.Sprintf("program-%x", sha256.Sum256([]byte(identity))),
        archive:   p.Path,
        member:    p.Member,
        transient: program.IsHelpFile(p.Path),
        zipFolder: p.ZIPFolder,
        name:      name,
        detail:    detail,
    }
}

// loadRegisteredPrograms accepts the original path list and explicit
// member records. Reading the catalog never converts a saved workspace.
func loadRegisteredPrograms(base string) ([]programLocation, error) {
    data, err := program.ReadFileInRoot(base, launcherProgramsFile)

    if os.IsNotExist(err) {
        return nil, nil
    }

    if err != nil {
        return nil, err
    }

    var records []json.RawMessage

    if err = json.Unmarshal(data, &records); err != nil {
        return nil, err
    }

    if len(records) > maxRegisteredPrograms {
        return nil, fmt.Errorf("too many registered programs")
    }

    var result []programLocation

    for _, record := range records {
        var location programLocation

        if err := json.Unmarshal(record, &location.Path); err != nil {
            if err := json.Unmarshal(record, &location); err != nil {
                return nil, err
            }
        }

        if !location.valid() {
            return nil, fmt.Errorf("invalid registered OS/2 program")
        }

        if !slices.Contains(result, location) {
            result = append(result, location)
        }
    }

    return result, nil
}

// rememberProgram adds one validated location and keeps ordinary paths
// in their original string format. A repeated choice leaves the file alone.
func rememberProgram(base string, selected programLocation) error {
    locations, err := loadRegisteredPrograms(base)

    if err != nil {
        return err
    }

    if slices.Contains(locations, selected) {
        return nil
    }

    if !selected.valid() || len(locations) >= maxRegisteredPrograms {
        return fmt.Errorf("cannot register selected OS/2 program")
    }

    var records []any

    for _, source := range append(locations, selected) {
        if source.Member == "" {
            records = append(records, source.Path)
        } else {
            records = append(records, source)
        }
    }

    return saveLauncherJSON(base, launcherProgramsFile, records)
}

// chooseProgram asks which EXE and data layout to open before recording
// a ZIP. Cancellation returns an empty location without changing any files.
func chooseProgram(filename, theme string) (programLocation, error) {
    path, err := filepath.Abs(filename)

    if err != nil {
        return programLocation{}, err
    }

    selection := programLocation{Path: path}

    if !strings.EqualFold(filepath.Ext(path), ".zip") {
        return selection, nil
    }

    data, err := program.ReadFile(path)

    if err != nil {
        return programLocation{}, err
    }

    names, err := program.ArchivePrograms(data)

    if err != nil {
        return programLocation{}, err
    }

    member, folder, err := desktop.SelectArchive(theme, filepath.Base(path), names)

    if err != nil || member == "" {
        return programLocation{}, err
    }

    //keep ordinary single-program archives on the existing path-only key
    if len(names) > 1 || folder {
        selection.Member = member
    }

    if folder {
        if _, err := program.ArchiveFolder(data, member); err != nil {
            return programLocation{}, err
        }

        selection.ZIPFolder = true
    }

    return selection, nil
}
