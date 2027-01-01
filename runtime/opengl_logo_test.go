package pm

import (
    "bytes"
    "crypto/sha256"
    "fmt"
    "image"
    "image/color"
    "image/png"
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
)

// TestOpenGLLogoWindow verifies IBM GLUT visual selection, an error-free
// first frame and mouse-driven later frames through the normal host wake path.
func TestOpenGLLogoWindow(t *testing.T) {
    const (
        fixtureFallback = "../.." // Private test archives outside the checkout.
        archive         = "gllogo-ibm-glut.zip"
        member          = "gllogo.exe"
        hash            = "b82a5fbffcf5b7d1ba4189429e23d86ee0fe889072af1c576a5422efe88c8fa5"
        title           = "3D Logo"
    )

    root := os.Getenv("PMANYWHERE_GL_FIXTURES")

    if root == "" {
        root = fixtureFallback
    }

    raw, err := os.ReadFile(filepath.Join(root, archive))

    if os.IsNotExist(err) {
        t.Skip("private original GL Logo/IBM GLUT archive unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    if fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
        t.Fatal("different private original fixture")
    }

    name, data, err := program.Decode(archive, raw, member)

    if err != nil {
        t.Fatal(err)
    }

    files, err := program.ArchiveFolder(raw, member)

    if err != nil {
        t.Fatal(err)
    }

    useTestEngine(t)

    m, err := NewWithDirectory(name, data, "", files.Libraries, files.Directory)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := files.ApplyMetadata(m.Drive); err != nil {
        t.Fatal(err)
    }

    for _, file := range []string{"GLLOGO.EXE", "ENV.SRC", "FONT.SRC", "STRING.SRC", "README"} {
        list := files.Attributes[file]

        if len(list) == 0 || !bytes.Equal(m.Drive.ExtendedAttributes(file), list) {
            t.Fatalf("missing or changed original attributes for %s", file)
        }
    }

    stats := m.ObserveImports()

    if err = m.Run(); err != nil || m.ExitCode >= 0 || !strings.Contains(m.Title(), title) {
        t.Fatalf("original GLUT main window: %q, exit %d, error %v", m.Title(), m.ExitCode, err)
    }

    g := m.glCurrent()

    if g == nil || !g.double || !g.accumEnabled {
        t.Fatal("original visual does not have the requested accumulation buffer")
    }

    for _, entry := range stats.Imports {
        if entry.Calls > 0 && entry.Name == "" {
            t.Fatal("reached unmapped original import", entry.Key)
        }
    }

    first := m.glFront(g.window)

    if first == nil {
        t.Fatal("original GLUT render worker did not publish its first frame")
    }

    pixels := map[color.RGBA]int{}

    for y := range first.Rect.Dy() {
        for x := range first.Rect.Dx() {
            pixels[first.RGBAAt(x, y)]++
        }
    }

    if len(pixels) < 3 {
        t.Fatalf("original GLUT first frame is blank: %v", pixels)
    }

    if g.error != glNoError {
        t.Fatalf("original GLUT startup left GL error %#x", g.error)
    }

    t.Logf("original GLUT first frame: %v, %d colors, %d calls, wake %d, workers %d blocked %d error %x", first.Rect.Size(), len(pixels), m.Calls, m.WakeDelay(), len(m.workers), len(m.blocked), g.error)

    save := func(label string, picture *image.RGBA) {
        t.Helper()

        path := filepath.Join(t.TempDir(), label + ".png")
        f, err := os.Create(path)

        if err != nil {
            t.Fatal(err)
        }

        if err = png.Encode(f, picture); err != nil {
            f.Close()
            t.Fatal(err)
        }

        if err = f.Close(); err != nil {
            t.Fatal(err)
        }
    }

    if m.OpenGLClientFrame(m.Canvas()) != first {
        t.Fatal("original logo did not expose its unchanged opaque base raster")
    }

    save("first", first)

    const maxTurns = 10

    center := first.Rect.Size().Div(2)

    if err = m.Click(center.X, center.Y); err != nil {
        t.Fatal("logo focus click", err)
    }

    if err = m.BeginDrag(center.X, center.Y, 0); err != nil {
        t.Fatal("logo drag start", err)
    }

    const (
        dragWidth     = 100
        dragHeight    = 40
        releaseWidth  = 130
        releaseHeight = 60
    )

    if err = m.DragTo(center.X + dragWidth, center.Y + dragHeight, false); err != nil {
        t.Fatal("logo drag move", err)
    }

    if err = m.DragTo(center.X + releaseWidth, center.Y + releaseHeight, true); err != nil {
        t.Fatal("logo drag release", err)
    }

    next := first

    for i := range maxTurns {
        delay := m.WakeDelay()

        if delay <= 0 {
            t.Fatal("GL render worker has no host wake")
        }

        time.Sleep(time.Duration(delay) * time.Millisecond)

        if _, err = m.WakeWorker(); err != nil {
            t.Fatal("GL render worker did not resume", err)
        }

        next = m.glFront(g.window)

        t.Logf("turn %d, calls %d, delay %d, updated %t", i, m.Calls, m.WakeDelay(), next != first)

        if next != nil && !bytes.Equal(next.Pix, first.Pix) {
            break
        }
    }

    if next == nil || bytes.Equal(next.Pix, first.Pix) {
        t.Fatal("original mouse interaction did not change visible pixels")
    }

    if g.error != glNoError {
        t.Fatalf("original GLUT mouse interaction left GL error %#x", g.error)
    }

    save("next", next)
    t.Logf("hardware raster: %d successful submissions, %d fallbacks", g.gpuFrames, g.gpuFallbacks)
}

// TestOpenGLLegacyWorkerBinding checks the unambiguous single-owner fallback
// used by the original IBM toolkit. Explicit unbind and multiple contexts
// must prevent an unrelated worker from mutating another context.
func TestOpenGLLegacyWorkerBinding(t *testing.T) {
    const (
        toolkitThread = 2
        otherThread   = 3
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    owner := m.glCurrent()

    m.workerID = toolkitThread

    if m.glCurrent() != owner {
        t.Fatal("single owner PGL binding unavailable to legacy worker")
    }

    glTestCall(t, m, "glColor3f", glTestFloat(1), 0, 0)

    if owner.currentColor != (glVector{1, 0, 0, 1}) {
        t.Fatal("legacy worker did not update the selected context")
    }

    glTestCall(t, m, "pglMakeCurrent", pmAnchor, nullHandle, nullHandle)

    if m.glCurrent() != nil {
        t.Fatal("explicit worker unbind did not suppress fallback")
    }

    visual := m.opengl.visuals[glVisualKey{double: true}]
    second := glTestCall(t, m, "pglCreateContext", pmAnchor, visual, nullHandle, pmTrue)

    if second == nullHandle || glTestCall(t, m, "pglMakeCurrent", pmAnchor, second, m.clientHWND) != pmTrue {
        t.Fatal("could not establish an explicit second context")
    }

    m.workerID = otherThread

    if m.glCurrent() != nil {
        t.Fatal("ambiguous contexts incorrectly selected by an unbound worker")
    }
}

// TestOpenGLFrameClock checks the scheduler without sleeping. The worker
// should pay for one display interval including any work already done.
func TestOpenGLFrameClock(t *testing.T) {
    const (
        idle         = true
        swap         = false
        shortestWait = time.Millisecond          // The host timer rounds to whole milliseconds.
        fastFrame    = glWorkerFrameInterval / 2 // Drawing consumed half the interval.
    )

    start := time.Now()
    clock := glFrameClock{}

    if first := clock.nextWake(start, swap); first.Sub(start) != glWorkerFrameInterval {
        t.Fatal("first swap did not establish a complete interval")
    }

    clock.started = start
    next := clock.nextWake(start, idle)

    if next.Sub(start) != shortestWait {
        t.Fatal("an idle poll added a full frame")
    }

    if wake := clock.nextWake(start.Add(fastFrame), swap); wake.Sub(start) != glWorkerFrameInterval ||
        !clock.started.IsZero() || clock.backoff != 0 {
        t.Fatal("work and idle time counted twice, or stale pacing state")
    }

    clock.started = start
    previous := time.Duration(0)

    for elapsed := time.Duration(0); elapsed < glWorkerFrameInterval; elapsed += shortestWait {
        pause := clock.nextWake(start.Add(elapsed), idle).Sub(start.Add(elapsed))

        if pause < previous || pause > glWorkerFrameInterval {
            t.Fatalf("invalid idle backoff from %v to %v", previous, pause)
        }

        previous = pause
    }

    late := start.Add(glWorkerFrameInterval + shortestWait)

    if previous != glWorkerFrameInterval || clock.nextWake(late, swap).Sub(late) != shortestWait {
        t.Fatal("idle poll did not back off or a late swap stalled the next frame")
    }
}

// TestOpenGLWorkerCriticalYield checks that the idle yield is limited to an
// actual frame-producing worker and occurs only at the last matching exit.
func TestOpenGLWorkerCriticalYield(t *testing.T) {
    const toolkitThread = 2

    m := newAPIMachine(t)

    glTestContext(t, m)

    m.workerID = toolkitThread

    m.dosEnterCritSec(params{})
    m.dosEnterCritSec(params{})

    m.opengl.workerPresented = map[int]int{toolkitThread: 0}
    m.Calls = glIdlePollCalls

    m.dosExitCritSec(params{})

    if m.opengl.workerPause {
        t.Fatal("nested critical section yielded prematurely")
    }

    m.dosExitCritSec(params{})

    if !m.opengl.workerPause {
        t.Fatal("completed GL worker poll did not offer an owner turn")
    }

    m.opengl.workerPause = false

    delete(m.opengl.workerPresented, toolkitThread)
    m.dosEnterCritSec(params{})

    m.Calls += glIdlePollCalls

    m.dosExitCritSec(params{})

    if m.opengl.workerPause {
        t.Fatal("worker that never rendered inherited GL scheduling")
    }
}
