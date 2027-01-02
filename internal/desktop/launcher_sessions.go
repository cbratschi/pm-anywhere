package desktop

import "strconv"

// SessionRow identifies one live launch and the C: drive it is using.
// ID is an opaque per-launch token. The process number is display-only.
type SessionRow struct {
    ID, Key, Name, Drive     string
    Started, Elapsed, Memory string
    PID                      int
    Ending                   bool
    Shared                   bool // An installed guest currently owns the system drive.
}

// updateSessions sends the latest live rows as individual Tcl arguments.
// Only displayed, active launch tokens are eligible for confirmation.
func (events LauncherEvents) updateSessions(base string) (map[string]bool, error) {
    if events.Running == nil {
        return nil, nil
    }

    sessions, err := events.Running(base)

    if err != nil {
        //a damaged session directory must not lock the whole Workplace
        _, err = evalWords("launcherSessions", err.Error())

        return nil, err
    }

    active := make(map[string]bool)
    words := []string{"launcherSessions", ""}

    for _, row := range sessions {
        active[row.ID] = !row.Ending
        words = append(
            words,
            row.ID,
            row.Key,
            row.Name,
            row.Drive,
            row.Started,
            row.Elapsed,
            row.Memory,
            strconv.Itoa(row.PID),
            strconv.FormatBool(row.Ending),
        )
    }

    _, err = evalWords(words...)

    return active, err
}
