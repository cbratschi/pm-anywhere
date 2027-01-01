package pm

import (
    "os"
    "testing"

    "pmanywhere/program"
)

// TestGallery runs Bitmap Viewer's own Next and Previous commands through
// the menu and toolbar. Both images live inside the same BA file.
func TestGallery(t *testing.T) {
    const (
        nextMenu       = 202 // Menu IDs and distinct WC_BUTTON IDs in Bitmap Viewer 1.20.
        previousMenu   = 203
        nextButton     = 0x20ca
        previousButton = 0x20cb
    )

    m := loadTest(t, "bitmap.zip", "", "C:\\GALLERY.BMP")
    data, err := program.DemoGallery("../apps/SPIRAL.BMP", "../apps/JULIA.BMP")

    if os.IsNotExist(err) {
        t.Skip("missing demo bitmap")
    }

    if err != nil {
        t.Fatal(err)
    }

    if _, err = m.Drive.Put("GALLERY.BMP", data); err != nil {
        t.Fatal(err)
    }

    if err = m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil {
        t.Fatal(m.Title(), m.TakeDialogs())
    }

    if m.Image.Icon(m.ResourceID) == nil || len(m.Buttons) != 3 || m.ToolbarHeight() != 37 {
        t.Fatal("missing icon or toolbar", m.Buttons)
    }

    verifyToolbarBitmaps(t, m)

    // The 10-pixel break separates Open from the pair of touching arrows.
    for i, x := range []int{6, 41, 66} {
        b := m.Buttons[i]

        if b.X != x || b.Y != 6 || b.W != 25 || b.H != 25 {
            t.Fatalf("toolbar button %d: %+v", i, b)
        }
    }

    initial := m.Drawing.Image.At(0, 0)

    for _, id := range []int{nextMenu, previousMenu} {
        if enabled, _ := m.MenuState(id); !enabled {
            t.Fatalf("menu %d disabled", id)
        }

        if err = m.Command(id); err != nil {
            t.Fatal(err)
        }

        if m.Drawing == nil || (m.Drawing.Image.At(0, 0) == initial) != (id == previousMenu) {
            t.Fatalf("wrong bitmap after command %d", id)
        }
    }

    for _, id := range []int{nextButton, previousButton} {
        handle := m.winWindowFromID(params{m.toolbarHandle(), id})

        if err = m.ToolbarButton(handle); err != nil {
            t.Fatal(err)
        }

        if m.Drawing == nil || (m.Drawing.Image.At(0, 0) == initial) != (id == previousButton) {
            t.Fatalf("the frame did not forward toolbar ID %#x to its client", id)
        }
    }

    //repeat the click at each end of the array while the arrow is disabled
    for _, id := range []int{nextButton, nextButton, previousButton, previousButton} {
        handle := m.winWindowFromID(params{m.toolbarHandle(), id})
        button, ok := m.toolbarControl(handle)

        if !ok {
            t.Fatalf("missing gallery arrow %#x", id)
        }

        for _, phase := range []string{"enter", "down", "up", "leave"} {
            if err := m.ToolbarPointer(handle, phase, button.W / 2, button.H / 2); err != nil {
                t.Fatal(err)
            }
        }

        if dialogs := m.TakeDialogs(); len(dialogs) != 0 {
            t.Fatalf("unexpected bitmap prompt after %#x: %v", id, dialogs)
        }

        if m.Drawing == nil || (m.Drawing.Image.At(0, 0) == initial) != (id == previousButton) {
            t.Fatalf("wrong gallery image after pointer click on %#x", id)
        }

        if m.toolbarEnabled(handle) {
            t.Fatalf("gallery arrow %#x stayed enabled past the last image in that direction", id)
        }
    }

    if err = m.Quit(); err != nil {
        t.Fatal(err)
    }
}
