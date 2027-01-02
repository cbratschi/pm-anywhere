package desktop

import (
    "context"
    "fmt"
    "slices"
    "testing"
    "time"
)

// TestSystemSelection checks that row actions cannot grant host paths or
// alter the command policy while the second dialog is choosing a handler.
func TestSystemSelection(t *testing.T) {
    const (
        rows     = 2 // Import and program pickers both contain two items.
        files    = true
        handlers = false
    )

    choice, err := systemSelection("import\n/a space/x.exe\n/b/y.wpi", rows, files)

    if err != nil || !slices.Equal(choice.Files, []string{"/a space/x.exe", "/b/y.wpi"}) {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("register\n1\nFile tools", rows, files)

    if err != nil || choice.Row != 1 || choice.Title != "File tools" {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("open\n0", rows, handlers)

    if err != nil || choice.Row != 0 || choice.Action != "open" {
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
        "", "download", "cancel\ncommands", "import\n", "import\nfile\n", "import\nfile\rname",
        "register\n1\n ", "open\n-1\nnormal", "open\n2\nnormal", "open\n0\n",
        "open\n0\ncommands", "open\n0\ncommands\nnormal", "open\n0\nunexpected",
    } {
        if _, err := systemSelection(action, rows, files); err == nil {
            t.Errorf("file picker accepted %q", action)
        }
    }
}

// checkSharedPicker exercises a package, a program, catalog placement and
// an empty search without fetching anything or changing execution policy.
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
                [.system.catalog.get cget -style] ne "Launcher.PMButton" || [winfo exists .system.allow]} {
                error "inconsistent Shared C: controls"
            }
            foreach w {.system.scope .system.catalog.get .system.catalog.hint .system.commands.open \
                    .system.commands.export .system.commands.exportZIP .system.name.register .system.filter.import} {
                if {![winfo ismapped $w] || [winfo width $w] < [winfo reqwidth $w]} {
                    error "clipped control $w"
                }
            }
            lassign [$tree bbox 1 size] left top width height
            if {$width eq "" || $left + $width > [winfo width $tree]} {
                error "size column outside Shared C:"
            }
            set search .system.filter.search
            $search insert 0 .exe
            systemFilter
            if {[$tree selection] ne "0" || [.system.name.title get] ne "SOURCE" ||
                [.system.name.register instate disabled]} {
                error "filter did not select the program"
            }
            $search insert end missing
            systemFilter
            if {![.system.name.register instate disabled] || ![.system.commands.open instate disabled]} {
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

    offer := SystemOffer{
        Button: "Set up WarpIN…",
        Hint:   "4OS/2 requires WarpIN 1.0.26",
        Load: func(context.Context) ([]byte, error) {
            return nil, fmt.Errorf("a normal selection requested a download")
        },
    }

    choice, err := SelectSystemFile("warp4", "", archive, files, offer)

    if err != nil {
        return err
    }

    if reason := call("set", "::systemTestError"); reason != "" {
        return fmt.Errorf("shared picker: %s", reason)
    }

    if choice.Action != "open" || choice.Row != packageIndex {
        return fmt.Errorf("unexpected shared file selection: %+v", choice)
    }

    return checkDownloadCancel(delay)
}

// checkDownloadCancel closes the dialog with a download in flight. The
// background provider must see cancellation and publish no guest file.
func checkDownloadCancel(delay string) error {
    const (
        timeout = 2 * time.Second // Bound the test if Tk loses the Close event.
        request = `after idle {.system.commands.close invoke}
            .system.catalog.get invoke`
    )

    stopped := make(chan struct{})
    offer := SystemOffer{
        Button: "Install…",
        Hint:   "Local test",
        Load: func(ctx context.Context) ([]byte, error) {
            defer close(stopped)

            select {
            case <-ctx.Done():
                return nil, ctx.Err()

            case <-time.After(timeout):
                return nil, fmt.Errorf("the download blocked Close")
            }
        },
    }

    timer := call("after", delay, request)

    defer call("after", "cancel", timer)

    choice, err := SelectSystemFile("warp4", "", "", nil, offer)

    if err != nil || choice.Action != "cancel" || choice.Archive != nil {
        return fmt.Errorf("cancel download: %+v, %v", choice, err)
    }

    select {
    case <-stopped:
        return nil

    case <-time.After(timeout):
        return fmt.Errorf("catalog worker was not canceled")
    }
}
