package desktop

import (
    "fmt"
    "strconv"
    "strings"
    "time"
)

// openManager keeps the Workplace and its selection alive while the file,
// drive or recovery dialog has its own PM widget and image hierarchy.
func (events LauncherEvents) openManager(action, key string) error {
    return withManagerDialog(".launcher", func() error {
        return events.Open(action, key)
    })
}

// withManagerDialog keeps the owner visible while the modal dialog processes
// events. Restore the parent interpreter even when loading the dialog fails.
func withManagerDialog(owner string, open func() error) error {
    parent := activeInterpreter()
    child, err := newWindowInterpreter()

    if err != nil {
        return err
    }

    defer deleteInterpreter(child)

    scale := call("set", "::pmPercent")
    bounds := call(
        "list",
        call("winfo", "rootx", owner),
        call("winfo", "rooty", owner),
        call("winfo", "width", owner),
        call("winfo", "height", owner),
    )

    if _, err := evalWords("tk", "busy", "hold", owner); err != nil {
        return err
    }

    defer call("tk", "busy", "forget", owner)
    defer call("raise", owner)
    defer selectInterpreter(parent)

    selectInterpreter(child)
    call("set", "::pmPercent", scale)
    call("set", "::launcherOwnerBounds", bounds)

    return open()
}

// SelectRecovery displays the active private drive and available local copies.
// An exact saved timestamp is returned only for a confirmed Restore command.
func SelectRecovery(name, theme string, current, interrupted bool, saved []time.Time) (string, time.Time, error) {
    const (
        minimumWidth  = 568 // Logical pels for the confirmation actions and heading.
        minimumHeight = 328 // Keep saved copies and the safety explanation visible.
        localDate     = "Mon, Jan 02, 2006   15:04:05 MST"
    )

    if err := initialize(); err != nil {
        return "", time.Time{}, err
    }

    art := installDialogArtwork(
        theme,
        []string{"Reset workspace…", "Restore…", "Finish…", "Close"},
        minimumWidth,
        minimumHeight,
    )

    defer art.close()

    words := []string{"recoveryPicker", theme, name, strconv.FormatBool(current), strconv.FormatBool(interrupted)}

    for _, date := range saved {
        words = append(words, date.Local().Format(localDate))
    }

    result, err := art.dialog(theme, ".recovery", "::recoveryChoice", words...)

    if err != nil {
        return "", time.Time{}, err
    }

    action, index, _ := strings.Cut(result, " ")

    switch action {
        case "cancel", "reset", "finish":
            return action, time.Time{}, nil

        case "restore":
            i, err := strconv.Atoi(index)

            if err == nil && i >= 0 && i < len(saved) {
                return action, saved[i], nil
            }
    }

    return "", time.Time{}, fmt.Errorf("invalid workspace selection")
}
