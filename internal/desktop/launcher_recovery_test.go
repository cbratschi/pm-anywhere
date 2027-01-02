package desktop

import (
    "fmt"
    "strings"
    "testing"
    "time"
)

// TestFormatFileSize checks the small-file singular and binary thresholds.
func TestFormatFileSize(t *testing.T) {
    for size, want := range map[int64]string{
        0:       "0 bytes",
        1:       "1 byte",
        1023:    "1023 bytes",
        1024:    "1.0 KiB",
        1536:    "1.5 KiB",
        1 << 20: "1.00 MiB",
        1 << 30: "1.00 GiB",
        1 << 40: "1.00 TiB",
    } {
        if got := FormatFileSize(size); got != want {
            t.Errorf("%d bytes: %q, want %q", size, got, want)
        }
    }
}

// checkLauncherManagers drives a private file dialog and a restore picker
// from the running Workplace, preserving selection and checking modality.
func checkLauncherManagers(delay string) error {
    const (
        timeout     = "12000" // Milliseconds for two independent window hierarchies.
        selectFiles = `launcherSelectPage .launcher.tabs.files
            launcherSelect .launcher.tabs.files.gallery.icons 0
            .launcher.tabs.files.buttons.open invoke`
        checkReturn = `set f .launcher.tabs.files
            set c $f.gallery.icons
            if {$::launcherSelection($c) eq "0" && [winfo ismapped $f.buttons.reset] &&
                [image width [lindex [$f.buttons.open cget -image] 0]] > 0} {
                $f.buttons.reset invoke
            } else {
                set ::applicationChoice cancel
            }`
        closeFiles = `set tree .workspace.tabs.files.table.rows
            set ::workspaceChoice cancel
            if {[$tree set 0 size] eq "1 byte" && [.workspace.close cget -text] eq "Close"} {
                .workspace.tabs.files.filter.search insert 0 A.TXT
                workspaceFilterFiles
                $tree selection set 0
                workspaceViewFile
            }`
        restore = `set ::recoveryChoice cancel
            set tree .recovery.list.rows
            $tree selection set 0
            update
            if {[.recovery.actions.restore instate disabled]} {return}
            rename tk_messageBox originalWarning
            proc tk_messageBox {args} {
                if {[dict get $args -default] ne "no"} {return no}
                return yes
            }
            try {
                .recovery.actions.restore invoke
            } finally {
                rename tk_messageBox {}
                rename originalWarning tk_messageBox
            }`
    )

    choices := []ApplicationChoice{{Key: "app", Name: "Example", Persistent: true}}
    parent := activeInterpreter()
    fail := ""

    var steps []string

    open := func(action, key string) error {
        if key != "app" || activeInterpreter() == parent {
            fail = "manager replaced the parent"

            return nil
        }

        steps = append(steps, action)

        switch action {
            case "manage":
                call("after", delay, closeFiles)

                files := []WorkspaceFile{{Name: "C:\\A.TXT", Size: 1}}
                checked := checkFileActions(files, delay)

                if checked != nil {
                    fail = checked.Error()
                }

            case "recover":
                call("after", delay, restore)

                saved := []time.Time{time.Now()}
                answer, date, err := SelectRecovery("Example", "warp4", true, false, saved)

                if err != nil || answer != "restore" || !date.Equal(saved[0]) {
                    fail = fmt.Sprintf("restore returned %q: %v", answer, err)
                }
        }

        return nil
    }

    refresh := func() error {
        if fail != "" || strings.Join(steps, " ") == "manage recover" {
            call("set", "::applicationChoice", "cancel")
        } else if len(steps) != 0 {
            call("after", "idle", checkReturn)
        }

        return nil
    }

    timeoutID := call("after", timeout, "set ::applicationChoice cancel")

    defer call("after", "cancel", timeoutID)

    call("after", delay, selectFiles)

    events := LauncherEvents{Refresh: refresh, Open: open}
    _, _, _, err := SelectLauncher(choices, Options{Theme: "warp4"}, "/temporary", events)

    if err != nil || fail != "" || strings.Join(steps, " ") != "manage recover" || activeInterpreter() != parent {
        return fmt.Errorf("Workplace dialogs %v: %s %v", steps, fail, err)
    }

    return checkSharedRefresh(delay)
}

