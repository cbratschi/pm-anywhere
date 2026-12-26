package pm

import (
    "os"
    "testing"

    "pmanywhere/program"
)

// viewer reads the local EXE outside the timed section.
func viewer(b *testing.B) (string, []byte) {
    b.Helper()
    useTestEngine(b)

    name, data, err := program.Read("../apps/bitmap.zip", "")

    if os.IsNotExist(err) {
        b.Skip("requires apps/bitmap.zip")
    }
    if err != nil {
        b.Fatal(err)
    }

    b.ReportAllocs()

    return name, data
}

// BenchmarkStartup measures LX loading, CPU setup, first idle and teardown.
func BenchmarkStartup(b *testing.B) {
    name, data := viewer(b)

    for b.Loop() {
        m, err := New(name, data, "")

        if err != nil {
            b.Fatal(err)
        }

        err = m.Run()

        m.Close()
        if err != nil {
            b.Fatal(err)
        }
    }
}

// BenchmarkPMCommand toggles Stretch through the real guest message queue.
func BenchmarkPMCommand(b *testing.B) {
    m := loadTest(b, "bitmap.zip", "", "")

    if err := m.Run(); err != nil {
        b.Fatal(err)
    }

    b.ReportAllocs()

    for b.Loop() {
        if err := m.Command(201); err != nil {
            b.Fatal(err)
        }
    }
}

// BenchmarkBitmapResize measures guest layout and paint without the Tk renderer.
func BenchmarkBitmapResize(b *testing.B) {
    m := loadTest(b, "bitmap.zip", "", "")
    name, err := m.Drive.Put("image.bmp", m.Image.Resource(2, 100))

    if err != nil {
        b.Fatal(err)
    }

    m.Choose = func() string { return name }

    if err := m.Run(); err != nil {
        b.Fatal(err)
    }

    for _, id := range []int{24330, 201} {
        if err := m.Command(id); err != nil {
            b.Fatal(err)
        }
    }

    width := 640

    b.ReportAllocs()

    for b.Loop() {
        width = 1281 - width

        if err := m.Resize(width, 420); err != nil {
            b.Fatal(err)
        }
    }
}

// BenchmarkImportDispatch compares the same mutex request with a prelinked
// entry point and the fallback dispatcher, excluding guest CPU time.
func BenchmarkImportDispatch(b *testing.B) {
    m := &Machine{mutex: map[int]int{1: 0}}
    p := params{1}

    for _, entry := range []struct {
        name string
        call importHandler
    }{
        {"lookup", (*Machine).dispatch},
        {"linked", handlerFor("WinRequestMutExSem")},
    } {
        b.Run(entry.name, func(b *testing.B) {
            for b.Loop() {
                entry.call(m, "WinRequestMutExSem", p)
            }
        })
    }
}
