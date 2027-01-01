package main

import (
    "archive/zip"
    "bytes"
    "fmt"
    "image/png"
    "os"
    "path/filepath"
    "strings"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// launcherFeatures describes tested or documented functions of bundled apps.
// Unverified functionality is explicitly labeled, rather than advertised.
var launcherFeatures = map[string]string{
    "files":    "Drive tree, directory navigation, file and folder icons, text/XML viewing and bookmarks. Some Workplace Shell integration remains incomplete.",
    "fbthumb":  "Thumbnail browsing and virtual photographs. Custom controls are still undergoing compatibility testing.",
    "fbcenter": "Desktop controls and virtual master volume. Full Workplace Shell integration is not yet verified.",
    "editor":   "Open, edit and save text documents; Save As, F2 save, calculator and options. Some clipboard and printing functions remain incomplete.",
    "mdiedit":  "Multiple document windows and editor menus. Find, Help and window placement are still being tested.",
    "bitmap":   "Open BMP files, stretch images, and move between bitmap array images. Original guest menus.",
    "pmview":   "Open and save images, thumbnails, selections, crop, undo, filters and PNG conversion. Trial; TWAIN and printer support are incomplete.",
    "mixomat":  "Virtual Sound Blaster mixer, master levels, linked left/right sliders and settings notebook. No physical OS/2 sound card required.",
    "doom":     "Original shareware 1.9b beta. DIVE video, keyboard, mouse, digital effects and MIDI tested. Multiplayer is unverified.",
    "sysbench": "Original system benchmark: graphics, DIVE and configuration tests; disk and CPU timing are virtual.",
}

// launcherDateAndSize uses the original ZIP member timestamp where available,
// otherwise leaves the original date unknown. Host file times do not establish
// an application release or build date.
func launcherDateAndSize(path, member string, data []byte, pinnedSize int64) (date, size string, length int64) {
    const dateLayout = "2006-01-02"

    date, size = "Unknown", "Unknown"
    length = pinnedSize

    if pinnedSize > 0 {
        size = fmt.Sprintf("%s (pinned package)", launcherBytes(pinnedSize))
    }

    if data == nil {
        return date, size, length
    }

    length = int64(len(data))
    size = launcherBytes(length)

    if strings.EqualFold(filepath.Ext(path), ".zip") {
        size += " (archive)"

        if reader, err := zip.NewReader(bytes.NewReader(data), length); err == nil {
            var chosen *zip.File

            for _, file := range reader.File {
                match := strings.EqualFold(file.Name, member)

                if member == "" {
                    match = strings.EqualFold(filepath.Ext(file.Name), ".exe")
                }

                if match {
                    if chosen != nil {
                        chosen = nil

                        break
                    }

                    chosen = file
                }
            }

            if chosen != nil && !chosen.Modified.IsZero() {
                return chosen.Modified.Format(dateLayout) + " (original EXE)", launcherBytes(int64(chosen.UncompressedSize64)) + " EXE / " + size, length
            }
        }
    }

    return date, size, length
}

// launcherBytes formats the exact package length with a readable binary unit.
func launcherBytes(size int64) string {
    const (
        kiB = 1024
        miB = kiB * kiB
    )

    if size >= miB {
        return fmt.Sprintf("%.2f MiB", float64(size) / miB)
    }

    if size >= kiB {
        return fmt.Sprintf("%.1f KiB", float64(size) / kiB)
    }

    return fmt.Sprintf("%d bytes", size)
}

// launcherChoice decodes an original icon without executing guest code or
// fetching optional archives, and reports factual original-package metadata.
func launcherChoice(app launcherApp, base, apps string) desktop.ApplicationChoice {
    var guestImage *pm.Image
    var views hostfile.Scope

    defer views.Close()

    archive, pinnedSize, recorded, ok := catalog.Describe(apps, app.example)

    if !ok {
        archive.Name = filepath.Base(app.archive)
        archive.Member = app.member
        archive.Data, _ = readProgramSource(app.archive, &views)
    }

    if archive.Data != nil {
        if _, data, err := program.Decode(archive.Name, archive.Data, archive.Member); err == nil {
            guestImage, _ = pm.Load(data)
        }
    }

    date, size, sizeBytes := launcherDateAndSize(archive.Name, archive.Member, archive.Data, pinnedSize)

    if recorded != "" {
        date = recorded + " (archive record)"
    }

    features := launcherFeatures[app.key]

    if features == "" {
        features = app.detail
    }

    icon := guestImage.OriginalApplicationIcon()

    if app.example != "" {
        //reuse the pinned guest's catalog artwork so rendering the launcher
        //does not require a download
        file := filepath.Join(filepath.Dir(apps), "web", "icons", app.example + ".png")

        if f, e := os.Open(file); e == nil {
            if art, e := png.Decode(f); e == nil {
                icon = art
            }

            f.Close()
        }
    }

    choice := desktop.ApplicationChoice{
        Key:        app.key,
        Name:       app.name,
        Detail:     app.detail,
        Category:   app.category,
        Tags:       app.tags,
        Features:   features,
        Updated:    date,
        Size:       size,
        Status:     launcherWorkspaceStatus(app, base),
        SizeBytes:  sizeBytes,
        Demo:       app.demo,
        Persistent: !app.transient,
        Icon:       icon,
    }

    applyCatalogueTags(&choice)

    return choice
}

// launcherWorkspaceStatus reads only the presence of an existing saved
// profile, so the center can refresh it when a guest closes.
func launcherWorkspaceStatus(app launcherApp, base string) string {
    if app.installed != nil {
        return "Shared C: · Files and settings are shared. Run one installed program at a time."
    }

    status := "Private C: · Created on first launch"

    if app.transient {
        status = "Temporary C: · Files are discarded on exit"
    } else if workspace.ProfileInitialized(filepath.Join(base, app.key)) {
        status = "Private C: · Files and settings are saved for this program"
    } else if workspace.ProfileExists(filepath.Join(base, app.key)) {
        status = "Private C: · Mounts saved. Drive created on first launch."
    }

    return status
}
