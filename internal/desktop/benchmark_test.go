package desktop

import (
    "encoding/json"
    "fmt"
    "image"
    "image/color"
    "os"
    "slices"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// benchmarkProgram lists the guest files used by the normal desktop shortcuts.
// All documents are copied into a new virtual drive for this process.
type benchmarkProgram struct {
    archive string
    gallery bool // Use the same composite opening bitmap as the shortcut.
    member  string
    line    string
    files   []string
}

// benchmarkPrograms keeps optional third-party inputs local to the checkout.
var benchmarkPrograms = map[string]benchmarkProgram{
    "bitmapViewer": {
        archive: "bitmap.zip",
        gallery: true,
        line:    "C:\\GALLERY.BMP",
        files:   []string{"apps/SPIRAL.BMP", "apps/JULIA.BMP"},
    },
    "fileBrowser": {
        archive: "fbrowser.zip",
        member:  "FBROWSER.EXE",
        line:    "C:\\",
        files:   []string{"examples/NOTES.TXT", "examples/hello.xml"},
    },
    "editor": {
        archive: "edp101b2.zip",
        line:    "C:\\NOTES.TXT",
        files:   []string{"examples/NOTES.TXT"},
    },
    "mixomat": {
        archive: "mixom200.zip",
        member:  "MIXOMAT.EXE",
    },
    "pmview": {
        archive: program.PMViewInstaller,
        line:    "C:\\SPIRAL.BMP",
        files:   []string{"apps/SPIRAL.BMP", "apps/JULIA.BMP"},
    },
    "sysbench": {
        archive: "sysb095d.zip",
        member:  "SYSBENCH.EXE",
    },
}

// benchSample separates elapsed time from guest requests and Tk updates.
// Timings are milliseconds. Rows holds the original SysBench results until
// the runner has verified and extracted the requested measurements.
type benchSample struct {
    Step    string   `json:"step"`
    MS      float64  `json:"ms"`
    Prepare float64  `json:"prepare,omitempty"` // Archive, drive and CPU setup on launch.
    Runtime float64  `json:"runtime"`
    Render  float64  `json:"render"`
    Longest float64  `json:"longest"`
    Calls   int      `json:"calls"`
    DPI     int      `json:"dpi,omitempty"`
    Rows    []string `json:"rows,omitempty"`
}

// desktopBench runs one application on the main Tk thread. Its session and
// graphics resources live only for the duration of the test process.
type desktopBench struct {
    *nativeSession
    samples []benchSample
}

// elapsedMS returns the monotonic elapsed time since start in milliseconds.
func elapsedMS(start time.Time) float64 {
    return float64(time.Since(start)) / float64(time.Millisecond)
}

// load prepares the same local demo inputs as the native launcher.
// The caller owns the returned machine. Any failure closes it here.
func (p benchmarkProgram) load() (*pm.Machine, error) {
    var (
        data, exe []byte
        name      string
        libraries program.Libraries
        m         *pm.Machine
        err       error
    )

    if data, err = program.ReadFile("../../apps/" + p.archive); err != nil {
        return nil, err
    }

    if name, exe, err = program.Decode(p.archive, data, p.member); err != nil {
        return nil, err
    }

    if libraries, err = program.ArchiveLibraries(data, p.member); err != nil {
        return nil, err
    }

    if m, err = pm.NewWithLibraries(name, exe, p.line, libraries); err != nil {
        return nil, err
    }

    if p.gallery {
        var gallery []byte

        if gallery, err = program.DemoGallery("../../" + p.files[0], "../../" + p.files[1]); err != nil {
            m.Close()

            return nil, err
        }

        if _, err := m.Drive.Put("GALLERY.BMP", gallery); err != nil {
            m.Close()

            return nil, err
        }
    }

    for _, file := range p.files {
        if _, err := program.Import(m.Drive, "../../" + file); err != nil {
            m.Close()

            return nil, err
        }
    }

    switch name {
        case "FBROWSER.EXE":
            err = program.FileBrowserExamples(m.Drive, data)

        case "PMVIEW.EXE":
            err = program.PMViewFiles(m.Drive, data)

        case "SYSBENCH.EXE":
            m.Profile = pm.BenchmarkProfile()
            m.Tools, err = program.SysbenchFiles(m.Drive, data)
    }

    if err != nil {
        m.Close()

        return nil, err
    }

    return m, nil
}

// prepareBenchDisplay lets Windows put Tk on a private, invisible desktop.
// Other hosts use their normal graphical session.
var prepareBenchDisplay = func() error {
    return nil
}

// runDesktopBenchmark opens a fresh native window, measures the original
// application and writes only the completed run to the parent process.
func runDesktopBenchmark(key string) error {
    profile, ok := benchmarkPrograms[key]

    if !ok {
        return fmt.Errorf("unknown benchmark application %q", key)
    }

    if err := prepareBenchDisplay(); err != nil {
        return err
    }

    var m *pm.Machine
    var err error

    start := time.Now()

    if m, err = profile.load(); err != nil {
        return err
    }

    defer m.Close()

    sample := benchSample{
        Step:    "open",
        Prepare: elapsedMS(start),
    }

    tick := time.Now()

    for {
        if err := m.Run(); err != nil {
            return err
        }

        sample.Longest = max(sample.Longest, elapsedMS(tick))

        if !m.Busy() {
            break
        }

        tick = time.Now()
    }

    sample.Runtime = elapsedMS(start) - sample.Prepare

    if m.Stopped() || len(m.TakeDialogs()) > 0 {
        return fmt.Errorf("guest failed before its first window")
    }

    tick = time.Now()

    if err := initializeToolkit(); err != nil {
        return err
    }

    var group sessionGroup

    defer group.closeAll(activeInterpreter())

    if err := group.open(m, Options{Language: "en", Theme: "warp4"}, false); err != nil {
        return err
    }

    call("update")

    sample.Render = elapsedMS(tick)
    sample.MS = elapsedMS(start)
    sample.Calls = m.Calls
    sample.DPI = group.sessions[0].window.dpi

    bench := desktopBench{
        nativeSession: group.sessions[0],
        samples:       []benchSample{sample},
    }

    if err := bench.exercise(key); err != nil {
        return err
    }

    return json.NewEncoder(os.Stdout).Encode(bench.samples)
}

// nextEvent waits for the frame timer that the normal desktop uses to
// coalesce resize requests or resume an active worker. Ignore pointer motion
// and unrelated host activity while driving a deterministic input sequence.
func nextEvent(want string) ([]string, error) {
    const timeoutMS = "5000"

    token := call("after", timeoutMS, "post benchmarkTimeout")

    defer call("after", "cancel", token)

    for {
        event := strings.Fields(call("nextEvent"))

        if len(event) == 0 || event[0] == "benchmarkTimeout" {
            return nil, fmt.Errorf("no %s event from Tk", want)
        }

        if event[0] == want {
            return event, nil
        }
    }
}

// measure times a real PM command through the final Tk update. For resizes,
// start precedes the physical window change and the configure timer.
func (b *desktopBench) measure(step string, start time.Time, event []string) error {
    sample := benchSample{Step: step}
    m := b.window.guest
    before := m.Calls

    defer b.remember()

    for {
        tick := time.Now()
        hover := event[0] == "move"

        if hover {
            changed, err := m.MovePointer(number(event[1]), number(event[2]))

            if err != nil || !changed {
                return fmt.Errorf("no status change on hover, error %v", err)
            }
        } else if err := b.window.dispatch(event); err != nil {
            return err
        }

        duration := elapsedMS(tick)
        sample.Runtime += duration
        sample.Longest = max(sample.Longest, duration)

        if m.Stopped() || len(m.TakeDialogs()) > 0 {
            return fmt.Errorf("unexpected exit or notice during %s", step)
        }

        tick = time.Now()

        if hover {
            b.window.renderClient()
        } else {
            b.window.refresh()
        }

        call("update")

        sample.Render += elapsedMS(tick)

        if !m.Busy() {
            break
        }

        var err error

        if event, err = nextEvent("resume"); err != nil {
            return err
        }
    }

    sample.MS = elapsedMS(start)
    sample.Calls = m.Calls - before
    b.samples = append(b.samples, sample)

    return nil
}

// action submits an event after any target lookup has completed.
func (b *desktopBench) action(step string, event ...string) error {
    return b.measure(step, time.Now(), event)
}

// runs returns the current text for verification, including offscreen results.
// A missing canvas must fail a lookup instead of dereferencing a nil pointer.
func (b *desktopBench) runs() []pm.TextRun {
    view := b.window.guest.Canvas()

    if view == nil {
        return nil
    }

    return view.Runs
}

// clickLabel resolves a visible PM text run before measuring the click.
func (b *desktopBench) clickLabel(step, caption string) error {
    for _, row := range b.runs() {
        if row.Text == caption {
            return b.action(step, "click", num(row.Left() + 4), num(row.Y + 5), "0")
        }
    }

    return fmt.Errorf("missing control %q", caption)
}

// sourceImage selects the original GPI bitmap before host scaling.
func (b *desktopBench) sourceImage() image.Image {
    if picture := b.window.guest.Drawing; picture != nil {
        return picture.Image
    }

    return nil
}

// verifyImage compares all pixels after the clock stops. Negative must flip
// every color channel, Undo must restore it, and the other edits must differ.
func verifyImage(before, after image.Image, step string) error {
    if before == nil || after == nil {
        return fmt.Errorf("missing source bitmap during %s", step)
    }

    bounds := before.Bounds()

    if after.Bounds() != bounds || bounds.Empty() {
        return fmt.Errorf("image size changed after %s", step)
    }

    changed := false

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            r, g, blue, a := before.At(x, y).RGBA()
            rr, gg, bb, aa := after.At(x, y).RGBA()
            same := r == rr && g == gg && blue == bb && a == aa
            changed = changed || !same

            switch step {
                case "negative":
                    const full = 0xffff

                    if r + rr != full || g + gg != full || blue + bb != full || a != aa {
                        return fmt.Errorf("wrong negative pixel at %d,%d", x, y)
                    }

                case "undo", "undo solarize":
                    if !same {
                        return fmt.Errorf("pixel not restored at %d,%d", x, y)
                    }
            }
        }
    }

    if !changed && (step == "solarize" || step == "next") {
        return fmt.Errorf("image unchanged after %s", step)
    }

    return nil
}

