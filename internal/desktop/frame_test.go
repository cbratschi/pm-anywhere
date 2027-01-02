package desktop

import (
    "fmt"
    "image"
    "image/color"
    "os"
    "path/filepath"
    "runtime"
    "testing"

    "pmanywhere/internal/pmfont"
    pm "pmanywhere/runtime"
)

// TestMain keeps the optional benchmark and frame checks on Tk's startup thread.
func TestMain(m *testing.M) {
    if os.Getenv("PMANYWHERE_UI_TEST") == startupDialogMode {
        //report the child result to the parent through the process exit status
        const (
            startupPassed = 0
            startupFailed = 1
        )

        runtime.LockOSThread()

        if err := checkStartupDialog(); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(startupFailed)
        }

        os.Exit(startupPassed)
    }

    if os.Getenv("PMANYWHERE_LIST_WHEEL_TEST") == "1" {
        runtime.LockOSThread()

        if err := initializeFrameTest(); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        path := os.Getenv("PMANYWHERE_TEST_PMLIST")

        if path == "" {
            fmt.Fprintln(os.Stderr, "missing PMLIST fixture")
            os.Exit(1)
        }

        call("buildWindow")

        if err := checkControlsWindow(path, (*window).checkListTouchpadWindow); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        call("buildWindow")

        if err := checkControlsWindow(path, (*window).checkListWindow); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        os.Exit(0)
    }

    if os.Getenv("PMANYWHERE_LAUNCHER_UI_TEST") == "1" {
        runtime.LockOSThread()

        if err := checkLauncherUI(); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        os.Exit(0)
    }

    if mode := os.Getenv("PMANYWHERE_GL_UI_TEST"); mode != "" {
        runtime.LockOSThread()

        if err := initializeFrameTest(); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        if mode == "1" || mode == "logo" {
            if err := checkDialogApplication(func() error {
                return checkNativeGL("gllogo-ibm-glut.zip", "gllogo.exe", "", []string{"ENV.SRC", "FONT.SRC", "STRING.SRC"}, true, false)
            }); err != nil {
                fmt.Fprintln(os.Stderr, err)
                os.Exit(1)
            }
        }

        if mode == "1" || mode == "native" || mode == "benchmark" {
            if err := checkDialogApplication(func() error {
                return checkNativeGL("ogf-native-helpers.zip", "ogf_os2.exe", "C:\\2101.3DS", []string{"2101.3DS"}, false, mode == "benchmark")
            }); err != nil {
                fmt.Fprintln(os.Stderr, err)
                os.Exit(1)
            }
        }

        if mode != "1" && mode != "logo" && mode != "native" && mode != "benchmark" {
            fmt.Fprintln(os.Stderr, "unknown GL UI test mode")
            os.Exit(1)
        }

        os.Exit(0)
    }

    if key := os.Getenv("PMANYWHERE_BENCH_APP"); key != "" {
        runtime.LockOSThread()

        if err := runDesktopBenchmark(key); err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        os.Exit(0)
    }

    if os.Getenv("PMANYWHERE_UI_TEST") == "1" {
        runtime.LockOSThread()

        if runtime.GOOS == "windows" && os.Getenv("PMANYWHERE_TK_DIR") == "" {
            dir, err := filepath.Abs("../../release/tk")

            if err != nil {
                panic(err)
            }

            if err := os.Setenv("PMANYWHERE_TK_DIR", dir); err != nil {
                panic(err)
            }
        }

        frameErr = initializeFrameTest()

        if frameErr == nil {
            frameErr = checkLiteralArguments()
        }

        if frameErr == nil {
            //prepare the real high-density PM icon before the first simulated click
            const frameDPI = 144 // 150 percent of the PM desktop density.

            call("setDensity", num(frameDPI))
            call("buildWindow")
            prepareCaption("warp4", frameDPI)
            call("captionIcon", "pm-system-0")

            _, frameErr = evalScript(frameTest)

            if frameErr == nil {
                frameErr = checkPhotoTransfer()
            }

            if frameErr == nil {
                frameErr = checkBitmapClient(frameDPI)
            }

            if frameErr == nil {
                frameErr = checkBrowserWindow()
            }

            if frameErr == nil {
                frameErr = checkBrowserDocuments()
            }

            if frameErr == nil {
                frameErr = checkFBCenterWindow()
            }

            if frameErr == nil {
                frameErr = checkLivePanel()
            }

            if frameErr == nil {
                frameErr = checkDialogApplication(checkWorkspacePrompt)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(
                    os.Getenv("PMANYWHERE_TEST_CONTROLS"),
                    (*window).checkControlGallery,
                )
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(
                    os.Getenv("PMANYWHERE_TEST_PMCHECK"),
                    (*window).checkControlRanges,
                )
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMCLIP"), (*window).checkClipWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMLIST"), (*window).checkListWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMBOOK"), (*window).checkBookWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMSTRIP"), (*window).checkStripWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMDESK"), (*window).checkDeskWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMENTRY"), (*window).checkEntryWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMLIMIT"), (*window).checkEntryLimits)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMBOUND"), (*window).checkBoundsWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMDLG"), (*window).checkTemplateWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMPAGE"), (*window).checkPageWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMBAND"), (*window).checkBandWindow)
            }

            if frameErr == nil {
                frameErr = checkControlsWindow(os.Getenv("PMANYWHERE_TEST_PMCALC"), (*window).checkCalculator)
            }

            if frameErr == nil {
                frameErr = checkTreeWindow(os.Getenv("PMANYWHERE_TEST_PMTREE"))
            }

            if frameErr == nil {
                frameErr = checkHelpViewer(os.Getenv("PMANYWHERE_TEST_PMTREE"))
            }

            if frameErr == nil {
                frameErr = checkClientWindow("edp101b2.zip", "EDITOR.EXE")
            }

            if frameErr == nil {
                frameErr = checkClientWindow("mdiedit.zip", "mdiedit.exe")
            }

            if frameErr == nil {
                frameErr = checkThumbnailWindow()
            }

            if frameErr == nil {
                frameErr = checkClientWindow("mixom200.zip", "MIXOMAT.EXE")
            }

            if frameErr == nil {
                frameErr = checkDialogApplication(checkSysbenchWindow)
            }

            if frameErr == nil {
                frameErr = checkDialogApplication(checkPMViewWindow)
            }

            if frameErr == nil {
                frameErr = checkTerminal()
            }
        }
    }

    os.Exit(m.Run())
}

