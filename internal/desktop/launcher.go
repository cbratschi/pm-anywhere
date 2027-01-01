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
    Icon                                   image.Image
}

// WorkspaceFile is a visible virtual file with its actual byte length.
type WorkspaceFile struct {
    Name string
    Size int64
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
    Reload  func() bool // Rebuild program choices after an installed guest exits.
    Open    func(action, key string) error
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
        minimumWidth  = 750 // Logical PM minimum for the seven tabs and file actions.
        minimumHeight = 480 // Keep the gallery and action row visible.
    )

    art := newLauncherArtwork(minimumWidth, minimumHeight)

    defer art.close()

    art.device = rasterDPI(art.points)

    art.workplaceImages(opts.Theme, choices)

    cache, _ := catalog.CacheDirectory()
    words := []string{"applicationPicker", opts.Theme, opts.Language, base, cache}

    for i, choice := range choices {
        words = append(
            words,
            choice.Key,
            choice.Name,
            choice.Detail,
            strconv.FormatBool(choice.Demo),
            strconv.FormatBool(choice.Persistent),
            strconv.FormatBool(choice.Shared),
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

    if _, err = evalWords(words...); err != nil {
        return "", "", "", err
    }

    defer evalWords("applicationClose")

    art.launcherButtons(opts.Theme)

    //Tk remains on the startup thread; update local usage figures without
    //destroying the workplace when a child exits or a workspace is saved.
    const (
        eventInterval   = 20 * time.Millisecond
        refreshInterval = time.Second
    )

    prior := make([]string, len(choices))

    for i, choice := range choices {
        prior[i] = launcherUsageKey(choice)
    }

    nextRefresh := time.Now().Add(refreshInterval)

    var notebook *pm.HostNotebook

    lastBook := ""
    labels := []string{"Discover", "Programs", "Favorites", "Tests", "Files & Drives", "Settings", "Help"}

    var live LauncherEvents

    if _, err = evalWords(append([]string{"launcherPageMenu"}, labels...)...); err != nil {
        return "", "", "", err
    }

    if len(events) > 0 {
        live = events[0]
    }

    for {
        if _, err = evalWords("update"); err != nil {
            return "", "", "", err
        }

        result, err := evalWords("set", "::applicationChoice")

        if err != nil {
            return "", "", "", err
        }

        if result != "" {
            action, key, file, err = launcherSelection(choices, result)

            if err != nil || live.Open == nil {
                return action, key, file, err
            }

            switch action {
                case "launch", "show-workspace", "show-base", "show-cache":
                    call("set", "::applicationChoice", "")

                    if err := live.Open(action, key); err != nil {
                        Alert(err.Error())
                    }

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

            if live.Reload != nil && live.Reload() {
                return "reload", "", "", nil
            }

            if err = live.Refresh(); err != nil {
                return "", "", "", err
            }

            for i, choice := range choices {
                value := launcherUsageKey(choice)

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

        time.Sleep(eventInterval)
    }
}

// launcherSelection maps only active, trusted catalog entries to commands.
func launcherSelection(choices []ApplicationChoice, result string) (string, string, string, error) {
    if result == "cancel" || result == "system" || result == "show-base" || result == "show-cache" {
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
        action == "show-workspace" || action == "mount-workspace" {
        for index, choice := range choices {
            if !choice.Showcase && value == strconv.Itoa(index) {
                return action, choice.Key, "", nil
            }
        }
    }

    return "", "", "", fmt.Errorf("invalid native launcher selection")
}

// ManageWorkspace displays saved virtual files and mount mappings. Return
// only a host-confirmed action, leaving actual profile changes to the caller.
func ManageWorkspace(
    name string,
    files []WorkspaceFile,
    mounts []LauncherMount,
    legacy, prepared, mountFirst bool,
    warnings, theme string,
) (string, error) {
    if err := initialize(); err != nil {
        return "", err
    }

    art := installWorkspaceArtwork(theme, []string{
        "View file…",
        "Import into C:\\IMPORT…",
        "Export selected file…",
        launcherFolderLabel(),
        "Choose folder…",
        "Forget mapping",
        "Back to center",
    })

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
        words = append(words, file.Name, strconv.FormatInt(file.Size, launcherRadix))
    }

    for _, m := range mounts {
        words = append(words, m.Letter, m.Folder, strconv.FormatBool(m.ReadWrite), strconv.FormatBool(m.Pending))
    }

    return art.dialog(theme, ".workspace", "::workspaceChoice", words...)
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
        minimumWidth  = 760 // Reserve room for the four-action row.
        minimumHeight = 560 // Keep files and mounts visible together.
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