// checkSharedRefresh closes the actual Shared C: dialog, then replaces the
// installed list with one reordered by a guest installation. The same mapped
// notebook must retain the search and the previously selected program key.
func checkSharedRefresh(delay string) error {
    const (
        timeout = "6000" // Milliseconds for both dialog event loops.
        start   = `set ::savedWindow [winfo id .launcher]
            set ::lostWindow 0
            bind .launcher <Unmap> {if {"%W" eq ".launcher"} {incr ::lostWindow}}
            set apps .launcher.tabs.apps
            $apps.filter.search insert 0 tool
            launcherFilter $apps.gallery.icons
            launcherSelect $apps.gallery.icons 0
            launcherSelectPage .launcher.tabs.files
            .launcher.tabs.files.hint.system invoke`
        verify = `set ::applicationChoice cancel
            set apps .launcher.tabs.apps
            set c $apps.gallery.icons
            if {$::lostWindow || [winfo id .launcher] ne $::savedWindow || ![winfo ismapped .launcher.tabs.files]} {return}
            if {[$apps.filter.search get] ne "tool" || $::launcherSelection($c) ne "1"} {return}
            if {$::launcherProgramKey(1) ne "existing" || [llength $::launcherIDs($c)] != 2} {return}
            $apps.filter.search delete 0 end
            set ::refreshVerified 1`
    )

    initial := ApplicationChoice{Key: "existing", Name: "Tool", Shared: true}
    added := ApplicationChoice{Key: "added", Name: "A tool", Shared: true}
    opened, changed := false, false

    events := LauncherEvents{
        Open: func(action, key string) error {
            if action != "system" || key != "" {
                return fmt.Errorf("unexpected Workplace action %s %s", action, key)
            }

            call("after", delay, ".system.commands.close invoke")

            picked, err := SelectSystemFile("warp4", "", "", nil, SystemOffer{})
            opened = err == nil && picked.Action == "cancel"

            return err
        },
        Reload: func() ([]ApplicationChoice, bool) {
            if !opened || changed {
                return nil, false
            }

            changed = true

            return []ApplicationChoice{added, initial}, true
        },
        Refresh: func() error {
            if changed {
                call("after", "idle", verify)
            }

            return nil
        },
    }

    call("set", "::refreshVerified", "0")
    call("after", delay, start)

    timer := call("after", timeout, "set ::applicationChoice cancel")

    defer call("after", "cancel", timer)

    _, _, _, err := SelectLauncher([]ApplicationChoice{initial}, Options{Theme: "warp4"}, "/temporary", events)

    if err != nil || call("set", "::refreshVerified") != "1" {
        return fmt.Errorf("Shared C: replaced the Workplace or lost its selection: %v", err)
    }

    return nil
}

// checkFileActions closes a text preview, then requests a ZIP with the
// original selection and search intact. The destination is never written.
func checkFileActions(files []WorkspaceFile, delay string) error {
    const target = "/temporary/Selected document.zip"

    owner := activeInterpreter()
    viewed, exported := false, false
    actions := FileActions{
        View: func(name string) error {
            child := activeInterpreter()

            defer selectInterpreter(child)

            call("after", delay, ".filePreview.close invoke")

            err := ViewWorkspaceFile(name, []byte("A"), "warp4")
            viewed = owner != child && err == nil && name == files[0].Name

            selectInterpreter(owner)
            call("after", "idle", call("list", "set", "::workspaceChoice", "exportZIP 0 " + target))

            return nil
        },
        Export: func(names []string, destination string, zip bool) error {
            exported = zip && len(names) == len(files) && names[0] == files[0].Name && destination == target &&
                call(".workspace.tabs.files.filter.search", "get") == "A.TXT" &&
                call(".workspace.tabs.files.table.rows", "selection") == "0"

            call(".workspace.close", "invoke")

            return nil
        },
    }

    answer, err := ManageWorkspace("Example", files, nil, false, false, false, "", "warp4", actions)

    if err != nil || answer != "cancel" || !viewed || !exported {
        return fmt.Errorf("file picker %q, preview %t, ZIP %t: %v", answer, viewed, exported, err)
    }

    return nil
}