// checkPhotoTransfer checks the Tk photo channel order, a size reduction
// and a switch back to the portable PNG path with a synthetic color strip.
func checkPhotoTransfer() error {
    if putOpaquePicture == nil {
        return nil
    }

    const (
        width       = 3 // Three distinct primary colors in a single scan line.
        height      = 1
        fullChannel = 255
        redRGB      = "255 0 0"
        greenRGB    = "0 255 0"
        blueRGB     = "0 0 255"
    )

    frame := image.NewRGBA(image.Rect(0, 0, width, height))

    frame.SetRGBA(0, 0, color.RGBA{R: fullChannel, A: fullChannel})
    frame.SetRGBA(1, 0, color.RGBA{G: fullChannel, A: fullChannel})
    frame.SetRGBA(2, 0, color.RGBA{B: fullChannel, A: fullChannel})

    if !putOpaquePicture(frame) {
        return fmt.Errorf("could not update the mapped Tk photo")
    }

    for i, want := range []string{redRGB, greenRGB, blueRGB} {
        got := call("picture", "get", num(i), "0")

        if got != want {
            return fmt.Errorf("pixel %d was %s, expected %s", i, got, want)
        }
    }

    smaller := frame.SubImage(image.Rect(1, 0, width, height)).(*image.RGBA)

    if !putOpaquePicture(smaller) ||
        call("image", "width", "picture") != num(smaller.Rect.Dx()) ||
        call("picture", "get", "0", "0") != greenRGB {
        return fmt.Errorf("a smaller Tk upload kept the previous dimensions or origin")
    }

    call("setPicture", photo(frame))

    if call("image", "width", "picture") != num(width) ||
        call("picture", "get", "2", "0") != blueRGB {
        return fmt.Errorf("portable upload retained the size of the direct transfer")
    }

    return nil
}

