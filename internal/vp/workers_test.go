//go:build !js

package vp

import (
    "fmt"
    "math/bits"
    "os"
    "strings"
    "testing"
    "time"

    pm "pmanywhere/runtime"
)

// jobCount and the calculation parameters match examples/pascal/THREADS.PAS.
// Each job performs the same number of steps on a distinct 32-bit seed.
const (
    jobCount      = 8
    seedStep      = 7919
    blocksPerJob  = 16
    stepsPerBlock = 24000
    rotateBits    = 5
    expectedSum   = 438575873 // Signed 32-bit sum from the original eight jobs.
)

// compileExample builds a project-relative Pascal sample with the shipped
// OS/2 compiler. The returned LX image can be reused across test runs.
func compileExample(t testing.TB, pack []byte, path string) []byte {
    t.Helper()

    const compiled = 0 // Virtual Pascal returned a successful compilation.

    src, err := os.ReadFile("../../" + path)

    if err != nil {
        t.Fatal(err)
    }

    result, err := Compile(pack, string(src))

    if err != nil || result.Code != compiled || len(result.EXE) == 0 {
        t.Fatal(err, result.Output)
    }

    return result.EXE
}

// computeJob implements the Pascal loop with a native rotate. All additions
// wrap at 32 bits and the guest prints signed decimal results.
func computeJob(job int) int32 {
    seed := uint32(job * seedStep)
    value := seed

    for range blocksPerJob {
        for step := 1; step <= stepsPerBlock; step++ {
            value = (bits.RotateLeft32(value, rotateBits) + uint32(step)) ^ seed
        }
    }

    return int32(value)
}

// expectedJobs returns the complete console output including the number of
// processors seen by the guest and a separate reference for each job.
func expectedJobs(processors int) string {
    var text strings.Builder

    fmt.Fprintf(&text, "Processors: %d\n", processors)

    for index := 1; index <= jobCount; index++ {
        fmt.Fprintf(&text, "Job %d = %d\n", index, computeJob(index))
    }

    fmt.Fprintf(&text, "Checksum: %d\n", expectedSum)

    return text.String()
}

// runJobs starts a fresh process, checks all results and returns its dispatch
// counters. A successful parallel run must include accepted worker turns.
func runJobs(
    t testing.TB,
    exe []byte,
    processors int,
    expected string,
) pm.ParallelStats {
    t.Helper()

    const completed = 0 // The guest rejects missing processors and failed semaphore calls.

    m, err := pm.New("THREADS.EXE", exe, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.SetProcessors(processors); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if output := m.Console(); m.ExitCode != completed || output != expected {
        t.Fatalf("exit %d\nwant %q\ngot %q", m.ExitCode, expected, output)
    }

    stats := m.ParallelStats()

    if processors == pm.SingleProcessor {
        if stats != (pm.ParallelStats{}) {
            t.Fatalf("serial run dispatched parallel turns: %+v", stats)
        }
    } else if stats.Batches == 0 || stats.Committed < jobCount || stats.Peak > processors {
        t.Fatalf("unexpected worker counters on %d CPUs: %+v", processors, stats)
    }

    return stats
}

// TestVirtualPascalThreads compares a single OS/2 executable with the Go
// reference. Scheduling and the number of physical cores vary on CI hosts.
func TestVirtualPascalThreads(t *testing.T) {
    pack := testInstallation(t)
    exe := compileExample(t, pack, "examples/pascal/THREADS.PAS")

    for _, cpus := range []int{pm.SingleProcessor, jobCount / 2, jobCount} {
        expected := expectedJobs(cpus)

        stats := runJobs(t, exe, cpus, expected)

        t.Logf("%d processors: %+v", cpus, stats)
    }

    checkWorkerWindow(t, pack)
}

// checkWorkerWindow drives the PMApp example through the same PM queue as a
// native host. The guest must process another click and a resize while jobs
// are pending. Each run starts the original Pascal threads again.
func checkWorkerWindow(t *testing.T, pack []byte) {
    t.Helper()

    const (
        workers       = 4   // PMTHREAD.PAS creates four independent jobs.
        width         = 500 // Logical client pixels for the initial progress bars.
        height        = 320
        resizedWidth  = 590 // Force a new layout while the jobs are running.
        resizedHeight = 370
        launches      = 2 // A second pass exercises engine and stack reuse.
        verified      = "Checksum verified. Click to run again"
        responded     = "Click received while computing"
    )

    exe := compileExample(t, pack, "examples/pascal/PMTHREAD.PAS")
    m, err := pm.New("PMTHREAD.EXE", exe, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.SetProcessors(workers); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    m.AsyncWorkers = true

    for range launches {
        if err := m.Resize(width, height); err != nil {
            t.Fatal(err)
        }

        before := m.ParallelStats()

        if err := m.Click(width / 2, height / 2); err != nil {
            t.Fatal(err)
        }

        if !m.BackgroundReady() || m.Busy() || m.WakeDelay() <= 0 {
            t.Fatal("the PM owner did not return to the host between worker turns")
        }

        if err := m.Click(width / 2, height / 2); err != nil {
            t.Fatal(err)
        }

        if err := m.Resize(resizedWidth, resizedHeight); err != nil {
            t.Fatal(err)
        }

        frame := m.Canvas()

        if frame == nil || len(frame.Runs) == 0 || frame.Runs[0].Text != responded ||
            frame.Width != resizedWidth || frame.Height != resizedHeight {
            t.Fatal("the job blocked input or a resize until completion")
        }

        for m.BackgroundReady() {
            if _, err := m.WakeWorker(); err != nil {
                t.Fatal(err)
            }
        }

        frame = m.Canvas()
        after := m.ParallelStats()

        if frame == nil || len(frame.Runs) == 0 || frame.Runs[0].Text != verified ||
            m.Busy() || m.WakeDelay() > 0 || after.Committed <= before.Committed {
            t.Fatalf("worker completion was lost: %+v", after)
        }
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }
}

// BenchmarkVirtualPascalThreads times a new OS/2 process from load through
// shutdown. Overlap counts accepted engine calls whose wall times intersect,
// including any host scheduling delays. It does not measure host CPU time.
func BenchmarkVirtualPascalThreads(b *testing.B) {
    exe := compileExample(b, testInstallation(b), "examples/pascal/THREADS.PAS")

    for cpus := pm.SingleProcessor; cpus <= jobCount; cpus *= 2 {
        b.Run(fmt.Sprintf("cpus=%d", cpus), benchmarkJobs(exe, cpus))
    }
}

// benchmarkJobs checks each execution and averages timing and retry counters
// over the completed processes for one selected virtual processor count.
func benchmarkJobs(exe []byte, processors int) func(*testing.B) {
    expected := expectedJobs(processors)

    return func(b *testing.B) {
        var overlap time.Duration
        var retried uint64

        for b.Loop() {
            stats := runJobs(b, exe, processors, expected)
            overlap += stats.Overlap
            retried += stats.Replayed
        }

        b.ReportMetric(float64(overlap) / float64(time.Millisecond) / float64(b.N), "overlap-ms/op")
        b.ReportMetric(float64(retried) / float64(b.N), "replays/op")
    }
}

// BenchmarkNativeThreadCalculation times the eight arithmetic jobs on one
// host thread without emulating OS/2 or paying process and semaphore costs.
func BenchmarkNativeThreadCalculation(b *testing.B) {
    for b.Loop() {
        var sum int32

        for index := 1; index <= jobCount; index++ {
            sum += computeJob(index)
        }

        if sum != expectedSum {
            b.Fatal(sum)
        }
    }
}
