package desktop

import (
    "fmt"
    "strconv"
    "strings"
)

// SystemSelection reports one action from the shared C: dialog. Files
// contains only host paths returned by an explicit multi-file selection.
// Commands applies to one launch and is never saved in an object.
type SystemSelection struct {
    Action   string
    Row      int
    Files    []string
    Title    string
    Commands bool
}

// SelectSystemFile presents either installed files or the matching programs
// for a document. Handlers cannot trigger the host import dialog.
func SelectSystemFile(theme, document string, rows []string) (SystemSelection, error) {
    const (
        minimumWidth  = 580 // Logical pels for import, register, open and back.
        minimumHeight = 360 // Keep the command warning and program list visible.
    )

    if err := initialize(); err != nil {
        return SystemSelection{}, err
    }

    labels := []string{"Open", "Back"}

    if document == "" {
        labels = append(labels, "Import files…", "Register")
    }

    art := installDialogArtwork(theme, labels, minimumWidth, minimumHeight)

    defer art.close()

    words := append([]string{"systemPicker", theme, document}, rows...)
    result, err := art.dialog(theme, ".system", "::systemChoice", words...)

    if err != nil {
        return SystemSelection{}, err
    }

    return systemSelection(result, len(rows), document == "")
}

// systemSelection keeps row selection separate from host paths. The file
// chooser rejects embedded newlines before encoding its native path list.
func systemSelection(result string, count int, files bool) (SystemSelection, error) {
    action, data, hasData := strings.Cut(result, "\n")
    choice := SystemSelection{Action: action}
    invalid := fmt.Errorf("invalid shared drive selection")

    switch action {
        case "cancel":
            if hasData {
                return SystemSelection{}, invalid
            }

            return choice, nil

        case "import":
            if !files || data == "" {
                return SystemSelection{}, invalid
            }

            choice.Files = strings.Split(data, "\n")

            for _, path := range choice.Files {
                if path == "" || strings.ContainsAny(path, "\r\x00") {
                    return SystemSelection{}, invalid
                }
            }

            return choice, nil

        case "register", "open":
            number, detail, ok := strings.Cut(data, "\n")
            row, err := strconv.Atoi(number)

            if err != nil || row < 0 || row >= count || !ok || strings.ContainsAny(detail, "\r\n\x00") {
                return SystemSelection{}, invalid
            }

            choice.Row = row

            if action == "register" {
                if !files || strings.TrimSpace(detail) == "" {
                    return SystemSelection{}, invalid
                }

                choice.Title = detail
            } else if detail == "commands" && files {
                choice.Commands = true
            } else if detail != "normal" {
                return SystemSelection{}, invalid
            }

            return choice, nil

        default:
            return SystemSelection{}, invalid
    }
}
