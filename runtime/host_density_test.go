package pm

import (
    "bytes"
    "image"
    "slices"
    "testing"
)

// TestHostControlDensity compares host notebook layout and input at
// Retina densities with the standard PM logical geometry. It also checks
// that a launcher button is painted by the same WC_BUTTON path.
func TestHostControlDensity(t *testing.T) {
    const (
        bookWidth    = 750 // Logical width reserved for the seven launcher tabs.
        bookHeight   = 400 // Includes all seven bound tabs on Warp 3.
        buttonWidth  = 100 // Logical Launch button dimensions.
        buttonHeight = 26
        handle       = 1   // Private drawing target, no guest window.
        active       = 1   // Second page selected.
        retina       = 2   // Backing pixels per Tk point.
        whole        = 100 // UI percentages are relative to the logical PM display.
    )

    labels := []string{"Discover", "Programs", "Favorites", "Demos & Tests", "Files & Drives", "Settings", "Help"}
    percentages := []int{100, 125, 150, 175, 200} // Supported Mac scale menu entries.

    for _, theme := range []string{"warp3", "warp4", "ecs"} {
        reference := RenderHostNotebook(theme, labels, active, bookWidth, bookHeight)

        if reference == nil {
            t.Fatalf("%s logical layout failed", theme)
        }

        p := newPresentation()
        p.warp3 = theme == "warp3"
        p.ecs = theme == "ecs"
        p.titles[handle] = "Launch"
        view := ClientView{Width: buttonWidth, Height: buttonHeight, face: p.controlFace()}
        item := dialogItem{
            Handle: handle,
            Class:  wcButton,
            Style:  bsPushButton | bsDefault,
            W:      buttonWidth,
            H:      buttonHeight,
        }

        p.drawItem(&view, item)

        for _, percent := range percentages {
            dpi := logicalDPI * percent * retina / whole
            book := RenderHostNotebookAtDPI(theme, labels, active, bookWidth, bookHeight, dpi)
            expectedSize := image.Pt(bookWidth * percent * retina / whole, bookHeight * percent * retina / whole)

            if book == nil || book.Image.Rect.Size() != expectedSize ||
                book.Content != reference.Content || !slices.Equal(book.tabs, reference.tabs) {
                t.Fatalf("%s at %d%% changed the notebook geometry", theme, percent)
            }

            visible := 0

            for _, tab := range book.tabs {
                if tab.part != majorTab {
                    continue
                }

                x := tab.x + tab.w / 2
                y := bookHeight - tab.y - tab.h / 2 - 1

                if book.PageAt(x, y) != tab.page - 1 {
                    t.Fatalf("%s at %d%% has an unreachable tab %q", theme, percent, tab.caption)
                }

                visible++
            }

            if visible != len(labels) {
                t.Fatalf("%s at %d%% hides a launcher page", theme, percent)
            }

            button := HostPushButtonAtDPI(theme, "Launch", buttonWidth, buttonHeight, false, false, true, dpi)
            expected := image.NewRGBA(image.Rect(0, 0, buttonWidth * percent * retina / whole, buttonHeight * percent * retina / whole))

            view.PaintAtDPI(expected, dpi)

            if button == nil || button.Rect != expected.Rect || !bytes.Equal(button.Pix, expected.Pix) {
                t.Fatalf("%s at %d%% differs from WC_BUTTON", theme, percent)
            }
        }
    }
}

// TestHostBackingLimits checks both PM and device dimensions before any
// allocation, including large products and an unsupported device density.
func TestHostBackingLimits(t *testing.T) {
    const (
        empty  = 0    // Zero-sized logical bounds.
        side   = 1    // Minimum nonempty control.
        square = 1024 // A fourfold display would exceed the 16 MP pixel budget.
    )

    if hostBacking(empty, side, logicalDPI) != nil ||
        hostBacking(maxSurfaceAxis + 1, side, logicalDPI) != nil ||
        hostBacking(side, maxSurfaceAxis, maxControlDPI) != nil ||
        hostBacking(square, square, maxControlDPI) != nil ||
        hostBacking(side, side, maxControlDPI + 1) != nil {
        t.Fatal("accepted an invalid or oversized PM surface")
    }
}
