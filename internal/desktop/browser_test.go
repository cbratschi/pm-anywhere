package desktop

import (
    "fmt"
    "image"
    "image/color"
    "os"
    "path/filepath"
    "runtime"
    "strings"

    "pmanywhere/internal/pmfont"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// testToolbarEntry locates the sole WC_ENTRYFIELD in the File Browser
// frame. Other programs can have zero, one or several such controls.
func testToolbarEntry() string {
    return call("lsearch", "-inline", "-glob", call("set", "::formFields"), ".tools.f*")
}

// checkPreviewDisk checks the surface sent to Tk and the actual arc in
// the device pixels used by both hosts. The icon is a separate GPI copy.
func (w *window) checkPreviewDisk(view *pm.BrowserView) error {
    const (
        fullChannel = 255 // Opaque blue in the default PM palette.
        radius      = 20  // File Browser creates a 41-pel GpiFullArc.
        inset       = 25  // Horizontal center from the client, after its frame sibling.
    )

    name := call(".paper.view", "itemcget", "controls", "-image")

    if name != "controlLayer" ||
        call("image", "width", name) != num(pixels(view.Width, w.dpi)) ||
        call("image", "height", name) != num(pixels(view.Height, w.dpi)) {
        return fmt.Errorf("missing preview surface at %d dpi", w.dpi)
    }

    dpi := rasterDPI(w.dpi)
    layer := view.ControlLayer(dpi)
    x, y := view.TreeWidth + inset, inset - 1
    blue := color.RGBA{B: fullChannel, A: fullChannel}

    if layer == nil || layer.RGBAAt(pixels(x, dpi), pixels(y, dpi)) != blue ||
        layer.RGBAAt(pixels(x - radius, dpi), pixels(y - radius, dpi)) == blue {
        return fmt.Errorf("incorrect preview disk at %d dpi", dpi)
    }

    return nil
}

// checkBrowserWindow runs on the Tk startup thread after the frame test.
// Reuse its withdrawn root, exercising the real guest and both frame modes.
func checkBrowserWindow() (err error) {
    if path := os.Getenv("PMANYWHERE_TEST_FACE"); path != "" {
        data, err := os.ReadFile(path)

        if err != nil {
            return err
        }

        if err := pmfont.Install(data); err != nil {
            return err
        }

        defer pmfont.Install(nil)
    }

    const archive = "../../apps/fbrowser.zip"

    if _, err := os.Stat(archive); os.IsNotExist(err) {
        return nil
    }

    if runtime.GOOS == "windows" && os.Getenv("PMANYWHERE_UNICORN") == "" {
        dll, err := filepath.Abs("../../release/unicorn.dll")

        if err != nil {
            return err
        }

        if err := os.Setenv("PMANYWHERE_UNICORN", dll); err != nil {
            return err
        }

        defer os.Unsetenv("PMANYWHERE_UNICORN")
    }

    defer func() {
        if fault := recover(); fault != nil {
            err = fmt.Errorf("File Browser widget check: %v", fault)
        }
    }()

    name, data, err := program.Read(archive, "FBROWSER.EXE")

    if err != nil {
        return err
    }

    m, err := pm.New(name, data, "C:\\")

    if err != nil {
        return err
    }

    defer m.Close()

    if _, err = m.Drive.Put("NOTES.TXT", []byte("Hello")); err != nil {
        return err
    }

    if err = m.Run(); err != nil {
        return err
    }

    w := window{Options: Options{Language: "en", Theme: "warp4"}, guest: m}

    defer w.closeSurfaces()
    defer w.closeOwners(0)
    defer call("wm", "withdraw", ".")

    for _, dpi := range []int{96, 144} {
        w.dpi = dpi

        call("setDensity", num(dpi))

        for _, theme := range []string{"native", "warp4"} {
            w.Theme = theme

            w.controls()
            w.refresh()
            call("showWindow")
            call("update")

            if err := w.checkToolbarMinimum(); err != nil {
                return err
            }

            v := m.Browser()
            label := v.ToolText[0]

            if err = w.checkBrowserText(label); err != nil {
                return err
            }

            if err := w.checkPreviewDisk(v); err != nil {
                return err
            }

            if err := w.checkBrowserPointer(); err != nil {
                return err
            }

            if err := w.checkFolderMotion(); err != nil {
                return err
            }

            if err = m.EnterAddress("C:\\NOTES.TXT"); err != nil {
                return err
            }

            w.refresh()
            // Changing directories rebuilds the drive buttons and toolbar.
            call("update", "idletasks")

            if err := w.openToolbarPopup(true); err != nil {
                return err
            }

            w.refresh()
            call("update", "idletasks")

            if call("winfo", "ismapped", ".pmPopup") != "1" ||
                call("winfo", "width", ".pmPopup") != num(pixels(v.Field.W, dpi)) {
                return fmt.Errorf("popup geometry at %d dpi, %s", dpi, theme)
            }

            for _, vk := range []string{"22", "30"} {
                if err = w.dispatch([]string{"popupKey", vk}); err != nil {
                    return err
                }

                w.refresh()
            }

            if call(testToolbarEntry(), "get") != "C:\\" || call("winfo", "manager", ".pmPopup") != "" {
                return fmt.Errorf("history navigation at %d dpi, %s", dpi, theme)
            }
        }
    }

    if err := w.checkBrowserMouse(); err != nil {
        return err
    }

    if call("tk", "windowingsystem") == "aqua" {
        if err := w.checkMacBrowser(); err != nil {
            return err
        }
    }

    return m.Quit()
}

// checkNavigation sends button events through Aqua's themed controls and
// verifies that the LX guest actually moves through its own address history.
func (w *window) checkNavigation(page string) error {
    const (
        back    = 102 // File Browser's Back and Forward command IDs.
        forward = 103
        root    = "C:\\"
    )

    for _, address := range []string{root, page} {
        if err := w.guest.EnterAddress(address); err != nil {
            return err
        }
    }

    w.refresh()
    call("update")

    for _, step := range []struct {
        command int
        want    string
    }{{back, root}, {forward, page}} {
        var handle string

        for _, button := range w.guest.Buttons {
            if button.Command == step.command {
                handle = num(button.Handle)

                break
            }
        }

        if handle == "" {
            return fmt.Errorf("missing navigation button %d", step.command)
        }

        address := testToolbarEntry()

        if address == "" || call("editorText", address) != w.guest.Browser().Address {
            return fmt.Errorf("navigation did not restore the guest's address in %q", address)
        }

        if err := w.clickNavigation(handle); err != nil {
            return err
        }

        if got := w.guest.Browser().Address; got != step.want {
            return fmt.Errorf("navigation reached %q, expected %q", got, step.want)
        }
    }

    return nil
}

// clickNavigation exercises the actual Tk bindings. Each repaint must
// preserve the pressed widget and show the pixels the PM owner supplied.
func (w *window) clickNavigation(handle string) error {
    const (
        // A point inside the navigation icon at either tested scale.
        x = "7"
        y = "8"
    )

    path := ".tools.b" + handle
    name := "img" + handle

    if call("winfo", "exists", path) != "1" || call(path, "instate", "disabled") != "0" {
        return fmt.Errorf("navigation button %s unavailable", handle)
    }

    if call(path, "cget", "-command") != "post toolbarKey " + handle {
        return fmt.Errorf("keyboard activation lost button %s", handle)
    }

    pixelsAtButton := func() string {
        if call(path, "cget", "-image") != name || number(call("image", "width", name)) != number(call("winfo", "width", path)) {
            return ""
        }

        for _, button := range w.buttons {
            if num(button.Handle) == handle {
                return string(w.guest.ToolbarSurface(button, w.toolDPI).Pix)
            }
        }

        return ""
    }
    previous := pixelsAtButton()

    if previous == "" {
        return fmt.Errorf("missing or clipped toolbar image %s", name)
    }

    for _, event := range []struct {
        input, phase string
    }{{"<Enter>", "enter"}, {"<ButtonPress-1>", "down"}, {"<ButtonRelease-1>", "up"}, {"<Leave>", "leave"}} {
        call("set", "::pending", "")
        call("event", "generate", path, event.input, "-x", x, "-y", y)

        input := call("nextEvent", "0")
        want := "toolbarPointer " + handle + " " + event.phase + " "

        if !strings.HasPrefix(input, want) {
            return fmt.Errorf("expected %q, got %q", want, input)
        }

        if err := w.dispatch(strings.Fields(input)); err != nil {
            return err
        }

        w.refresh()
        call("update")

        actual := pixelsAtButton()

        if (actual == "" || actual == previous) && (event.phase == "enter" || event.phase == "down") {
            return fmt.Errorf("owner did not redraw button %s on %s", handle, event.phase)
        }

        previous = actual
    }

    return nil
}

// checkMacBrowser replays a compact CBXML form at two menu-selected scales.
// Each escape must release the PM icon without disturbing a pending address.
func (w *window) checkMacBrowser() error {
    const (
        page     = "about:settings(general)"
        compact  = "950x485" // Window in points with the form extending below the client.
        original = "Top"     // Toolbar positions provided by the guest form.
        second   = "Bottom"
    )

    if err := w.checkNavigation(page); err != nil {
        return err
    }

    w.refresh()
    call("wm", "geometry", ".", compact)
    call("update")

    const testMenu = `
if {[.menubar entrycget "PM Anywhere" -menu] ne $::hostMenu || $::hostMenu eq ".system"} {
    error "Mac host operations missing from the menu bar"
}
set entry [lsearch -inline -glob $::formFields .tools.f*]
set original [$entry get]
$entry insert end "draft"
focus -force $entry
update
set iconGeometry [winfo geometry .caption.icon]
event generate .caption.icon <Enter>
if {[.caption.icon cget -relief] ne "raised"} {error "no hover over the system icon"}
event generate .caption.icon <Leave>
if {[.caption.icon cget -relief] ne "flat"} {error "stale hover over the system icon"}
foreach interaction {escape outside deactivate} {
    iconPress
    update
    if {!$::pmMenu::count || ![winfo ismapped .pmMenu0]} {error "missing system menu"}
    if {[grab current .] ne ""} {error "Mac menu captured the frame"}
    if {[.caption.icon cget -relief] ne "sunken" || $::pmMenu::pointerTimer eq ""} {
        error "menu opened without feedback or pointer tracking"
    }
    set rows .pmMenu0.rows
    set center [expr {[winfo width $rows]/2}]
    foreach command {minimize maximizeWindow} {
        for {set i 0} {$i <= [.system index end]} {incr i} {
            if {[.system type $i] ne "command" || [.system entrycget $i -command] ne $command} {continue}
            set y [expr {[lindex $::pmMenu::bounds(0) $i]+$::pmMenu::rowHeight/2}]
            event generate $rows <Motion> -x $center -y $y
            if {$::pmMenu::selected(0) != $i || [$rows itemcget row$i -fill] ne $::blue} {
                error "no hover highlight on $command"
            }
            break
        }
    }
    event generate .caption.icon <Motion> -x 1 -y 1
    if {$::pmMenu::selected(0) >= 0} {error "stale menu highlight outside the menu"}
    if {$interaction eq "escape"} {
        event generate $entry <KeyPress-Escape>
    } elseif {$interaction eq "deactivate"} {
        event generate . <Deactivate>
    } else {
        event generate .paper.view <ButtonPress-1> -x 500 -y 100
        event generate .paper.view <ButtonRelease-1> -x 500 -y 100
    }
    update
    if {$::pmMenu::count || [grab current .] ne "" || [winfo ismapped .pmMenu0] ||
        $::pmMenu::pointerTimer ne "" || [.caption.icon cget -relief] ne "flat" ||
        [winfo geometry .caption.icon] ne $iconGeometry || [$entry get] ne "${original}draft"} {
        error "system menu kept mouse capture or changed the draft after $interaction"
    }
}
pmEditor::setText $entry $original
proc invokeSystemRow {command} {
    iconPress
    update
    for {set i 0} {$i <= [.system index end]} {incr i} {
        if {[.system type $i] eq "command" && [.system entrycget $i -command] eq $command} {
            set y [expr {[lindex $::pmMenu::bounds(0) $i] + $::pmMenu::rowHeight/2}]
            event generate .pmMenu0.rows <ButtonPress-1> -x 18 -y $y
            event generate .pmMenu0.rows <ButtonRelease-1> -x 18 -y $y
            update
            if {$::pmMenu::count || [grab current .] ne ""} {error "menu blocked after $command"}
            return
        }
    }
    error "missing system command $command"
}
`

    if _, err := evalScript(testMenu); err != nil {
        return err
    }

    w.updateScale()

    if _, err := evalScript("invokeSystemRow maximizeWindow"); err != nil {
        return err
    }

    if err := checkMonitorBounds(false); err != nil {
        return err
    }

    if call("winfo", "ismapped", ".caption") != "1" || call("frameMaximized") != "1" {
        return fmt.Errorf("maximized PM frame lost its caption")
    }

    if _, err := evalScript("invokeSystemRow restoreWindow"); err != nil {
        return err
    }

    if call("frameMaximized") != "0" {
        return fmt.Errorf("system menu did not restore the PM frame")
    }

    const (
        standardDPI = logicalDPI
        enlargedDPI = logicalDPI * 3 / 2 // 150 percent.
    )

    for _, target := range []struct {
        label string
        dpi   int
    }{{"100 %", standardDPI}, {"150 %", enlargedDPI}} {
        call("set", "::pending", "")
        call(call("set", "::hostMenu") + ".scale", "invoke", target.label)

        change := call("nextEvent", "0")

        if change != "scale" {
            return fmt.Errorf("unexpected Mac scale action %q", change)
        }

        if err := w.dispatch([]string{change}); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.dpi != target.dpi {
            return fmt.Errorf("scale %s produced %d dpi", target.label, w.dpi)
        }

        status := w.guest.Browser().StatusText
        cells := strings.Fields(call(".fileStatus", "find", "withtag", "glyphs"))

        if len(status) == 0 || len(cells) != len(status) {
            return fmt.Errorf("painted %d glyph strips for %d status runs", len(cells), len(status))
        }

        for _, run := range status {
            if err := w.checkTextImage(".fileStatus", run); err != nil {
                return err
            }
        }

        const alignment = `
canvas .strokeCheck
paintMarks .strokeCheck 1 2 1 7 black 0 0 {} 2 3 1 7 black 0 0 {} 1 3 5 1 black 1 0 {} 1 4 5 1 black 1 0 {}
foreach mark [.strokeCheck find all] {
    lassign [.strokeCheck coords $mark] left top right bottom
    if {$right-$left != [px 1] || ($mark > 2 && $bottom-$top != [px 1])} {
        error "inconsistent width of PM rules and selection dots"
    }
}
destroy .strokeCheck
foreach widget {.tools .fileStatus} {
    if {[winfo rootx $widget] != [winfo rootx .paper.view] ||
        [winfo width $widget] != [winfo width .paper.view]} {
        error "File Browser client and $widget have different horizontal bounds"
    }
}
`

        if _, err := evalScript(alignment); err != nil {
            return err
        }
    }

    //the harness has no outer event loop to consume the final configure event
    width := number(call("winfo", "width", ".paper.view")) * logicalDPI / w.dpi
    height := number(call("winfo", "height", ".paper.view")) * logicalDPI / w.dpi

    if err := w.guest.Resize(width, height); err != nil {
        return err
    }

    w.refresh()

    bars := w.guest.Browser().ScrollControls

    if len(bars) == 0 {
        return fmt.Errorf("missing PM scrollbar after resize")
    }

    bar := bars[0]

    if bar.W <= 0 || bar.X + bar.W != width || bar.H != height {
        return fmt.Errorf("misaligned PM scrollbar %+v in %dx%d", bar, width, height)
    }

    if err := w.openToolbarPopup(true); err != nil {
        return err
    }

    w.refresh()
    call("update")
    call("set", "::pending", "")

    if call("winfo", "ismapped", ".pmPopup") != "1" {
        return fmt.Errorf("history did not open")
    }

    //the test client point (520, 180) lies outside the open history list
    for _, phase := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
        call("event", "generate", ".paper.view", phase, "-x", "520", "-y", "180")
    }

    if event := call("nextEvent", "0"); event != "dismissPopup" {
        return fmt.Errorf("outside click on history delivered %q", event)
    }

    if err := w.dispatch([]string{"dismissPopup"}); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if call("winfo", "ismapped", ".pmPopup") == "1" || w.guest.Browser().Address != page {
        return fmt.Errorf("history remained visible or navigated after outside click")
    }

    if err := w.checkBrowserWheel(); err != nil {
        return err
    }

    if err := w.guest.Scroll(true, true); err != nil {
        return err
    }

    w.refresh()

    for _, f := range w.guest.Browser().Fields {
        if f.Text != original || len(f.Choices) < 2 || f.Choices[1] != second {
            continue
        }

        if err := w.clickClient(f.X + f.W - 1, f.Y + f.H / 2); err != nil {
            return err
        }

        if call("winfo", "exists", ".pmChoices.rows") != "1" {
            return fmt.Errorf("missing PM toolbar position dropdown at %+v", f.ControlBox)
        }

        const outside = `
foreach target [list .paper.view [lsearch -inline -glob $::formFields .tools.f*] .fileStatus] {
    set field $::choiceField
    set initial [$field current]
    event generate .pmChoices.rows <KeyPress-Down>
    set ::pending {}
    event generate $target <ButtonPress-1> -x 8 -y 6
    event generate $target <ButtonRelease-1> -x 8 -y 6
    update
    if {[winfo exists .pmChoices] || [$field current] != $initial || [grab current .] ne ""} {
        error "outside click on $target did not dismiss the list cleanly"
    }
    foreach pendingEvent $::pending {
        if {[lindex $pendingEvent 0] in {click command field beginDrag}} {
            error "outside click leaked through to $pendingEvent"
        }
    }
    openChoices $field
}
`

        if _, err := evalScript(outside); err != nil {
            return err
        }

        call("set", "::pending", "")
        call("event", "generate", ".pmChoices.rows", "<KeyPress-Down>")
        call("event", "generate", ".pmChoices.rows", "<KeyPress-Return>")
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        for _, field := range w.guest.Browser().Fields {
            if field.Handle == f.Handle && field.Text == second && call("grab", "current", ".") == "" {
                return nil
            }
        }

        return fmt.Errorf("toolbar position did not receive the confirmed dropdown selection")
    }

    return fmt.Errorf("missing CBXML toolbar position")
}