// checkBitmapClient verifies that a bitmap-only frame removes the previous
// client's PM drawing commands while preserving the underlying Tk image.
func checkBitmapClient(dpi int) error {
    const canvas = ".paper.view"

    bitmap := call(canvas, "find", "withtag", "bitmap")

    if bitmap == "" {
        return fmt.Errorf("missing bitmap item before client replacement")
    }

    //a retained one-pixel rectangle outlives the owner's text and image caches
    call(canvas, "create", "rectangle", "0", "0", "1", "1", "-tags", "guest")

    guest := &pm.Machine{Presentation: &pm.Presentation{}}
    w := window{guest: guest, dpi: dpi}

    w.renderClient()

    if got := call(canvas, "find", "withtag", "guest"); got != "" {
        return fmt.Errorf("bitmap-only client retained guest items %s", got)
    }

    if got := call(canvas, "find", "withtag", "bitmap"); got != bitmap {
        return fmt.Errorf("client replacement changed bitmap item %s to %s", bitmap, got)
    }

    return nil
}

// checkDialogApplication starts each Aqua dialog test with its own Tk window, as
// in a normal launch. A recycled test window can still have pending native
// moves that AppKit applies to the next guest's dialogs and floating tools.
// It returns interpreter initialization errors and failures from check.
func checkDialogApplication(check func() error) error {
    if runtime.GOOS != "darwin" {
        return check()
    }

    original := activeInterpreter()
    guest, err := newWindowInterpreter()

    if err != nil {
        return err
    }

    defer deleteInterpreter(guest)

    selectInterpreter(guest)

    defer selectInterpreter(original)

    return check()
}

// initializeFrameTest loads the optional private cache before Tk discovers
// the process-local font families, following normal application startup.
// It reports font loading and desktop initialization errors.
func initializeFrameTest() error {
    if path := os.Getenv("PMANYWHERE_TEST_FONT"); path != "" && os.Getenv("PMANYWHERE_TEST_FACE") == "" {
        data, err := os.ReadFile(path)

        if err != nil {
            return err
        }

        if err := pmfont.InstallWarpSans(data); err != nil {
            return err
        }
    }

    if err := initialize(); err != nil {
        return err
    }

    //the frame fixture creates controls before the first document refresh
    call("set", "::choiceBarWidth", num(pm.ChoiceBarWidth))

    return nil
}

// checkLiteralArguments protects the boundary shared by both Tk adapters.
// Brackets, substitutions and separators must stay in the guest's string.
func checkLiteralArguments() error {
    const text = "Öffnen $::titleText [error unexpected]; \\ { }\nß"

    empty, err := evalScript("")

    if err != nil || empty != "" {
        return fmt.Errorf("empty host script returned %q, %v", empty, err)
    }

    got, err := evalWords("set", "::pmLiteralTest", text)

    if err != nil {
        return err
    }

    if got != text {
        return fmt.Errorf("Tcl argument changed to %q", got)
    }

    return nil
}

// frameErr carries the result from the main thread to the test goroutine.
var frameErr error

// TestFitDisplay checks both limiting dimensions and a larger host window.
func TestFitDisplay(t *testing.T) {
    type fitCase struct {
        width, height int
        wantW, wantH  int
    }

    cases := []fitCase{
        {640, 457, 640, 400},
        {651, 400, 640, 400},
        {1440, 720, 1152, 720},
        {1920, 1080, 1280, 800},
    }

    for _, tc := range cases {
        w, h := fitDisplay(1280, 800, tc.width, tc.height)

        if w != tc.wantW || h != tc.wantH {
            t.Errorf(
                "fit in %dx%d = %dx%d, want %dx%d",
                tc.width,
                tc.height,
                w,
                h,
                tc.wantW,
                tc.wantH,
            )
        }
    }
}

// TestWindowTransitions requires a real window manager. Run separately with
// PMANYWHERE_UI_TEST=1 so ordinary builds never open a desktop on the host.
func TestWindowTransitions(t *testing.T) {
    if os.Getenv("PMANYWHERE_UI_TEST") != "1" {
        t.Skip("requires an interactive desktop")
    }

    if frameErr != nil {
        t.Fatal(frameErr)
    }

    if runtime.GOOS == "darwin" {
        checkLauncherChild(t)
    }
}

// checkMonitorBounds checks the visible origin as well as the size. A guest
// screen covers the display and a maximized document uses its work area.
func checkMonitorBounds(screen bool) error {
    area := call("monitorArea")

    if screen {
        area = call("monitorArea", "1")
    }

    bounds := call(
        "list",
        call("winfo", "x", "."),
        call("winfo", "y", "."),
        call("winfo", "width", "."),
        call("winfo", "height", "."),
    )

    if area != bounds {
        return fmt.Errorf("frame covers %s, expected %s", bounds, area)
    }

    return nil
}

