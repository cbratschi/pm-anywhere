package desktop

import (
    "fmt"
    "math"
    "os"
    "path/filepath"
    "slices"

    pm "pmanywhere/runtime"
)

// checkControlsWindow runs the supplied checks on a Pascal control sample in Tk.
// Both optional executables stay outside the source tree and public packages.
func checkControlsWindow(path string, check func(*window) error) (err error) {
    if path == "" {
        return nil
    }

    defer func() {
        if value := recover(); value != nil {
            err = fmt.Errorf("PM Controls window: %v", value)
        }
    }()

    data, err := os.ReadFile(path)

    if err != nil {
        return err
    }

    m, err := pm.New(filepath.Base(path), data, "")

    if err != nil {
        return err
    }

    defer m.Close()

    return checkPMWindow(m, check)
}

// checkPMWindow presents a private fixture at 150 percent through the normal
// Tk adapter and drains initial layout events before exercising its controls.
func checkPMWindow(m *pm.Machine, check func(*window) error) error {
    m.StandardDialogs = true

    if err := m.Run(); err != nil {
        return err
    }

    const (
        enlargedDPI = logicalDPI * 3 / 2 // Requested 150 percent UI scale.
        noOwners    = 0                  // Release every suspended frame at test cleanup.
    )

    w := window{Options: Options{Theme: "warp4", Language: "en"}, guest: m, dpi: enlargedDPI}

    defer w.surface.layer.close()
    defer w.closeOwners(noOwners)
    defer call("wm", "withdraw", ".")

    call("setDensity", num(w.dpi))
    w.controls()
    w.refresh()
    call("showWindow")
    call("focus", "-force", ".")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    return check(&w)
}

// checkListArrow clicks the permanent list's lower arrow at the current DPI.
// A press scrolls a long list by one row without selecting another item.
func (w *window) checkListArrow(wantTop int) error {
    const (
        arrowInset = 4 // Logical pels from the bottom edge, inside the arrow.
        firstRow   = 0 // Tk list boxes use zero-based indexes.
        topPixel   = 0 // Tk nearest takes a y coordinate relative to the widget.
    )

    for _, field := range w.guest.Canvas().Fields {
        if !field.List {
            continue
        }

        list := ".paper.view.f" + num(field.Handle)
        bar := list + "bar"

        if call("winfo", "exists", bar) != "1" || call("winfo", "ismapped", bar) != "1" {
            return fmt.Errorf("missing list bar for %s", list)
        }

        const borders = 2 // One logical pel each for the top and bottom edges.

        var first, last float64

        if _, err := fmt.Sscan(call(list, "yview"), &first, &last); err != nil {
            return err
        }

        if field.RowHeight <= 0 {
            return fmt.Errorf("list %s has no row height", list)
        }

        rows := int(math.Round((last - first) * float64(len(field.Choices))))
        expected := min(len(field.Choices), (field.H - borders) / field.RowHeight)

        if rows != expected {
            return fmt.Errorf("list %s has %d visible rows, want %d", list, rows, expected)
        }

        selection := call(list, "curselection")
        x := number(call("winfo", "width", bar)) / 2
        y := number(call("winfo", "height", bar)) - pixels(arrowInset, w.dpi)

        if call(list, "nearest", num(topPixel)) != num(firstRow) {
            return fmt.Errorf("unexpected initial list position for %s", list)
        }

        for _, event := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
            call("event", "generate", bar, event, "-x", num(x), "-y", num(y))
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        //an unrelated repaint must not scroll the selection back into view
        w.refresh()
        call("update")

        top := call(list, "nearest", num(topPixel))
        after := call(list, "curselection")

        if top != num(wantTop) || after != selection {
            return fmt.Errorf(
                "list %s at row %s with selection %q, want %d and %q",
                list, top, after, wantTop, selection,
            )
        }

        return nil
    }

    return fmt.Errorf("missing WC_LISTBOX")
}

// checkControlRanges exercises a scrolling list and both SHORT conversions.
func (w *window) checkControlRanges() error {
    const nextRow = 1 // One SB_LINEDOWN from the initial top row.

    if err := w.checkListArrow(nextRow); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Check values"); err != nil {
        return err
    }

    return w.requireControlText("Signed: -32768    Unsigned: 65535")
}