// checkBrowserWheel verifies that a real Tk 9 trackpad gesture on an entry
// moves the form, then a wheel detent on the client returns to the same row.
func (w *window) checkBrowserWheel() error {
    const (
        missingField = 0            // No matching editor handle.
        touchDown    = "65504"      // Tk packs horizontal zero and signed vertical -32 in %D.
        wheelUp      = "120"        // One positive mouse wheel detent.
        home         = "about:help" // Initial text of the Home entry on the General page.
    )

    position := func() (int, int) {
        for _, f := range w.guest.Browser().Fields {
            if f.Text == home {
                return f.Handle, f.Y
            }
        }

        return missingField, 0
    }

    handle, start := position()

    if handle == missingField {
        return fmt.Errorf("missing Home entry for trackpad test")
    }

    events := []struct {
        widget    string
        kind      string
        delta     string
        direction string
    }{{
        widget:    ".paper.view.f" + num(handle),
        kind:      "<TouchpadScroll>",
        delta:     touchDown,
        direction: "down",
    }, {
        widget:    ".paper.view",
        kind:      "<MouseWheel>",
        delta:     wheelUp,
        direction: "up",
    }}

    for _, event := range events {
        call("set", "::pending", "")
        call("event", "generate", event.widget, event.kind, "-delta", event.delta)

        action := strings.Fields(call("nextEvent", "0"))

        if strings.Join(action, " ") != "scroll " + event.direction + " line" {
            return fmt.Errorf("Tk %s produced %v", event.kind, action)
        }

        if err := w.dispatch(action); err != nil {
            return err
        }

        w.refresh()

        _, y := position()

        if event.direction == "down" && y >= start || event.direction == "up" && y != start {
            return fmt.Errorf("Tk %s moved Home from %d to %d", event.kind, start, y)
        }
    }

    return nil
}

