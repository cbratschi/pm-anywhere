package main

import (
    "fmt"
    "os"
    "time"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
)

// launchActivityBase and launchActivityKey name the environment variables
// that pass the activity directory and application key to a launcher child.
const (
    launchActivityBase = "PMANYWHERE_LAUNCHER_ACTIVITY_BASE"
    launchActivityKey  = "PMANYWHERE_LAUNCHER_ACTIVITY_KEY"
)

// beginLaunchActivity counts a launcher guest after its first successful Run.
// The child records elapsed time on exit even if the launcher has closed.
// Validation, downloads, and failed startup attempts are excluded.
func beginLaunchActivity() func() {
    base, key := os.Getenv(launchActivityBase), os.Getenv(launchActivityKey)

    if os.Getenv("PMANYWHERE_LAUNCHER_CHILD") != "1" || base == "" || key == "" {
        return func() {}
    }

    //child processes started by the guest must not inherit the parent key
    os.Unsetenv(launchActivityBase)
    os.Unsetenv(launchActivityKey)

    started := time.Now()

    err := workspace.UpdateLauncherActivity(
        base,
        key,
        func(record workspace.ApplicationActivity) workspace.ApplicationActivity {
            record.Starts++

            record.LastStart = started.UTC()

            return record
        },
    )

    if err != nil {
        fmt.Fprintln(os.Stderr, "Launcher usage:", err)

        return func() {}
    }

    return func() {
        elapsed := time.Since(started)

        err := workspace.UpdateLauncherActivity(
            base,
            key,
            func(record workspace.ApplicationActivity) workspace.ApplicationActivity {
                record.TotalTime += elapsed

                return record
            },
        )

        if err != nil {
            fmt.Fprintln(os.Stderr, "Launcher usage:", err)
        }
    }
}

// applyLauncherActivity attaches locally recorded statistics to a view row.
func applyLauncherActivity(choice *desktop.ApplicationChoice, record workspace.ApplicationActivity) {
    const (
        lastStartFormat = "2006-01-02 15:04"
        hiddenProgress  = -1  // launcherDownloadStatus hides the bar for negative values.
        fullPercent     = 100 // Cap the displayed share at the complete transfer.
    )

    choice.Favorite = record.Favorite
    choice.Starts = record.Starts
    choice.UsageSeconds = int64(record.TotalTime / time.Second)
    choice.LastStarted = "Never"
    choice.LastStartUnix = 0

    if !record.LastStart.IsZero() {
        choice.LastStarted = record.LastStart.Local().Format(lastStartFormat)
        choice.LastStartUnix = record.LastStart.Unix()
    }

    choice.Usage = record.TotalTime.Truncate(time.Second).String()
    choice.Download = ""
    choice.DownloadPercent = hiddenProgress

    switch record.DownloadPhase {
        case "Downloading":
            const staleAfter = 2 * time.Minute // An interrupted child cannot leave an active progress indicator forever.

            if time.Since(record.DownloadUpdated) > staleAfter {
                choice.Download = "Previous download was interrupted"
            } else if record.DownloadTotal > 0 {
                choice.DownloadPercent = int(min(
                    fullPercent,
                    fullPercent * record.DownloadReceived / record.DownloadTotal,
                ))
                choice.Download = fmt.Sprintf(
                    "Downloading %s of %s (%d%%)",
                    desktop.FormatFileSize(record.DownloadReceived),
                    desktop.FormatFileSize(record.DownloadTotal),
                    choice.DownloadPercent,
                )
            }

        case "Verified":
            choice.Download = "Last archive check: complete and verified"

        case "Failed":
            choice.Download = "Last download failed; launch again to retry"
    }
}

// launcherDownloadProgress records the actual verified downloader's current
// phase with the same child-owned application key as usage accounting.
func launcherDownloadProgress() func(catalog.Progress) {
    base, key := os.Getenv(launchActivityBase), os.Getenv(launchActivityKey)

    if os.Getenv("PMANYWHERE_LAUNCHER_CHILD") != "1" || base == "" || key == "" {
        return nil
    }

    return func(progress catalog.Progress) {
        if err := workspace.UpdateLauncherActivity(
            base,
            key,
            func(record workspace.ApplicationActivity) workspace.ApplicationActivity {
                record.DownloadPhase = progress.Phase
                record.DownloadReceived, record.DownloadTotal = progress.Received, progress.Total
                record.DownloadUpdated = time.Now().UTC()

                return record
            },
        ); err != nil {
            fmt.Fprintln(os.Stderr, "Launcher download reporting:", err)
        }
    }
}
