package pm

import (
    "image"
    "testing"
)

// treeFolder returns the first folder drawn by the real tree control.
func treeFolder(t *testing.T, m *Machine) (IconRun, image.Image) {
    t.Helper()

    _, _, tree := m.treeWindows()

    for _, icon := range m.Browser().Icons {
        if icon.Window == tree {
            art := m.Image.PointerIcon(icon)

            if art == nil {
                t.Fatal("missing folder artwork")
            }

            return icon, art
        }
    }

    t.Fatal("missing tree folder")

    return IconRun{}, nil
}

// TestFileBrowserFolderHover verifies the guest's diagonal, wrapping copies
// independently of the plus sign, background and pointer timer serials.
func TestFileBrowserFolderHover(t *testing.T) {
    const (
        step    = 1  // The guest moves the image one PM pixel up and right per tick.
        outside = -1 // A pointer beyond the client on both axes.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    icon, original := treeFolder(t, m)

    if _, err := m.MovePointer(icon.X + icon.W / 2, icon.Y + icon.H / 2); err != nil {
        t.Fatal(err)
    }

    check := func(offset int) {
        t.Helper()

        current, art := treeFolder(t, m)

        if current.X != icon.X || current.Y != icon.Y || art.Bounds().Size() != original.Bounds().Size() {
            t.Fatal("animation moved or resized the tree row", current)
        }

        for y := range icon.H {
            for x := range icon.W {
                sx := (x + icon.W - offset) % icon.W
                sy := (y + offset) % icon.H
                want := original.At(original.Bounds().Min.X + sx, original.Bounds().Min.Y + sy)
                got := art.At(art.Bounds().Min.X + x, art.Bounds().Min.Y + y)

                if got != want {
                    t.Fatalf("offset %d at (%d, %d): got %v, want %v", offset, x, y, got, want)
                }
            }
        }
    }

    for tick := step; tick <= icon.W / 2; tick += step {
        view := m.Browser()

        if err := m.PointerTimeout(view.HoverWindow, view.HoverSerial); err != nil {
            t.Fatal(err)
        }

        check(tick)
    }

    if _, err := m.MovePointer(outside, outside); err != nil {
        t.Fatal(err)
    }

    check(0)
}