// checkTextImage checks that the entire guest run reached one Tk image
// with its original PM origin and a device-resolution glyph backing.
func (w *window) checkTextImage(canvas string, run pm.TextRun) error {
    const prefix = "pmText"

    dpi := rasterDPI(w.dpi)

    for _, id := range strings.Fields(call(canvas, "find", "withtag", "glyphs")) {
        name := call(canvas, "itemcget", id, "-image")
        index := number(strings.TrimPrefix(name, prefix))

        if !strings.HasPrefix(name, prefix) || index < 0 || index >= len(w.strips) {
            return fmt.Errorf("untracked glyph strip %q", name)
        }

        key := w.strips[index]

        if key.run.Text != run.Text || key.run.Font != run.Font || key.run.Ink != run.RGB() {
            continue
        }

        origin := call(canvas, "coords", id)
        _, expected := placeStrip(key.run, run.Left(), run.Y, w.dpi)

        if origin != fmt.Sprintf("%d.0 %d.0", expected.X, expected.Y) {
            continue
        }

        if key.run.DPI != dpi || key.run.Size.X != run.Width() ||
            call("image", "width", name) != num(key.points.X) ||
            call("image", "height", name) != num(key.points.Y) {
            return fmt.Errorf("wrong PM strip geometry for %q at %d dpi", run.Text, dpi)
        }

        if dpi > w.dpi && call("image", "type", name) != "nsimage" {
            return fmt.Errorf("lost Retina backing for %q", run.Text)
        }

        return nil
    }

    return fmt.Errorf("missing whole text %q at (%d,%d) on %s", run.Text, run.Left(), run.Y, canvas)
}

