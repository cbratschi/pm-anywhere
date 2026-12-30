package desktop

import (
    "fmt"
    "strconv"
    "strings"
)

// SelectArchive shows a bounded list of original member paths. A successful
// choice returns its unchanged name and whether to expand the selected
// folder. Closing the dialog returns an empty member and no error.
func SelectArchive(theme, name string, members []string) (string, bool, error) {
    const (
        minimumWidth  = 530 // Three PM commands with margins in logical pels.
        minimumHeight = 288 // Keep the selection and folder explanation visible.
    )

    if len(members) == 0 {
        return "", false, fmt.Errorf("no programs in archive")
    }

    if err := initialize(); err != nil {
        return "", false, err
    }

    labels := []string{"Open program", "Open as folder", "Cancel"}
    art := installDialogArtwork(theme, labels, minimumWidth, minimumHeight)

    defer art.close()

    words := []string{"archivePicker", theme, name}
    words = append(words, members...)
    selection, err := art.dialog(theme, ".archive", "::archiveChoice", words...)

    if err != nil || selection == "cancel" {
        return "", false, err
    }

    mode, index, _ := strings.Cut(selection, " ")
    row, err := strconv.Atoi(index)

    if err != nil || row < 0 || row >= len(members) || mode != "open" && mode != "folder" {
        return "", false, fmt.Errorf("invalid archive selection")
    }

    return members[row], mode == "folder", nil
}
