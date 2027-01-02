package desktop

import "fmt"

// checkLauncherSessions verifies the actual notebook, selection and warning.
// Synthetic private and live sessions distinguish a single program from
// the emergency stop for all windows on a shared desktop.
func checkLauncherSessions(delay string) error {
    const (
        timeout    = "6000" // Milliseconds to map the Workplace and process a stop request.
        reader     = "reader-launch"
        writer     = "writer-launch"
        programKey = "sample"
        run        = `set ::applicationChoice cancel
            set page .launcher.tabs.running
            set tree $page.table.rows
            set icons .launcher.tabs.apps.gallery.icons
            set member [lindex $::launcherIDs($icons) end]
            if {$::launcherStorage($member) ne "Live C:"} {return}
            if {![string match "*Live C:*" $::launcherDriveSummary]} {return}
            if {[.launcher.tabs.help.body search "Live C:" 1.0 end] eq ""} {return}
            if {[$tree children {}] ne "reader-launch writer-launch member-launch desktop-launch"} {return}
            if {[$page.summary cget -text] ne "3 running programs"} {return}
            if {[$tree set desktop-launch memory] ne "42.00 MiB" || [$tree set member-launch memory] ne "Shared"} {return}
            update idletasks
            lassign [$tree bbox desktop-launch memory] left top width height
            if {$width eq "" || $left + $width > [winfo width $tree]} {return}
            if {[$tree set reader-launch drive] ne "Private C:" || [$tree set writer-launch drive] ne "Temporary C:"} {return}
            foreach widget {buttons.open buttons.prompt hint.prompt} {
                if {![.launcher.tabs.files.$widget instate disabled]} {return}
            }
            if {[$page.buttons.end cget -style] ne "Launcher.PMButton"} {return}
            rename tk_messageBox originalLaunchWarning
            proc tk_messageBox {args} {
                if {[dict get $args -default] ne "no"} {return no}
                set ::lastWarning [dict get $args -message]
                return $::warningAnswer
            }
            try {
                set ::warningAnswer no
                foreach {id warning hint} {
                    desktop-launch "*every program*" "*whole live desktop*"
                    member-launch "*Member*" "*task list*"
                    writer-launch "*Writer*" "*Temporary*"
                } {
                    set ::lastWarning ""
                    $tree selection set $id
                    launcherRunningSelection
                    if {![string match $hint [$page.detail cget -text]]} {return}
                    $page.buttons.end invoke
                    if {![string match $warning $::lastWarning]} {return}
                }
                if {$::applicationChoice ne "cancel"} {set ::applicationChoice cancel; return}
                set ::warningAnswer yes
                if {[tk windowingsystem] eq "aqua"} {
                    set actions .launcher.menubar.apple
                    if {![winfo exists $actions] || [.launcher cget -menu] ne ".launcher.menubar"} {return}
                    if {[winfo exists .launcher.system] &&
                        (![catch {.launcher.system index "Running programs"}] ||
                         ![catch {.launcher.system index "End session…"}])} {return}
                    launcherSelectPage .launcher.tabs.files
                    launcherSessionCommand
                    if {[$actions entrycget "End session…" -state] ne "disabled"} {return}
                    launcherSelectPage $page
                    launcherSessionCommand
                    $actions invoke "End session…"
                } else {
                    $page.buttons.end invoke
                }
            } finally {
                rename tk_messageBox {}
                rename originalLaunchWarning tk_messageBox
            }`
    )

    choices := []ApplicationChoice{{
        Key:        programKey,
        Name:       "Reader",
        Persistent: true,
    }, {
        Key:    "installed-member",
        Name:   "Member",
        Shared: true,
        Live:   true,
    }}
    rows := []SessionRow{{
        ID:    reader,
        Name:  "Reader",
        Key:   programKey,
        Drive: "Private C:",
    }, {
        ID:    writer,
        Name:  "Writer",
        Drive: "Temporary C:",
    }, {
        ID:     "member-launch",
        Name:   "Member",
        Drive:  "Live C:",
        Memory: "Shared",
    }, {
        ID:     "desktop-launch",
        Name:   "Live desktop (all programs)",
        Drive:  "Desktop host",
        Memory: "42.00 MiB",
    }}

    timeoutID := call("after", timeout, "set ::applicationChoice cancel")

    defer call("after", "cancel", timeoutID)

    ended := ""
    actions := LauncherEvents{
        Running: func(string) ([]SessionRow, error) {
            return rows, nil
        },
        Open: func(action, key string) error {
            if action == "end-session" {
                ended = key
            }

            call("set", "::applicationChoice", "cancel")

            return nil
        },
    }

    //let the notebook finish its first paint before checking cell geometry
    call("after", delay, "launcherSelectPage .launcher.tabs.running; after " + delay + " {" + run + "}")

    _, _, _, err := SelectLauncher(choices, Options{Theme: "warp4"}, "/temporary", actions)

    if err != nil || ended != writer {
        return fmt.Errorf("running session selection ended %q: %v", ended, err)
    }

    return nil
}