// filters verifies PMView's own Negative and Solarize commands and both
// Undo operations on the original sample. No host filter handles the work.
func (b *desktopBench) filters() error {
    const negative = "1087"
    const solarize = "1086"

    m := b.window.guest
    before := b.sourceImage()

    if err := b.action("negative", "command", negative); err != nil {
        return err
    }

    if err := verifyImage(before, b.sourceImage(), "negative"); err != nil {
        return err
    }

    if len(m.Menu) < 2 || len(m.Menu[1].Children) == 0 {
        return fmt.Errorf("missing Edit menu after Negative")
    }

    undo := num(m.Menu[1].Children[0].ID)

    if err := b.action("undo", "command", undo); err != nil {
        return err
    }

    if err := verifyImage(before, b.sourceImage(), "undo"); err != nil {
        return err
    }

    if err := b.action("solarize dialog", "command", solarize); err != nil {
        return err
    }

    if !m.Modal() {
        return fmt.Errorf("missing Solarize dialog")
    }

    if err := b.clickLabel("solarize", "OK"); err != nil {
        return err
    }

    if m.Modal() {
        return fmt.Errorf("Solarize dialog remained open")
    }

    if err := verifyImage(before, b.sourceImage(), "solarize"); err != nil {
        return err
    }

    if err := b.action("undo solarize", "command", undo); err != nil {
        return err
    }

    return verifyImage(before, b.sourceImage(), "undo solarize")
}

