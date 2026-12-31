package pm

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "fmt"
    "image"
    "path"
    "testing"
    "time"

    "pmanywhere/program"
)

// The original 2012 archive supplies both renderers and one shared data directory.
const (
    billardArchive = "bgl_120131.zip"
    billardDIVE    = "bglm_os2.exe"
    billardPGL     = "betas/bgl_os2.exe"
)

// billardGuest loads an original executable with the main program's assets.
// The IBM edition has its own dependencies and must not load WarpMesa.
func billardGuest(t *testing.T, member string) *Machine {
    t.Helper()

    const digest = "d4e668a64d0cb4dac91242cef46b7f6fa53226fb2416b094bbbeab13a0d20109"

    data := fixtureFile(t, "PMANYWHERE_TEST_BILLARDGL", "")

    if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
        t.Fatal("unexpected private BillardGL archive")
    }

    files, err := program.ArchiveFolder(data, billardDIVE)

    if err != nil {
        t.Fatal(err)
    }

    if member == billardPGL {
        const (
            toolkit = "GLUT.DLL"
            hash    = "3adb29b22a631c279401aedfb8b856dad903e2e77fb9651e27f1af3feaeb00c8"
        )

        raw := fixtureFile(t, "PMANYWHERE_TEST_GLUT", "")
        archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

        if err != nil {
            t.Fatal(err)
        }

        files.Libraries = program.Libraries{toolkit: goldModule(t, archive, toolkit, hash)}

        for name := range files.Directory {
            if ext := path.Ext(name); ext == ".DLL" || ext == ".EXE" {
                delete(files.Directory, name)
            }
        }
    }

    name, exe, err := program.Decode(billardArchive, data, member)

    if err != nil {
        t.Fatal(err)
    }

    useTestEngine(t)

    m, err := NewWithDirectory(name, exe, "", files.Libraries, files.Directory)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    m.StandardDialogs = true

    return m
}

// TestOriginalBillardGL follows the original acceleration prompt through
// scene preparation and two subsequent live frames. The private archive
// includes its own renderer. It is deliberately absent from the test suite
// unless a local copy is selected explicitly.
func TestOriginalBillardGL(t *testing.T) {
    const (
        width      = 640 // Initial DIVE resolution in the 2012 distribution.
        height     = 480
        frameCount = 2             // Require a second presentation after the loading screen.
        maxTurns   = 12000         // More than twice the observed startup in bounded CPU turns.
        sceneWork  = 1_000_000_000 // Texture generation between two guest imports.
    )

    m := billardGuest(t, billardDIVE)

    if err := m.Run(); err != nil || m.Title() != "2D Acceleration" {
        t.Fatal("missing acceleration prompt", m.Title(), err)
    }

    pressDialogButton(t, m, mbIDYes)

    var loading *Drawing
    var frames int

    for range maxTurns {
        if err := m.Run(); err != nil || m.Stopped() {
            t.Fatal("DIVE startup failed", m.Calls, err)
        }

        if m.display.uninterrupted >= sceneWork {
            loading = m.Drawing
        }

        if loading == nil || m.Drawing == loading || !m.videoClient() {
            continue
        }

        if m.Drawing.Image.Bounds().Size() != image.Pt(width, height) {
            t.Fatal("unexpected DIVE size", m.Drawing.Image.Bounds())
        }

        loading = m.Drawing

        frames++

        if frames == frameCount {
            return
        }
    }

    t.Fatal("DIVE did not reach live frames", m.Calls, frames)
}

// billardRun tracks original IBM OpenGL front buffers across input actions.
type billardRun struct {
    guest  *Machine
    start  time.Time
    last   *image.RGBA
    frames int
}

// billardSplashFrame is the first reference frame with the full logo and ball.
const billardSplashFrame = 21