// checkControlGallery tests the short list, menus, controls and standard dialogs.
func (w *window) checkControlGallery() error {
    const topRow = 0 // All gallery entries fit, so the bar is disabled.

    if err := w.checkListArrow(topRow); err != nil {
        return err
    }

    var entry pm.FieldView

    for _, field := range w.guest.Canvas().Fields {
        if field.Text == "Edit this text" {
            entry = field

            break
        }
    }

    if entry.Text == "" {
        return fmt.Errorf("missing entry field")
    }

    if w.vectorText {
        const label = `
set found 0
foreach id [.paper.view find withtag outline] {
    if {[.paper.view itemcget $id -text] eq "Text and lists"} {set found 1}
}
if {!$found} {error "a fitting PM group label was split between letters"}
`

        if _, err := evalScript(label); err != nil {
            return err
        }
    }

    if err := w.checkControlMenus(); err != nil {
        return err
    }

    if err := w.checkMenuReturn(entry); err != nil {
        return err
    }

    if err := w.checkControlEdit(entry); err != nil {
        return err
    }

    if err := w.checkControlTabs(entry); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Document"); err != nil {
        return err
    }

    if err := w.requireControlText("Container selection: Document"); err != nil {
        return err
    }

    return w.checkStandardDialogs()
}

// checkControlMenus opens a guest-created menu with its PM mnemonic.
// Clicking the arrow exposes the default command. Clicking the caption
// must run it directly. Check both changes of the guest's live check mark.
func (w *window) checkControlMenus() error {
    const open = `
if {![pmMenu::shortcut m]} {error "no Menu tests heading"}
# Wait for the native popup before measuring its screen position.
update
set menu $::pmMenu::source(0)
if {[$menu entrycget [$menu index "Disabled item"] -state] ne "disabled"} {
    error "the disabled item can be selected"
}
set row [$menu index "Default action"]
set canvas .pmMenu0.rows
if {[$canvas itemcget defaultArrow$row -image] ne "pm-cascade-1"} {
    error "missing conditional arrow"
}
lassign [$canvas coords defaultArrow$row] arrowX arrowY
set x [expr {[winfo rootx $canvas]+int($arrowX-[$canvas canvasx 0])}]
set y [expr {[winfo rooty $canvas]+int($arrowY-[$canvas canvasy 0])}]
if {[pmMenu::hitAt $x $y] ne $canvas} {
    error "default arrow at $x,$y outside [winfo geometry $canvas], mapped=[winfo ismapped $canvas]"
}
`
    const expand = `
pmMenu::pointer release $x $y
update idletasks
if {$::pmMenu::count != 2 || [.pmMenu1.rows type defaultItem0] ne "rectangle"} {
    error "default action row=$row, count=$::pmMenu::count, selected=$::pmMenu::selected(0), grab=[grab current .]"
}
pmMenu::key s
`
    const selectLabel = `
pmMenu::pointer release [expr {[winfo rootx $canvas]+$::pmMenu::gutter}] $y
`

    for _, step := range []struct {
        action string
        want   string
    }{
        {expand, "Menu: second command"},
        {selectLabel, "Menu: first command (default)"},
        {"pmMenu::key c", "Menu check mark: off"},
        {"pmMenu::key c", "Menu check mark: on"},
    } {
        if _, err := evalScript(open + step.action); err != nil {
            return err
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if err := w.requireControlText(step.want); err != nil {
            return err
        }
    }

    return nil
}

// checkMenuReturn clicks through Aqua menu windows while an entry owns
// the keyboard. A Tk-generated click skips the native target change, so
// also verify that the release reasserts the actual editor before dispatch.
func (w *window) checkMenuReturn(field pm.FieldView) error {
    if call("tk", "windowingsystem") != "aqua" {
        return nil
    }

    const prepare = `
proc captureMenuFocus {request op} {
    if {[lindex $request 1] eq "-force"} {set ::menuFocus [lindex $request 2]}
}
proc pressMenuWidget {widget x y} {
    event generate $widget <ButtonPress-1> -x $x -y $y
    event generate $widget <ButtonRelease-1> -x $x -y $y
    update idletasks
}
proc pressMenuRow {depth label} {
    set source $::pmMenu::source($depth)
    set index [$source index $label]
    set rows [pmMenu::panel $depth].rows
    set y [expr {[lindex $::pmMenu::bounds($depth) $index]+$::pmMenu::rowHeight/2}]
    set before [focus]
    set ::menuFocus ""
    trace add execution focus enter captureMenuFocus
    try {
        pressMenuWidget $rows [expr {[winfo width $rows]/2}] $y
    } finally {
        trace remove execution focus enter captureMenuFocus
    }
    if {$before eq "" || $::menuFocus ne $before} {
        error "Aqua kept the pointer in $rows after $label (focus $before, restored $::menuFocus)"
    }
}
proc pressHeading {title} {
    foreach heading [winfo children .bar] {
        if {[$heading cget -text] ne $title} {continue}
        pressMenuWidget $heading [expr {[winfo width $heading]/2}] [expr {[winfo height $heading]/2}]
        if {!$::pmMenu::count} {error "cannot reopen $title"}
        return
    }
    error "missing $title"
}
`
    const toggle = `
pressHeading "Menu tests"
pressMenuRow 0 "Disabled item"
if {!$::pmMenu::count} {error "disabled item closed the menu"}
pressMenuRow 0 "Check mark"
`
    const help = `
pressHeading Help
pressMenuRow 0 "How to test menus"
`
    const message = `
pressHeading "Menu tests"
pressMenuRow 0 Submenu
pressMenuRow 1 "Message..."
`

    if _, err := evalScript(prepare); err != nil {
        return err
    }

    editor := ".paper.view.f" + num(field.Handle)
    tags := call("bindtags", editor)

    for index, step := range []struct {
        action   string
        feedback string
    }{
        {toggle, "Menu check mark: off"},
        {help, ""},
        {message, ""},
        {toggle, "Menu check mark: on"},
    } {
        call("focus", "-force", editor)
        call("update")

        if _, err := evalScript(step.action); err != nil {
            return err
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if step.feedback == "" {
            if !w.guest.Modal() {
                return fmt.Errorf("menu did not open its dialog")
            }

            call("event", "generate", ".", "<KeyPress-Escape>")
            call("update")

            if err := w.dispatchClientInput(); err != nil {
                return err
            }
        } else if err := w.requireControlText(step.feedback); err != nil {
            return err
        }

        if w.guest.Modal() || call("set", "::pmMenu::count") != "0" ||
            call("set", "::pmMenu::target") != "" || call("grab", "current", ".") != "" ||
            call("bindtags", editor) != tags || call("focus") != editor {
            return fmt.Errorf(
                "menu step %d did not restore %s (focus %q, last %q, active %s, modal %t, target %q)",
                index,
                editor,
                call("focus"),
                call("focus", "-lastfor", "."),
                call("set", "::active"),
                w.guest.Modal(),
                call("set", "::pmMenu::target"),
            )
        }

        if err := w.clickGuestLabel("Push button"); err != nil {
            return err
        }

        if err := w.requireControlText("Push button: default action"); err != nil {
            return err
        }
    }

    return nil
}

// requireControlText checks an original guest notification in the status line.
func (w *window) requireControlText(text string) error {
    for _, run := range w.guest.Canvas().Runs {
        if run.Text == text {
            return nil
        }
    }

    return fmt.Errorf("missing PM Controls feedback %q", text)
}

// checkControlEdit clicks the real entry, types through its class bindings,
// repaints a draft and checks the geometry before and after the commit.
func (w *window) checkControlEdit(field pm.FieldView) error {
    const (
        x = "8" // Points inside the editor rather than its outer bevel.
        y = "6"
    )

    path := ".paper.view.f" + num(field.Handle)
    before := call("winfo", "geometry", path)

    //a synthetic press cannot activate a background Aqua window
    if call("tk", "windowingsystem") == "aqua" && call("focus") == "" {
        call("focus", "-force", ".")
        call("update")
    }

    for _, event := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
        call("event", "generate", path, event, "-x", x, "-y", y)
        call("update")
    }

    if call("focus") != path || call("winfo", "geometry", path) != before {
        return fmt.Errorf(
            "entry focus %s or size %s changed from %s",
            call("focus"),
            call("winfo", "geometry", path),
            before,
        )
    }

    call(path, "selection", "range", "0", "end")
    call("event", "generate", path, "<KeyPress-x>")
    w.refresh()
    call("update")

    if text := call(path, "get"); text != "x" {
        return fmt.Errorf("entry draft lost during paint: %q", text)
    }

    call("event", "generate", path, "<KeyPress-Return>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if call("winfo", "geometry", path) != before {
        return fmt.Errorf("entry changed position after commit")
    }

    return w.requireControlText("Entry field: x")
}

// checkControlTabs crosses a painted button and two host editors with the
// real Tab bindings. The disabled button must never become a keyboard target.
func (w *window) checkControlTabs(entry pm.FieldView) error {
    const (
        back = "<Shift-KeyPress-Tab>"
        next = "<KeyPress-Tab>"
    )

    path := ".paper.view.f" + num(entry.Handle)

    call("focus", path)
    call("update")

    for _, step := range []struct {
        key  string
        want string
    }{{
        key:  back,
        want: "Classic, right tabs",
    }, {
        key:  back,
        want: "Push button",
    }, {
        key:  next,
        want: "Classic, right tabs",
    }, {
        key:  next,
        want: "x",
    }, {
        key:  next,
        want: "Mercury",
    }, {
        key:  back,
        want: "x",
    }} {
        call("event", "generate", call("focus"), step.key)
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        view := w.guest.Canvas()
        text, target := "", "."

        for _, run := range view.Runs {
            if run.Window == view.Focus {
                text = run.Text
            }
        }

        for _, field := range view.Fields {
            if field.Handle == view.Focus {
                text = field.Text
                target = ".paper.view.f" + num(field.Handle)
            }
        }

        if text != step.want || call("focus") != target {
            return fmt.Errorf(
                "%s focused %q at %s, want %q at %s",
                step.key,
                text,
                call("focus"),
                step.want,
                target,
            )
        }
    }

    return nil
}

// checkStandardDialogs verifies the owner stays mapped at the same geometry
// while each standard PM child opens and closes with the Escape key.
func (w *window) checkStandardDialogs() error {
    const (
        escape      = 15 // OS/2 VK_ESC.
        noChar      = 0
        noModifiers = 0
        owner       = 1 // First suspended frame.
    )

    geometry := call("wm", "geometry", ".")

    for _, label := range []string{"Open...", "Save as...", "Font...", "Message..."} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }

        if !w.guest.Modal() || w.dialogHost() != nil && w.ownerGeometry(owner) != geometry {
            return fmt.Errorf(
                "%s did not preserve its owner at %s (got %s)",
                label,
                geometry,
                w.ownerGeometry(owner),
            )
        }

        if checkWindowRoles != nil {
            if err := checkWindowRoles(w); err != nil {
                return err
            }
        }

        if label == "Font..." {
            if err := w.checkFontChooser(); err != nil {
                return err
            }
        }

        if err := w.guest.Key(noChar, escape, noModifiers); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.guest.Modal() || call("wm", "geometry", ".") != geometry {
            return fmt.Errorf("%s did not restore its original owner", label)
        }
    }

    return nil
}

