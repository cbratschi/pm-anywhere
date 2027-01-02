package desktop

import (
    "bytes"
    _ "embed"
    "fmt"
    "image"
    "image/png"
    "strconv"
    "strings"
    "time"

    "golang.org/x/image/draw"

    "pmanywhere/internal/catalog"
    pm "pmanywhere/runtime"
)

// ApplicationChoice describes one host catalog entry, including its
// original guest icon when present and the scope of its guest drive.
type ApplicationChoice struct {
    Key, Name, Detail                      string
    Features, Updated, Size, Status        string
    LastStarted, Usage                     string
    Starts                                 uint64
    SizeBytes, LastStartUnix, UsageSeconds int64
    Category, Tags, Source                 string
    Recommended, Showcase                  bool
    Download                               string
    DownloadPercent                        int
    Favorite                               bool
    Demo                                   bool
    Persistent                             bool // Private C: with a per-program workspace.
    Shared                                 bool // Shortcut on the installed system instead.
    Live                                   bool // Can join this launcher's running PM desktop.
    Icon                                   image.Image
}

// WorkspaceFile is a visible virtual file with its actual byte length.
type WorkspaceFile struct {
    Name string
    Size int64
}

// FormatFileSize shows byte counts for small files and binary units for
// larger documents, guest applications and download progress.
func FormatFileSize(size int64) string {
    const (
        singleByte = 1
        kibibyte   = 1 << 10
        mebibyte   = 1 << 20
        gibibyte   = 1 << 30
        tebibyte   = 1 << 40
    )

    switch {
        case size >= tebibyte:
            return fmt.Sprintf("%.2f TiB", float64(size) / tebibyte)

        case size >= gibibyte:
            return fmt.Sprintf("%.2f GiB", float64(size) / gibibyte)

        case size >= mebibyte:
            return fmt.Sprintf("%.2f MiB", float64(size) / mebibyte)

        case size >= kibibyte:
            return fmt.Sprintf("%.1f KiB", float64(size) / kibibyte)

        case size == singleByte:
            return "1 byte"

        default:
            return fmt.Sprintf("%d bytes", size)
    }
}

// LauncherMount describes one saved host folder mapping in the manager.
type LauncherMount struct {
    Letter, Folder     string
    ReadWrite, Pending bool
}

// launcherRadix keeps numeric fields in decimal for the Tk launcher and workspace manager.
const launcherRadix = 10

// LauncherEvents supplies the activity refresh and actions which can leave
// the open notebook intact while a separate application takes focus.
type LauncherEvents struct {
    Refresh func() error
    Reload  func() ([]ApplicationChoice, bool) // Replace the catalog without closing the notebook.
    Open    func(action, key string) error
    Running func(base string) ([]SessionRow, error)
}

// launcherEventInterval bounds the time between Tk updates during host work.
const launcherEventInterval = 20 * time.Millisecond

// launcherCatalogWords passes the same fields to the initial notebook
// and subsequent refreshes. Every guest string is a literal Tcl argument.
func launcherCatalogWords(words []string, choices []ApplicationChoice) []string {
    for i, choice := range choices {
        words = append(
            words,
            choice.Key,
            choice.Name,
            choice.Detail,
            strconv.FormatBool(choice.Demo),
            strconv.FormatBool(choice.Persistent),
            strconv.FormatBool(choice.Shared),
            strconv.FormatBool(choice.Live),
            launcherIconName(i),
            choice.Features,
            choice.Updated,
            choice.Size,
            choice.Status,
            strconv.FormatBool(choice.Favorite),
            choice.LastStarted,
            choice.Usage,
            strconv.FormatUint(choice.Starts, launcherRadix),
            strconv.FormatInt(choice.SizeBytes, launcherRadix),
            strconv.FormatInt(choice.LastStartUnix, launcherRadix),
            strconv.FormatInt(choice.UsageSeconds, launcherRadix),
            choice.Download,
            strconv.Itoa(choice.DownloadPercent),
            choice.Category,
            choice.Tags,
            strconv.FormatBool(choice.Recommended),
            strconv.FormatBool(choice.Showcase),
        )
    }

    return words
}

