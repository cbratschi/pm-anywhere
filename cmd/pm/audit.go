package main

import (
    "encoding/json"
    "fmt"
    "io"
    "strconv"
    "strings"

    pm "pmanywhere/runtime"
)

// assessment distinguishes static imports, observed dispatches and the first
// failed operation. Counts describe distinct identifiers, not percentages of
// application functionality or estimated engineering hours.
type assessment struct {
    *pm.Observations
    Program         string    `json:"program"`
    Stage           string    `json:"stage"`
    Processors      int       `json:"processors,omitempty"`      // Configured CPU count for an executed guest.
    ParallelBatches uint64    `json:"parallelBatches,omitempty"` // Concurrent execution groups dispatched.
    ReplayedTurns   uint64    `json:"replayedTurns,omitempty"`   // Worker turns repeated on the process CPU.
    PeakWorkers     int       `json:"peakWorkers,omitempty"`     // Maximum overlap among accepted worker turns.
    Title           string    `json:"title,omitempty"`           // Final guest title at idle, useful for assertions.
    WaitingForKey   bool      `json:"waitingForKey,omitempty"`   // A blocking console prompt is idle.
    Modal           bool      `json:"modal,omitempty"`
    Menu            []pm.Menu `json:"menu,omitempty"` // Initial PM command IDs, including submenus.
    Static          int       `json:"static"`
    Unmapped        int       `json:"unmapped"`
    Reached         int       `json:"reached"`
    ReachedUnmapped int       `json:"reachedUnmapped"`
    LastAPI         string    `json:"lastAPI,omitempty"`
    Commands        []int     `json:"commands,omitempty"` // Attempted in order, including a failing command.
    ExitCode        *int      `json:"exitCode,omitempty"`
    Failure         string    `json:"failure,omitempty"`
}

// listImports prints static keys and known dispatcher names without executing
// the guest. Quoting keeps untrusted identifiers safe for terminal display.
func listImports(name string, imports []pm.Import) {
    unmapped := 0

    for _, entry := range imports {
        label := entry.Name

        if label == "" {
            unmapped++

            label = "(unmapped)"
        }

        fmt.Printf("%-28q %s\n", entry.Key, label)
    }

    fmt.Printf("%q: %d static host imports, %d unmapped\n", name, len(imports), unmapped)
}

// write emits a single JSON document even when the loader or guest failed.
func (a *assessment) write(out io.Writer, failure error) error {
    if failure != nil {
        a.Failure = failure.Error()
    }

    a.Static = len(a.Imports)
    a.Unmapped, a.Reached, a.ReachedUnmapped = 0, 0, 0

    for _, entry := range a.Imports {
        if entry.Name == "" {
            a.Unmapped++
        }

        if entry.Calls > 0 {
            a.Reached++

            if entry.Name == "" {
                a.ReachedUnmapped++
            }
        }
    }

    return json.NewEncoder(out).Encode(a)
}

// exercise runs through the first idle point and any requested PM commands.
// It never opens a host window. A program exit stops further command dispatch.
func (a *assessment) exercise(m *pm.Machine, commands string) (int, error) {
    var sequence []int

    if commands != "" {
        for _, value := range strings.Split(commands, ",") {
            id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 16)

            if err != nil {
                return 1, fmt.Errorf("expected comma-separated 16-bit command IDs: %w", err)
            }

            sequence = append(sequence, int(id))
        }
    }

    a.Observations = m.ObserveImports()
    a.Stage = "startup"

    defer func() {
        stats := m.ParallelStats()
        a.LastAPI = m.LastAPI
        a.ParallelBatches = stats.Batches
        a.ReplayedTurns = stats.Replayed
        a.PeakWorkers = stats.Peak
    }()

    if err := m.Run(); err != nil {
        return 1, err
    }

    if len(sequence) == 0 {
        a.Menu = m.Menu
    }

    for _, id := range sequence {
        if m.ConsoleWaiting() {
            return 1, fmt.Errorf("guest needs keyboard input before command %d", id)
        }

        if m.ExitCode >= 0 {
            return 1, fmt.Errorf("guest exited before command %d", id)
        }

        a.Stage = "command"
        a.Commands = append(a.Commands, id)

        if err := m.Command(id); err != nil {
            return 1, err
        }
    }

    if m.ExitCode >= 0 {
        code := m.ExitCode
        a.Stage = "exited"
        a.ExitCode = &code

        return code, nil
    }

    a.Stage = "idle"
    a.Title = m.Title()
    a.Modal = m.Modal()
    a.WaitingForKey = m.ConsoleWaiting()

    return 0, nil
}
