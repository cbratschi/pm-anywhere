package pm

import (
    "image"
    "strings"
    "testing"
)

// TestPMViewActionBar checks the Help alignment and startup deletions in
// both the initial frame snapshot and the live Edit submenu.
func TestPMViewActionBar(t *testing.T) {
    const (
        editMenu = 1216 // PMView's Edit submenu.
        crop     = 1044 // Last remaining command in the English OS/2 trial.
        editRows = 8    // Seven commands and a separator after Undo Enabled.
    )

    m, _ := pmViewPair(t)

    if len(m.Menu) == 0 || m.Menu[len(m.Menu) - 1].Label != "~Help" {
        t.Fatal("missing Help cascade")
    }

    for i, item := range m.Menu {
        if item.RightAligned() != (i == len(m.Menu) - 1) {
            t.Fatalf("wrong action bar alignment for %q", item.Label)
        }
    }

    path := submenuPath(m.Menu, editMenu)

    if len(path) == 0 || len(path[0].Children) != editRows {
        t.Fatal("the Edit menu still includes removed rows")
    }

    initial := path[0].Children
    live, err := m.TrackSubmenu(editMenu, true)

    if err != nil {
        t.Fatal(err)
    }

    if len(live) != len(initial) || initial[len(initial) - 1].ID != crop {
        t.Fatal("Edit must end at Crop", initial)
    }

    for i, item := range live {
        if item.ID != initial[i].ID || item.Label == "" && item.style & misSeparator == 0 {
            t.Fatalf("stale menu row %d, %+v", i, item)
        }
    }

    if _, err := m.TrackSubmenu(editMenu, false); err != nil {
        t.Fatal(err)
    }
}

// TestPMViewInitialSelection queries the original View > Show cascade
// before the first drag. Its checked option controls future selections.
// No tool should open until the image has a marked rectangle.
func TestPMViewInitialSelection(t *testing.T) {
    const (
        showMenu      = 1230 // View > Show in the trial's English resources.
        selectionInfo = 1126 // Visibility of the modeless selection palette.
    )

    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    for _, want := range []bool{true, false, true} {
        if items, err := m.TrackSubmenu(showMenu, true); err != nil || len(items) == 0 {
            t.Fatalf("opening Show returned %d entries, error %v", len(items), err)
        }

        enabled, checked := m.MenuState(selectionInfo)

        if !enabled || checked != want || m.FloatingWindow() != nil {
            t.Fatalf(
                "initial selection option enabled=%v checked=%v, want %v",
                enabled,
                checked,
                want,
            )
        }

        if _, err := m.TrackSubmenu(showMenu, false); err != nil {
            t.Fatal(err)
        }

        if err := m.Command(selectionInfo); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.BeginDrag(155, 110, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(301, 212, true); err != nil {
        t.Fatal(err)
    }

    selected := m.DisplayDrawing()

    if selected == m.Drawing || m.FloatingWindow() != nil || m.capture != 0 {
        t.Fatal("the unchecked option must leave the selection usable without a tool")
    }

    if err := m.Command(selectionInfo); err != nil {
        t.Fatal(err)
    }

    tool := m.FloatingWindow()

    if tool == nil || tool.Title != "Selection Info" ||
        m.DisplayDrawing() != selected || m.capture != 0 || m.Modal() {
        t.Fatal("first activation lost the rectangle, captured the mouse or failed to open")
    }
}

// TestPMViewSubmenuTracking checks shortcut installation and removal in
// the English trial. Closing Next/Previous also restores entries in its
// nested File List. A failed text update makes PMView exit without a fault.
func TestPMViewSubmenuTracking(t *testing.T) {
    const (
        nextPrevious = 1202 // File > Next/Previous.
        paste        = 1217 // Edit > Paste.
        zoom         = 1228 // View > Zoom.
        page         = 1229 // View > Page.
        show         = 1230 // View > Show.
    )

    type submenuCase struct {
        id       int
        shortcut string // Accelerator of the first item, empty for Show.
    }

    branches := []submenuCase{
        {nextPrevious, "Home"},
        {paste, "Ctrl+V"},
        {page, "Alt+Home"},
        {zoom, "-"},
        {show, ""},
    }

    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    for range 2 {
        for _, branch := range branches {
            items, err := m.TrackSubmenu(branch.id, true)

            if err != nil || len(items) == 0 {
                t.Fatalf("submenu %d returned %d items, error %v", branch.id, len(items), err)
            }

            _, shortcut, _ := strings.Cut(items[0].Label, "\t")

            if shortcut != branch.shortcut {
                t.Fatalf(
                    "submenu %d has %q, want shortcut %q",
                    branch.id,
                    items[0].Label,
                    branch.shortcut,
                )
            }

            if _, err := m.TrackSubmenu(branch.id, false); err != nil {
                t.Fatal(err)
            }

            if m.Stopped() || m.Busy() || m.Modal() {
                t.Fatalf("PMView did not return to the document after submenu %d", branch.id)
            }
        }
    }
}

// TestPMViewPasteSelection copies part of the original image through the
// guest clipboard and verifies the pixels in Paste > As New Image.
func TestPMViewPasteSelection(t *testing.T) {
    const (
        copyImage = 1041 // Edit > Copy.
        paste     = 1217 // Edit > Paste.
        newImage  = 1043 // Paste > As New Image.
    )

    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    if enabled, _ := m.MenuState(paste); enabled {
        t.Fatal("Paste was enabled with an empty clipboard")
    }

    //the guest includes both pixels at the drag endpoints
    original := m.Drawing.Image
    area := image.Rect(155, 110, 302, 213)
    offset := area.Min.Sub(image.Pt(m.Drawing.X, m.Drawing.Y))

    if err := m.BeginDrag(area.Min.X, area.Min.Y, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(area.Max.X - 1, area.Max.Y - 1, true); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(copyImage); err != nil {
        t.Fatal(err)
    }

    if enabled, _ := m.MenuState(paste); !enabled || m.clipboard.opened {
        t.Fatal("Copy failed to enable Paste and release the guest clipboard")
    }

    if err := m.Command(newImage); err != nil {
        t.Fatal(err)
    }

    if m.Stopped() || m.Modal() || m.Drawing == nil ||
        m.Drawing.Image.Bounds().Size() != area.Size() {
        t.Fatalf("unexpected pasted image in %q", m.Title())
    }

    for y := range area.Dy() {
        for x := range area.Dx() {
            r, g, b, a := original.At(offset.X + x, offset.Y + y).RGBA()
            pr, pg, pb, pa := m.Drawing.Image.At(x, y).RGBA()

            if r != pr || g != pg || b != pb || a != pa {
                t.Fatalf("pasted pixel at (%d, %d) differs from the selection", x, y)
            }
        }
    }
}