// SelectLauncher displays the native central dashboard. The response maps
// a selected row to an opaque trusted key, never a guest-supplied command.
func SelectLauncher(
    choices []ApplicationChoice,
    opts Options,
    base string,
    events ...LauncherEvents,
) (action, key, file string, err error) {
    if err = initialize(); err != nil {
        return "", "", "", err
    }

    const (
        minimumWidth  = 750 // Logical PM minimum for the tabs and file actions.
        minimumHeight = 480 // Keep the gallery and action row visible.
    )

    art := newLauncherArtwork(minimumWidth, minimumHeight)

    defer art.close()

    art.device = rasterDPI(art.points)

    art.workplaceImages(opts.Theme, choices)

    cache, _ := catalog.CacheDirectory()
    words := []string{"applicationPicker", opts.Theme, opts.Language, base, cache}

    words = launcherCatalogWords(words, choices)

    if _, err = evalWords(words...); err != nil {
        return "", "", "", err
    }

    defer evalWords("applicationClose")

    art.launcherButtons(opts.Theme)

    //Tk remains on the startup thread; update local usage figures without
    //destroying the workplace when a child exits or a workspace is saved.
    const refreshInterval = time.Second

    prior := make([]string, len(choices))

    for i, choice := range choices {
        prior[i] = launcherUsageKey(choice)
    }

    nextRefresh := time.Now().Add(refreshInterval)

    var notebook *pm.HostNotebook

    lastBook := ""
    labels := []string{"Discover", "Programs", "Favorites", "Tests", "Files & Drives", "Running", "Settings", "Help"}

    var live LauncherEvents

    if _, err = evalWords(append([]string{"launcherPageMenu"}, labels...)...); err != nil {
        return "", "", "", err
    }

    if len(events) > 0 {
        live = events[0]
    }

    sessions, err := live.updateSessions(base)

    if err != nil {
        return "", "", "", err
    }

    for {
        if _, err = evalWords("update"); err != nil {
            return "", "", "", err
        }

        result, err := evalWords("set", "::applicationChoice")

        if err != nil {
            return "", "", "", err
        }

        if id, end := strings.CutPrefix(result, "end-session "); end {
            call("set", "::applicationChoice", "")

            if sessions[id] && live.Open != nil {
                if err := live.Open("end-session", id); err != nil {
                    Alert(err.Error())
                }

                nextRefresh = time.Time{}
            }
        } else if result != "" {
            action, key, file, err = launcherSelection(choices, result)

            if err != nil || live.Open == nil {
                return action, key, file, err
            }

            switch action {
                case "launch", "show-workspace", "show-base", "show-cache", "workspace-prompt", "system-prompt":
                    call("set", "::applicationChoice", "")

                    if err := live.Open(action, key); err != nil {
                        Alert(err.Error())
                    }

                case "manage", "mount-workspace", "recover", "system":
                    call("set", "::applicationChoice", "")

                    if err := live.openManager(action, key); err != nil {
                        Alert(err.Error())
                    }

                    nextRefresh = time.Time{}

                default:
                    return action, key, file, nil
            }
        }

        //Aqua can change backing density without changing the window size
        if dpi := rasterDPIFor(".launcher", art.points); dpi != art.device {
            art.device = dpi
            lastBook = ""

            art.workplaceImages(opts.Theme, choices)
            art.launcherButtons(opts.Theme)
            call("launcherRefreshBars", ".launcher")
        }

        click := call("launcherNotebookClick")

        var x, y int

        if _, e := fmt.Sscanf(click, "%d %d", &x, &y); e == nil && notebook != nil {
            pt := art.logicalPoint(x, y)

            if page := notebook.PageAt(pt.X, pt.Y); page >= 0 && page < len(labels) {
                call("launcherBookSelect", strconv.Itoa(page))
            }
        }

        state := call("launcherBookState")

        if state != lastBook {
            var width, height, active int

            if _, e := fmt.Sscanf(state, "%d %d %d", &width, &height, &active); e == nil {
                notebook = art.notebook(opts.Theme, labels, active, width, height)

                if notebook != nil {
                    r := art.bounds(notebook.Content)

                    art.publish("pmLauncherBook", notebook.Image, image.Pt(width, height))
                    call("launcherBookPaint", "pmLauncherBook", num(r.Min.X), num(r.Min.Y), num(r.Dx()), num(r.Dy()))

                    //resolve page geometry before painting bars for this frame
                    call("update", "idletasks")

                    lastBook = state
                }
            }
        }

        art.scrollbars(opts.Theme)

        if live.Refresh != nil && time.Now().After(nextRefresh) {
            nextRefresh = time.Now().Add(refreshInterval)

            var replaced bool

            if live.Reload != nil {
                if updated, changed := live.Reload(); changed {
                    choices = updated
                    replaced = true
                }
            }

            sessions, err = live.updateSessions(base)

            if err != nil {
                return "", "", "", err
            }

            if err = live.Refresh(); err != nil {
                return "", "", "", err
            }

            if replaced {
                art.workplaceImages(opts.Theme, choices)

                words := launcherCatalogWords([]string{"launcherPopulate"}, choices)

                if _, err := evalWords(words...); err != nil {
                    return "", "", "", err
                }

                prior = make([]string, len(choices))
            }

            for i, choice := range choices {
                value := launcherUsageKey(choice)

                if replaced {
                    prior[i] = value

                    continue
                }

                if value != prior[i] {
                    prior[i] = value

                    if _, err = evalWords(
                        "launcherUpdate",
                        strconv.Itoa(i),
                        choice.Status,
                        choice.LastStarted,
                        choice.Usage,
                        strconv.FormatUint(choice.Starts, launcherRadix),
                        strconv.FormatInt(choice.LastStartUnix, launcherRadix),
                        strconv.FormatInt(choice.UsageSeconds, launcherRadix),
                        choice.Download,
                        strconv.Itoa(choice.DownloadPercent),
                    ); err != nil {
                        return "", "", "", err
                    }
                }
            }
        }

        time.Sleep(launcherEventInterval)
    }
}

