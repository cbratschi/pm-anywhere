package workspace

import (
    "fmt"
    "sort"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// MountDescription contains the host-visible metadata needed by the manager.
type MountDescription struct {
    Letter, Folder     string
    ReadWrite, Pending bool
}

// MountDescriptions returns saved mount choices without touching backing files.
func (p *Profile) MountDescriptions() []MountDescription {
    var mounts []MountDescription

    for letter, mount := range p.state.Mounts {
        mounts = append(mounts, MountDescription{
            Letter:    letter,
            Folder:    mount.Folder,
            ReadWrite: mount.ReadWrite,
            Pending:   mount.Pending != nil,
        })
    }

    sort.Slice(mounts, func(i, j int) bool { return mounts[i].Letter < mounts[j].Letter })

    return mounts
}

// MountDirectory returns the selected host path only while it still names
// the remembered directory. The caller can reveal it in the host file manager.
func (p *Profile) MountDirectory(letter string) (string, error) {
    mount, ok := p.state.Mounts[letter]

    if !ok {
        return "", fmt.Errorf("saved mount not found")
    }

    root, _, err := openMount(&mount, false)

    if err != nil {
        return "", err
    }

    root.Close()

    return mount.Folder, nil
}

// Preview loads guest files for inspection and export without replaying a
// pending write. A missing mount still permits export of its verified copy.
// The returned drive is for the manager only and must never be checkpointed.
func (p *Profile) Preview() (*pm.Drive, []error, error) {
    defer p.releaseSnapshots()

    return p.managerDrive("", nil)
}

// managerDrive previews the saved workspace or validates a proposed change.
// For a mount, omit the replaced letter. For an import, use the proposed C:
// image. Only validation charges writable allocations for external drives.
func (p *Profile) managerDrive(replace string, imported *pm.VolumeImage) (*pm.Drive, []error, error) {
    var warnings []error

    drive := pm.NewDrive()
    ready := false

    defer func() {
        if !ready {
            drive.Close()
        }
    }()

    validate := replace != "" || imported != nil

    if imported != nil {
        if err := drive.RestoreWorkspace(*imported); err != nil {
            return nil, nil, err
        }
    } else if native := p.state.Native; native != nil && native.Pending != nil {
        image := pm.VolumeImage{
            Entries:    native.Pending.Desired,
            Status:     native.Status,
            RootStatus: native.RootStatus,
        }

        if err := drive.RestoreWorkspace(image); err != nil {
            return nil, nil, err
        }

        warnings = append(warnings, fmt.Errorf("C: showing pending guest files for export. Preview does not write to the drive."))
    } else if err := p.Restore(drive); err != nil {
        return nil, nil, err
    }

    for _, description := range p.MountDescriptions() {
        letter := description.Letter

        if letter == replace {
            continue
        }

        mount := p.state.Mounts[letter]

        var entries map[string][]byte

        if mount.Pending != nil {
            entries = mount.Pending.Desired

            warnings = append(warnings, fmt.Errorf("%s: showing pending guest files for export. Preview does not write to the drive.", letter))
        } else {
            snapshot, _, err := p.snapshotMount(&mount, false)

            if err != nil {
                warnings = append(warnings, fmt.Errorf("%s: %w. Select the folder again to relink", letter, err))

                continue
            }

            entries = snapshot
        }

        if err := drive.MountMode(letter, entries, validate && mount.ReadWrite); err != nil {
            failure := fmt.Errorf("%s: %w", letter, err)

            if validate {
                return nil, nil, failure
            }

            warnings = append(warnings, failure)
        }
    }

    ready = true

    return drive, warnings, nil
}

// RememberMount validates a new explicitly selected folder without syncing or
// replacing any pending changes. The next launch reads a fresh snapshot.
func (p *Profile) RememberMount(letter, folder string, rw bool) error {
    if !validLetter(letter) {
        return fmt.Errorf("invalid mount letter")
    }

    defer p.releaseSnapshots()

    mount, data, _, err := p.selectMount(folder, rw)

    if err != nil {
        return err
    }

    saved := p.state.Mounts[letter]

    if saved.Pending != nil {
        if !rw || mount.DirectoryID != saved.DirectoryID {
            return fmt.Errorf("pending writes require the original folder and explicit read-write access")
        }

        //relink the original directory without changing the journal or writing to the host
        saved.Folder = mount.Folder
        p.state.Mounts[letter] = saved

        return p.save()
    }

    drive, _, err := p.managerDrive(letter, nil)

    if err != nil {
        return err
    }

    defer drive.Close()

    if err = drive.MountFolderSnapshot(letter, mount.Folder, data, rw); err != nil {
        return err
    }

    if saved.DirectoryID == mount.DirectoryID {
        mount.Metadata = saved.Metadata
        mount.RootStatus = saved.RootStatus
    }

    p.state.Mounts[letter] = mount

    return p.save()
}

// ForgetMount removes a saved mapping, not its backing folder or files.
func (p *Profile) ForgetMount(letter string) error {
    if !validLetter(letter) {
        return fmt.Errorf("invalid mount letter")
    }

    if p.state.Mounts[letter].Pending != nil {
        return fmt.Errorf("mount has pending guest changes; resolve them in the application first")
    }

    delete(p.state.Mounts, letter)

    return p.save()
}

// ImportFile adds a document to the saved C: tree without replacing an
// existing file or displacing an available or pending drive. The checkpoint
// uses the C: drive alone so it cannot synchronize the validation snapshots.
func (p *Profile) ImportFile(name string, data []byte) error {
    return p.importIntoDrive(func(d *pm.Drive) error {
        if d.HasPath(name) {
            return fmt.Errorf("virtual file already exists: %s", name)
        }

        _, err := d.Put(name, data)

        return err
    })
}

// ImportZIP restores a complete folder and its OS/2 metadata to the private
// guest volume. Collisions and malformed archives leave the profile intact.
func (p *Profile) ImportZIP(name string, data []byte) error {
    return p.importIntoDrive(func(d *pm.Drive) error {
        _, err := program.ImportZIP(d, name, data)

        return err
    })
}

// importIntoDrive validates the saved drive and mount limits around one
// explicit import, without writing to any remembered host directories.
func (p *Profile) importIntoDrive(add func(*pm.Drive) error) error {
    if p.state.Native != nil && p.state.Native.Pending != nil {
        return fmt.Errorf("export or resolve the pending C drive changes before importing files")
    }

    if p.Prepared() {
        return fmt.Errorf("launch the program once to initialize C: before importing files")
    }

    d := pm.NewDrive()

    defer d.Close()

    if err := p.Restore(d); err != nil {
        return err
    }

    if err := add(d); err != nil {
        return err
    }

    if len(p.state.Mounts) != 0 {
        image, err := d.SnapshotVolumeIn("C", &p.views)

        if err != nil {
            return err
        }

        check, _, err := p.managerDrive("", &image)

        if err != nil {
            return err
        }

        check.Close()
    }

    return p.Checkpoint(d, false)
}
