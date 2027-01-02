package desktop

import (
    "fmt"
    "slices"
    "testing"
)

// TestSystemSelection checks that row actions cannot grant host paths or
// enable guest commands while the second dialog is just choosing a handler.
func TestSystemSelection(t *testing.T) {
    const (
        rows     = 2 // Import and program pickers both contain two items.
        files    = true
        handlers = false
    )

    choice, err := systemSelection("import\n/a space/x.exe\n/b/y.wpi", rows, files)

    if err != nil || !slices.Equal(choice.Files, []string{"/a space/x.exe", "/b/y.wpi"}) || choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("register\n1\nFile tools", rows, files)

    if err != nil || choice.Row != 1 || choice.Title != "File tools" || choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("open\n0\ncommands", rows, files)

    if err != nil || !choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("open\n0\nnormal", rows, handlers)

    if err != nil || choice.Commands {
        t.Fatal(choice, err)
    }

    for _, action := range []string{
        "import\n/a.exe", "register\n1\nTest", "open\n0\ncommands",
    } {
        if _, err := systemSelection(action, rows, handlers); err == nil {
            t.Errorf("handler accepted %q", action)
        }
    }

    for _, action := range []string{
        "", "cancel\ncommands", "import\n", "import\nfile\n", "import\nfile\rname",
        "register\n1\n ", "open\n-1\nnormal", "open\n2\nnormal", "open\n0\n",
        "open\n0\ncommands\nnormal", "open\n0\nunexpected",
    } {
        if _, err := systemSelection(action, rows, files); err == nil {
            t.Errorf("file picker accepted %q", action)
        }
    }
}

// checkSharedPicker exercises a newly imported package, a program and an
// empty search. The per-launch command grant must follow a single file.
func checkSharedPicker(delay string) error {
    const (
        program      = "C:\\TOOLS\\SOURCE.EXE"
        archive      = "C:\\PACKAGES\\NEW.WPI"
        packageIndex = 1 // The new archive follows the registered executable.
        check        = `try {
            set tree .system.list.rows
            if {[$tree selection] ne "1" || [$tree set 1 name] ne "NEW.WPI" ||
                [$tree set 1 size] ne "1 byte" || ![.system.name.register instate disabled]} {
                error "the new archive was not selected"
            }
            if {[.system.filter.search cget -font] ne "LauncherBody" ||
                [.system.commands.open cget -style] ne "Launcher.PMButton" ||
                [.system.allow cget -image] eq ""} {
                error "inconsistent Shared C: controls"
            }
            foreach w {.system.allow .system.commands.open .system.name.register .system.filter.import} {
                if {![winfo ismapped $w] || [winfo width $w] < [winfo reqwidth $w]} {
                    error "clipped control $w"
                }
            }
            lassign [$tree bbox 1 size] left top width height
            if {$width eq "" || $left + $width > [winfo width $tree]} {
                error "size column outside Shared C:"
            }
            .system.allow invoke
            if {!$::systemCommands} {error "command grant did not toggle"}
            set search .system.filter.search
            $search insert 0 .exe
            systemFilter
            if {[$tree selection] ne "0" || [.system.name.title get] ne "SOURCE" ||
                [.system.name.register instate disabled] || $::systemCommands} {
                error "filter did not select the program and clear the grant"
            }
            $search insert end missing
            systemFilter
            if {![.system.name.register instate disabled] || ![.system.commands.open instate disabled] ||
                ![.system.allow instate disabled]} {
                error "empty result still offers an action"
            }
            $search delete 0 end
            $search insert 0 .wpi
            systemFilter
            .system.commands.open invoke
        } on error {reason} {
            set ::systemTestError $reason
            set ::systemChoice cancel
        }`
    )

    files := []WorkspaceFile{{Name: program}, {Name: archive, Size: 1}}

    call("set", "::systemTestError", "")

    timer := call("after", delay, check)

    defer call("after", "cancel", timer)

    choice, err := SelectSystemFile("warp4", "", archive, files)

    if err != nil {
        return err
    }

    if reason := call("set", "::systemTestError"); reason != "" {
        return fmt.Errorf("shared picker: %s", reason)
    }

    if choice.Action != "open" || choice.Row != packageIndex || choice.Commands {
        return fmt.Errorf("unexpected shared file selection: %+v", choice)
    }

    return nil
}
