package desktop

import (
    "io"
    "os"
    "path/filepath"
    "time"

    pm "pmanywhere/runtime"
)

// mixerFile contains only the virtual output register pairs and MCI volume.
// A fixed name lets independently launched PM programs share adjustments.
const mixerFile = "mixer.bin"

// nativeMixer polls one user's virtual mixer while the guest has sound.
// The path never comes from the guest. A missing cache leaves audio local.
type nativeMixer struct {
    directory string
    next      time.Time
    last      os.FileInfo     // Identity of the last complete snapshot read from disk.
    pending   *pm.MixerLevels // Retried if another process has the destination open.
}

// InitializeMixer restores the user's virtual output levels before an
// interactive guest reads its first mixer register. Headless audits and
// isolated tests keep their process defaults.
func InitializeMixer(m *pm.Machine) {
    var mixer nativeMixer

    mixer.sync(m)
}

// sync publishes completed slider gestures and samples the shared controls
// before each PCM delivery. A slower poll handles idle register reads.
// Reading the levels creates no files.
func (mixer *nativeMixer) sync(m *pm.Machine) {
    const pollInterval = 10 * time.Millisecond // At most half one PCM delivery period.

    if !m.UsesMixer() && mixer.pending == nil {
        return
    }

    if mixer.directory == "" {
        root, err := os.UserCacheDir()

        if err != nil {
            return
        }

        mixer.directory = filepath.Join(root, "PM Anywhere")
    }

    now := time.Now()

    if levels, changed := m.TakeMixerChange(); changed {
        mixer.pending = &levels
        mixer.next = time.Time{}
    }

    if now.Before(mixer.next) && !m.AudioReady() {
        return
    }

    mixer.next = now.Add(pollInterval)

    if mixer.pending != nil {
        if mixer.store(*mixer.pending) {
            mixer.pending = nil
            mixer.last = nil
        }

        return
    }

    if levels, changed := mixer.load(); changed {
        m.SetMixerLevels(levels)
    }
}

// load reads at most one complete private register snapshot. Atomic
// replacement changes file identity even on coarse timestamp filesystems.
func (mixer *nativeMixer) load() (pm.MixerLevels, bool) {
    var levels pm.MixerLevels

    path := filepath.Join(mixer.directory, mixerFile)
    info, err := os.Lstat(path)

    if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(levels)) ||
        mixer.last != nil && os.SameFile(info, mixer.last) && info.ModTime() == mixer.last.ModTime() {
        return levels, false
    }

    file, err := os.Open(path)

    if err != nil {
        return levels, false
    }

    defer file.Close()

    opened, err := file.Stat()

    if err != nil || !os.SameFile(info, opened) {
        return levels, false
    }

    if _, err := io.ReadFull(file, levels[:]); err != nil {
        return levels, false
    }

    mixer.last = info

    return levels, true
}

// store replaces a complete snapshot in one rename so simultaneous readers
// never see half of a stereo pair. An unavailable cache is nonfatal.
func (mixer *nativeMixer) store(levels pm.MixerLevels) bool {
    const privateDirectory = 0o700

    if os.MkdirAll(mixer.directory, privateDirectory) != nil {
        return false
    }

    file, err := os.CreateTemp(mixer.directory, ".mixer-*")

    if err != nil {
        return false
    }

    defer os.Remove(file.Name())

    _, err = file.Write(levels[:])

    if file.Close() != nil || err != nil {
        return false
    }

    return os.Rename(file.Name(), filepath.Join(mixer.directory, mixerFile)) == nil
}