// benchResizeSteps is one outward and return sweep in 16 by 10 PM pixel steps.
const benchResizeSteps = 20

// results checks SysBench's expanded tree. The optional longer run executes
// its original CPU, graphics and DIVE benchmarks on their own clocks.
func (b *desktopBench) results() error {
    const (
        expandAll = 5108   // SysBench command to expose all result categories.
        accept    = "5279" // Confirm the startup notebook.
    )

    m := b.window.guest

    if err := b.action("accept", "command", accept); err != nil {
        return err
    }

    if m.Modal() || !strings.Contains(m.Title(), "Ready") {
        return fmt.Errorf("SysBench did not reach Ready")
    }

    if err := b.action("expand", "command", num(expandAll)); err != nil {
        return err
    }

    for range benchResizeSteps {
        before := b.runs()

        if err := b.action("scroll", "scroll", "down", "line"); err != nil {
            return err
        }

        if !resultLineMoved(before, b.runs(), -resultLineHeight) {
            return fmt.Errorf("results did not scroll by one line")
        }
    }

    if os.Getenv("PMANYWHERE_BENCH_EXTENDED") != "1" {
        return nil
    }

    for _, test := range []struct {
        name string
        id   string
    }{{
        name: "Dhrystone",
        id:   "5121",
    }, {
        name: "PM Graphics",
        id:   "5119",
    }, {
        name: "DIVE",
        id:   "5154",
    }} {
        if err := b.action(test.name, "command", test.id); err != nil {
            return err
        }

        if m.Modal() || !strings.Contains(m.Title(), "Ready") {
            return fmt.Errorf("incomplete SysBench test %s", test.name)
        }
    }

    return b.collectResults(expandAll)
}

