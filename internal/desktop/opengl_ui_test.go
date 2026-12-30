package desktop

import (
    "crypto/sha256"
    "fmt"
    "image"
    "os"
    "path/filepath"
    "strings"
    "time"

    "pmanywhere/internal/chrome"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// Native test key IDs select the original viewer's documented controls.
const (
    glTestOrbit = iota
    glTestZoomIn
    glTestZoomOut
)

// checkNativeGL checks the real Tk event queue and original guest render
// path, including repeated input and timer wakes instead of a single frame.
func checkNativeGL(archive, member, args string, assets []string, logo, benchmark bool) error {
    const (
        privateFixtureFallback = "../../.."
        testFrames             = 12
        benchmarkFrames        = 120
        pmRightKey             = 23 // PM VK_RIGHT; the desktop Tcl binding uses the same key code.
        waitLimit              = 5 * time.Second
        tick                   = 5 * time.Millisecond
        dx                     = 12 // Logical mouse displacement per test frame.
        dy                     = 5
    )

    frameCount := testFrames

    if benchmark {
        frameCount = benchmarkFrames
    }

    var dispatchTime, idleTime time.Duration
    var measuredFrames int

    root := os.Getenv("PMANYWHERE_GL_FIXTURES")

    if root == "" {
        root = privateFixtureFallback
    }

    raw, err := os.ReadFile(filepath.Join(root, archive))

    if err != nil {
        return err
    }

    name, data, err := program.Decode(archive, raw, member)

    if err != nil {
        return err
    }

    libraries, err := program.ArchiveLibraries(raw, member)

    if err != nil {
        return err
    }

    m, err := pm.NewWithLibraries(name, data, args, libraries)

    if err != nil {
        return err
    }

    defer m.Close()

    for _, asset := range assets {
        contents, err := os.ReadFile(filepath.Join(root, asset))

        if err != nil {
            return err
        }

        if _, err := m.Drive.Put(asset, contents); err != nil {
            return err
        }
    }

    if err := m.Run(); err != nil {
        return err
    }

    m.AsyncWorkers = true
    s := &nativeSession{}

    if err := s.openDocument(m, Options{Theme: "warp4", Language: "en"}, false, ""); err != nil {
        return err
    }

    defer s.closeDocument()

    snapshot := func() [32]byte {
        client := m.Canvas()

        if client == nil {
            return [32]byte{}
        }

        picture := image.NewRGBA(image.Rect(0, 0, client.Width, client.Height))

        client.PaintAtDPI(picture, logicalDPI)

        return sha256.Sum256(picture.Pix)
    }

    drain := func() error {
        call("update")

        for {
            event := strings.Fields(call("nextEvent", "0"))

            if len(event) == 0 {
                return nil
            }

            started := time.Now()
            prior := s.window.glFrame
            _, closing, err := s.step(event, noSession, noSessionSlots)
            dispatch := time.Since(started)
            rendered := s.window.glFrame != nil && s.window.glFrame != prior

            if rendered {
                idleStarted := time.Now()

                call("update", "idletasks")

                if benchmark && event[0] == "key" {
                    measuredFrames++

                    dispatchTime += dispatch
                    idleTime += time.Since(idleStarted)
                }
            }

            fmt.Printf("%s %s %s calls=%d wake=%d rendered=%t\n", member, event[0], time.Since(started), m.Calls, m.WakeDelay(), rendered)

            if err != nil || closing {
                return fmt.Errorf("%s event %v: closed=%t error=%v", member, event, closing, err)
            }
        }
    }

    if err := drain(); err != nil {
        return err
    }

    client := m.Canvas()

    if client == nil || (!s.window.glPlanes.active && call(".paper.view", "find", "withtag", "controls") == "") ||
        s.window.glFrame == nil || call("set", "::plainGLClient") != "1" {
        return fmt.Errorf("%s native canvas lacks its original rendering", member)
    }

    if benchmark {
        //compare the same logical viewport as the original timing runs
        call("sizeDocument", num(chrome.ClientWidth), num(chrome.ClientHeight))
        call("post", "size", num(chrome.ClientWidth), num(chrome.ClientHeight))

        if err := drain(); err != nil {
            return err
        }

        client = m.Canvas()

        if client == nil || client.Width != chrome.ClientWidth || client.Height != chrome.ClientHeight {
            return fmt.Errorf("%s benchmark failed to establish the reference client size", member)
        }
    }

    x, y := pixels(client.Width / 2, s.window.dpi), pixels(client.Height / 2, s.window.dpi)
    start := time.Now()
    prior := snapshot()

    if prior == ([32]byte{}) {
        return fmt.Errorf("%s missing original canvas", member)
    }

    if logo {
        call("event", "generate", ".paper.view", "<ButtonPress-1>", "-x", num(x), "-y", num(y))
    } else if !benchmark && os.Getenv("PMANYWHERE_GL_UI_NO_CLICK") == "" {
        if err := nativeGLTestClick(x, y); err != nil {
            return err
        }
    }

    if err := drain(); err != nil {
        return err
    }

    priorThunks := m.APIThunkStats()

    for i := range frameCount {
        if logo {
            call("event", "generate", ".paper.view", "<B1-Motion>", "-x", num(x + dx * (i + 1)), "-y", num(y + dy * (i + 1)))
        } else if benchmark {
            //feed the same normal desktop queue without depending on physical focus
            call("post", "key", "0", num(pmRightKey), "0")
        } else {
            if err := nativeGLTestKey(glTestOrbit); err != nil {
                return err
            }
        }

        deadline := time.Now().Add(waitLimit)

        var next [32]byte

        for time.Now().Before(deadline) {
            if err := drain(); err != nil {
                return err
            }

            next = snapshot()

            if next != prior {
                break
            }

            time.Sleep(tick)
        }

        if next == prior {
            return fmt.Errorf("%s no changed pixels for input %d (focus %s)", member, i, call("focus"))
        }

        prior = next

        fmt.Printf("%s changed frame %d at %s\n", member, i + 1, time.Since(start))
    }

    if !logo && !benchmark {
        for _, key := range []int{glTestZoomIn, glTestZoomOut} {
            if err := nativeGLTestKey(key); err != nil {
                return err
            }

            deadline := time.Now().Add(waitLimit)

            for time.Now().Before(deadline) {
                if err := drain(); err != nil {
                    return err
                }

                next := snapshot()

                if next != prior {
                    prior = next

                    fmt.Printf("%s zoom key %d changed the visible frame\n", member, key)

                    break
                }

                time.Sleep(tick)
            }

            if time.Now().After(deadline) {
                return fmt.Errorf("%s zoom key %d did not change the frame", member, key)
            }
        }
    }

    if logo {
        // Inject a burst before dispatch: only adjacent motion is coalesced.
        // A button release remains separately queued and is delivered last.
        call("set", "::pending", "")
        call("post", "drag", "20", "20", "0")
        call("post", "drag", "30", "30", "0")
        call("post", "drag", "40", "40", "1")

        if got := call("llength", call("set", "::pending")); got != "2" {
            return fmt.Errorf("GL drag queue did not preserve final motion and release: %s", got)
        }

        call("set", "::pending", "")
        call("event", "generate", ".paper.view", "<ButtonRelease-1>", "-x", num(x + dx * frameCount), "-y", num(y + dy * frameCount))

        if err := drain(); err != nil {
            return err
        }
    }

    elapsed := time.Since(start)

    if benchmark {
        if capture := os.Getenv("PMANYWHERE_GL_CLIENT_CAPTURE"); capture != "" {
            call("update")

            if !captureGLClient(capture) {
                return fmt.Errorf("could not capture the native test client")
            }
        }
    }

    if benchmark {
        fmt.Printf("native independent compositor active=%t overlays=%d\n", s.window.glPlanes.active, len(s.window.glPlanes.text))

        if os.Getenv("PMANYWHERE_GL_PLANES") == "1" && !s.window.glPlanes.active {
            return fmt.Errorf("requested native independent GL layer did not render")
        }

        if measuredFrames != frameCount {
            return fmt.Errorf("measured %d native render updates, expected %d", measuredFrames, frameCount)
        }

        fmt.Printf("native queued GL benchmark: %d frames in %s (%.1f frames/s); dispatch mean %s; synchronous Tk idle mean %s; physical display cadence not measured\n",
            measuredFrames, elapsed, float64(measuredFrames) / elapsed.Seconds(),
            dispatchTime / time.Duration(measuredFrames), idleTime / time.Duration(measuredFrames))
    }

    stats := m.OpenGLRasterStats()
    thunks := m.APIThunkStats()

    fmt.Printf("%s generated ABI calls=%d batches=%d during input\n", member, thunks.Calls - priorThunks.Calls, thunks.Batches - priorThunks.Batches)

    if !logo && os.Getenv("PMANYWHERE_API_THUNKS") == "1" && thunks.Calls == priorThunks.Calls {
        return fmt.Errorf("%s did not use the generated API route during input", member)
    }

    fmt.Printf("%s Metal submissions=%d software replays=%d native batches=%d\n", member, stats.MetalSubmissions, stats.SoftwareReplays, stats.NativeBatches)

    if !logo && os.Getenv("PMANYWHERE_GL_FAST") == "1" && stats.NativeBatches == 0 {
        return fmt.Errorf("%s did not use the requested fast native route", member)
    }

    if os.Getenv("PMANYWHERE_GL_GPU") == "metal" && (stats.MetalSubmissions == 0 || stats.SoftwareReplays != 0) {
        return fmt.Errorf("%s did not complete the requested Metal rendering", member)
    }

    if benchmark && s.window.glPlanes.active {
        if err := checkGLPlaneLifecycle(s, drain); err != nil {
            return err
        }
    }

    return nil
}

// checkGLPlaneLifecycle exercises the same generic compositor eligibility and
// resize paths after the recorded benchmark. It never changes guest files.
func checkGLPlaneLifecycle(s *nativeSession, drain func() error) error {
    const (
        canvas      = ".paper.view"
        deltaWidth  = 24 // Small logical resize forces a new source and target.
        deltaHeight = 16
    )

    w := s.window
    m := w.guest
    client := m.Canvas()

    if client == nil || len(w.glPlanes.text) == 0 || len(client.Runs) == 0 {
        return fmt.Errorf("layered test requires independently rendered glyphs")
    }

    //remove and restore every text layer with the same base raster to check
    //that changing the layer count leaves no stale glyphs
    trimmed := *client
    trimmed.Runs = nil

    call(canvas, "delete", "guest")

    if !w.paintGLClient(&trimmed) || !w.glPlanes.active || len(w.glPlanes.text) != 0 {
        return fmt.Errorf("native GL overlay trimming failed")
    }

    w.renderClient()

    if !w.glPlanes.active || len(w.glPlanes.text) == 0 {
        return fmt.Errorf("native GL overlays did not return")
    }

    //a client with an unsupported icon layer must fall back to the normal
    //canvas path with a fresh base image instead of a stale GL cache
    unsupported := *client
    unsupported.Icons = []pm.IconRun{{}}

    call(canvas, "delete", "guest")

    if !w.paintGLClient(&unsupported) || w.glPlanes.active ||
        call(canvas, "find", "withtag", "controls") == "" {
        return fmt.Errorf("native GL fallback failed")
    }

    w.renderClient()

    if !w.glPlanes.active || call(canvas, "find", "withtag", "controls") != "" {
        return fmt.Errorf("native GL plane did not recover after canvas fallback")
    }

    //native PM system menus use their own toplevel and must remain above
    //the clipped noninteractive compositor with the normal menu queue
    call("event", "generate", ".caption.icon", "<ButtonPress-1>", "-x", "4", "-y", "4")
    call("update")

    if call("set", "::pmMenu::count") == "0" || call("winfo", "toplevel", ".pmMenu0") != ".pmMenu0" {
        return fmt.Errorf("native system menu did not open in a separate host surface")
    }

    call("pmMenu::close")

    if err := drain(); err != nil {
        return err
    }

    if !w.glPlanes.active || call("set", "::pmMenu::count") != "0" {
        return fmt.Errorf("native GL menu close did not recover the original frame")
    }

    width, height := client.Width + deltaWidth, client.Height + deltaHeight

    call("sizeDocument", num(width), num(height))
    call("update")
    call("post", "size", num(width), num(height))

    if err := drain(); err != nil {
        return err
    }

    next := m.Canvas()

    if next == nil || next.Width != width || next.Height != height ||
        !w.glPlanes.active || w.glFrame == nil || w.glFrame.Rect.Size() != image.Pt(width, height) {
        return fmt.Errorf("native GL layered resize did not update the guest and presentation geometry")
    }

    fmt.Println("native layered compositor: text trim/restore, fallback/recovery, system menu and resize passed")

    return nil
}
