package desktop

import (
    "bytes"
    "fmt"
    "image"
    "image/png"
    "strings"

    pm "pmanywhere/runtime"
)

// checkLauncherUI runs the actual Tk selection procedures on the startup
// thread, without choosing any real files or mounts on the host.
func checkLauncherUI() error {
    const dialogDelay = "200" // Milliseconds for Tk to map the dialog before invoking its controls.

    if err := initialize(); err != nil {
        return err
    }

    var iconImage *pm.Image

    icon := iconImage.ApplicationIcon()

    choices := []ApplicationChoice{
        {Key: "first", Name: "Editor+", Detail: "Text editor", Features: "Edit documents", Favorite: true, SizeBytes: 200, LastStarted: "Today", Usage: "10m", Starts: 2, Persistent: true, Icon: icon},
        {Key: "second", Name: "File Browser", Detail: "Virtual files", SizeBytes: 300, Persistent: true, Icon: icon},
        {Key: "demo", Name: "PMList", Detail: "List diagnostic", Demo: true, Icon: icon},
    }

    fmt.Println("Testing native application selection")
    call(
        "after",
        dialogDelay,
        `set a .launcher.tabs.apps.gallery.icons; ` +
            `set b .launcher.tabs.demos.gallery.icons; ` +
            `set f .launcher.tabs.files.gallery.icons; ` +
            `set icon [$a itemcget icon0 -image]; ` +
            `set g .launcher.tabs.favorites.gallery.icons; ` +
            `set ::launcherTest [list $::launcherIDs($a) $::launcherIDs($b) $::launcherIDs($f) $::launcherIDs($g) ` +
            `[image width $icon] [image height $icon]]; ` +
            `.launcher.tabs.apps.filter.search insert 0 "documents"; ` +
            `launcherFilter $a; ` +
            `set ::launcherSearchTest $::launcherVisible($a); ` +
            `.launcher.tabs.apps.filter.search delete 0 end; ` +
            `.launcher.tabs.apps.filter.sort.value set Size; ` +
            `launcherFilter $a; ` +
            `set ::launcherSortTest $::launcherVisible($a); ` +
            `launcherSelect $a 1; ` +
            `.launcher.tabs.apps.buttons.open invoke`,
    )

    action, key, file, err := SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

    if err != nil || action != "launch" || key != "second" || file != "" {
        return fmt.Errorf("native application selection failed: %q %q %v", key, file, err)
    }

    expectedIcon := call("launcherPoints", num(launcherIconSide))
    expectedLayout := "{0 1} 2 {0 1} 0 " + expectedIcon + " " + expectedIcon

    if result := call("set", "::launcherTest"); result != expectedLayout {
        return fmt.Errorf("incorrect program/demo split, managed profiles or icon: %s", result)
    }

    if result := call("set", "::launcherSearchTest"); result != "0" {
        return fmt.Errorf("feature search failed: %s", result)
    }

    if result := call("set", "::launcherSortTest"); result != "1 0" {
        return fmt.Errorf("size sorting failed: %s", result)
    }

    call(
        "after",
        dialogDelay,
        `launcherSelectPage .launcher.tabs.favorites; ` +
            `.launcher.tabs.favorites.buttons.favorite invoke`,
    )

    action, key, file, err = SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

    if err != nil || action != "favorite" || key != "first" {
        return fmt.Errorf("favorite selection failed: %q %q %v", action, key, err)
    }

    call(
        "after",
        dialogDelay,
        `launcherSelectPage .launcher.tabs.settings; ` +
            `.launcher.tabs.settings.form.view.body.theme.value set eComStation; ` +
            `.launcher.tabs.settings.form.view.body.lang.value set Deutsch; ` +
            `.launcher.tabs.settings.save invoke`,
    )

    action, key, file, err = SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

    if err != nil || action != "settings" || key != "ecs" || file != "de" {
        return fmt.Errorf("settings selection failed: %q %q %q %v", action, key, file, err)
    }

    call(
        "after",
        dialogDelay,
        `launcherSelectPage .launcher.tabs.files; ` +
            `launcherSelect .launcher.tabs.files.gallery.icons 0; ` +
            `.launcher.tabs.files.buttons.open invoke`,
    )

    action, key, file, err = SelectLauncher(choices, Options{Theme: "ecs", Language: "de"}, "/temporary")

    if err != nil || action != "manage" || key != "first" {
        return fmt.Errorf("workspace selection failed: %q %q %v", action, key, err)
    }

    for _, prompt := range []struct {
        button string
        action string
        key    string
    }{{
        button: "buttons.prompt",
        action: "workspace-prompt",
        key:    "second",
    }, {
        button: "hint.prompt",
        action: "system-prompt",
    }} {
        call(
            "after",
            dialogDelay,
            `launcherSelectPage .launcher.tabs.files
            launcherSelect .launcher.tabs.files.gallery.icons 1
            set ::applicationChoice cancel
            .launcher.tabs.files.` + prompt.button + " invoke",
        )

        action, key, file, err = SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

        if err != nil || action != prompt.action || key != prompt.key || file != "" {
            return fmt.Errorf("%s chose %q %q %q: %v", prompt.button, action, key, file, err)
        }
    }

    //the shared drive belongs to Files & Drives, independent of the selected application
    call(
        "after",
        dialogDelay,
        `launcherSelectPage .launcher.tabs.files
        set ::applicationChoice cancel
        foreach page $::launcherPages {
            if {[winfo exists $page.buttons.system] || [winfo exists $page.buttons.file]} {return}
        }
        set shared .launcher.tabs.files.hint.system
        if {[winfo exists $shared] && [.launcher.tabs.files.hint.installed instate disabled]} {
            $shared invoke
        }`,
    )

    action, key, file, err = SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

    if err != nil || action != "system" || key != "" || file != "" {
        return fmt.Errorf("shared drive selection failed: %q %q %q %v", action, key, file, err)
    }

    if err := checkInstalledPrograms(dialogDelay); err != nil {
        return err
    }

    fmt.Println("Testing live launcher updates and search typing")

    if err := checkLauncherManagers(dialogDelay); err != nil {
        return err
    }

    if err := checkFileExports(dialogDelay); err != nil {
        return err
    }

    if err := checkLauncherSessions(dialogDelay); err != nil {
        return err
    }

    if err := checkLauncherRefresh(); err != nil {
        return err
    }

    if err := checkLauncherGeometry(); err != nil {
        return err
    }

    if err := checkLauncherActions(); err != nil {
        return err
    }

    if err := checkArchivePicker(); err != nil {
        return err
    }

    if err := checkWorkspaceLayout(); err != nil {
        return err
    }

    call(
        "after",
        dialogDelay,
        `set ::workspaceTest [list [winfo exists .workspace.tabs.files] ` +
            `[.workspace.tabs.drives.table.rows item E -values] ` +
            `[.workspace.tabs.drives.buttons.access.value get] ` +
            `[.workspace.tabs.drives.buttons.mount cget -style]]; ` +
            `.workspace.close invoke`,
    )

    //the workspace table shows the sizes of the synthetic C: and E: documents
    const (
        exampleBytes = 12
        mountedBytes = 8
    )

    result, err := ManageWorkspace(
        "Test",
        []WorkspaceFile{{
            Name: "C:\\EXAMPLE.TXT",
            Size: exampleBytes,
        }},
        []LauncherMount{{
            Letter:    "E",
            Folder:    "/temporary",
            ReadWrite: true,
            Pending:   true,
        }},
        false,
        false,
        true,
        "",
        "warp4",
    )

    if err != nil || result != "cancel" || !strings.Contains(call("set", "::workspaceTest"), "pending") ||
        !strings.HasPrefix(call("set", "::workspaceTest"), "0 ") ||
        !strings.HasSuffix(call("set", "::workspaceTest"), "Read-only Launcher.PMButton") {
        return fmt.Errorf("workspace display failed: %q %v", result, err)
    }

    call(
        "after",
        dialogDelay,
        `.workspace.tabs.files.table.rows selection set 1; ` +
            `workspaceViewFile`,
    )

    result, err = ManageWorkspace(
        "Test",
        []WorkspaceFile{{
            Name: "C:\\EXAMPLE.TXT",
            Size: exampleBytes,
        }, {
            Name: "E:\\FILE.TXT",
            Size: mountedBytes,
        }},
        []LauncherMount{{Letter: "E", Folder: "/temporary"}},
        false,
        false,
        false,
        "",
        "warp4",
    )

    if err != nil || result != "view 1" {
        return fmt.Errorf("mounted file viewing selection failed: %q %v", result, err)
    }

    call(
        "after",
        dialogDelay,
        `set ::previewTest [.filePreview.body.text get 1.0 end-1c]; ` +
            `.filePreview.close invoke`,
    )

    if err = ViewWorkspaceFile("E:\\FILE.TXT", []byte("original text"), "warp4"); err != nil || call("set", "::previewTest") != "original text" {
        return fmt.Errorf("virtual text viewer failed: %v", err)
    }

    call(
        "after",
        dialogDelay,
        `set ::previewTest [.filePreview.body.text get 1.0 end-1c]; ` +
            `.filePreview.close invoke`,
    )

    if err = ViewWorkspaceFile("C:\\BINARY.DAT", []byte{0, 0xff}, "warp4"); err != nil || !strings.Contains(call("set", "::previewTest"), "00 ff") {
        return fmt.Errorf("virtual binary viewer failed: %v", err)
    }

    //a synthetic image checks the rendered preview without opening any
    //original user document or invoking an external viewer
    var picture bytes.Buffer

    const side = 16

    if err = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, side, side))); err != nil {
        return err
    }

    call(
        "after",
        dialogDelay,
        `set ::previewTest [image width [.filePreview.image cget -image]]; ` +
            `.filePreview.close invoke`,
    )

    if err = ViewWorkspaceFile("C:\\IMAGE.PNG", picture.Bytes(), "warp4"); err != nil || call("set", "::previewTest") != fmt.Sprint(side) {
        return fmt.Errorf("virtual image viewer failed: %v", err)
    }

    call("wm", "deiconify", ".")
    call("update")
    fmt.Println("Testing default RO selection")
    call("after", dialogDelay, ".drives.mount invoke")

    if result := call("drivePicker", "C", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "D" {
        return fmt.Errorf("new mount must default to read-only: %q", result)
    }

    fmt.Println("Testing explicit RW selection")
    call("after", dialogDelay, ".drives.rw invoke; .drives.mount invoke")

    if result := call("drivePicker", "C", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "D rw" {
        return fmt.Errorf("explicit writable mount selection failed: %q", result)
    }

    fmt.Println("Testing explicit sync")
    call("after", dialogDelay, ".drives.sync invoke")

    if result := call("drivePicker", "CD", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "sync" {
        return fmt.Errorf("explicit sync selection failed: %q", result)
    }

    fmt.Println("Native catalog, default RO, explicit RW and sync selectors passed")

    return nil
}

// checkInstalledPrograms verifies the drive labels and opens a registered
// program despite a stale search and a misleading private catalog category.
func checkInstalledPrograms(delay string) error {
    choices := []ApplicationChoice{{
        Key:        "private",
        Name:       "Editor",
        Persistent: true,
        Category:   "Installed",
    }, {
        Key:  "temporary",
        Name: "Shell",
    }, {
        Key:    "shared",
        Name:   "Editor",
        Shared: true,
    }}

    call("after", delay, `apply {{} {
        set ::applicationChoice cancel
        set page .launcher.tabs.apps
        set c $page.gallery.icons
        foreach row $::launcherIDs($c) scope {{Private C:} {Temporary C:} {Shared C:}} {
            if {[lindex [split [$c itemcget category$row -text] "\n"] 0] ne $scope} {return}
        }
        $page.filter.search insert 0 "missing"
        launcherFilter $c
        launcherSelectPage .launcher.tabs.files
        .launcher.tabs.files.hint.installed invoke
        if {[lindex $::launcherPages $::launcherPageIndex] ne $page ||
            [$page.filter.search get] ne "" || [$page.filter.category.value get] ne "Installed" ||
            [llength $::launcherVisible($c)] != 1} {return}
        $page.buttons.open invoke
    }}`)

    action, key, file, err := SelectLauncher(choices, Options{Theme: "warp4", Language: "en"}, "/temporary")

    if err != nil || action != "launch" || key != "shared" || file != "" {
        return fmt.Errorf("installed drive filter returned %q %q %q: %v", action, key, file, err)
    }

    return nil
}

// checkLauncherGeometry exercises the smallest workplace with the same long
// program name at normal, fractional and large PM scales. No file is opened.
func checkLauncherGeometry() error {
    const (
        normal     = "100"
        fractional = "150"
        large      = "200"
        settle     = "150" // Milliseconds to wait for the first mapped notebook.
    )

    previous := call("set", "::pmPercent")

    defer call("set", "::pmPercent", previous)

    choices := []ApplicationChoice{{
        Key:         "catalogue",
        Name:        "An original program with a long name",
        Category:    "Graphics",
        Features:    strings.Repeat("Selection and drawing. ", 20),
        Recommended: true,
    }}

    for _, percent := range []string{normal, fractional, large} {
        call("set", "::pmPercent", percent)

        timer := call("after", settle, `lassign [wm minsize .launcher] w h
            launcherSelectPage .launcher.tabs.discover
            wm geometry .launcher ${w}x${h}`)
        action, _, _, err := SelectLauncher(
            choices,
            Options{Theme: "warp4", Language: "en"},
            "/temporary",
            LauncherEvents{Refresh: checkLauncherBounds},
        )

        call("after", "cancel", timer)

        if err != nil || action != "cancel" {
            return fmt.Errorf("launcher at %s%% returned %q: %v", percent, action, err)
        }

        if err := checkSharedPicker(settle); err != nil {
            return fmt.Errorf("Shared C: at %s%%: %w", percent, err)
        }
    }

    return nil
}

// checkLauncherBounds checks the visible Tk rectangles, then uses real
// bindings to dismiss and reopen the system menu without losing the owner.
func checkLauncherBounds() error {
    const script = `{} {
        set page .launcher.tabs.discover
        set c $page.gallery.icons
        lassign [$c bbox name0] l t r bottom
        lassign [$c bbox category0] l top r b
        if {$bottom >= $top || [winfo height $c] < [launcherPoints 100]} {
            error "Gallery labels overlap or the icon row is hidden"
        }
        if {![winfo ismapped $page.info.scroll]} {error "Unreachable program details"}
        if {-[font configure LauncherBody -size] != [launcherPoints 14]} {
            error "Text and PM controls use different point sizes"
        }
        set book .launcher.tabs
        foreach tab {discover apps favorites demos} {
            set open $book.$tab.filter.file
            if {[$open cget -command] ne "launcherOpenFile" || [$open cget -style] ne "Launcher.PMButton" ||
                [$open instate disabled] || [winfo exists $book.$tab.hint.system]} {
                error "Opening a file must be independent of the selection on $tab"
            }
        }
        set open $page.filter.file
        if {![winfo ismapped $open] || [winfo width $open] < [winfo reqwidth $open] ||
            [winfo x $open] + [winfo width $open] > [winfo width $page.filter] ||
            [winfo width $page.filter.search] < [font measure LauncherBody "Search"]} {
            error "Open program or Search is clipped at the minimum window width"
        }
        launcherSelectPage $book.files
        update idletasks
        foreach item {hint.prompt buttons.prompt buttons.reset buttons.mount buttons.finder buttons.open} {
            set button $book.files.$item
            if {![winfo ismapped $button] || [winfo width $button] < [winfo reqwidth $button] ||
                [$button cget -style] ne "Launcher.PMButton"} {
                error "Files & Drives action $item is [winfo width $button] wide, needs [winfo reqwidth $button] at the minimum width"
            }
        }
        launcherSelectPage $page
        update idletasks
        set target [lsearch -exact $::launcherPages $book.settings]
        set previous $::launcherPageIndex
        event generate $book <ButtonPress-3> -x 2 -y 2
        update idletasks
        if {$::pmMenu::system ne "$book.pages" || $::launcherPageIndex != $previous ||
            [$book.pages entrycget $target -label] ne "Settings"} {
            error "Secondary click did not open the notebook page list"
        }
        pmMenu::highlight 0 $target 0
        pmMenu::invoke 0 0
        update idletasks
        if {$::launcherPageIndex != $target || $::pmMenu::count} {
            error "Notebook page list did not switch to Settings"
        }
        set page .launcher.tabs.settings
        set form $page.form.view.body
        if {![winfo ismapped $page.save] || [winfo height $page.save] < [winfo reqheight $page.save] ||
            [$form.theme.value get] ne "OS/2 Warp 4"} {
            error "Settings action or theme label missing"
        }
        set field $form.theme.value
        focus -force $field
        event generate $field <KeyPress-F4>
        update
        set list .launcher.pmChoices.rows
        if {![winfo ismapped $list] || [$list get active] ne "OS/2 Warp 4"} {
            error "Closed field and popup have different selections"
        }
        event generate $list <KeyPress-Down>
        event generate $list <KeyPress-Return>
        if {[$field get] ne "OS/2 Warp 3" || [focus] ne $field || [winfo exists $list]} {
            error "Return did not commit the new theme or restore focus"
        }
        event generate $form.theme <ButtonPress-1>
        event generate $list <KeyPress-Down>
        event generate $page.save <ButtonPress-1>
        event generate $page.save <ButtonRelease-1>
        if {[$field get] ne "OS/2 Warp 3" || [winfo exists $list] || $::applicationChoice ne ""} {
            error "An outside press selected a different theme or saved the form"
        }
        if {[winfo exists .launcher.caption]} {
            set icon .launcher.caption.system
            set close .launcher.caption.close
            set cell [lindex $::pmFrame(warp4) end]
            if {[image width [lindex [$close cget -image] 0]] != [launcherPoints $cell]} {
                error "Wrong caption icon width"
            }
            # Check mapped positions, not the order in which Tk created the buttons.
            set edge [expr {[winfo x .launcher.caption.title]+[winfo width .launcher.caption.title]}]
            foreach kind {close min max} {
                set button .launcher.caption.$kind
                set normal pmLauncherCaption$kind
                set images [$button cget -image]
                if {![winfo ismapped $button] || [winfo x $button] < $edge ||
                    $images ne [list $normal pressed ${normal}Down]} {
                    error "Wrong caption position or pressed image for $kind at [winfo x $button], expected >= $edge"
                }
                set edge [expr {[winfo x $button]+[winfo width $button]}]
            }
            focus -force $form.theme.value
            set tags [bindtags $form.theme.value]
            foreach step {escape outside} {
                event generate $icon <ButtonPress-1>
                update idletasks
                set rows [pmMenu::panel 0].rows
                if {![winfo ismapped $rows] || [winfo toplevel $rows] ne ".launcher"} {
                    error "System menu is outside its PM owner"
                }
                set first [lindex $::pmMenu::bounds(0) 1]
                event generate $rows <Motion> -x 4 -y [expr {$first+2}]
                if {$::pmMenu::selected(0) != 1} {error "System menu hover was lost"}
                if {$step eq "escape"} {
                    event generate $form.theme.value <KeyPress-Escape>
                } else {
                    event generate $close <ButtonPress-1>
                    event generate $close <ButtonRelease-1>
                }
                if {$::applicationChoice ne "" || $::pmMenu::count || [winfo ismapped $rows] || [bindtags $form.theme.value] ne $tags ||
                    [$icon cget -relief] ne "flat"} {
                    error "System menu retained launcher input after $step"
                }
            }
            # Two ordinary presses within the Tk double-click interval.
            set ms 10000
            set clickGap 60
            foreach click {first second} {
                event generate $icon <ButtonPress-1> -x 3 -y 3 -time $ms
                event generate $icon <ButtonRelease-1> -x 3 -y 3 -time $ms
                incr ms $clickGap
            }
            if {$::applicationChoice ne "cancel" || $::pmMenu::count || [bindtags $form.theme.value] ne $tags} {
                error "Double-click on the tracked system icon did not close its owner"
            }
        }
        set ::applicationChoice cancel
    }`

    _, err := evalWords("apply", script)

    return err
}

// checkLauncherRefresh exercises two actual refresh ticks on the Tk thread.
// The first changes the selected program. The second checks its details and
// types a search that hides it before launching the remaining match.
func checkLauncherRefresh() error {
    //allow several one-second refresh intervals for a slow desktop
    const timeoutMilliseconds = "6000"

    choices := []ApplicationChoice{{
        Key:      "reader",
        Name:     "Reader",
        Category: "Books",
        Tags:     "Text",
    }, {
        Key:      "writer",
        Name:     "Writer",
        Category: "Text tools",
        Status:   "Available",
    }}

    timeout := call("after", timeoutMilliseconds, "set ::applicationChoice cancel")

    defer call("after", "cancel", timeout)

    refreshed := false
    refresh := func() error {
        if refreshed {
            return checkLauncherTyping()
        }

        call("launcherSelectPage", ".launcher.tabs.apps")
        call("launcherSelect", ".launcher.tabs.apps.gallery.icons", "0")

        refreshed = true
        choices[0].Status = "Ready"
        choices[0].Download = "Complete"
        choices[0].Usage = "12m"

        return nil
    }

    action, key, _, err := SelectLauncher(
        choices,
        Options{Theme: "warp4", Language: "en"},
        "/temporary",
        LauncherEvents{Refresh: refresh},
    )

    if err != nil {
        return fmt.Errorf("launcher refresh: %w", err)
    }

    if action != "launch" || key != "writer" {
        return fmt.Errorf("launcher after search returned %q %q", action, key)
    }

    return nil
}

// checkLauncherTyping checks category filtering and live labels, then sends
// keys to the current Tk focus owner so a focus change cannot go unnoticed.
func checkLauncherTyping() error {
    const script = `{} {
        set page .launcher.tabs.apps
        if {[$page.info.view.body.status cget -text] ne "Books  |  Text\nReady" ||
            [$page.info.view.body.download cget -text] ne "Complete" ||
            ![string match "*12m" [$page.info.view.body.usage cget -text]]} {
            error "Live launcher details did not refresh"
        }

        set filter $page.filter.category.value
        if {[$filter cget -values] ne "All Books {Text tools}"} {
            error "Category choices do not match the programs on this page"
        }
        $filter set "Text tools"
        event generate $filter <<ComboboxSelected>>
        if {[$page.info.view.body.title cget -text] ne "Writer" ||
            [$page.info.view.body.status cget -text] ne "Text tools\nAvailable"} {
            error "Missing tags left an empty separator or changed the selected program"
        }
        set gallery $page.gallery.icons
        set selected $::launcherSelection($gallery)
        lassign $::launcherInfo($gallery,$selected) {*}$::launcherFields
        launcherUpdate $selected Active $lastStarted $usage $starts $lastUnix $usageSeconds $download $percent
        if {[$page.info.view.body.status cget -text] ne "Text tools\nActive"} {
            error "Live update added an empty separator"
        }
        $filter set All
        event generate $filter <<ComboboxSelected>>
        set search $page.filter.search
        focus -force $search
        foreach key {w r} {
            event generate [focus] <KeyPress-$key>
            event generate [focus] <KeyRelease-$key>
            if {[focus] ne $search} {error "Search lost focus after $key"}
        }
        if {[$search get] ne "wr"} {error "Search did not receive both keys"}
        $page.buttons.open invoke
    }`

    _, err := evalWords("apply", script)

    return err
}

// checkWorkspaceLayout checks minimum-size file actions, pointer selection
// and the largest supported preview on the Aqua startup thread.
func checkWorkspaceLayout() error {
    const (
        normal  = "100" // Mac UI percentages before work-area limits.
        large   = "200"
        settle  = "200" // Milliseconds for Tk to place the window.
        observe = "300" // Sample after the first arrow action, before auto-repeat.
        width   = 620   // Largest preview in ViewWorkspaceFile, in image pixels.
        height  = 420
        oneKiB  = 1024 // File size at the first binary unit boundary.
    )

    const hold = `apply {{} {
        set bar .workspace.warning.scroll
        if {[winfo exists $bar]} {
            launcherRequest $bar press [expr {[winfo width $bar]/2}] [expr {[winfo height $bar]-1}]
        }
    }}`

    const manager = `apply {{} {
        if {[catch {
            lassign [wm minsize .workspace] width height
            wm geometry .workspace [format {%dx%d} $width $height]
            update idletasks
            if {[winfo exists .workspace.tabs.drives]} {error "Mounts belong in their own dialog"}
            set files .workspace.tabs.files
            foreach button [list .workspace.close $files.filter.import $files.filter.importZIP $files.buttons.view \
                    $files.buttons.export $files.buttons.exportZIP] {
                if {![winfo ismapped $button] || [winfo height $button] < [winfo reqheight $button] ||
                    [winfo width $button] < [winfo reqwidth $button] || [$button cget -style] ne "Launcher.PMButton"} {
                    error "Hidden workspace action $button"
                }
            }
            set notice .workspace.warning.text
            set bar .workspace.warning.scroll
            if {[lindex [$notice yview] 0] <= 0 || ![info exists ::launcherRepeat($bar)]} {
                error "The warning arrow did not scroll or arm its repeat"
            }
            $notice yview moveto 1
            if {[lindex [$notice yview] 1] != 1 || [$notice cget -state] ne "disabled"} {
                error "Mount notices are no longer readable"
            }
            set timer $::launcherRepeat($bar)
            destroy $notice
            if {[info exists ::launcherOwner($bar)] || ![catch {after info $timer}]} {
                error "A deleted scrollbar owner retained a repeat timer"
            }
            set tree .workspace.tabs.files.table.rows
            if {[$tree set 0 name] ne "A.TXT" || [$tree set 0 size] ne "1.0 KiB" ||
                ![$files.buttons.export instate disabled]} {error "Unexpected file details"}
            $tree selection set 0
            $files.filter.search insert 0 B.TXT
            workspaceFilterFiles
            if {[$tree children {}] ne "1" || [llength [$tree selection]] ||
                ![$files.buttons.export instate disabled]} {error "A hidden row can still be exported"}
            $files.filter.search delete 0 end
            workspaceFilterFiles
            update idletasks
            $tree selection set 0
            $tree see 1
            update idletasks
            if {[$tree bbox 1 name] eq ""} {
                error "File list is clipped at [winfo geometry $tree] with rows [$tree children {}]"
            }
            lassign [$tree bbox 1 name] x y w h
            set x [expr {$x+$w/2}]
            workspaceViewFile $x 0
            if {$::workspaceChoice ne ""} {error "Header activated a file"}
            workspaceViewFile $x [expr {$y+$h/2}]
            if {$::workspaceChoice ne "view 1"} {error "Wrong row selected"}
        } message]} {
            set ::workspaceChoice $message
        }
    }}`

    const preview = `apply {{} {
        lassign [monitorArea] left top width height
        set ::previewLayout [expr {
            [winfo ismapped .filePreview.close] &&
            [winfo height .filePreview.close] >= [winfo reqheight .filePreview.close] &&
            [winfo exists .filePreview.image] &&
            [winfo height .filePreview.image] >= [winfo reqheight .filePreview.image] &&
            [winfo rooty .filePreview]+[winfo height .filePreview] <= $top+$height
        }]
        set ::previewChoice 1
    }}`

    if call("tk", "windowingsystem") != "aqua" {
        return nil
    }

    previous := call("set", "::pmPercent")

    defer call("set", "::pmPercent", previous)

    var picture bytes.Buffer

    if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
        return err
    }

    files := []WorkspaceFile{{Name: "C:\\A.TXT", Size: oneKiB}, {Name: "C:\\B.TXT"}}

    //one warning for every mount letter in the drive picker
    warnings := strings.Repeat("Missing source directory\n", 'Z' - 'D' + 1)

    for _, percent := range []string{normal, large} {
        call("set", "::pmPercent", percent)
        call("after", settle, hold)
        call("after", observe, manager)

        action, err := ManageWorkspace("Test", files, nil, false, false, false, warnings, "warp4")

        if err != nil || action != "view 1" {
            return fmt.Errorf("workspace at %s%%: %q %v", percent, action, err)
        }

        call("after", settle, preview)

        if err := ViewWorkspaceFile("C:\\IMAGE.PNG", picture.Bytes(), "warp4"); err != nil {
            return err
        }

        if call("set", "::previewLayout") != "1" {
            return fmt.Errorf("preview clipped at %s%%", percent)
        }
    }

    return nil
}

// checkLauncherActions exercises a disabled catalog item and the live launch
// and folder actions without actually starting any program or file manager.
func checkLauncherActions() error {
    const (
        rows     = 36     // Enough icons to exceed the visible area on a large desktop.
        timeout  = "6000" // Allow several one-second refresh ticks on a slow desktop.
        activate = `{} {
            set disabled .launcher.tabs.discover.gallery.icons
            set id [lindex $::launcherVisible($disabled) end]
            launcherOpen $disabled $id
            if {$::applicationChoice ne "" || $::launcherSelection($disabled) ne "" ||
                [$disabled itemcget cell$id -state] ne "disabled"} {
                error "A disabled classic was selectable"
            }
            set page .launcher.tabs.apps
            launcherSelectPage $page
            $page.filter.search delete 0 end
            $page.filter.category.value set All
            $page.filter.sort.value set Name
            set grid $page.gallery.icons
            launcherFilter $grid
            update idletasks
            $grid yview moveto 1
            set ::savedView [$grid yview]
            set ::savedWindow [winfo id .launcher]
            set id [lindex $::launcherVisible($grid) end]
            if {[lindex $::savedView 0] <= 0} {error "Expected a scrolled program list"}
            uplevel #0 [$grid bind entry$id <Double-Button-1>]
        }`
        reveal = `{} {
            set grid .launcher.tabs.apps.gallery.icons
            if {[$grid yview] ne $::savedView || [winfo id .launcher] ne $::savedWindow} {
                error "Launching reset the program list"
            }
            launcherSelectPage .launcher.tabs.files
            update idletasks
            .launcher.tabs.files.buttons.finder invoke
        }`
    )

    choices := make([]ApplicationChoice, rows)

    for i := range choices {
        name := fmt.Sprintf("Program %02d", i)
        choices[i] = ApplicationChoice{Key: name, Name: name, Persistent: true}
    }

    choices = append(choices, ApplicationChoice{Key: "classic", Name: "Classic", Showcase: true})
    timeoutID := call("after", timeout, "set ::applicationChoice cancel")

    defer call("after", "cancel", timeoutID)

    var launched, revealed bool

    refresh := func() error {
        if revealed {
            call("set", "::applicationChoice", "cancel")

            return nil
        }

        script := activate

        if launched {
            script = reveal
        }

        _, err := evalWords("apply", script)

        return err
    }
    open := func(action, key string) error {
        switch action {
            case "launch":
                launched = key == choices[rows - 1].Key

                choices[rows - 1].Starts++

            case "show-workspace":
                revealed = launched && key == choices[0].Key &&
                    call("winfo", "id", ".launcher") == call("set", "::savedWindow")
        }

        return nil
    }

    result, _, _, err := SelectLauncher(
        choices,
        Options{Theme: "warp4", Language: "en"},
        "/temporary",
        LauncherEvents{Refresh: refresh, Open: open},
    )

    if err != nil || !revealed || result != "cancel" {
        return fmt.Errorf("launcher actions returned %q after launch %v and reveal %v: %v", result, launched, revealed, err)
    }

    return nil
}