// collectResults reads the full visible result tree outside the timed
// measurements. Restore the client size before the separate resize sweep.
func (b *desktopBench) collectResults(expandAll int) error {
    const (
        resultWidth = 640 // Logical PM pels for the full result and unit strings.
        resultLines = 156 // Expanded SysBench 0.9.5d tree, including blank rows.
    )

    m := b.window.guest
    client := m.Canvas()

    if client == nil {
        return fmt.Errorf("missing SysBench results client")
    }

    if err := m.Resize(resultWidth, resultLines * resultLineHeight); err != nil {
        return err
    }

    expanded := slices.ContainsFunc(b.runs(), func(row pm.TextRun) bool {
        return strings.Contains(row.Text, "Dhrystone")
    })

    if !expanded {
        if err := m.Command(expandAll); err != nil {
            return err
        }
    }

    last := &b.samples[len(b.samples) - 1]

    for _, run := range b.runs() {
        last.Rows = append(last.Rows, run.Text)
    }

    return m.Resize(client.Width, client.Height)
}

// resize drives the native frame, requiring a distinct configure event and
// a complete guest response at each size before moving on.
func (b *desktopBench) resize() error {
    const dx = 16
    const dy = 10

    call("update")

    width := number(call("winfo", "width", "."))
    height := number(call("winfo", "height", "."))
    clientW := number(call("winfo", "width", ".paper.view"))
    clientH := number(call("winfo", "height", ".paper.view"))

    for i := 1; i <= benchResizeSteps; i++ {
        scale := min(i, benchResizeSteps - i)
        x, y := pixels(dx * scale, b.window.dpi), pixels(dy * scale, b.window.dpi)
        geometry := num(width + x) + "x" + num(height + y)

        call("set", "::pending", "")

        start := time.Now()

        call("wm", "geometry", ".", geometry)

        if event, err := nextEvent("size"); err != nil {
            return err
        } else if err := b.measure("resize", start, event); err != nil {
            return err
        }

        if number(call("winfo", "width", ".paper.view")) != clientW + x ||
            number(call("winfo", "height", ".paper.view")) != clientH + y {
            return fmt.Errorf("client did not follow the native resize at step %d", i)
        }
    }

    return nil
}

