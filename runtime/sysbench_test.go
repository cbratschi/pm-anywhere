package pm

import (
    "bytes"
    "flag"
    "image"
    "regexp"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
)

// paceBenchmarkMedia selects the launcher's optional controller timing
// model for both focused SysBench checks and the complete benchmark.
var paceBenchmarkMedia = flag.Bool("pace-media", false, "simulate virtual controller timing in SysBench tests")

// sysbenchExpandAll and sysbenchAcceptSettings identify the commands in
// the original SysBench results menu and configuration notebook.
const (
    sysbenchExpandAll      = 5108
    sysbenchAcceptSettings = 5279
)

// loadSysbench opens the optional local archive and runs the main program
// with the approved tools until it reaches the configuration notebook.
func loadSysbench(t *testing.T) *Machine {
    t.Helper()

    m := loadTest(t, "sysb095d.zip", "SYSBENCH.EXE", "")
    archive, err := program.ReadFile("../apps/sysb095d.zip")

    if err != nil {
        t.Fatal(err)
    }

    m.Profile = BenchmarkProfile()
    m.Profile.PaceMedia = *paceBenchmarkMedia

    if m.Profile.PaceMedia {
        t.Log(MediaPacingNotice())
    }

    m.Tools, err = program.SysbenchFiles(m.Drive, archive)

    if err != nil {
        t.Fatal(err)
    }

    if len(m.Tools) != 9 ||
        m.Tools["C:\\SBCPUSE.RUN"] == nil ||
        m.Tools["C:\\PMB_DHRY.EXE"] == nil ||
        m.Tools["C:\\DISKIT.EXE"] == nil ||
        m.Tools["C:\\CMD.EXE"] != nil {
        t.Fatal("unexpected virtual tools")
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    return m
}

// confirmSysbench accepts the configuration and finishes any remaining
// startup work before the test sends another command.
func confirmSysbench(t *testing.T, m *Machine) {
    t.Helper()

    if err := m.Command(sysbenchAcceptSettings); err != nil {
        t.Fatal(err)
    }

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if m.Modal() || !strings.Contains(m.Title(), "Ready") || len(m.Menu) == 0 {
        t.Fatal("main window did not open", m.Title())
    }
}

// sysbenchRows fits the expanded result tree into one client using the
// height reported by its scrollbar. GPI clips text outside the paint area.
func sysbenchRows(t *testing.T, m *Machine) []string {
    t.Helper()

    bar := m.frameBar()

    if bar.total <= 0 {
        t.Fatal("missing expanded results extent", bar)
    }

    if err := m.Resize(m.sizes[m.frameHWND][0], bar.total); err != nil {
        t.Fatal(err)
    }

    var rows []string

    for _, run := range m.Canvas().Runs {
        rows = append(rows, run.Text)
    }

    return rows
}

// TestSysbench opens the original notebook, dismisses it and expands the
// results tree before testing the default close procedure. The archive and
// its CPU tests remain optional local fixtures.
func TestSysbench(t *testing.T) {
    m := loadSysbench(t)
    view := m.Canvas()

    if !strings.Contains(m.Console(), "config.sys...OK") ||
        strings.Contains(m.Console(), "Not enough space") {
        t.Fatal("inconsistent virtual startup files or free space", m.Console())
    }

    if strings.Contains(m.Console(), "DosOpen") || strings.Contains(m.Console(), "DosDevIOCtl") {
        t.Fatal("virtual hardware detection failed", m.Console())
    }

    if !m.Modal() || view == nil || len(view.Fields) == 0 {
        t.Fatal("missing machine information page", m.Title())
    }

    if owner := m.ModalOwner(); owner == nil || !strings.Contains(owner.Title(), "SysBench") {
        t.Fatal("configuration dialog lost its parent")
    }

    checkSettingsFields(t, view)
    confirmSysbench(t, m)

    menu, index := findMenuItem(&m.Menu, 5209, true)

    if index < 0 || len((*menu)[index].Children) == 0 {
        t.Fatal("missing guest drive selection menu")
    }

    checkSysbenchControls(t, m)

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    if err := m.Scroll(true, false); err != nil {
        t.Fatal(err)
    }

    visible := func(label string) bool {
        for _, run := range m.Canvas().Runs {
            if strings.Contains(run.Text, label) {
                return true
            }
        }

        return false
    }

    if !visible("Dhrystone") {
        t.Fatal("missing Dhrystone entry in the expanded result tree")
    }

    //the final group is below the initial viewport
    const lastGroup = "CD-ROM use CPU load"

    if visible(lastGroup) {
        t.Fatal("an off-screen result survived the PS clip")
    }

    for bar := m.frameBar(); bar.position < bar.last; bar = m.frameBar() {
        if err := m.Scroll(true, true); err != nil {
            t.Fatal(err)
        }

        if m.frameBar().position <= bar.position {
            t.Fatal("page down failed to reach the last group", bar)
        }
    }

    if !visible(lastGroup) {
        t.Fatal("the final group is missing at the lower scroll limit")
    }

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    if !m.Stopped() || m.ExitCode != 0 {
        t.Fatal("WinDefWindowProc did not close Sysbench", m.ExitCode)
    }
}

// checkSettingsFields compares the recessed edge under each machine label
// with its exposed end. The guest leaves one dialog unit of overlap.
func checkSettingsFields(t *testing.T, view *ClientView) {
    t.Helper()

    const (
        machineFields = 7                  // Entry fields on the original Machine Info page.
        corner        = 2                  // Skip the intersections with the outer and inner vertical edges.
        scaled        = logicalDPI * 3 / 2 // Fractional host zoom.
        retina        = logicalDPI * 2
    )

    if len(view.Fields) != machineFields {
        t.Fatalf("Machine Info has %d entries, want %d", len(view.Fields), machineFields)
    }

    for _, dpi := range []int{logicalDPI, scaled, retina} {
        screen := image.NewRGBA(view.deviceClient(dpi))

        view.PaintAtDPI(screen, dpi)

        for _, field := range view.Fields {
            top := scaledImage(field.X + corner, field.Y, field.W - 2 * corner, corner, dpi)

            for y := top.Min.Y; y < top.Max.Y; y++ {
                want := screen.RGBAAt(top.Max.X - 1, y)

                for x := top.Min.X; x < top.Max.X; x++ {
                    if got := screen.RGBAAt(x, y); got != want {
                        t.Fatalf(
                            "Machine Info field %#x at %d dpi has a broken edge at %d,%d",
                            field.Handle,
                            dpi,
                            x,
                            y,
                        )
                    }
                }
            }
        }
    }
}

// TestSysbenchDialogRedraw checks every result pixel across both dialogs
// after enlarging, shrinking and scrolling the guest window.
func TestSysbenchDialogRedraw(t *testing.T) {
    m := loadSysbench(t)

    confirmSysbench(t, m)
    checkSysbenchResultSize(t, m)

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    for _, size := range []pair{{790, 515}, {480, 250}, {825, 705}} {
        if err := m.Resize(size[0], size[1]); err != nil {
            t.Fatal(err)
        }

        if err := m.Scroll(true, false); err != nil {
            t.Fatal(err)
        }

        before := sysbenchPixels(t, m, size)

        checkSysbenchAbout(t, m)

        if !bytes.Equal(before, sysbenchPixels(t, m, size)) {
            t.Fatal("About changed the results", size)
        }

        if err := m.Command(5260); err != nil {
            t.Fatal(err)
        }

        if !m.Modal() {
            t.Fatal("Machine data did not open")
        }

        confirmSysbench(t, m)

        if !bytes.Equal(before, sysbenchPixels(t, m, size)) {
            t.Fatal("Machine data changed the results", size)
        }
    }
}

// checkSysbenchResultSize verifies the frame requested by the original
// program before its configuration notebook opens. Closing the notebook
// must restore that surface and leave the pending host request intact.
func checkSysbenchResultSize(t *testing.T, m *Machine) {
    t.Helper()

    //SysBench 0.9.5d requests these outer dimensions with WinSetWindowPos
    //after querying the default 1280 by 800 PM desktop
    const (
        frameWidth  = 636
        frameHeight = 795
    )

    surface := pair{
        frameWidth - 2 * systemValue(svCxSizeBorder),
        frameHeight - 2 * systemValue(svCySizeBorder) - systemValue(svCyTitleBar) -
            systemValue(svCyMenu) - systemValue(svCyBorder),
    }
    client := pair{surface[0] - systemValue(svCxVScroll), surface[1]}
    width, height := m.TakeClientSize()

    if outer, _ := m.frameBounds(); outer != (pair{frameWidth, frameHeight}) {
        t.Fatalf("unexpected results frame %v, want %dx%d", outer, frameWidth, frameHeight)
    }

    if (pair{width, height}) != surface || m.sizes[m.frameHWND] != surface ||
        m.sizes[m.clientHWND] != client {
        t.Fatalf(
            "results request %dx%d, surface %v, client %v, want surface %v and client %v",
            width,
            height,
            m.sizes[m.frameHWND],
            m.sizes[m.clientHWND],
            surface,
            client,
        )
    }

    sysbenchPixels(t, m, surface)
}

// sysbenchPixels renders the entire result tree at 96 DPI and checks that
// the guest painted the background all the way to the resized edges.
func sysbenchPixels(t *testing.T, m *Machine, size pair) []byte {
    t.Helper()

    view := m.Canvas()

    if view == nil || view.Width != size[0] || view.Height != size[1] ||
        len(view.Marks) == 0 || len(view.Runs) == 0 || len(m.paintClips) != 0 {
        t.Fatal("incomplete results window", size)
    }

    background := view.Marks[0]

    if background.X != 0 || background.Y != 0 || background.W != view.Width - view.ScrollWidth ||
        background.H != view.Height || background.RGB != 0 {
        t.Fatal("stale result clip", background, size)
    }

    dst := image.NewRGBA(image.Rect(0, 0, view.Width, view.Height))

    view.PaintAtDPI(dst, 96)

    return dst.Pix
}

// TestSysbenchCounterHelper runs the original counter program synchronously.
// Its first invocation stores one sample per processor. Its second returns
// the mean utilization in hundredths of a percent and removes the private log.
func TestSysbenchCounterHelper(t *testing.T) {
    const (
        name   = rasterPage
        result = name + 128
        helper = "C:\\SBCPUSE.RUN"

        tcExit    = 0                   // RESULTCODES.codeTerminate for a normal child exit.
        code      = result + dwordBytes // RESULTCODES.codeResult follows codeTerminate.
        firstLoad = 0                   // The first sample has no previous measurement.

        interval = 100 * time.Second // Simulated time between counter samples.
        active   = 25 * time.Second  // Only the process CPU is busy in this interval.
        fullLoad = 10000             // SysBench reports hundredths of a percent.
        margin   = 50                // Allow half a percentage point for elapsed host time.
    )

    m := loadSysbench(t)

    confirmSysbench(t, m)
    uc(memMap(m.handle, rasterPage, page, 3))
    m.putText(name, helper, 128)

    //a completed asynchronous tool still owns its slot until DosWaitChild
    sibling := &Machine{stopped: true, ExitCode: 73}
    m.toolsRunning[0] = sibling
    m.usage = cpuUsage{
        origin: time.Now().Add(-time.Hour),
        active: 45 * time.Minute,
    }

    run := params{0, 0, 0, 0, 0, result, name}
    rc := m.execGuest(run)

    if rc != rcOK || m.word(result) != tcExit || m.word(code) != firstLoad {
        t.Fatalf("initial sample failed with %d, result %d", rc, m.word(code))
    }

    data, err := m.Drive.CopyFile("SBCPUSE.LOG")
    processors := m.Processors()
    expectedBytes := processors * cpuCounterBytes

    if err != nil || len(data) != expectedBytes {
        t.Fatalf("counter log has %d bytes, want %d, error %v", len(data), expectedBytes, err)
    }

    //the next interval is 25 percent busy, distinct from the initial 75 percent
    m.usage.origin = m.usage.origin.Add(-interval)
    m.usage.active += active

    rc = m.execGuest(run)
    load := m.word(code)

    //the helper averages all processors and truncates the final percentage
    busy := int(fullLoad * active / interval)
    lower, upper := (busy - margin) / processors, busy / processors

    if rc != rcOK || m.word(result) != tcExit || load < lower || load > upper {
        t.Fatalf("second sample returned %d, utilization %d, want %d to %d", rc, load, lower, upper)
    }

    if _, err := m.Drive.CopyFile("SBCPUSE.LOG"); err == nil {
        t.Fatal("the second sample did not remove the counter log")
    }

    if m.toolsRunning != [4]*Machine{sibling} || m.childPending {
        t.Fatal("synchronous execution changed a pending child result")
    }

    if rc := m.waitChild(params{0, 0, result, 0, 2}); rc != 0 || m.word(result + 4) != 73 {
        t.Fatal("lost asynchronous exit status", rc)
    }

    if _, err := m.Drive.Put("OTHER.RUN", m.Tools[helper]); err != nil {
        t.Fatal(err)
    }

    m.putText(name, "C:\\OTHER.RUN", 128)

    if m.execGuest(run) != 5 {
        t.Fatal("copying a file must not authorize starting a child process")
    }
}

// diskReadError is the original DISKIT.EXE message. A read past the
// advertised geometry can still return a successful process exit code.
const diskReadError = "Disk read error."

// failedDiskScore recognizes the numeric placeholders printed by the
// simultaneous I/O test on failure. A zero CPU load is still a valid score.
var failedDiskScore = regexp.MustCompile(
    `^\s*(Disk .+?:\s+0+\.0+\s+Megabytes/second|Total\s*:\s+0+\.0+\s+Simultaneous I/O-marks)\s*$`,
)

// TestSysbenchParallelIO checks that two real helpers run in overlapping
// turns. On fast unpaced systems a helper may reach the end of a disk
// before its timer fires. Verify that failure instead of accepting a zero.
func TestSysbenchParallelIO(t *testing.T) {
    if testing.Short() {
        t.Skip("requires a ten-second guest measurement")
    }

    m := loadSysbench(t)

    confirmSysbench(t, m)

    const simultaneousIO = 5190 // Disk I/O, Simultaneous I/O test.

    warnings := 0
    m.MediaWarning = func(message string) {
        warnings++

        t.Log(message)
    }

    if err := m.Command(simultaneousIO); err != nil {
        t.Fatal(err)
    }

    overlap := false

    for m.Busy() {
        first, second := m.toolsRunning[0], m.toolsRunning[1]

        if first != nil && second != nil && !first.stopped && !second.stopped &&
            first.Calls > 0 && second.Calls > 0 && first.media != second.media {
            overlap = true
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if !overlap || m.toolsRunning != [4]*Machine{} || !strings.Contains(m.Title(), "Ready") {
        t.Fatal("helpers did not run together and exit cleanly", m.Title())
    }

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    var rates, failed int

    total, zeroTotal := false, false

    for _, line := range sysbenchRows(t, m) {
        switch {
            case strings.HasPrefix(line, "Disk ") && strings.Contains(line, "Megabytes/second"):
                rates++

                if failedDiskScore.MatchString(line) {
                    failed++
                }

            case strings.Contains(line, "Simultaneous I/O-marks"):
                total = true
                zeroTotal = failedDiskScore.MatchString(line)

            default:
                continue
        }

        if strings.Contains(line, "--.---") {
            t.Fatal("missing result", line)
        }

        t.Log(line)
    }

    if rates != diskCount || !total || zeroTotal != (failed == rates) {
        t.Fatal("inconsistent simultaneous I/O results", rates, total, failed, zeroTotal)
    }

    errors := strings.Count(m.Console(), diskReadError)

    if failed != errors || errors != warnings || m.Profile.PaceMedia && failed != 0 {
        t.Fatalf("%d zero disk rates, %d guest errors, %d boundary warnings", failed, errors, warnings)
    }

    if failed != 0 {
        t.Log("Verified end-of-disk handling. No valid simultaneous I/O score.")
    }
}

// checkSysbenchControls clicks both copies of the first branch button at
// their eCS positions and checks that the guest opens and closes the branch.
func checkSysbenchControls(t *testing.T, m *Machine) {
    t.Helper()

    const y = 23

    for _, x := range []int{17, m.sizes[m.clientHWND][0] - 21} {
        for _, expanded := range []bool{false, true} {
            view := m.Canvas()

            if view.TextInput {
                t.Fatal("read-only results requested an insertion cursor")
            }

            checkSysbenchSign(t, view, x, y, expanded)

            if err := m.Click(x, y); err != nil {
                t.Fatal(err)
            }

            if len(m.Canvas().Runs) == len(view.Runs) {
                t.Fatalf("tree branch did not toggle at (%d, %d)", x, y)
            }
        }
    }

    checkSysbenchAbout(t, m)
}

// checkSysbenchSign checks the first row against the visible PM bitmap in
// the eCS reference. Its center lies two pixels below the heading rule.
func checkSysbenchSign(t *testing.T, view *ClientView, x, y int, expanded bool) {
    t.Helper()

    pixels := image.NewRGBA(image.Rect(0, 0, view.Width, view.Height))

    view.PaintAtDPI(pixels, 96)

    right := view.Width - view.ScrollWidth

    //the left rule begins after the cell and the right bitmap covers its end
    if packedRGB(pixels.At(26, y - 2)) != 0 || packedRGB(pixels.At(27, y - 2)) != 0x00ff00 ||
        packedRGB(pixels.At(right - 31, y - 2)) != 0x00ff00 ||
        packedRGB(pixels.At(right - 30, y - 2)) != 0 {
        t.Fatal("Graphics rule does not meet the tree bitmap margins")
    }

    for dy := -6; dy <= 6; dy++ {
        for dx := -6; dx <= 6; dx++ {
            ax, ay := max(dx, -dx), max(dy, -dy)
            border := (ax == 6 || ay == 6) && ax != ay
            stroke := dy == 0 && ax <= 3 || !expanded && dx == 0 && ay <= 3
            want := 0

            if border || stroke {
                want = 0xffffff
            }

            got := packedRGB(pixels.RGBAAt(x + dx, y + dy))

            if got != want {
                t.Fatalf(
                    "tree sign at (%d, %d) is #%06x, want #%06x",
                    x + dx,
                    y + dy,
                    got,
                    want,
                )
            }
        }
    }
}

// checkSysbenchAbout opens the guest's About dialog and clicks its OK
// button to return to the results without issuing a synthetic command.
func checkSysbenchAbout(t *testing.T, m *Machine) {
    t.Helper()

    if err := m.Command(5103); err != nil {
        t.Fatal(err)
    }

    if !m.Modal() {
        t.Fatal("About did not open")
    }

    view := m.Canvas()
    icon := m.children[pair{m.clientHWND, 5351}]
    origin, size := m.origins[icon], m.sizes[icon]
    top := view.Height - origin[1] - size[1]
    painted := false

    for _, mark := range view.Marks {
        if mark.X >= origin[0] && mark.X < origin[0] + size[0] &&
            mark.Y >= top && mark.Y < top + size[1] {
            painted = true

            break
        }
    }

    if !painted {
        t.Fatal("SysBench About icon missing")
    }

    for _, run := range view.Runs {
        if run.Window == icon {
            t.Fatalf("binary icon ordinal appeared as text %q", run.Text)
        }
    }

    for _, item := range m.dialogItems {
        if item.ID == 5361 {
            if err := m.Click(item.X + 3, m.Canvas().Height - item.Y - 3); err != nil {
                t.Fatal(err)
            }

            break
        }
    }

    if m.Modal() || !strings.Contains(m.Title(), "Ready") {
        t.Fatal("About failed to dismiss")
    }
}

// TestEventTimers covers one-shot posts, periodic wakeups and cancellation
// without depending on the speed of the host or an installed benchmark.
func TestEventTimers(t *testing.T) {
    const (
        oneShot  = 10 // Synthetic timer handles, separate from the events they post.
        periodic = 11
    )

    start := time.Unix(100, 0)
    m := Machine{
        events: map[int]int{1: 0, 2: 0},
        eventTimers: map[int]eventTimer{
            oneShot:  {event: 1, next: start},
            periodic: {event: 2, next: start, interval: time.Second},
        },
        blocked: []worker{{id: 4, event: 1}},
    }

    m.pollTimers(start.Add(-time.Millisecond))

    if len(m.workers) != 0 || m.events[1] != 0 || m.events[2] != 0 {
        t.Fatal("timer fired early")
    }

    m.pollTimers(start)

    if len(m.workers) != 1 || m.workers[0].id != 4 || m.events[1] != 1 || m.events[2] != 1 {
        t.Fatal("missing event or wakeup")
    }

    m.pollTimers(start.Add(3 * time.Second))

    if m.events[1] != 1 || m.events[2] != 2 || len(m.eventTimers) != 1 {
        t.Fatal("one-shot repeated or missed periods were replayed")
    }

    if code := m.dosStopTimer(params{periodic}); code != rcOK || len(m.eventTimers) != 0 {
        t.Fatalf("DosStopTimer returned %d", code)
    }
}