// checkBrowserText checks the address caption and a long directory label
// on the same painter as the title and the status text.
func (w *window) checkBrowserText(label pm.TextRun) error {
    if err := w.checkTextImage(".tools.background", label); err != nil {
        return err
    }

    if w.Theme == "warp4" {
        title := w.guest.Title()

        if w.caption.run.Text != title || w.caption.run.DPI != rasterDPI(w.dpi) ||
            call(".caption.title", "itemcget", "all", "-image") != "warpCaption" ||
            call("image", "width", "warpCaption") != num(w.caption.points.X) {
            return fmt.Errorf("wrong Warp 4 title at %d dpi", w.dpi)
        }
    }

    for _, run := range w.guest.Browser().Runs {
        if run.Text == "FBROWSER.EXE" {
            return w.checkTextImage(".paper.view", run)
        }
    }

    return fmt.Errorf("no File Browser executable in directory listing")
}

// checkBrowserPointer delivers the original toolbar caption's motion
// events. The same CP resource and hotspot apply at both UI scales.
func (w *window) checkBrowserPointer() error {
    const (
        toolbar     = ".tools.background"
        inside      = 10 // Inside the link at the left of the original address bar.
        aboveClient = 11
        side        = 32 // CP 100, measured in original pointer pels.
        hotX        = 12
        hotY        = 9
    )

    session := nativeSession{documentWindow: documentWindow{window: w}}
    y := w.guest.ToolbarHeight() - aboveClient

    call("set", "::pending", "")
    sendPointer(toolbar, "<Motion>", inside, y, w.dpi)

    if err := session.waitForBrowserInput("move"); err != nil {
        return err
    }

    if w.cursor.pixels == nil || w.cursor.pixels.Bounds().Size() != image.Pt(side, side) ||
        w.cursor.hotspot != image.Pt(hotX, hotY) {
        return fmt.Errorf("missing guest pointer or incorrect hotspot %v at %d dpi", w.cursor.hotspot, w.dpi)
    }

    if call("tk", "windowingsystem") == "aqua" && w.cursor.native == nil {
        return fmt.Errorf("missing AppKit cursor at %d dpi", w.dpi)
    }

    sendPointer(toolbar, "<Leave>", inside, y, w.dpi)

    if err := session.waitForBrowserInput("move"); err != nil {
        return err
    }

    if w.cursor.pixels != nil || w.cursor.native != nil {
        return fmt.Errorf("guest pointer remained active after leaving the toolbar")
    }

    return nil
}

// checkFolderMotion holds the Tk pointer over the C: tree folder through
// a real guest timer tick. The photo must change, then return to its original
// pixels when the pointer leaves the client.
func (w *window) checkFolderMotion() error {
    const (
        pane       = ".paper.view"
        missingRow = -1 // No matching drive label in the visible tree.
    )

    view := w.guest.Browser()
    rowY := missingRow

    for _, row := range view.Runs {
        if row.X < view.TreeWidth && row.Y >= view.TreeTop && row.Text == "C:\\" {
            rowY = row.Y

            break
        }
    }

    for _, icon := range view.Icons {
        if icon.X >= view.TreeWidth || icon.Y < view.TreeTop || rowY < icon.Y || rowY >= icon.Y + icon.H {
            continue
        }

        x, y := icon.X + icon.W / 2, icon.Y + icon.H / 2
        left, top := num(pixels(x, w.dpi)), num(pixels(y, w.dpi))
        photo := func() string {
            for _, id := range strings.Fields(call(pane, "find", "overlapping", left, top, left, top)) {
                if call(pane, "type", id) == "image" {
                    name := call(pane, "itemcget", id, "-image")

                    if strings.HasPrefix(name, "rowIcon") {
                        return call(name, "data")
                    }
                }
            }

            return ""
        }

        session := nativeSession{documentWindow: documentWindow{window: w}}
        original := photo()

        //deliver the synthetic point before a real mouse move can replace it
        call("set", "::pending", "")
        call("unset", "-nocomplain", "::clientPoint")
        sendPointer(pane, "<Motion>", x, y, w.dpi)
        call("cancelClientMotion")

        if call("info", "exists", "::clientPoint") != "1" {
            return fmt.Errorf("missing folder motion binding at %d dpi", w.dpi)
        }

        move := strings.Fields("move " + call("set", "::clientPoint"))

        if _, _, err := session.step(move, noSession, noSessionSlots); err != nil {
            return err
        }

        if w.guest.Browser().HoverWindow != icon.Window {
            return fmt.Errorf("folder did not request a timer at %v, %d dpi", move, w.dpi)
        }

        if err := session.waitForBrowserInput("workerWake"); err != nil {
            return err
        }

        moved := photo()

        if original == "" || moved == "" || moved == original {
            return fmt.Errorf("tree folder did not animate at %d dpi", w.dpi)
        }

        sendPointer(pane, "<Leave>", x, y, w.dpi)

        if err := session.waitForBrowserInput("move"); err != nil {
            return err
        }

        if photo() != original {
            return fmt.Errorf("tree folder did not reset at %d dpi", w.dpi)
        }

        return nil
    }

    return fmt.Errorf("no tree folder at %d dpi", w.dpi)
}