// exercise sends the first useful command and verifies the guest's response.
// Fixed dialogs are deliberately excluded from the frame resize sweep.
func (b *desktopBench) exercise(key string) error {
    m := b.window.guest

    switch key {
        case "bitmapViewer":
            const next = "202"

            before := b.sourceImage()

            if err := b.action("next", "command", next); err != nil {
                return err
            }

            if err := verifyImage(before, b.sourceImage(), "next"); err != nil {
                return err
            }

        case "fileBrowser":
            const name = "NOTES.TXT"

            if m.Browser() == nil {
                return fmt.Errorf("missing File Browser view")
            }

            for _, row := range m.Browser().Runs {
                if row.Text == name {
                    if err := b.action("hover", "move", num(row.X + 4), num(row.Y + 5)); err != nil {
                        return err
                    }

                    break
                }
            }

            if m.Browser() == nil || !strings.Contains(strings.Join(m.Browser().Status, " "), name) {
                return fmt.Errorf("File Browser did not update its status")
            }

        case "editor":
            if err := b.action("type", "key", num('x'), "0", "0"); err != nil {
                return err
            }

            typed := slices.ContainsFunc(b.runs(), func(row pm.TextRun) bool {
                return strings.HasPrefix(row.Text, "x")
            })

            if !typed {
                return fmt.Errorf("Editor did not insert the test character")
            }

        case "mixomat":
            if err := b.clickLabel("tab", "Refresh"); err != nil {
                return err
            }

            master := slices.ContainsFunc(b.runs(), func(row pm.TextRun) bool {
                return row.Text == "Master"
            })

            if !master {
                return fmt.Errorf("Mixomat did not change pages")
            }

            return nil

        case "pmview":
            if err := b.filters(); err != nil {
                return err
            }

        case "sysbench":
            if err := b.results(); err != nil {
                return err
            }
    }

    return b.resize()
}

// TestBenchmarkImageChecks proves that a fast, skipped effect cannot pass the
// benchmark and that Undo must restore the alpha channel as well as the color.
func TestBenchmarkImageChecks(t *testing.T) {
    bounds := image.Rect(0, 0, 2, 1)
    original := image.NewRGBA(bounds)
    negative := image.NewRGBA(bounds)

    original.SetRGBA(0, 0, color.RGBA{R: 20, G: 60, B: 128, A: 255})
    original.SetRGBA(1, 0, color.RGBA{R: 4, G: 22, B: 123, A: 255})
    negative.SetRGBA(0, 0, color.RGBA{R: 235, G: 195, B: 127, A: 255})
    negative.SetRGBA(1, 0, color.RGBA{R: 251, G: 233, B: 132, A: 255})

    if err := verifyImage(original, negative, "negative"); err != nil {
        t.Fatal(err)
    }

    for _, step := range []string{"negative", "solarize", "next"} {
        if verifyImage(original, original, step) == nil {
            t.Fatalf("%s accepted a skipped operation", step)
        }
    }

    negative.SetRGBA(1, 0, color.RGBA{R: 251, G: 233, B: 131, A: 255})

    if verifyImage(original, negative, "negative") == nil {
        t.Fatal("an incorrect final channel passed verification")
    }

    copy(negative.Pix, original.Pix)

    if err := verifyImage(original, negative, "undo"); err != nil {
        t.Fatal(err)
    }

    negative.Pix[len(negative.Pix) - 1]--

    if verifyImage(original, negative, "undo") == nil ||
        verifyImage(original, nil, "undo") == nil ||
        verifyImage(original, image.NewRGBA(image.Rect(0, 0, 1, 1)), "undo") == nil {
        t.Fatal("Undo accepted an incomplete result")
    }
}