// advance pumps the guest until it publishes a new front buffer after delay.
// Count every swap from startup, including the splash animation.
func (run *billardRun) advance(t *testing.T, delay time.Duration) *image.RGBA {
    t.Helper()

    const timeout = 90 * time.Second // Bound the entire replay if the guest keeps polling.

    m := run.guest
    next := time.Now().Add(delay)

    for time.Since(run.start) < timeout {
        if err := m.Run(); err != nil || m.Stopped() || m.Modal() {
            t.Fatalf("frame %d, %q, last call %s, error %v", run.frames, m.Title(), m.LastAPI, err)
        }

        if g := m.glCurrent(); g != nil && !m.Busy() {
            if g.error != glNoError {
                t.Fatalf("frame %d, GL error %#x", run.frames, g.error)
            }

            if front := m.glFront(g.window); front != nil && front != run.last {
                run.last = front

                run.frames++

                if run.frames >= billardSplashFrame && !time.Now().Before(next) {
                    return front
                }
            }
        }

        if wait := m.WakeDelay(); wait > noWake {
            time.Sleep(time.Duration(wait) * time.Millisecond)
        }
    }

    t.Fatalf("no new presentation after %d frames, last call %s", run.frames, m.LastAPI)

    return nil
}

// TestBillardGLPGL exercises texture allocation, worker scheduling, pointer
// input and a shot with the original IBM OpenGL executable. Report the number
// of guest swaps separately from the cost of reaching the first full splash.
func TestBillardGLPGL(t *testing.T) {
    const (
        width       = 632 // Default client size of the IBM OpenGL build in pels.
        height      = 454
        pause       = 1200 * time.Millisecond // Allow the guest's transitions to settle.
        immediately = 0                       // Sample the splash on its first complete swap.
    )

    m := billardGuest(t, billardPGL)

    m.EnableInteractiveScheduling()

    run := billardRun{guest: m, start: time.Now()}
    logo := run.advance(t, immediately)
    loaded := time.Now()

    if logo.Bounds().Size() != image.Pt(width, height) {
        t.Fatal("unexpected client size", logo.Bounds())
    }

    t.Logf(
        "frame %d in %v, %d calls, RGBA %x",
        run.frames,
        loaded.Sub(run.start),
        m.Calls,
        sha256.Sum256(logo.Pix),
    )

    //client pixels for dismissing the splash, Training and 8-Ball at default resolution
    dismiss := image.Pt(width / 2, height / 2)
    training := image.Pt(223, 210)
    eightBall := image.Pt(253, 210)

    for _, point := range []image.Point{dismiss, training, eightBall} {
        run.advance(t, pause)

        if _, err := m.MovePointer(point.X, point.Y); err != nil {
            t.Fatal("hover", err)
        }

        if err := m.Click(point.X, point.Y); err != nil {
            t.Fatal("menu selection", err)
        }
    }

    table := run.advance(t, pause)
    felt := table.RGBAAt(width / 2, height / 4)

    if felt.G <= felt.B || felt.G <= felt.R {
        t.Fatal("no green table after selecting Training and 8-Ball", felt)
    }

    //place the cue ball, aim, set power and take the shot
    for _, key := range []rune{' ', ' ', ' ', 't'} {
        virtual := noVirtualKey

        if key == ' ' {
            virtual = vkSpace
        }

        if err := m.Key(key, virtual, noModifiers); err != nil {
            t.Fatal("shot", err)
        }

        run.advance(t, pause)
    }

    //the camera is now stationary, compare the rack away from the animated FPS counter
    before := rackDigest(run.last)

    run.advance(t, pause)

    after := rackDigest(run.advance(t, pause))
    duration := time.Since(loaded)
    count := run.frames - billardSplashFrame

    t.Logf("%d more frames in %v, %.1f fps", count, duration, float64(count) / duration.Seconds())

    if bytes.Equal(before, after) {
        t.Fatal("no motion around the rack after the shot")
    }
}

// rackDigest covers the central half of the upper table, away from the
// frame counter, controls and window borders.
func rackDigest(frame *image.RGBA) []byte {
    width, height := frame.Rect.Dx(), frame.Rect.Dy()
    hash := sha256.New()

    for y := height / 4; y < height / 2; y++ {
        left := frame.PixOffset(width / 4, y)
        right := frame.PixOffset(width - width / 4, y)

        hash.Write(frame.Pix[left:right])
    }

    return hash.Sum(nil)
}
