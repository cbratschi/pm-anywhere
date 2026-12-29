package desktop

import (
    "crypto/sha256"
    "fmt"
    "image"
    "os"
    "strings"
    "time"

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
func checkNativeGL(archive, member, args string, assets []string, logo bool) error {
    const (
        root       = "../../.."
        frameCount = 12
        waitLimit  = 5 * time.Second
        tick       = 5 * time.Millisecond
        dx         = 12 // Logical mouse displacement per test frame.
        dy         = 5
    )

    raw, err := os.ReadFile(root + "/" + archive)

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
        contents, err := os.ReadFile(root + "/" + asset)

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
            rendered := s.window.glFrame != nil && s.window.glFrame != prior

            if rendered {
                call("update", "idletasks")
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

    if client == nil || call(".paper.view", "find", "withtag", "controls") == "" ||
        s.window.glFrame == nil || call("set", "::plainGLClient") != "1" {
        return fmt.Errorf("%s native canvas lacks its original rendering", member)
    }

    x, y := pixels(client.Width / 2, s.window.dpi), pixels(client.Height / 2, s.window.dpi)
    start := time.Now()
    prior := snapshot()

    if prior == ([32]byte{}) {
        return fmt.Errorf("%s missing original canvas", member)
    }

    if logo {
        call("event", "generate", ".paper.view", "<ButtonPress-1>", "-x", num(x), "-y", num(y))
    } else if os.Getenv("PMANYWHERE_GL_UI_NO_CLICK") == "" {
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

    if !logo {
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

    return nil
}
