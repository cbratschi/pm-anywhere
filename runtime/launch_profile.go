package pm

import (
    "runtime"
    "time"
)

// LaunchProfile selects independent, bounded guest resources before the first
// Run or RunBatch. The zero value uses ordinary application limits. No setting
// authorizes an executable or exposes a host file, drive or physical device.
type LaunchProfile struct {
    TimedJobs       bool // Poll the host during long worker jobs and use finite per-job deadlines.
    ExtendedScratch bool // Raise the portable volatile file allowance to 128 MiB.
    PaceMedia       bool // Opt into modeled seek and transfer delays on synthetic devices only.
    VirtualMedia    bool // Attach read-only simulated hard disks and an optical disc if D: is free.
}

// BenchmarkProfile returns the timed execution, storage and device settings
// for benchmarks. The host must separately authorize any guest helpers
// and opt into simulated controller speeds.
func BenchmarkProfile() LaunchProfile {
    return LaunchProfile{
        TimedJobs:       true,
        ExtendedScratch: true,
        VirtualMedia:    true,
    }
}

// jobLimits returns maximum wall time for a job and each authorized helper.
// Translated CPU loops in timed WebAssembly jobs need a larger allowance.
// Guest clocks and timeouts keep their original rates.
func (p LaunchProfile) jobLimits() (time.Duration, time.Duration) {
    const (
        jobLimit       = 45 * time.Minute
        helperLimit    = 5 * time.Minute
        webJobLimit    = 2 * time.Hour
        webHelperLimit = 10 * time.Minute
    )

    if runtime.GOOS == "js" && p.TimedJobs {
        return webJobLimit, webHelperLimit
    }

    return jobLimit, helperLimit
}
