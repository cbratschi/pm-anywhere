package main

import (
    "flag"
    "fmt"
    "math"
    "strconv"
    "strings"

    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// storageOptions are explicit launch choices. A program cannot change
// the host capacity source or enable media pacing through guest settings.
type storageOptions struct {
    filesystem string // Defaults to the JFS allocation and attachment reports.
    limitMiB   int    // Optional total writable allocation in MiB, zero uses host free space.
    paceMedia  bool   // Simulated controller delays are off by default.
}

// bytesPerMiB converts the launcher's binary MiB to guest byte counts.
const bytesPerMiB = 1 << 20

// register exposes the same controls for a direct launch and its launcher.
func (storage *storageOptions) register(flags *flag.FlagSet) {
    flags.StringVar(&storage.filesystem, "filesystem", pm.JFS, "OS/2 filesystem identity and allocation units (JFS or HPFS)")
    flags.IntVar(&storage.limitMiB, "disk-limit-mib", pm.NoDiskLimit, "shared writable disk quota in MiB (0 uses host free space)")
    flags.BoolVar(&storage.paceMedia, "pace-media", false, "simulate disk and CD controller latency on virtual media")
}

// validate rejects invalid choices before any workspace is opened.
func (storage storageOptions) validate() error {
    if storage.limitMiB < 0 || storage.limitMiB > math.MaxInt / bytesPerMiB {
        return fmt.Errorf("invalid -disk-limit-mib value %d", storage.limitMiB)
    }

    switch strings.ToUpper(storage.filesystem) {
        case "", pm.JFS, pm.HPFS:
            return nil

        default:
            return fmt.Errorf("expected -filesystem JFS or HPFS")
    }
}

// apply configures a transient or persistent volume before importing
// guest documents. An empty directory selects temporary storage.
func (storage storageOptions) apply(d *pm.Drive, directory string) error {
    if err := storage.validate(); err != nil {
        return err
    }

    if storage.filesystem != "" {
        if err := d.SetFileSystem(storage.filesystem); err != nil {
            return err
        }
    }

    if directory != "" {
        if err := d.SetVolumeDirectory("C", directory); err != nil {
            return err
        }
    }

    return d.SetDiskLimit(storage.limitMiB * bytesPerMiB)
}

// arguments forwards only explicit overrides to a separate native process.
// The launcher keeps these choices for its lifetime, across theme changes.
func (storage storageOptions) arguments() []string {
    var args []string

    if strings.EqualFold(storage.filesystem, pm.HPFS) {
        args = append(args, "-filesystem", pm.HPFS)
    }

    if storage.limitMiB != pm.NoDiskLimit {
        args = append(args, "-disk-limit-mib", strconv.Itoa(storage.limitMiB))
    }

    if storage.paceMedia {
        args = append(args, "-pace-media")
    }

    return args
}

// mountSnapshot installs a read-only folder and captures its volume
// for guest allocation queries. The drive owns a separate private copy.
func mountSnapshot(d *pm.Drive, letter, folder string) error {
    var views hostfile.Scope

    defer views.Close()

    entries, err := program.SnapshotIn(folder, &views)

    if err != nil {
        return err
    }

    return d.MountFolderSnapshot(letter, folder, entries, false)
}
