package desktop

import (
    "fmt"
    "os"
    "os/exec"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// startupDialogMode runs the first modal window in a fresh Aqua process.
const startupDialogMode = "startup-dialog"

// checkLauncherChild reproduces the workplace launch with no terminal.
// Tk decides whether to create its console just once per process.
func checkLauncherChild(t *testing.T) {
    t.Helper()

    exe, err := os.Executable()

    if err != nil {
        t.Fatal(err)
    }

    child := exec.Command(exe)
    child.Env = append(os.Environ(), "PMANYWHERE_UI_TEST=" + startupDialogMode)

    if output, err := child.CombinedOutput(); err != nil {
        t.Fatalf("workplace launch failed: %v\n%s", err, output)
    }
}

// checkStartupDialog opens the bundled mixer with its first-run Settings
// dialog. Report unexpected consoles and asynchronous moves after mapping.
func checkStartupDialog() error {
    name, data, err := program.Read("../../apps/mixom200.zip", "MIXOMAT.EXE")

    if err != nil {
        return err
    }

    m, err := pm.New(name, data, "")

    if err != nil {
        return err
    }

    defer m.Close()

    if err := m.Run(); err != nil {
        return err
    }

    if err := initializeFrameTest(); err != nil {
        return err
    }

    session := &nativeSession{}
    opts := Options{Theme: "warp4", Language: "en"}

    if err := session.openDocument(m, opts, false, ""); err != nil {
        return err
    }

    defer session.close()

    host := session.window.dialogHost()

    if host == nil || !m.Modal() {
        return fmt.Errorf("no startup dialog over the mixer")
    }

    //let AppKit deliver queued window moves before measuring either frame
    const settle = "250" // Milliseconds for native window notifications in the test only.

    call("after", settle, "set ::startupMapped true")
    call("vwait", "::startupMapped")

    var owner, console string

    host.withParent(func() {
        owner = call("mappedFrameBounds")

        if call("info", "commands", "console") != "" {
            console = call("console", "eval", "wm state .")
        }
    })

    //the dialog must be centered on the visible owner, within the work area
    const position = `{owner} {
        scan $owner "%dx%d%d%d" ow oh ox oy
        lassign [monitorArea] left top width height
        set w [winfo width .]
        set h [winfo height .]
        set x [expr {max($left,min($ox+($ow-$w)/2,$left+$width-$w))}]
        set y [expr {max($top,min($oy+($oh-$h)/2,$top+$height-$h))}]
        format "%dx%d%+d%+d" $w $h $x $y
    }`

    expected, err := evalWords("apply", position, owner)

    if err != nil {
        return err
    }

    if got := call("mappedFrameBounds"); got != expected || console != "" && console != "withdrawn" {
        return fmt.Errorf(
            "owner %s, dialog %s, want %s with no visible console, console state %q",
            owner,
            got,
            expected,
            console,
        )
    }

    return nil
}