// waitForBrowserInput services the Tk event loop until the requested input
// arrives. Ignore unrelated window notifications and bound a missing timer.
func (s *nativeSession) waitForBrowserInput(want string) error {
    const timeout = "2000" // Milliseconds, allowing for a delayed CI event loop.

    alarm := call("after", timeout, "post browserTestTimeout")

    defer call("after", "cancel", alarm)

    for {
        event := strings.Fields(call("nextEvent"))

        if event[0] == "browserTestTimeout" {
            return fmt.Errorf("missing %s on PM client", want)
        }

        if event[0] == want {
            _, _, err := s.step(event, noSession, noSessionSlots)

            return err
        }
    }
}

// sendPointer delivers a Tk event at logical guest coordinates. Pair a
// button release with its press so it represents a complete click.
func sendPointer(path, kind string, x, y, dpi int) {
    left, top := num(pixels(x, dpi)), num(pixels(y, dpi))

    if kind == "<ButtonRelease-1>" {
        call("event", "generate", path, "<ButtonPress-1>", "-x", left, "-y", top)
    }

    call("event", "generate", path, kind, "-x", left, "-y", top)
}

// gesture sends an event at guest coordinates and dispatches the expected PM
// action. It returns an error if the event is missing, unexpected or fails.
func (w *window) gesture(path, kind string, x, y int, name string) error {
    //let Tk process window activation and any X11 grab changes first
    call("update")

    //Aqua drops generated key events when the test window is in the background
    if strings.HasPrefix(kind, "<KeyPress") && call("focus") == "" && call("tk", "windowingsystem") == "aqua" {
        call("focus", "-force", path)
        call("update")
    }

    call("set", "::pending", "")

    sendPointer(path, kind, x, y, w.dpi)

    if call("set", "::pending") == "" {
        return fmt.Errorf("no %s event from %s for %s with focus %q", name, path, kind, call("focus"))
    }

    event := strings.Fields(call("nextEvent"))

    if event[0] != name {
        return fmt.Errorf("wanted %s, got %v", name, event)
    }

    return w.dispatch(event)
}

// checkBookmarkContext sends a real Tk secondary click with no preceding
// motion. Both guest layers must be painted until Escape restores the owner.
func (w *window) checkBookmarkContext(root *pm.PopupView) error {
    for _, row := range root.Runs {
        if row.Text != "My Homepage" {
            continue
        }

        x := row.X + 1
        y := row.Y + row.Font.Metrics().Height() / 2

        if err := w.gesture(".pmPopup", "<ButtonPress-3>", x, y, "popupContextAt"); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        menu := w.guest.Browser().Popup

        if menu == nil ||
            len(menu.Parents) != 1 ||
            menu.Parents[0].Handle != root.Handle ||
            call("winfo", "ismapped", ".pmParent1") != "1" ||
            call(".pmParent1", "find", "all") == "" {
            return fmt.Errorf("the bookmark context menu did not paint above its owner")
        }

        if err := w.gesture(".pmPopup", "<KeyPress-Escape>", x, y, "key"); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        if parent := w.guest.Browser().Popup; parent == nil || parent.Handle != root.Handle {
            return fmt.Errorf("Escape did not restore the bookmark menu")
        }

        return nil
    }

    return fmt.Errorf("no editable link in the bookmark fixture")
}

// checkBookmarkCascade tracks a real PMApp timer and ensures the original
// bookmark canvas stays mapped while the pointer moves into its submenu.
func (w *window) checkBookmarkCascade(root *pm.PopupView) error {
    item := call(".pmPopup", "find", "all")

    call("set", "::popupUnmaps", "0")
    call("bind", ".pmPopup", "<Unmap>", "incr ::popupUnmaps")

    defer call("bind", ".pmPopup", "<Unmap>", "")

    for _, row := range root.Runs {
        if err := w.guest.PopupMove(root.Handle, row.X + 1, row.Y + 3); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        p := w.guest.Browser().Popup

        if p == nil {
            return fmt.Errorf("bookmark dismissed over %q", row.Text)
        }

        if p.Serial == 0 {
            continue
        }

        session := nativeSession{documentWindow: documentWindow{window: w}}

        if err := session.waitForBrowserInput("workerWake"); err != nil {
            return err
        }

        w.refresh()
        call("update", "idletasks")

        child := w.guest.Browser().Popup

        if child == nil || len(child.Parents) != 1 || len(child.Runs) == 0 {
            return fmt.Errorf("missing submenu for %q", row.Text)
        }

        first := child.Runs[0]

        for offset := 0; offset < 4; offset++ {
            if err := w.guest.PopupMove(child.Handle, first.X + offset, first.Y + 3); err != nil {
                return err
            }

            w.refresh()
            call("update", "idletasks")

            if call("winfo", "ismapped", ".pmParent1") != "1" ||
                call(".pmPopup", "find", "all") != item ||
                call("set", "::popupUnmaps") != "0" {
                return fmt.Errorf("bookmark canvas replaced over %q", row.Text)
            }
        }

        for _, key := range []string{"<KeyPress-Right>", "<KeyPress-space>"} {
            if err := w.checkBookmarkKey("<KeyPress-Left>", root.Handle); err != nil {
                return err
            }

            if err := w.checkBookmarkKey(key, child.Handle); err != nil {
                return err
            }
        }

        return w.checkBookmarkKey("<KeyPress-Left>", root.Handle)
    }

    return fmt.Errorf("no bookmark started a cascade timer")
}

