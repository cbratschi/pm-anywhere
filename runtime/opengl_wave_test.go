package pm

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "fmt"
    "image"
    "io"
    "testing"
    "time"
)

// goldModule verifies each private IBM Gold member independent of ZIP order,
// host timestamps and the compression settings used for a local test.
func goldModule(t *testing.T, archive *zip.Reader, name, want string) []byte {
    t.Helper()

    const maxMember = 256 << 10 // The sample executable and toolkit DLLs fit in 256 KiB.

    file, err := archive.Open(name)

    if err != nil {
        t.Fatal(err)
    }

    defer file.Close()

    data, err := io.ReadAll(io.LimitReader(file, maxMember + 1))

    if err != nil {
        t.Fatal(err)
    }

    if len(data) > maxMember || fmt.Sprintf("%x", sha256.Sum256(data)) != want {
        t.Fatal("unexpected IBM Gold fixture member", name)
    }

    return data
}

// nextWaveFrame runs only scheduled work. The original TK worker may
// process the keystroke and publish a new image in separate turns.
func nextWaveFrame(t *testing.T, m *Machine, g *glContext, previous *image.RGBA, ready func() bool) *image.RGBA {
    t.Helper()

    const (
        maxTurns = 12          // Allow the key, a pending frame and multiple worker yields.
        maxDelay = time.Second // A repeating sample should not go idle for a full second.
    )

    for range maxTurns {
        if g.error != glNoError {
            t.Fatalf("original TK renderer reported GL error %#x after %s", g.error, m.LastAPI)
        }

        frame := m.glFront(g.window)

        if frame != nil && ready() && !bytes.Equal(frame.Pix, previous.Pix) {
            return frame
        }

        if !m.BackgroundReady() {
            delay := m.WakeDelay()

            if delay == noWake || time.Duration(delay) * time.Millisecond > maxDelay {
                t.Fatalf("no animation wake after %s (delay %d ms)", m.LastAPI, delay)
            }

            time.Sleep(time.Duration(delay) * time.Millisecond)
        }

        if _, err := m.WakeWorker(); err != nil {
            t.Fatal(err)
        }
    }

    t.Fatalf("no changed frame in %d turns after %s", maxTurns, m.LastAPI)

    return nil
}

// TestOpenGLWaveWindow starts the unmodified IBM TK sample. It checks real
// animation, first-key routing, lighting and both contour coordinate systems.
func TestOpenGLWaveWindow(t *testing.T) {
    const (
        program         = "WAVE.EXE"
        library         = "LIBTK.DLL"
        programHash     = "179ac5e6b94354ba465a48db3be9eb0e5086b12c023f264f6184e0e1a8b7671e"
        libraryHash     = "a102f5eefe7dc581f8a5e73d76f17190346c0f550b4634a19cf2cbea91a7a3e7"
        lighting        = 'l' // IBM WAVE.C TK_l toggles lighting.
        contour         = 'c' // TK_c cycles object planes, eye planes and disabled.
        side            = 300 // Client pels requested by tkInitPosition in IBM WAVE.C.
        minimumCoverage = 16  // A filled mesh covers well over one sixteenth of the client.
    )

    raw := fixtureFile(t, "PMANYWHERE_TEST_WAVE", "")
    archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

    if err != nil {
        t.Fatal(err)
    }

    exe := goldModule(t, archive, program, programHash)
    dll := goldModule(t, archive, library, libraryHash)

    useTestEngine(t)

    m, err := NewWithLibraries(program, exe, "", map[string][]byte{library: dll})

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    stats := m.ObserveImports()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    g := m.glCurrent()

    if g == nil || g.window != m.clientHWND || g.window != m.focus || !g.lighting.enabled {
        t.Fatal("the original TK client did not reach a focused, lit frame")
    }

    frame := m.glFront(g.window)

    if frame == nil || frame.Rect != image.Rect(0, 0, side, side) || frame.Rect != g.viewport {
        t.Fatal("TK client and viewport must match the requested square")
    }

    if width, height := m.TakeClientSize(); width != side || height != side {
        t.Fatalf("requested host size %d x %d, want %d x %d", width, height, side, side)
    }

    lit := 0

    for y := range frame.Rect.Dy() {
        for x := range frame.Rect.Dx() {
            ink := frame.RGBAAt(x, y)

            if ink.R != 0 || ink.G != 0 || ink.B != 0 {
                lit++
            }
        }
    }

    if lit * minimumCoverage < frame.Rect.Dx() * frame.Rect.Dy() {
        t.Fatal("the original projection collapsed the mesh")
    }

    frame = nextWaveFrame(t, m, g, frame, func() bool { return g.lighting.enabled })

    if err := m.Key(lighting, noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    frame = nextWaveFrame(t, m, g, frame, func() bool { return !g.lighting.enabled })

    for _, mode := range []int{glObjectLinear, glEyeLinear, noTexgen} {
        if err := m.Key(contour, noVirtualKey, noModifiers); err != nil {
            t.Fatal(err)
        }

        //both generated coordinates must change on the same contour command
        frame = nextWaveFrame(t, m, g, frame, func() bool {
            if mode == noTexgen {
                return !g.texture.enabled && g.texgen.enabled == noTexgen
            }

            return g.texture.enabled && g.texgen.active(0) && g.texgen.active(1) &&
                g.texgen.mode[0] == mode && g.texgen.mode[1] == mode
        })
    }

    for _, entry := range stats.Imports {
        if entry.Calls > 0 && entry.Name == "" {
            t.Fatal("unresolved call in IBM TK sample", entry.Key)
        }
    }
}