// checkFontChooser verifies the PM popup, selection, cut and preview using
// the real Tk bindings. The long size list must have a visible scrollbar.
func (w *window) checkFontChooser() error {
    for _, choice := range []string{"Go Mono", "Bold Italic", "18"} {
        if err := w.chooseControlItem(choice); err != nil {
            return err
        }
    }

    for _, run := range w.guest.Canvas().Runs {
        if run.Text == "AaBbCc 123" {
            metrics := run.Font.Metrics()

            if metrics.Source != "Go Mono Bold Italic" || !metrics.Bold || !metrics.Italic {
                return fmt.Errorf("font preview used %s", metrics.Source)
            }

            return nil
        }
    }

    return fmt.Errorf("missing font sample")
}

// chooseControlItem opens a PM combo at its arrow, selects a row, and
// confirms through the list's Return binding before checking the guest.
func (w *window) chooseControlItem(choice string) error {
    const visibleRows = 10 // PM popup row limit in openChoices.

    for _, field := range w.guest.Canvas().Fields {
        index := slices.Index(field.Choices, choice)

        if index < 0 {
            continue
        }

        if err := w.clickClient(field.X + field.W - field.H / 2, field.Y + field.H / 2); err != nil {
            return err
        }

        const list = ".pmChoices.rows"

        if call("winfo", "exists", list) != "1" || call("winfo", "ismapped", list) != "1" {
            return fmt.Errorf("combo popup did not open for %s", choice)
        }

        if len(field.Choices) > visibleRows && call("winfo", "ismapped", ".pmChoices.bar") != "1" {
            return fmt.Errorf("missing long-list scrollbar for %s", choice)
        }

        call(list, "see", num(index))
        call(list, "selection", "clear", "0", "end")
        call(list, "selection", "set", num(index))
        call("event", "generate", list, "<KeyPress-Return>")
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        for _, selected := range w.guest.Canvas().Fields {
            if selected.Handle == field.Handle && selected.Text == choice {
                return nil
            }
        }

        return fmt.Errorf("selection for %s did not reach the guest", choice)
    }

    return fmt.Errorf("missing combo item %s", choice)
}