// checkBookmarkKey sends a key to the popup canvas that owns keyboard focus.
// It reports an error if Tk fails to deliver it or the guest selects another menu.
func (w *window) checkBookmarkKey(key string, want int) error {
    //keyboard events go to the focused window and ignore pointer coordinates
    const unusedPosition = 0

    if err := w.gesture(".pmPopup", key, unusedPosition, unusedPosition, "key"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    popup := w.guest.Browser().Popup

    if popup == nil || popup.Handle != want || len(popup.Marks) == 0 {
        return fmt.Errorf("bookmark key %s did not activate menu %d", key, want)
    }

    return nil
}

// checkTreeContext opens the resource menu twice. Escape must release the
// pointer and Return must deliver Rescan before the delayed dismissal.
func (w *window) checkTreeContext() error {
    for _, key := range []string{"Escape", "Return"} {
        if err := w.gesture(".paper.view", "<Button-3>", 26, 32, "context"); err != nil {
            return err
        }

        if w.guest.Context == nil {
            return fmt.Errorf("missing tree menu")
        }

        w.showNotifications()
        call("update", "idletasks")

        if call("winfo", "ismapped", ".pmMenu0") != "1" ||
            call(".pmMenu0.rows", "find", "withtag", "row0") == "" ||
            call(".pmContext", "entrycget", "0", "-label") != "Rescan" {
            return fmt.Errorf("tree menu did not paint Rescan")
        }

        call("set", "::pending", "")
        call("pmMenu::key", "Down")
        call("pmMenu::key", key)
        call("update", "idletasks")

        executed := false

        for call("set", "::pending") != "" {
            event := strings.Fields(call("nextEvent"))

            if event[0] == "command" {
                if executed || w.guest.Context == nil ||
                    event[1] != num(w.guest.Context.Items[0].ID) {
                    return fmt.Errorf("unexpected tree command %v", event)
                }

                executed = true
            }

            if err := w.dispatch(event); err != nil {
                return err
            }
        }

        if executed != (key == "Return") || w.guest.Context != nil ||
            call("winfo", "ismapped", ".pmMenu0") != "0" || call("grab", "current", ".") != "" {
            return fmt.Errorf("tree menu failed to finish on %s", key)
        }
    }

    return nil
}

// checkDefaultMenu clicks the two parts of File Browser's conditional Open
// cascade. Only the label may invoke the framed default command directly.
func (w *window) checkDefaultMenu() error {
    const noDefault = 0 // No default command in the Open cascade.

    view := w.guest.Browser()

    for _, line := range view.Runs {
        if line.Text != "NOTES.TXT" || line.X < view.TreeWidth + view.Split {
            continue
        }

        x := line.X + line.Width() / 2
        y := line.Y + line.Font.Metrics().Height() / 2

        if err := w.gesture(".paper.view", "<Button-3>", x, y, "context"); err != nil {
            return err
        }

        menu := w.guest.Context

        if menu == nil || len(menu.Items) == 0 || menu.Items[0].DefaultID == noDefault {
            return fmt.Errorf("missing conditional Open command")
        }

        w.showNotifications()

        //let the window manager finish mapping the reused popup before hit testing
        call("update")

        const expand = `
set ::pending {}
set c .pmMenu0.rows
set child [.pmContext entrycget 0 -menu]
if {[$c type defaultArrow0] ne "image" ||
    [$c itemcget defaultArrow0 -image] ne "pm-cascade-1"} {error "missing framed arrow"}
lassign [$c coords defaultArrow0] arrowX arrowY
set x [expr {[winfo rootx $c]+int($arrowX-[$c canvasx 0])}]
set y [expr {[winfo rooty $c]+int($arrowY-[$c canvasy 0])}]
if {[pmMenu::hitAt $x $y] ne $c} {
    error "framed arrow at $x,$y outside [winfo geometry $c], mapped=[winfo ismapped $c]"
}
pmMenu::pointer release $x $y
update idletasks
if {$::pmMenu::count != 2 ||
    [.pmMenu1.rows type defaultItem$::menuDefault($child)] ne "rectangle"} {
    error "default submenu count=$::pmMenu::count, row=$::pmMenu::selected(0), pending=$::pending, grab=[grab current .]"
}
`
        const choose = `
pmMenu::key Escape
update idletasks
lassign [$c coords defaultArrow0] arrowX arrowY
set x [expr {[winfo rootx $c]+$::pmMenu::gutter}]
set y [expr {[winfo rooty $c]+int($arrowY-[$c canvasy 0])}]
if {[pmMenu::hitAt $x $y] ne $c} {error "default item outside parent menu"}
pmMenu::pointer release $x $y
update idletasks
`

        if _, err := evalScript(expand); err != nil {
            return err
        }

        for _, state := range []string{"1", "0"} {
            id := num(menu.Items[0].ID)
            want := "popupSubmenu " + num(menu.Handle) + " " + id + " " + state + " .pmContext.sub" + id
            event := call("nextEvent", "0")

            if event != want {
                return fmt.Errorf("Open cascade gave %q, want %q", event, want)
            }

            if err := w.dispatch(strings.Fields(event)); err != nil {
                return err
            }

            if state == "1" {
                call("update")

                if _, err := evalScript(choose); err != nil {
                    return err
                }
            }
        }

        if event := call("nextEvent", "0"); event != "command " + num(menu.Items[0].DefaultID) {
            return fmt.Errorf("unexpected default selection %q", event)
        }

        call("set", "::pending", "")

        return w.guest.DismissContext()
    }

    return fmt.Errorf("missing text document for the conditional menu")
}

// openToolbarPopup sends the actual Tk down and up events at a point on
// the original File Browser toolbar. Its entry arrow reacts on press.
// Its caption captures the mouse and waits until release.
func (w *window) openToolbarPopup(arrow bool) error {
    view := w.guest.Browser()
    box := view.Caption

    if arrow {
        box = view.Field
        right := box.X + box.W
        box.X = view.Entry.X + view.Entry.W
        box.W = right - box.X
    }

    x := box.X + box.W / 2
    y := w.guest.ToolbarHeight() - box.Y - box.H / 2

    if err := w.gesture(".tools.background", "<ButtonRelease-1>", x, y, "beginDrag"); err != nil {
        return err
    }

    if popup := w.guest.Browser().Popup; (popup != nil) != arrow {
        return fmt.Errorf("toolbar press at (%d, %d), arrow %t, popup %t", x, y, arrow, popup != nil)
    }

    release := strings.Fields(call("nextEvent", "0"))

    if len(release) == 0 || release[0] != "drag" {
        return fmt.Errorf("missing physical toolbar release at (%d, %d), got %v", x, y, release)
    }

    if err := w.dispatch(release); err != nil {
        return err
    }

    if w.guest.Browser().Popup == nil {
        return fmt.Errorf("missing toolbar popup at (%d, %d)", x, y)
    }

    return nil
}

// checkPopupFocus verifies that dismissing a guest popup returns both PM
// and Tk focus to the same editor, including one outside the toolbar.
func (w *window) checkPopupFocus(handle int) error {
    field := w.editors[handle]

    if field == nil {
        return fmt.Errorf("missing editor for HWND %d", handle)
    }

    call("focus", "-force", field.path)
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if w.guest.Browser().Focus != handle {
        return fmt.Errorf("missing editor focus for HWND %d", handle)
    }

    const (
        missing = "-1" // Tcl lsearch found no matching event.
        unused  = 0    // Keyboard input ignores the pointer location.
    )

    for _, key := range []string{"<KeyPress-Next>", "<KeyPress-Prior>"} {
        before := w.guest.Calls

        if err := w.gesture(field.path, key, unused, unused, "entryKey"); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.guest.Calls <= before || w.guest.Browser().Focus != handle || call("focus") != field.path {
            return fmt.Errorf("%s missed entry HWND %d", key, handle)
        }

        if call("lsearch", "-index", "0", "-exact", call("set", "::pending"), "scroll") != missing {
            return fmt.Errorf("%s in HWND %d moved the parent page", key, handle)
        }
    }

    //one umlaut occupies a single CP850 byte despite its UTF-8 length
    original := call(field.path, "get")
    full := strings.Repeat("ü", field.field.Limit)

    call(field.path, "delete", "0", "end")
    call(field.path, "insert", "end", full)
    call(field.path, "icursor", "end")
    call("event", "generate", field.path, "<KeyPress-x>")
    call("update")

    if call(field.path, "get") != full {
        return fmt.Errorf("HWND %d did not enforce its %d-byte entry limit", handle, field.field.Limit)
    }

    call("pmEditor::setText", field.path, original)
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if err := w.openToolbarPopup(false); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if call("focus") != ".pmPopup" {
        return fmt.Errorf("popup did not receive the keyboard")
    }

    const (
        inside  = 2 // Logical pels inside the status strip.
        noFocus = 0 // NULLHANDLE after the popup detaches.
    )

    if err := w.gesture(".fileStatus", "<ButtonPress-1>", inside, inside, "dismissPopup"); err != nil {
        return err
    }

    sendPointer(".fileStatus", "<ButtonRelease-1>", inside, inside, w.dpi)
    w.refresh()
    call("update")

    if w.guest.Browser().Focus != handle || call("focus") != field.path {
        return fmt.Errorf("popup returned focus to HWND %d and %q, expected %d and %q",
            w.guest.Browser().Focus, call("focus"), handle, field.path)
    }

    if err := w.openToolbarPopup(false); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if err := w.gesture(".pmPopup", "<KeyPress-Tab>", unused, unused, "key"); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if w.guest.Browser().Popup == nil || call("focus") != ".pmPopup" {
        return fmt.Errorf("Tab escaped the focused popup")
    }

    if err := w.gesture(".pmPopup", "<KeyPress-Escape>", unused, unused, "key"); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if w.guest.Browser().Popup != nil || w.guest.Browser().Focus != noFocus || call("focus") != "." {
        return fmt.Errorf("Escape left focus on HWND %d and %q", w.guest.Browser().Focus, call("focus"))
    }

    //a page key must still follow WM_CHAR when the guest releases focus
    for _, key := range []string{"<KeyPress-x>", "<KeyPress-Next>", "<KeyPress-Prior>"} {
        before := w.guest.Calls

        if err := w.gesture(".", key, unused, unused, "key"); err != nil {
            return err
        }

        if w.guest.Calls <= before || w.guest.Browser().Focus != noFocus {
            return fmt.Errorf("%s did not reach the unfocused queue", key)
        }
    }

    return nil
}

// checkEntryNavigation follows WinSetFocus in the Home entry's original
// owner. Down retains the editor and Up selects its painted Apply button.
func (w *window) checkEntryNavigation(home pm.FieldView) error {
    const (
        unused    = 0 // Keyboard input ignores the pointer location.
        noFocus   = 0 // NULLHANDLE if PM dropped keyboard focus.
        draft     = "Élan"
        beginning = "0" // First insertion position in the Tk entry.
    )

    path := ".paper.view.f" + num(home.Handle)
    press := func(key string) error {
        if err := w.gesture(path, key, unused, unused, "entryKey"); err != nil {
            return err
        }

        w.refresh()
        call("update")

        return w.dispatchClientInput()
    }

    for _, text := range []string{home.Text, draft, home.Text} {
        call("focus", "-force", path)
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        call("pmEditor::setText", path, text)

        if text == home.Text {
            call(path, "icursor", beginning)

            if err := press("<KeyPress-Down>"); err != nil {
                return err
            }

            if call("focus") != path || w.guest.Browser().Focus != home.Handle || call(path, "index", "insert") != beginning {
                return fmt.Errorf("Down moved the Home insertion point or focus")
            }
        }

        if err := press("<KeyPress-Up>"); err != nil {
            return err
        }

        view := w.guest.Browser()

        if view.Focus == home.Handle || view.Focus == noFocus || call("focus") != "." ||
            view.Fields[0].Text != text || call(path, "get") != text {
            return fmt.Errorf("Home after Up has focus %d and %q, text %q", view.Focus, call("focus"), view.Fields[0].Text)
        }
    }

    return nil
}

// checkBrowserMouse checks that popup and toolbar changes preserve the frame.
func (w *window) checkBrowserMouse() error {
    addr := call("winfo", "id", testToolbarEntry())

    if err := w.checkTreeContext(); err != nil {
        return err
    }

    if err := w.checkDefaultMenu(); err != nil {
        return err
    }

    if err := w.openToolbarPopup(false); err != nil {
        return err
    }

    p := w.guest.Browser().Popup

    if p == nil || len(p.Runs) < 2 || len(p.Marks) == 0 {
        return fmt.Errorf("missing first bookmark paint")
    }

    w.refresh()
    call("update", "idletasks")

    if call("winfo", "ismapped", ".pmPopup") != "1" || call(".pmPopup", "find", "all") == "" {
        return fmt.Errorf("blank bookmark canvas")
    }

    if err := w.checkBookmarkContext(p); err != nil {
        return err
    }

    if err := w.checkBookmarkCascade(p); err != nil {
        return err
    }

    if err := w.guest.DismissPopup(); err != nil {
        return err
    }

    if err := w.guest.EnterAddress("about:settings(general)"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    fields := w.guest.Browser().Fields

    if len(fields) < 2 || call("winfo", "ismapped", ".paper.view.f" + num(fields[0].Handle)) != "1" {
        return fmt.Errorf("settings fields missing")
    }

    if err := w.checkEntryNavigation(fields[0]); err != nil {
        return err
    }

    if err := w.checkPopupFocus(fields[0].Handle); err != nil {
        return err
    }

    if err := w.checkPopupFocus(w.guest.Browser().EntryHandle); err != nil {
        return err
    }

    if err := w.checkEditorSurface(fields[0]); err != nil {
        return err
    }

    if err := w.checkEditorSurface(pm.FieldView{Handle: w.guest.Browser().EntryHandle}); err != nil {
        return err
    }

    if err := w.guest.EnterAddress("about:settings(replacelist)"); err != nil {
        return err
    }

    w.refresh()
    call("update", "idletasks")

    fields = w.guest.Browser().Fields

    if len(fields) == 0 || !fields[0].List ||
        call(".paper.view.f" + num(fields[0].Handle), "get", "0") != "localhost" {
        return fmt.Errorf("replace list is empty")
    }

    if addr != call("winfo", "id", testToolbarEntry()) {
        return fmt.Errorf("address widget replaced during toolbar update")
    }

    if err := w.guest.EnterAddress("C:\\"); err != nil {
        return err
    }

    if err := w.checkBookmarkEdit(); err != nil {
        return err
    }

    return w.checkBrowserFrames()
}

// bookmarkGesture dispatches a button to a visible label using the original
// guest font metrics. It exercises Tk's bindings without moving the desktop pointer.
func (w *window) bookmarkGesture(caption, button, action string) error {
    browser := w.guest.Browser()

    if browser == nil || browser.Popup == nil {
        return fmt.Errorf("missing bookmark menu for %q", caption)
    }

    for _, run := range browser.Popup.Runs {
        if run.Text != caption {
            continue
        }

        x := run.X + run.Font.Metrics().Width(caption) / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        //Tk keeps the root canvas mapped and raises a new layer for each submenu
        layer := ".pmPopup"

        if depth := len(browser.Popup.Parents); depth > 0 {
            layer = ".pmParent" + num(depth)
        }

        if err := w.gesture(layer, button, x, y, action); err != nil {
            return err
        }

        w.refresh()

        //process the new top-level window's Map event before sending the next click
        call("update")

        return nil
    }

    return fmt.Errorf("missing bookmark command %q", caption)
}

// checkBookmarkEdit opens the reused popup before any motion and tests both
// dialog buttons. Only the isolated virtual session receives the rename.
func (w *window) checkBookmarkEdit() error {
    const (
        original      = "My Homepage"
        renamed       = "Local Bookmark"
        firstPosition = "0" // Tk entry indexes start at the first character.
    )

    w.refresh()

    if err := w.openToolbarPopup(false); err != nil {
        return err
    }

    w.refresh()

    for _, command := range []string{"Cancel", "Ok"} {
        if err := w.bookmarkGesture(original, "<ButtonPress-3>", "popupContextAt"); err != nil {
            return err
        }

        if err := w.bookmarkGesture("Edit...", "<ButtonRelease-1>", "popupClickAt"); err != nil {
            return err
        }

        canvas := w.guest.Canvas()

        if !w.guest.Modal() || canvas == nil || len(canvas.Fields) == 0 {
            return fmt.Errorf("missing bookmark editor")
        }

        field := canvas.Fields[0]
        editor := ".paper.view.f" + num(field.Handle)

        if call(editor, "get") != "My ~Homepage" {
            return fmt.Errorf("unexpected bookmark name after reopening the editor")
        }

        if err := w.clickClient(field.X + field.W / 2, field.Y + field.H / 2); err != nil {
            return err
        }

        if call("focus") != editor {
            return fmt.Errorf(
                "bookmark editor %s missed focus, mapped=%s focus=%q pending=%q",
                editor,
                call("winfo", "ismapped", editor),
                call("focus"),
                call("set", "::pending"),
            )
        }

        call(editor, "delete", firstPosition, "end")
        call(editor, "insert", firstPosition, renamed)

        if err := w.clickGuestLabel(command); err != nil {
            return err
        }

        if w.guest.Modal() || !w.guest.InBrowser() || len(w.owners) != 0 {
            return fmt.Errorf("%s did not return focus to File Browser", command)
        }
    }

    if err := w.bookmarkGesture(renamed, "<ButtonPress-3>", "popupContextAt"); err != nil {
        return err
    }

    return w.guest.DismissPopup()
}

// checkBrowserFrames switches between guest frames using the host menu
// and closes the original frame before the second one.
func (w *window) checkBrowserFrames() error {
    m := w.guest
    first := m.FrameHandle()

    for _, row := range m.Browser().Runs {
        if row.Text != "NOTES.TXT" {
            continue
        }

        if err := m.ContextAt(row.X + 3, row.Y + 4); err != nil {
            return err
        }

        if err := m.Command(100); err != nil {
            return err
        }

        break
    }

    w.refresh()
    call("update", "idletasks")

    second := m.FrameHandle()

    if second == first || !m.HasPreviousFrame() {
        return fmt.Errorf("new window did not create a frame")
    }

    call("set", "::pending", "")

    menu := call("set", "::hostMenu")

    if runtime.GOOS == "darwin" {
        if _, err := evalWords(".system", "index", "1   *"); err == nil {
            return fmt.Errorf("document switcher in the OS/2 window menu")
        }
    }

    call(menu, "invoke", "1   *")

    if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != second {
        return fmt.Errorf("unexpected active frame")
    }

    call("set", "::pending", "")
    call(menu, "invoke", "2   *")

    if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != first {
        return fmt.Errorf("failed to reactivate original frame")
    }

    if err := w.dispatch([]string{"close"}); err != nil {
        return err
    }

    w.refresh()

    if m.FrameHandle() != second || m.ExitCode >= 0 {
        return fmt.Errorf("closing one frame ended the process")
    }

    return nil
}