// launcherSelection maps only active, trusted catalog entries to commands.
func launcherSelection(choices []ApplicationChoice, result string) (string, string, string, error) {
    if result == "cancel" || result == "system" || result == "system-prompt" ||
        result == "show-base" || result == "show-cache" {
        return result, "", "", nil
    }

    action, value, _ := strings.Cut(result, " ")

    if action == "file" {
        return action, "", value, nil
    }

    if action == "settings" {
        theme, lang, _ := strings.Cut(value, " ")

        return action, theme, lang, nil
    }

    if action == "launch" || action == "manage" || action == "favorite" ||
        action == "show-workspace" || action == "mount-workspace" || action == "recover" ||
        action == "workspace-prompt" {
        for index, choice := range choices {
            if !choice.Showcase && value == strconv.Itoa(index) && (action != "workspace-prompt" || choice.Persistent) {
                return action, choice.Key, "", nil
            }
        }
    }

    return "", "", "", fmt.Errorf("invalid native launcher selection")
}

// FileActions lets a host operate on the current read-only preview without
// dismissing the picker. Each selected name comes from the original snapshot.
type FileActions struct {
    View   func(name string) error
    Export func(names []string, destination string, zip bool) error
}

// ManageWorkspace opens the requested file or mount dialog. With file
// callbacks, preview and export preserve filters and the current selection.
// A command that changes the saved drive returns to the owning host.
func ManageWorkspace(
    name string,
    files []WorkspaceFile,
    mounts []LauncherMount,
    legacy, prepared, mountFirst bool,
    warnings, theme string,
    actions ...FileActions,
) (string, error) {
    if err := initialize(); err != nil {
        return "", err
    }

    const (
        minimumWidth  = 690 // Logical pels for the four PM buttons and search controls.
        minimumHeight = 356 // Leave room for a warning and a short file list.
    )

    art := installDialogArtwork(theme, []string{
        "View file…",
        "Import file…",
        "Import ZIP…",
        "Export…",
        "ZIP + EAs…",
        launcherFolderLabel(),
        "Choose folder…",
        "Forget mapping",
        "Close",
    }, minimumWidth, minimumHeight)

    defer art.close()

    words := []string{
        "workspacePicker",
        theme,
        name,
        strconv.FormatBool(legacy),
        strconv.FormatBool(prepared),
        strconv.FormatBool(mountFirst),
        warnings,
        strconv.Itoa(len(files)),
    }

    for _, file := range files {
        words = append(words, file.Name, FormatFileSize(file.Size))
    }

    for _, m := range mounts {
        words = append(words, m.Letter, m.Folder, strconv.FormatBool(m.ReadWrite), strconv.FormatBool(m.Pending))
    }

    if _, err := evalWords(words...); err != nil {
        return "", err
    }

    defer call("launcherCloseDialog", ".workspace")

    return art.waitFiles(theme, ".workspace", "::workspaceChoice", files, actions)
}

// waitFiles keeps both file pickers open after nonmutating actions.
// Import, registration, program startup and cancel return to their owner.
func (art *launcherArtwork) waitFiles(
    theme, window, choice string,
    files []WorkspaceFile,
    actions []FileActions,
) (string, error) {
    for {
        result, err := art.waitDialog(theme, window, choice)

        if err != nil || len(actions) == 0 {
            return result, err
        }

        kind, values, _ := strings.Cut(result, " ")

        if kind != "view" && kind != "export" && kind != "exportZIP" {
            return result, nil
        }

        call("set", choice, "")

        if err := actions[0].perform(window, files, kind, values); err != nil {
            Alert(err.Error())
        }
    }
}

