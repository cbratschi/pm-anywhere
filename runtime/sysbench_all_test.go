package pm

import (
    "encoding/json"
    "fmt"
    "os"
    "regexp"
    "runtime"
    "strings"
    "testing"
    "time"
)

// sysbenchResult preserves the guest's expanded rows and wall time. Startup,
// result expansion and shutdown are outside the timed interval.
type sysbenchResult struct {
    Host        string   `json:"host"`
    Title       string   `json:"title"`
    Seconds     float64  `json:"seconds"`
    Rows        []string `json:"rows"`
    MediaPacing bool     `json:"mediaPacing"` // Only synthetic controllers are paced.
}

// TestSysbenchAll runs the original Do all tests command on the native CPU
// bridge. Set PMANYWHERE_SYSBENCH_RESULT to a new file and allow an hour.
// A warning anywhere in the run fails the check even if SysBench says Ready.
func TestSysbenchAll(t *testing.T) {
    path := os.Getenv("PMANYWHERE_SYSBENCH_RESULT")

    if path == "" || testing.Short() {
        t.Skip("requires an explicit result path and a full benchmark run")
    }

    if _, err := os.Stat(path); !os.IsNotExist(err) {
        t.Fatal("expected a new result file", path, err)
    }

    m := loadSysbench(t)

    confirmSysbench(t, m)

    started := time.Now()
    next := started
    err := m.Command(5102)

    for err == nil && m.Busy() {
        if dialogs := m.TakeDialogs(); len(dialogs) != 0 {
            t.Fatalf("%s: unexpected notices %v", m.Title(), dialogs)
        }

        now := time.Now()

        if !now.Before(next) {
            if strings.Contains(m.Console(), diskReadError) {
                t.Fatal("a raw disk read failed, refusing to save scores")
            }

            t.Logf("%s  %s", now.Sub(started).Round(time.Second), m.Title())

            next = now.Add(30 * time.Second)
        }

        err = m.Run()
    }

    elapsed := time.Since(started)

    if err != nil {
        t.Fatal(err)
    }

    if !strings.HasSuffix(m.Title(), " - Ready") || m.Modal() || m.Stopped() {
        t.Fatal("incomplete run", m.Title(), m.ExitCode)
    }

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    if dialogs := m.TakeDialogs(); len(dialogs) != 0 {
        t.Fatal("unexpected notices", dialogs)
    }

    if strings.Contains(m.Console(), diskReadError) {
        t.Fatal("a raw disk read failed, refusing to save scores")
    }

    result := sysbenchResult{
        Host:        runtime.GOOS + "/" + runtime.GOARCH,
        Title:       m.Title(),
        Seconds:     elapsed.Seconds(),
        Rows:        sysbenchRows(t, m),
        MediaPacing: m.Profile.PaceMedia,
    }

    if err := result.validate(); err != nil {
        t.Fatal(err)
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    if !m.Stopped() || m.ExitCode != 0 {
        t.Fatal("unexpected exit", m.ExitCode)
    }

    f, err := os.OpenFile(path, os.O_WRONLY | os.O_CREATE | os.O_EXCL, 0600)

    if err != nil {
        t.Fatal(err)
    }

    defer f.Close()

    if err := json.NewEncoder(f).Encode(result); err != nil {
        t.Fatal(err)
    }

    t.Logf("finished in %.3f s, saved %s", result.Seconds, path)
}

// validate checks all 105 measurements and ten numeric totals from SysBench
// 0.9.5d. A missing value or nonfinite score must not pass as a complete run.
func (r sysbenchResult) validate() error {
    numeric := regexp.MustCompile(`^(.+?)\s*:\s+[0-9]+\.[0-9]+\s+\S`)
    values, totals := 0, 0

    for _, line := range r.Rows {
        if failedDiskScore.MatchString(line) {
            return fmt.Errorf("invalid simultaneous disk measurement: %s", line)
        }

        match := numeric.FindStringSubmatch(line)

        if match == nil {
            continue
        }

        if strings.TrimSpace(match[1]) == "Total" {
            totals++
        } else {
            values++
        }
    }

    if values != 105 || totals != 10 {
        return fmt.Errorf("found %d of 105 values and %d of 10 totals", values, totals)
    }

    return nil
}

// TestSysbenchDiskResults rejects a numeric-looking disk failure even if
// the helper message is unavailable. Unrelated zeroes remain valid.
func TestSysbenchDiskResults(t *testing.T) {
    const (
        failedRate  = "Disk 39-1:  1024 MB   :        0.000    Megabytes/second"
        failedTotal = "Total                 :        0.000    Simultaneous I/O-marks"
        validRate   = "Disk 39-1:  1024 MB   :       23.633    Megabytes/second"
        validLoad   = "CD-ROM use CPU load   :        0.000    percent"
    )

    for _, row := range []string{failedRate, failedTotal} {
        r := sysbenchResult{Rows: []string{row}}

        if err := r.validate(); err == nil || !strings.Contains(err.Error(), row) {
            t.Fatal("missed failed disk measurement", row, err)
        }
    }

    if failedDiskScore.MatchString(validRate) || failedDiskScore.MatchString(validLoad) {
        t.Fatal("valid measurement rejected")
    }
}
