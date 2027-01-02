package desktop

import (
    "context"
    "fmt"
    "strconv"
    "strings"
    "time"
)

// SystemSelection reports one action from the shared C: dialog. Files
// contains only host paths returned by an explicit multi-file selection.
type SystemSelection struct {
    Action  string
    Row     int
    Files   []string
    Title   string
    Archive []byte // Verified bytes from an explicit catalog request only.
}

// SystemOffer describes one catalog step. Load runs off the GUI thread and
// may fetch only its fixed download. It must never access the guest drive.
type SystemOffer struct {
    Button, Hint string
    Load         func(context.Context) ([]byte, error)
}

// SelectSystemFile presents either installed files or the matching programs
// for a document. Select the imported file if it is still present. Optional
// file actions apply only to the installed-file picker. Handlers cannot
// import or export files, request downloads or change execution policy.
func SelectSystemFile(
    theme, document, selected string,
    rows []WorkspaceFile,
    offer SystemOffer,
    actions ...FileActions,
) (SystemSelection, error) {
    const (
        minimumWidth  = 650 // Logical PM pels for four buttons, gaps and the frame.
        minimumHeight = 360 // Keep the catalog and program list visible.
    )

    if err := initialize(); err != nil {
        return SystemSelection{}, err
    }

    labels := []string{"Open", "Close"}

    if document == "" {
        labels = append(labels, "Import files…", "Add to Programs", "Export…", "ZIP + EAs…")
    } else {
        actions = nil
    }

    if document != "" || offer.Load == nil {
        offer = SystemOffer{}
    } else {
        labels = append(labels, offer.Button)
    }

    art := installDialogArtwork(theme, labels, minimumWidth, minimumHeight)

    defer art.close()

    words := []string{"systemPicker", theme, document, selected, offer.Button, offer.Hint}

    for _, row := range rows {
        words = append(words, row.Name, FormatFileSize(row.Size))
    }

    if _, err := evalWords(words...); err != nil {
        return SystemSelection{}, err
    }

    defer call("launcherCloseDialog", ".system")

    result, err := art.waitFiles(theme, ".system", "::systemChoice", rows, actions)

    if err != nil {
        return SystemSelection{}, err
    }

    if result == "download" && offer.Load != nil {
        return offer.download()
    }

    return systemSelection(result, len(rows), document == "")
}

// download keeps Close, Escape and window events responsive. The worker
// never calls Tk. An abandoned result cannot write to the user's drive.
func (offer SystemOffer) download() (SystemSelection, error) {
    if _, err := evalWords("systemDownloading"); err != nil {
        return SystemSelection{}, err
    }

    ctx, cancel := context.WithCancel(context.Background())

    defer cancel()

    done := make(chan struct{})

    var data []byte
    var err error

    go func() {
        defer close(done)

        data, err = offer.Load(ctx)
    }()

    for {
        if _, updateErr := evalWords("update"); updateErr != nil {
            return SystemSelection{}, updateErr
        }

        if call("set", "::systemChoice") == "cancel" {
            return SystemSelection{Action: "cancel"}, nil
        }

        select {
        case <-done:
            return SystemSelection{Action: "download", Archive: data}, err

        default:
            time.Sleep(launcherEventInterval)
        }
    }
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
            number, detail, hasTitle := strings.Cut(data, "\n")
            row, err := strconv.Atoi(number)

            if err != nil || row < 0 || row >= count || strings.ContainsAny(detail, "\r\n\x00") {
                return SystemSelection{}, invalid
            }

            choice.Row = row

            if action == "register" {
                if !files || strings.TrimSpace(detail) == "" {
                    return SystemSelection{}, invalid
                }

                choice.Title = detail
            } else if hasTitle {
                return SystemSelection{}, invalid
            }

            return choice, nil

        default:
            return SystemSelection{}, invalid
    }
}
