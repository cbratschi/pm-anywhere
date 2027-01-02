package desktop

import (
    "fmt"
    "slices"
    "testing"
)

// TestFileSelection rejects invalid row requests before opening a document
// or creating a host file. Spaces in a previously chosen path must survive.
func TestFileSelection(t *testing.T) {
    const (
        target = "/temporary/Two files.zip"
        file   = "C:\\TWO.TXT"
    )

    rows := []WorkspaceFile{{Name: "C:\\ONE.TXT"}, {Name: file}}
    called := false
    actions := FileActions{
        Export: func(names []string, destination string, zip bool) error {
            called = true

            if !slices.Equal(names, []string{file}) || zip || destination != target {
                t.Fatalf("unexpected export: %v, %q, %t", names, destination, zip)
            }

            return nil
        },
    }

    for _, indices := range []string{"-1", "", "0,0", "0,2", "1,", "0,bad"} {
        if err := actions.perform(".workspace", rows, "export", indices + " " + target); err == nil || called {
            t.Fatal("accepted invalid file rows", indices)
        }
    }

    if err := actions.perform(".workspace", rows, "export", "1 " + target); err != nil || !called {
        t.Fatal("single file was not exported", err)
    }
}

// checkFileExports drives both real file lists, including filtering,
// selection and popup actions. Only the host save dialog is simulated.
func checkFileExports(delay string) error {
    const (
        timeout     = "6000" // Milliseconds for the file popup, save dialog and callback.
        destination = "/temporary/Selected files.zip"
        script      = `try {
            if {[winfo exists .system.list.rows]} {
                set tree .system.list.rows
                set buttons .system.commands
                set search .system.filter.search
                set primary $buttons.open
            } else {
                set tree .workspace.tabs.files.table.rows
                set buttons .workspace.tabs.files.buttons
                set search .workspace.tabs.files.filter.search
                set primary $buttons.view
            }
            set owner [winfo toplevel $tree]
            $tree selection set 1
            $search insert 0 .txt
            if {$owner eq ".system"} {systemFilter} else {workspaceFilterFiles}
            update idletasks
            lassign [$tree bbox 0 name] x y width height
            incr x [expr {$width/2}]
            incr y [expr {$height/2}]
            event generate $tree <Button-3> -x $x -y $y
            if {$::pmMenu::system ne "$tree.menu"} {error "Missing PM file popup"}
            pmMenu::close
            $tree.menu invoke "Select all"
            update
            if {[$tree selection] ne "0 2" || ![$primary instate disabled] ||
                ![$buttons.exportZIP instate disabled] || [$buttons.export instate disabled]} {
                error "Filtered selection or button state incorrect: [$tree selection]"
            }
            if {[$tree cget -selectmode] ne "extended" || [bind $tree <Control-a>] eq ""} {
                error "No extended selection or Select all shortcut"
            }
            rename tk_getSaveFile originalSaveFile
            proc tk_getSaveFile {args} {
                set ::suggestedName [dict get $args -initialfile]
                return $::selectedTarget
            }
            try {
                $buttons.export invoke
            } finally {
                rename tk_getSaveFile {}
                rename originalSaveFile tk_getSaveFile
            }
        } on error {reason} {
            set ::fileExportFailure $reason
            set ::systemChoice cancel
            set ::workspaceChoice cancel
        }`
    )

    files := []WorkspaceFile{
        {Name: "C:\\A.TXT"},
        {Name: "C:\\ARCHIVE.ZIP"},
        {Name: "C:\\DOCS\\B.TXT"},
    }
    expected := []string{files[0].Name, files[2].Name}

    for _, window := range []string{".system", ".workspace"} {
        cancel := "set ::" + window[1:] + "Choice cancel"
        exported := false
        actions := FileActions{
            Export: func(names []string, target string, zip bool) error {
                exported = slices.Equal(names, expected) && zip && target == destination &&
                    call("set", "::suggestedName") == "PMAnywhere.zip"

                call("after", "idle", cancel)

                return nil
            },
        }

        call("set", "::fileExportFailure", "")
        call("set", "::selectedTarget", destination)
        call("set", "::suggestedName", "")

        pending := call("after", delay, script)
        timer := call("after", timeout, cancel)

        var err error

        if window == ".system" {
            _, err = SelectSystemFile("warp4", "", "", files, SystemOffer{}, actions)
        } else {
            _, err = ManageWorkspace("Documents", files, nil, false, false, false, "", "warp4", actions)
        }

        call("after", "cancel", pending)
        call("after", "cancel", timer)

        if reason := call("set", "::fileExportFailure"); err != nil || reason != "" || !exported {
            return fmt.Errorf("%s multi-file export failed: %s, %v", window, reason, err)
        }
    }

    return nil
}
