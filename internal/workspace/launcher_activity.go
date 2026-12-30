package workspace

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "time"

    "pmanywhere/program"
)

// Local launcher activity uses a short, bounded lock and a separate file
// so simultaneous launches never have to lock the guest workspace.
const (
    launcherActivityFile = "launcher-activity.json"
    launcherActivityLock = "launcher-activity.lock"
    activityLockWait     = 20 * time.Millisecond // Do not block a launch for prolonged contention.
    activityLockAttempts = 25
    maxActivityEntries   = 1024 // Limit local metadata even after catalog changes.
)

// ApplicationActivity is local launcher metadata. TotalTime contains only
// completed native guest process runtimes, not keyboard or mouse activity.
type ApplicationActivity struct {
    DownloadPhase                   string `json:"downloadPhase,omitempty"`
    DownloadReceived, DownloadTotal int64
    DownloadUpdated                 time.Time     `json:"downloadUpdated,omitempty"`
    Favorite                        bool          `json:"favorite,omitempty"`
    Starts                          uint64        `json:"starts,omitempty"`
    LastStart                       time.Time     `json:"lastStart,omitempty"`
    TotalTime                       time.Duration `json:"totalTime,omitempty"`
}

// ReadLauncherActivity reads one atomically stored snapshot without
// creating files. Nothing is sent to a server.
func ReadLauncherActivity(base string) (map[string]ApplicationActivity, error) {
    data, err := program.ReadFileInRoot(base, launcherActivityFile)

    if os.IsNotExist(err) {
        return make(map[string]ApplicationActivity), nil
    }

    if err != nil {
        return nil, err
    }

    var entries map[string]ApplicationActivity

    if err = json.Unmarshal(data, &entries); err != nil {
        return nil, err
    }

    if entries == nil || len(entries) > maxActivityEntries {
        return nil, fmt.Errorf("invalid launcher activity data")
    }

    for _, entry := range entries {
        if entry.TotalTime < 0 {
            return nil, fmt.Errorf("invalid launcher usage duration")
        }
    }

    return entries, nil
}

// UpdateLauncherActivity serializes changes from the center and independent
// child processes, preserving other entries and the existing tracking file
// on failure. The callback must perform only a short in-memory update.
func UpdateLauncherActivity(base, key string, update func(ApplicationActivity) ApplicationActivity) error {
    if key == "" || base == "" {
        return fmt.Errorf("launcher tracking requires a base and application key")
    }

    if err := os.MkdirAll(base, privateDirectory); err != nil {
        return err
    }

    root, err := os.OpenRoot(base)

    if err != nil {
        return err
    }

    defer root.Close()

    if info, err := root.Lstat(launcherActivityLock); err == nil && !info.Mode().IsRegular() {
        return fmt.Errorf("launcher activity lock must be a regular file")
    }

    lock, err := root.OpenFile(launcherActivityLock, os.O_CREATE | os.O_RDWR, privateFile)

    if err != nil {
        return err
    }

    defer lock.Close()

    for attempt := 0; attempt < activityLockAttempts; attempt++ {
        err = lockFile(lock)

        if err == nil {
            break
        }

        time.Sleep(activityLockWait)
    }

    if err != nil {
        return err
    }

    entries, err := ReadLauncherActivity(base)

    if err != nil {
        return err
    }

    entries[key] = update(entries[key])

    if len(entries) > maxActivityEntries || entries[key].TotalTime < 0 {
        return fmt.Errorf("launcher activity data exceeds limits")
    }

    raw, err := json.Marshal(entries)

    if err != nil {
        return err
    }

    f, err := os.CreateTemp(base, ".launcher-activity-")

    if err != nil {
        return err
    }

    name := filepath.Base(f.Name())

    defer root.Remove(name)

    if _, err = f.Write(raw); err == nil {
        err = f.Sync()
    }

    if closeErr := f.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return err
    }

    return root.Rename(name, launcherActivityFile)
}