// perform resolves visible selections by original row number. Only the
// picker supplies a host path. Guest names can never become destinations.
func (a FileActions) perform(window string, files []WorkspaceFile, kind, values string) error {
    const singleFile = 1 // Preview and raw export support one file only.

    indices, target, hasPath := strings.Cut(values, " ")
    seen := make(map[int]bool)

    var names []string

    for index := range strings.SplitSeq(indices, ",") {
        row, err := strconv.Atoi(index)

        if err != nil || row < 0 || row >= len(files) || seen[row] {
            return fmt.Errorf("invalid file selection")
        }

        seen[row] = true
        names = append(names, files[row].Name)
    }

    if kind == "view" && !hasPath && len(names) == singleFile && a.View != nil {
        return withManagerDialog(window, func() error {
            return a.View(names[0])
        })
    }

    if (kind == "export" || kind == "exportZIP") && target != "" && a.Export != nil {
        return a.Export(names, target, len(names) > singleFile || kind == "exportZIP")
    }

    return fmt.Errorf("invalid file action")
}

// dockIcon is the PM Anywhere fallback for programs without application art.
//
//go:embed pm-anywhere.png
var dockIcon []byte

// launcherIconSide reserves one square in logical PM pels for each program.
const launcherIconSide = 48

// launcherIcon fits the visible part of an original icon to the device
// surface. Missing icons use the full-size artwork shared with the Mac Dock.
func launcherIcon(source image.Image, dpi int) *image.RGBA {
    const margin = 4 // Clear space on each side, in logical PM pels.

    iconSide := pixels(launcherIconSide, dpi)
    artworkSide := pixels(launcherIconSide - 2 * margin, dpi)
    dst := image.NewRGBA(image.Rect(0, 0, iconSide, iconSide))

    if source == nil {
        artwork, err := png.Decode(bytes.NewReader(dockIcon))

        if err != nil {
            return dst
        }

        marginPixels := (iconSide - artworkSide) / 2
        origin := image.Pt(marginPixels, marginPixels)
        target := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(artworkSide, artworkSide))}

        draw.CatmullRom.Scale(dst, target, artwork, artwork.Bounds(), draw.Src, nil)

        return dst
    }

    bounds := source.Bounds()
    visible := image.Rectangle{}

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            _, _, _, alpha := source.At(x, y).RGBA()

            if alpha != 0 {
                pixel := image.Rect(x, y, x + 1, y + 1)
                visible = visible.Union(pixel)
            }
        }
    }

    if visible.Empty() {
        return dst
    }

    w, h := visible.Dx(), visible.Dy()

    if w >= h {
        h = max(1, h * artworkSide / w)
        w = artworkSide
    } else {
        w = max(1, w * artworkSide / h)
        h = artworkSide
    }

    origin := image.Pt((iconSide - w) / 2, (iconSide - h) / 2)

    target := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(w, h))}

    draw.ApproxBiLinear.Scale(dst, target, source, visible, draw.Src, nil)

    return dst
}

// launcherUsageKey identifies display-only statistics that can change while
// the native center remains open.
func launcherUsageKey(choice ApplicationChoice) string {
    return fmt.Sprintf(
        "%s|%s|%s|%d|%d|%d|%s|%d",
        choice.Status,
        choice.LastStarted,
        choice.Usage,
        choice.Starts,
        choice.LastStartUnix,
        choice.UsageSeconds,
        choice.Download,
        choice.DownloadPercent,
    )
}

// installWorkspaceArtwork uses the identical PM caption/button renderer in
// the host's file-management and preview windows. Tk handles activation.
func installWorkspaceArtwork(theme string, labels []string) *launcherArtwork {
    const (
        minimumWidth  = 760 // Fit a full 620-pixel image preview plus its frame.
        minimumHeight = 560 // Fit a 420-pixel preview, caption, details and Close.
    )

    return installDialogArtwork(theme, labels, minimumWidth, minimumHeight)
}

// installDialogArtwork registers the shared PM caption and command images
// for one dialog, using its logical minimum size to fit the monitor.
func installDialogArtwork(theme string, labels []string, minimumWidth, minimumHeight int) *launcherArtwork {
    artwork := newLauncherArtwork(minimumWidth, minimumHeight)
    artwork.device = rasterDPI(artwork.points)

    call("set", "::launcherImages", "")
    call("array", "unset", "::launcherButtonArt")

    artwork.actions = labels

    artwork.dialogImages(theme)

    return artwork
}
