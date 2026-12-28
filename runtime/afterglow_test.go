package pm

import (
    "os"
    "slices"
    "testing"
)

// TestAfterglowDrag verifies the bundled LX captures a press, repaints in
// both directions before release and stops tracking after the button goes up.
func TestAfterglowDrag(t *testing.T) {
    useTestEngine(t)

    const (
        width  = 640
        height = 480
        startX = width / 4
        y      = height / 2
    )

    data, err := os.ReadFile("../web/demos/pascal/COAST.EXE")

    if err != nil {
        t.Fatal(err)
    }

    m, err := New("COAST.EXE", data, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    if err := m.BeginDrag(startX, y, 0); err != nil {
        t.Fatal(err)
    }

    if m.capture != m.clientHWND || m.dragTarget != m.clientHWND {
        t.Fatal("Afterglow did not capture the pointer")
    }

    initial := slices.Clone(m.Canvas().Marks)

    for _, x := range []int{width - startX, startX} {
        if err := m.DragTo(x, y, false); err != nil {
            t.Fatal(err)
        }

        if slices.Equal(initial, m.Canvas().Marks) != (x == startX) {
            t.Fatalf("unexpected sun position during drag to x=%d", x)
        }
    }

    if err := m.DragTo(width / 2, y, true); err != nil {
        t.Fatal(err)
    }

    released := slices.Clone(m.Canvas().Marks)

    if m.capture != 0 || m.dragTarget != 0 || slices.Equal(released, initial) {
        t.Fatal("release did not move the sun and end capture")
    }

    if _, err := m.MovePointer(startX, y); err != nil {
        t.Fatal(err)
    }

    if !slices.Equal(released, m.Canvas().Marks) {
        t.Fatal("uncaptured motion moved the sun")
    }
}