// frameTest exercises the shared frame metrics, enlarged grips and caption
// buttons in Tk. A pointer move after the second double-click used to
// reapply the full-screen drag geometry.
const frameTest = `
proc doubleClick {time} {
    foreach phase {ButtonPress ButtonRelease ButtonPress ButtonRelease} {
        event generate .caption.title <$phase-1> -time $time -x 90 -y 9
        incr time 40
    }
    update
}
setTheme warp4 en Host Min Max Restore Close Window Scale Automatic
finishControls
showWindow
update
set original [wm geometry .]

# Host preferences must be reachable through the PM system icon on Windows
# and X11. Preserve the independent Aqua menu and its default percentage.
if {[$::hostMenu entrycget Scale -menu] ne "$::hostMenu.scale"} {
    error "Scale menu missing"
}
if {[tk windowingsystem] ne "aqua"} {
    if {$::hostMenu ne ".system" || $::pmPercent ne "auto"} {
        error "Expected the monitor default in the PM system menu"
    }
    foreach {item expected} {"150 %" 150 Automatic auto} {
        set ::pending {}
        .system.scale invoke $item
        if {$::pmPercent ne $expected || [nextEvent false] ne "scale"} {
            error "Scale choice $item was lost"
        }
    }
}

# The flat resize grips cover the full document edge. A single recessed
# title uses the same active and inactive colors as the web package.
set inset [px $::pmFrameInset]
set left [expr {[winfo rootx .paper.view]-[winfo rootx .]}]
set right [expr {[winfo width .]-[winfo width .paper.view]-$left}]
if {$left != $inset || $right != $inset} {
    error "client has a second border: $left $right, expected $inset each"
}
if {[.caption.icon cget -image] ne "pm-system-0" || [winfo width .caption.icon] != [px $::captionCell]} {
    error "missing or mis-sized PM system icon: [winfo geometry .caption.icon]"
}
if {[winfo width .edgew] != $inset || [winfo height .edgen] != $inset ||
    [.edgew cget -relief] ne "flat" || [.edgew cget -background] ne $::face ||
    [.caption.title cget -relief] ne "sunken" ||
    [winfo width .caption.close] != [px $::captionCell]} {
    error "inconsistent PM frame geometry"
}
set wasActive [captionState false]
if {[.caption.title cget -background] ne $::inactiveBlue} {error "inactive caption color"}
captionState true
if {[.caption.title cget -background] ne $::blue} {error "active caption color"}
captionState $wasActive

# Drag from inside the client, beyond the small visible frame. The corner
# moves both sides and a side grip must keep the other dimension fixed.
proc testGrip {edge insetX insetY dx dy} {
    set geometry [wm geometry .]
    set w [winfo width .]
    set h [winfo height .]
    set x [expr {[winfo rootx .]+$w-[px $insetX]-[winfo rootx .paper.view]}]
    set y [expr {[winfo rooty .]+$h-[px $insetY]-[winfo rooty .paper.view]}]
    set saved [.paper.view cget -cursor]

    event generate .paper.view <Motion> -x $x -y $y
    if {[.paper.view cget -cursor] ne [.edge$edge cget -cursor]} {
        error "missing $edge cursor inside the client"
    }

    event generate .paper.view <ButtonPress-1> -x $x -y $y
    if {![info exists ::resizeDrag] || [info exists ::dragOrigin]} {
        error "resize press reached the guest"
    }

    incr x 31
    incr y 23
    event generate .paper.view <B1-Motion> -x $x -y $y
    event generate .paper.view <ButtonRelease-1> -x $x -y $y
    update

    if {[winfo width .] != $w+$dx || [winfo height .] != $h+$dy ||
        [info exists ::resizeDrag] || [.paper.view cget -cursor] ne $saved} {
        error "incorrect $edge resize from $geometry to [wm geometry .]"
    }

    wm geometry . $geometry
    update
}

testGrip se 14 14 31 23
testGrip e 7 50 31 0
testGrip s 50 7 0 23

# A release without an intermediate motion must still resize the frame.
set width [winfo width .]
set height [winfo height .]
event generate .edgese <ButtonPress-1> -x 1 -y 1
event generate .edgese <ButtonRelease-1> -x 15 -y 12
update

if {[winfo width .] != $width+14 || [winfo height .] != $height+11} {
    error "lost the last resize event"
}

# Windows temporarily attaches a native frame while iconifying custom chrome.
if {[tk windowingsystem] eq "win32"} {
    set resized [wm geometry .]
    minimize
    update
    wm deiconify .
    update

    if {[wm geometry .] ne $resized} {
        error "restoring the document changed $resized to [wm geometry .]"
    }
}

wm geometry . $original
update

workerDisplay 640 400
update
if {[winfo width .paper.view] != 640 || [winfo height .paper.view] != 400} {
    error "incorrect worker display size"
}
workerDisplay 0 0
update
if {[wm geometry .] ne $original} {error "worker changed owner size"}
doubleClick 1100
if {!$::zoomed || [wm geometry .] eq $original} {error "maximize failed"}
if {[resizeZone [expr {[winfo width .]-2}] [expr {[winfo height .]-2}]] ne ""} {
    error "maximized frame retained a resize grip"
}
doubleClick 2600
event generate .caption.title <B1-Motion> -time 2790 -x 91 -y 9
update
if {$::zoomed || [wm geometry .] ne $original} {error "restore failed"}
setTheme native de Systemfenster Min Max Restore Close Fenster Skalierung Automatisch
sessionMenu . {Private C:} {End session…} {End this session?} {Unsaved changes may be lost.}
finishControls
if {[tk windowingsystem] eq "win32" &&
    [.menubar.system entrycget {End session…} -state] ne "normal"} {
    error "missing Windows system menu command"
}
update
if {[.menubar index "Fenster"] eq "none"} {error "missing native Window menu"}
entry .themeEntry
place .themeEntry -x 18 -y 22
.themeEntry insert 0 "sample"
update
focus .themeEntry
update
set ::pending {}
event generate .themeEntry <Control-Shift-T>
update
if {$::pending ne "theme" || [.themeEntry get] ne "sample"} {
    error "theme shortcut in [focus] sent $::pending with text [.themeEntry get]"
}
destroy .themeEntry
set ::pending {}
set menu [.menubar entrycget "Fenster" -menu]
if {[tk windowingsystem] eq "aqua"} {set menu [.menubar entrycget "PM Anywhere" -menu]}
$menu invoke "OS/2 Warp 4"
if {$::pending ne {{theme warp4}}} {error "failed to request Warp 4"}
setTheme warp4 de Systemfenster Min Max Restore Close Fenster Skalierung Automatisch
finishControls
update
if {![winfo ismapped .caption.title]} {error "frame hidden"}
if {[tk windowingsystem] eq "aqua" && ![catch {wm attributes . -stylemask} style]} {
    if {[wm overrideredirect .] || "titled" in $style} {
        error "Warp needs a borderless, activatable Mac window"
    }
} elseif {![wm overrideredirect .]} {
    error "native title bar still visible"
}
set ::pending {}
# Start a fresh double-click sequence, in milliseconds after earlier test events.
set firstPress 4800
set clickInterval 40
set time $firstPress

foreach phase {ButtonPress ButtonRelease ButtonPress ButtonRelease} {
    event generate .caption.icon <$phase-1> -time $time -x 6 -y 6
    update idletasks

    if {$time == $firstPress && ($::pmMenu::count != 1 || ![winfo ismapped .pmMenu0])} {
        error "system menu was not visible on the first press"
    }
    if {$time == $firstPress && [tk windowingsystem] eq "aqua" &&
        ([winfo toplevel .pmMenu0.rows] ne ".pmMenu0" ||
        ![wm overrideredirect .pmMenu0] ||
        [.pmMenu0.rows itemcget row0 -font] ne "warpFont" ||
        [.pmMenu0.rows cget -background] ne $::face)} {
        error "system menu did not use a separate undecorated PM surface"
    }

    incr time $clickInterval
}

if {$::pending ne "close" || $::pmMenu::count || [grab current .] ne ""} {
    error "system icon double-click failed"
}

# Verify the real menu commands without displaying a confirmation to the user.
sessionMenu . {Private C:} {End session…} {End this session?} {Unsaved changes may be lost.}
rename tk_messageBox originalMessageBox
proc tk_messageBox {args} {
    if {[dict get $args -default] ne "no"} {error "unsafe session default"}
    return $::endChoice
}
try {
    set menus [list .system .toolSystem]
    if {[tk windowingsystem] eq "aqua"} {
        if {$::hostMenu ne ".menubar.apple" || [.menubar entrycget 0 -label] ne $::pmApplicationName} {
            error "missing application menu"
        }
        foreach windowMenu $menus {
            foreach label {{Private C:} {Command prompt…} {End session…}} {
                if {![catch {$windowMenu index $label}]} {error "$label in $windowMenu"}
            }
        }
        set menus [list $::hostMenu]
    }
    foreach menu $menus {
        if {[$menu entrycget {Private C:} -state] ne "disabled"} {
            error "missing session scope"
        }
        set ::pending {}
        $menu invoke {Command prompt…}
        if {$::pending ne "workspacePrompt"} {error "missing prompt action"}
        set ::pending {}
        set ::endChoice no
        $menu invoke {End session…}
        if {$::pending ne ""} {error "canceled session end posted a guest event"}
        set ::endChoice yes
        $menu invoke {End session…}
        if {$::pending ne "endSession"} {error "confirmed session end was lost"}
    }
} finally {
    rename tk_messageBox {}
    rename originalMessageBox tk_messageBox
    unset ::endChoice
}

# A guest resize supersedes the old frame, including sizes already posted
# or awaiting coalescing. Keep all other pending input in its original order.
set ::pending [list [list key 65 0 0] [list size 640 420] [list keyUp 0 0 0]]
queueSize [px 640] [px 420]
sizeDocument 320 200
update
if {[lrange $::pending 0 1] ne {{key 65 0 0} {keyUp 0 0 0}} ||
    [lsearch -exact $::pending {size 640 420}] >= 0 ||
    [winfo width .paper.view] != [px 320] || [winfo height .paper.view] != [px 200]} {
    error "stale client sizing or lost input after guest resize"
}
set ::pending {}

# A resizable document may explicitly request less than the host default.
# Rebuilding a toolbar must preserve those bounds. The next large request
# restores normal tracking limits without locking manual resizing.
set smallWidth 92
set smallHeight 74
sizeDocument $smallWidth $smallHeight
toolbarSize 0 0
update
if {[winfo width .paper.view] != [px $smallWidth] || [winfo height .paper.view] != [px $smallHeight]} {
    error "host minimum enlarged a small guest document"
}

# A large PM desktop can be wider than the available display at 150%.
# Use both work area dimensions as logical dimensions and exceed them
# even at the smallest scale. Neither axis may push the frame off screen.
lassign [monitorArea] workLeft workTop workWidth workHeight
set overflow 100
sizeDocument [expr {$workWidth+$overflow}] [expr {$workHeight+$overflow}]
update
if {[winfo width .] > $workWidth || [winfo height .] > $workHeight ||
    [winfo x .] < $workLeft || [winfo x .]+[winfo width .] > $workLeft+$workWidth ||
    [winfo y .] < $workTop || [winfo y .]+[winfo height .] > $workTop+$workHeight} {
    error "oversized guest escaped the monitor work area"
}

sizeDocument $::clientWidth $::clientHeight
update
if {[wm minsize .] ne [list [px $::minimumWidth] [px $::minimumHeight]]} {
    error "document minimum did not recover"
}
set ::pending {}

# A very small dialog retains both dimensions when dragged or restyled.
frameMode 1 0 10
setTheme warp4 en Host Min Max Restore Close Window Scale Automatic
clientTools 1 194 88 0 0
finishControls
update
set small [wm geometry .]
startDrag move 100 100
dragFrame 120 116
update
set moved [wm geometry .]

if {[winfo width .paper.view] != [px 194] || [winfo height .paper.view] != [px 88] ||
    $moved eq $small} {
    error "moving a fixed dialog changed its dimensions: $small to $moved"
}

resizeDialog 201 109
update

if {[winfo width .paper.view] != [px 201] || [winfo height .paper.view] != [px 109]} {
    error "a programmatic dialog resize was ignored"
}

# Simulate one PM window handle passing from an MLE to a combo and an entry.
# Repainting a live field must keep its draft. Reuse must clear the old state.
set fieldID 17
set field .paper.view.f$fieldID
set ::formFields {}
set ::fieldRects {}
set fieldBox [list $fieldID 3 3 104 24]
set multilineArgs [list text -1 false false 0 true true false true false 0 0 false 0 0 48]
browserField .paper.view {*}$fieldBox {*}$multilineArgs
$field insert end " draft"
browserField .paper.view {*}$fieldBox {*}$multilineArgs
if {[editorText $field] ne "text draft"} {error "redraw lost live draft"}
set ::pendingText($field) "pending"
browserField .paper.view {*}$fieldBox first 0 true false 0 true false false false false first second
if {[winfo class $field] ne "TCombobox" || [$field get] ne "first" ||
    [info exists ::multilineState($field)] || [info exists ::multilineView($field)] ||
    [info exists ::pendingText($field)]} {
    error "a combo inherited stale multiline state"
}
browserField .paper.view {*}$fieldBox value -1 false false 0 true true false false false
if {[winfo class $field] ne "Entry" || [$field get] ne "value"} {
    error "an entry inherited a combo"
}

# Win32 delivers both keys as VK_RETURN. The extended flag distinguishes
# the keypad. Num Lock (Mod1) and Scroll Lock (Mod3) must not imply Alt.
if {[tk windowingsystem] eq "win32"} {
    set tkNumLock 0x08
    set tkScrollLock 0x20
    set tkExtended 0x40000
    set tkAlt 0x20000
    set kcAlt 32
    set noModifiers 0
    set noCharacter 0
    set vkNewline 8
    set vkEnter 30
    set locks [expr {$tkNumLock | $tkScrollLock}]
    set extended [expr {$locks | $tkExtended}]

    if {[pointerFlags $locks] != $noModifiers ||
        [pointerFlags [expr {$locks | $tkAlt}]] != $kcAlt} {
        error "Windows lock keys changed the PM Alt modifier"
    }
    focus -force $field
    update
    foreach state [list $locks $extended] vk [list $vkNewline $vkEnter] {
        set ::pending {}
        event generate $field <KeyPress-Return> -state $state
        update
        set event [lsearch -inline -index 0 -exact $::pending entryKey]
        if {$event ne [list entryKey $fieldID $field $vk $noModifiers]} {
            error "unexpected Windows entry activation: $event"
        }
        clientKey Return {} $state
        if {[lindex $::pending end] ne [list key $noCharacter $vk $noModifiers]} {
            error "Windows client activation differs from the entry"
        }
    }
}

# Multiple rows and a distinct cursor must survive a redraw. The shared PM
# control receives a row and KC_CTRL without Tk replacing the other choices.
set listBox [list $fieldID 3 3 166 86]
# The list has a two-pel rim and a fourteen-pel vertical scrollbar.
set rowLayout [list 16 0 false 5 5 148 82 154 4 14 84]
set listArgs [list First {multiple 1 0 2} false true $rowLayout true false false false false First Second Third Fourth]
browserField .paper.view {*}$listBox {*}$listArgs
update
browserField .paper.view {*}$listBox {*}$listArgs
if {[$field curselection] ne {0 2} || [$field index active] != 1} {
    error "redraw lost the multiple-selection rows or cursor"
}

set ::pending {}
set tkControl 4
set kcCtrl 16
set row 1
set noVirtualKey 0
set rowHeight 16
set center [px [expr {$rowHeight/2}]]
set y [expr {[px [expr {$row*$rowHeight}]]+$center}]
paintChoiceRows $::choiceByList($field) true
update idletasks
event generate $field.pmRows <ButtonPress-1> -x $center -y $y -state $tkControl
event generate $field.pmRows <ButtonRelease-1> -x $center -y $y
if {[lsearch -exact $::pending [list listRow $fieldID $row $noVirtualKey $kcCtrl]] < 0 ||
    [$field curselection] ne {0 2}} {
    error "Tk consumed or duplicated a PM row gesture: $::pending"
}
if {[tk windowingsystem] eq "win32"} {
    set activeRow -1
    focus -force $field
    update
    set ::pending {}
    event generate $field <KeyPress-Return> -state $extended
    update
    if {[lsearch -exact $::pending [list listRow $fieldID $activeRow $vkEnter $noModifiers]] < 0} {
        error "Windows list activation lost the keypad flag: $::pending"
    }
}
event generate $field <KeyPress-Return>
focus .
update
if {[lsearch -exact $::pending [list field $fieldID -1]] >= 0} {
    error "list box committed text after Return or focus loss"
}

browserField .paper.view {*}$listBox First 0 false true $rowLayout true false false false false First Second Third Fourth
if {[$field cget -selectmode] eq "multiple" || [$field curselection] ne {0}} {
    error "a reused single-selection list inherited multiple-selection state"
}
set ::formFields {}
set ::fieldRects {}
finishFields

wm withdraw .
`
