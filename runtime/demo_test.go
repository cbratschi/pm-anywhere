package pm

import (
    "os"
    "testing"
)

// TestDemoLifecycle exercises the command-line path through Bitmap Viewer,
// including cleanup of an image large enough to require a separate allocation.
func TestDemoLifecycle(t *testing.T) {
    data, err := os.ReadFile("../apps/SPIRAL.BMP")

    if os.IsNotExist(err) {
        t.Skip("requires the local demo bitmap")
    }

    if err != nil {
        t.Fatal(err)
    }

    m := loadTest(t, "bitmap.zip", "", "C:\\SPIRAL.BMP")
    name, err := m.Drive.Put("SPIRAL.BMP", data)

    if err != nil {
        t.Fatal(err)
    }

    m.Choose = func() string { return name }

    for index, step := range []func() error{
        m.Run,
        func() error { return m.Command(201) },
        func() error { return m.Resize(460, 262) },
        func() error { return m.Resize(468, 291) },
        func() error { return m.Command(24329) },
        func() error { return m.Command(24330) },
        m.Quit,
    } {
        if err := step(); err != nil {
            t.Fatal(err)
        }

        switch index {
            case 0, 5:
                if m.Drawing == nil || m.Drawing.Image.Bounds().Dx() != 640 {
                    t.Fatalf("step %d: demo was not loaded", index)
                }

            case 4:
                if m.Drawing != nil {
                    t.Fatal("New left the bitmap visible")
                }
        }
    }

    if m.ExitCode != 0 {
        t.Fatalf("exit code %d", m.ExitCode)
    }
}
