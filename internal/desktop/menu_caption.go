package desktop

import (
    "strings"

    pm "pmanywhere/runtime"
)

// menuLabel identifies a dynamic MM_SETITEMTEXT target. A path and row
// distinguish siblings even when a menu reuses a command ID.
type menuLabel struct {
    raw, slot string
}

// menuImages retains the raster backing of each installed guest menu item.
// A submenu may replace its entries while the parent still needs its images.
type menuImages struct {
    rasters rasterCache
    rows    map[string]menuImageRow
    dpi     int
    used    int // Logical text area charged against the window's paint budget.
}

// menuImageRow owns both columns in normal, selected and disabled colors.
type menuImageRow struct {
    names []string
    cost  int
}

// remove releases a single row before an MM_SETITEMTEXT replacement.
func (m *menuImages) remove(slot string) {
    if row, ok := m.rows[slot]; ok {
        call(append([]string{"image", "delete"}, row.names...)...)

        for _, name := range row.names {
            m.rasters.discard(name)
        }

        m.used -= row.cost

        delete(m.rows, slot)
    }
}

// clearBranch discards a replaced popup subtree, or the complete previous
// menu if a new frame has been installed in the current interpreter.
func (m *menuImages) clearBranch(parent string) {
    for slot := range m.rows {
        if parent == "" || strings.HasPrefix(slot, parent + ":") || strings.HasPrefix(slot, parent + ".") {
            m.remove(slot)
        }
    }
}

// menuImage lays out a guest label once and keeps direct color variants
// available to the nonblocking Tk pointer tracker. The native theme and
// over-budget rows keep their accessible text without allocating a bitmap.
func (w *window) menuImage(slot string, label pm.MenuLabel, heading bool) string {
    const (
        normal   = 0x000000 // PM menu foreground.
        selected = 0xffffff // Highlighted command.
        disabled = 0x777777 // Disabled command in both host themes.
    )

    if w.Theme == "native" {
        return ""
    }

    images := &w.menuImages

    images.remove(slot)

    if images.rows == nil {
        images.rows = make(map[string]menuImageRow)
    }

    available := pm.TextPixelBudget - images.used
    remaining := available
    title, shortcut := label.Strips(heading, images.dpi, &remaining)

    if title.Text == "" {
        return ""
    }

    row := menuImageRow{cost: available - remaining}
    base := "pmMenuText" + slot

    for _, strip := range []pm.MenuStrip{title, shortcut} {
        if strip.Text == "" {
            break
        }

        position, _ := placeStrip(strip.TextStrip, 0, 0, w.dpi)

        for _, state := range []struct {
            variant string
            ink     int
        }{{"normal", normal}, {"selected", selected}, {"disabled", disabled}} {
            strip.Ink = state.ink
            name := base + "-" + state.variant
            art := position.padded(strip.Draw(&w.painter))

            if !images.rasters.upload(name, art, position.points) {
                scaled := resample(art, position.points.X, position.points.Y)

                call("image", "create", "photo", name, "-data", photo(scaled), "-format", "png")
            }

            row.names = append(row.names, name)
        }

        base += "-key"
    }

    images.rows[slot] = row
    images.used += row.cost

    return "pmMenuText" + slot
}
