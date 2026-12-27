package pm

import (
    "os"
    "testing"

    "pmanywhere/program"
)

// TestGallery runs Bitmap Viewer's own Next and Previous menu commands. Both
// images live inside the same BA file, so directory enumeration cannot fake it.
func TestGallery(t *testing.T) {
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

    // The 10-pixel break separates Open from the pair of touching arrows.
    for i, x := range []int{6, 41, 66} {
        b := m.Buttons[i]

        if b.X != x || b.Y != 6 || b.W != 25 || b.H != 25 {
            t.Fatalf("toolbar button %d: %+v", i, b)
        }
    }

    initial := m.Drawing.Image.At(0, 0)

    for _, id := range []int{202, 203} {
        if enabled, _ := m.MenuState(id); !enabled {
            t.Fatalf("menu %d disabled", id)
        }

        if err = m.Command(id); err != nil {
            t.Fatal(err)
        }

        if m.Drawing == nil || (m.Drawing.Image.At(0, 0) == initial) != (id == 203) {
            t.Fatalf("wrong bitmap after command %d", id)
        }
    }

    if err = m.Quit(); err != nil {
        t.Fatal(err)
    }
}
