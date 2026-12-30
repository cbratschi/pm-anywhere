package desktop

import (
    "bytes"
    "fmt"
    "image/png"
    "os"
    "slices"
    "strings"

    "golang.org/x/image/bmp"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkMenuTracking verifies the Help position, heading changes, delayed
// cascades and keyboard dismissal without disturbing PMView's client focus.
func (w *window) checkMenuTracking() error {
    const check = `
set initial [focus]
set help [lindex [winfo children .bar] end]
if {[$help cget -text] ne "Help" || [winfo x $help]+[winfo width $help] != [winfo width .bar]} {
    error "Help is not at the right edge of the action bar"
}
# The action-bar decoration shares the same SV_CYMENU budget as the guest.
set actionHeight [px 21]
if {[winfo height .bar] != $actionHeight} {error "action bar changed the client height"}
lassign [.bar find withtag rule] shadow light
if {[.bar cget -background] ne "#cecece" || [.bar itemcget $shadow -fill] ne "#828282" ||
    [.bar itemcget $light -fill] ne "#fefefe" ||
    [lindex [.bar coords $shadow] 3] != [lindex [.bar coords $light] 1]} {
    error "missing Warp action bar shadow and highlight"
}
# The glyph mask includes the mnemonic at the original PM advance.
foreach heading [winfo children .bar] {
    set image [$heading cget -image]
    if {$image eq "" || ![image inuse $image] ||
        [image height $image] > [winfo height $heading] ||
        [image width $image] >= [winfo width $heading] ||
        [$heading cget -underline] < 0} {
        error "missing PM mnemonic image for [$heading cget -text]"
    }
}
event generate .bar.b0 <ButtonPress-1> -x 8 -y 8
event generate .bar.b0 <ButtonRelease-1> -x 8 -y 8
update
if {$::pmMenu::heading ne ".bar.b0"} {error "File did not open"}
if {[.bar.b0 cget -background] ne $::blue ||
    [.bar.b0 cget -image] ne "$::pmMenu::glyphs(.bar.b0)-selected"} {
    error "File did not switch to its highlighted glyphs"
}
event generate .bar.b1 <Enter> -x 8 -y 8
update
if {$::pmMenu::heading ne ".bar.b1"} {error "Edit did not open on hover"}

set menu $::pmMenu::source(0)
set rows .pmMenu0.rows
set undo [$menu index "Undo Enabled"]
set check [$rows coords check$undo]
if {![llength $check] || [lindex $check 4] >= $::pmMenu::gutter} {
    error "Undo checkmark outside the menu gutter"
}

set index [$menu index Paste]
set y [expr {[lindex $::pmMenu::bounds(0) $index]+6}]
event generate $rows <Motion> -x 24 -y $y
after 220 {set ::endHover 1}
vwait ::endHover
update
if {$::pmMenu::count != 2 || ![winfo ismapped .pmMenu1]} {error "Paste did not expand"}
if {[focus] ne $initial} {error "a cascade took the client's focus"}
pmMenu::key Down
if {$::pmMenu::selected(1) < 0} {error "no keyboard selection"}
pmMenu::key Escape
if {$::pmMenu::count != 1} {error "Escape did not dismiss the last submenu"}
pmMenu::key Escape
if {$::pmMenu::count || [grab current .] ne ""} {error "menu grab was not released"}
`

    if _, err := evalScript(check); err != nil {
        return err
    }

    if dpi := rasterDPI(w.dpi); dpi > w.dpi && dpi % w.dpi == 0 {
        name := call(".bar.b0", "cget", "-image")
        size := w.menuImages.rasters.backingSize(name)
        scale := dpi / w.dpi

        if size.X != number(call("image", "width", name)) * scale ||
            size.Y != number(call("image", "height", name)) * scale {
            return fmt.Errorf("missing menu backing at %d dpi: %q %v", dpi, name, size)
        }
    }

    return nil
}

// checkPMViewWindow verifies nested dialogs, entry protection, file operations
// and the first image selection at the Tk boundary using private trial fixtures.
func checkPMViewWindow() (err error) {
    const path = "../../apps/" + program.PMViewInstaller

    if _, err := os.Stat(path); os.IsNotExist(err) {
        return nil
    }

    defer func() {
        if x := recover(); x != nil {
            err = fmt.Errorf("PMView widget check failed, %v", x)
        }
    }()

    name, data, err := program.Read(path, "")

    if err != nil {
        return err
    }

    archive, err := program.ReadFile(path)

    if err != nil {
        return err
    }

    help, err := program.PMViewHelp(archive)

    if err != nil {
        return err
    }

    image, err := os.ReadFile("../../apps/SPIRAL.BMP")

    if err != nil {
        return err
    }

    m, err := pm.New(name, data, "C:\\SPIRAL.BMP")

    if err != nil {
        return err
    }

    defer m.Close()

    if _, err := m.Drive.Put("SPIRAL.BMP", image); err != nil {
        return err
    }

    if _, err := m.Drive.Put("PMVIEW.HLP", help); err != nil {
        return err
    }

    if err := m.Run(); err != nil {
        return err
    }

    w := window{
        Options: Options{
            Theme:    "warp4",
            Language: "en",
        },
        guest: m,
        dpi:   144,
    }

    defer w.closeSurfaces()
    defer w.closeOwners(0)
    defer call("wm", "withdraw", ".")

    call("setDensity", num(w.dpi))
    call("buildWindow")
    w.controls()

    if err := w.fitInitialPicture(); err != nil {
        return err
    }

    w.refresh()

    initial := m.Canvas()
    origin := m.Drawing.Y

    call("showWindow")
    call("update")

    if len(m.ToolbarMarks()) == 0 || call("winfo", "ismapped", ".tools.background") != "1" ||
        call(".tools.background", "find", "withtag", "guest") == "" {
        return fmt.Errorf("missing guest-painted toolbar background")
    }

    if initial.Width != number(call("winfo", "width", ".paper.view")) * logicalDPI / w.dpi ||
        initial.Height != number(call("winfo", "height", ".paper.view")) * logicalDPI / w.dpi ||
        m.Drawing.Y != origin {
        return fmt.Errorf(
            "initial image layout changed on map from %d x %d at y=%d",
            initial.Width,
            initial.Height,
            origin,
        )
    }

    //a centered initial window masks a lost position after a dialog
    call("wm", "geometry", ".", "865x615+105+110")
    call("update")

    width := number(call("winfo", "width", ".paper.view")) * 96 / w.dpi
    height := number(call("winfo", "height", ".paper.view")) * 96 / w.dpi

    if err := m.Resize(width, height); err != nil {
        return err
    }

    w.refresh()
    call("update")

    owner := call("wm", "geometry", ".")

    if err := w.checkFirstSelection(); err != nil {
        return err
    }

    if err := w.checkSubmenuLayout(); err != nil {
        return err
    }

    if err := w.checkMenuTracking(); err != nil {
        return err
    }

    if err := w.checkIndependentSession(); err != nil {
        return err
    }

    if err := w.checkFilterPreview(owner); err != nil {
        return err
    }

    if call("wm", "geometry", ".") != owner {
        return fmt.Errorf("filter changed the position of the image window")
    }

    if err := w.checkPMViewHelp(owner); err != nil {
        return err
    }

    if err := w.checkFileOpenEditor(); err != nil {
        return err
    }

    if err := w.checkPMViewCopy(owner, image); err != nil {
        return err
    }

    if err := w.checkPMViewConversion(owner, image); err != nil {
        return err
    }

    if err := m.Command(1007); err != nil {
        return err
    }

    w.refresh()
    call("update")

    outer := call("wm", "geometry", ".")

    if err := w.checkSaveOptions(outer); err != nil {
        return err
    }

    for _, field := range m.Canvas().Fields {
        if !field.Editable {
            continue
        }

        if err := w.clickClient(field.X + 12, field.Y + 8); err != nil {
            return err
        }

        editor := ".paper.view.f" + num(field.Handle)

        if call("focus") != editor {
            return fmt.Errorf("file name editor did not receive focus")
        }

        call(editor, "delete", "0", "end")
        call(editor, "insert", "0", "NEWCOPY.bmp")

        break
    }

    if err := w.clickGuestLabel("Save"); err != nil {
        return err
    }

    if len(w.owners) != 0 || call("wm", "geometry", ".") != owner ||
        !strings.Contains(strings.ToUpper(m.Title()), "NEWCOPY.BMP") {
        return fmt.Errorf("save did not restore the document window, got %q", m.Title())
    }

    if err := w.checkImageDrag(); err != nil {
        return err
    }

    if call("tk", "windowingsystem") == "win32" {
        return w.checkPMViewScreenRestore(owner)
    }

    return nil
}

// checkPMViewScreenRestore exercises PMView's full-screen command, then
// returns through Escape and Restore with both managed and custom frames.
func (w *window) checkPMViewScreenRestore(owner string) error {
    const (
        fullScreenCommand = 1118
        escapeKey         = 15
    )

    for _, theme := range []string{"native", "warp4"} {
        if err := w.selectTheme([]string{"theme", theme}); err != nil {
            return err
        }

        call("maximizeWindow")
        call("update")

        if err := w.guest.Command(fullScreenCommand); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if !w.guest.FullScreen() {
            return fmt.Errorf("PMView did not enter full screen under %s", theme)
        }

        if err := checkMonitorBounds(true); err != nil {
            return err
        }

        if err := w.guest.Key(0, escapeKey, 0); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.guest.FullScreen() || call("frameMaximized") != "1" {
            return fmt.Errorf("Escape lost the maximized %s document", theme)
        }

        if theme == "warp4" {
            if err := checkMonitorBounds(false); err != nil {
                return err
            }
        }

        call("restoreWindow")
        call("update")

        if actual := call("wm", "geometry", "."); actual != owner {
            return fmt.Errorf("full screen in %s changed %s to %s", theme, owner, actual)
        }
    }

    return nil
}

// checkPMViewHelp sends a real Tk F1 event to the preferences dialog and
// verifies that Help dismisses to the same dialog and then the image window.
func (w *window) checkPMViewHelp(owner string) error {
    m := w.guest

    if err := m.Command(1128); err != nil {
        return err
    }

    w.refresh()
    call("update")

    dialog := call("wm", "geometry", ".")
    handle := m.FrameHandle()

    if w.dialogHost() == nil && call("winfo", "exists", ".owner") == "1" {
        //the inactive owner can receive focus when X11 maps the snapshot
        call("focus", ".owner")
        call("update")

        target := call("focus")

        if target == "" || call("winfo", "toplevel", target) != "." {
            return fmt.Errorf("the inactive owner kept keyboard focus on %q", target)
        }
    }

    call("set", "::pending", "")
    call("event", "generate", ".", "<KeyPress-F1>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    view := m.Canvas()

    if m.ModalDepth() != 2 || m.Title() != "PMView Help" ||
        view == nil || len(view.Runs) == 0 || view.Runs[0].Text != "View" {
        return fmt.Errorf("F1 opened %q at depth %d", m.Title(), m.ModalDepth())
    }

    if err := w.clickGuestLabel("Previous"); err != nil {
        return err
    }

    if m.ModalDepth() != 1 || m.FrameHandle() != handle ||
        call("wm", "geometry", ".") != dialog {
        return fmt.Errorf("leaving Help changed the preferences window")
    }

    if err := w.clickGuestLabel("Cancel"); err != nil {
        return err
    }

    if m.Modal() || call("wm", "geometry", ".") != owner {
        return fmt.Errorf("leaving Preferences after Help changed the image window")
    }

    return nil
}

// checkFieldHelp marks the last letter of an uncommitted target and opens
// Help with F1. The original field must recover its draft, focus and selection.
func (w *window) checkFieldHelp(editor string) error {
    m := w.guest

    call(editor, "icursor", "8")
    call(editor, "selection", "range", "8", "9")
    call("set", "::pending", "")
    call("event", "generate", editor, "<KeyPress-F1>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if m.ModalDepth() != 2 || m.Title() != "PMView Help" {
        return fmt.Errorf("field F1 produced %q at %d", m.Title(), m.ModalDepth())
    }

    if err := w.clickGuestLabel("Previous"); err != nil {
        return err
    }

    if call("focus") != editor || call(editor, "get") != "C:\\BACKUP" {
        return fmt.Errorf("F1 changed the active field or its draft")
    }

    if call(editor, "index", "insert") != "8" ||
        call(editor, "selection", "present") != "1" ||
        call(editor, "index", "sel.first") != "8" ||
        call(editor, "index", "sel.last") != "9" {
        return fmt.Errorf("F1 lost the target caret or its selection")
    }

    return nil
}

// checkCopyDestination checks a CBS_SIMPLE entry and its permanent list
// before the user types a directory. The list's scrollbar stays visible
// even when the destination history is empty on this virtual drive.
func (w *window) checkCopyDestination() error {
    var entry, list pm.FieldView

    for _, field := range w.guest.Canvas().Fields {
        if field.Editable {
            entry = field
        }

        if field.List {
            list = field
        }
    }

    const listInset = 2 // One horizontal dialog unit on the virtual PM display.

    if entry.W <= 0 || list.H <= 0 || entry.X + listInset != list.X ||
        entry.X + entry.W != list.X + list.W ||
        entry.Y + entry.H != list.Y || entry.Handle == list.Handle || entry.Choices != nil {
        return fmt.Errorf("copy destination lacks a full-width entry and permanent list")
    }

    if err := w.checkListBounds(list); err != nil {
        return err
    }

    edit := ".paper.view.f" + num(entry.Handle)

    const rim = 2 // Each edge of the PM entry is two logical pels.

    left := pixels(entry.X + rim, w.dpi)
    right := pixels(entry.X + entry.W - rim, w.dpi)
    x := number(call("winfo", "x", edit))
    width := number(call("winfo", "width", edit))

    if call("winfo", "class", edit) != "Entry" || x != left || x + width != right {
        return fmt.Errorf(
            "copy destination %s covers %d..%d, want %d..%d",
            call("winfo", "class", edit), x, x + width, left, right,
        )
    }

    return nil
}

// checkPMViewCopy edits the destination, visits context help and copies the
// image. Only the target directory should accept text.
func (w *window) checkPMViewCopy(owner string, source []byte) error {
    m := w.guest

    if _, err := m.Drive.Put("BACKUP/README.TXT", nil); err != nil {
        return err
    }

    if err := m.Command(1029); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if err := w.checkCopyDestination(); err != nil {
        return err
    }

    var locked, typed bool

    for _, field := range m.Canvas().Fields {
        if field.Text != "C:\\" && !field.Editable {
            continue
        }

        if err := w.clickClient(field.X + 8, field.Y + 8); err != nil {
            return err
        }

        editor := ".paper.view.f" + num(field.Handle)

        if call("focus") != editor {
            return fmt.Errorf("copy field %d did not receive focus", field.Handle)
        }

        call(editor, "delete", "0", "end")
        call(editor, "insert", "0", "C:\\BACKUP")

        if field.Editable {
            typed = call(editor, "get") == "C:\\BACKUP"

            if err := w.checkFieldHelp(editor); err != nil {
                return err
            }
        } else {
            locked = call(editor, "get") == "C:\\"
        }
    }

    if !locked || !typed {
        return fmt.Errorf("copy source protected %t, target accepted text %t", locked, typed)
    }

    if err := w.clickGuestLabel("OK"); err != nil {
        return err
    }

    copied, err := m.Drive.CopyFile("BACKUP/SPIRAL.BMP")

    if err != nil || !bytes.Equal(copied, source) {
        return fmt.Errorf("copy did not preserve the source file, %v", err)
    }

    if m.Modal() || len(w.owners) != 0 || call("wm", "geometry", ".") != owner {
        return fmt.Errorf("copy did not restore the original document window")
    }

    return nil
}

// checkPMViewConversion visits both secondary dialogs and selects PNG in
// the native format list. Commit the name by clicking Convert, then verify
// the exported pixels and the original document's geometry.
func (w *window) checkPMViewConversion(owner string, source []byte) error {
    m := w.guest

    if err := m.Command(1031); err != nil {
        return err
    }

    w.refresh()
    call("update")

    //saving the guest's copy settings can preselect the source directory
    hasTarget := slices.ContainsFunc(m.Canvas().Fields, func(field pm.FieldView) bool {
        return field.Editable
    })

    if !hasTarget {
        if err := w.clickGuestLabel("Use same directory as original"); err != nil {
            return err
        }
    }

    bounds := call("wm", "geometry", ".")

    for _, label := range []string{"New...", "Browse..."} {
        if err := w.clickGuestLabel(label); err != nil {
            return err
        }

        if len(w.owners) != 2 || w.ownerGeometry(2) == "" {
            return fmt.Errorf("missing Convert owner for %s", label)
        }

        if checkWindowRoles != nil {
            if err := checkWindowRoles(w); err != nil {
                return err
            }
        }

        if err := w.clickGuestLabel("Cancel"); err != nil {
            return err
        }

        current := call("wm", "geometry", ".")

        if m.Title() != "File Convert" || current != bounds {
            return fmt.Errorf(
                "%s restored %q at %s, wanted File Convert at %s",
                label,
                m.Title(),
                current,
                bounds,
            )
        }
    }

    if err := w.chooseOutputFormat("PNG - "); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Use same directory as original"); err != nil {
        return err
    }

    for _, field := range m.Canvas().Fields {
        if !strings.EqualFold(field.Text, "SPIRAL.png") {
            continue
        }

        if err := w.clickClient(field.X + 8, field.Y + 8); err != nil {
            return err
        }

        editor := ".paper.view.f" + num(field.Handle)

        call(editor, "delete", "0", "end")
        call(editor, "insert", "0", "COPY.PNG")

        break
    }

    if err := w.clickGuestLabel("Convert"); err != nil {
        return err
    }

    if len(w.owners) != 0 || call("wm", "geometry", ".") != owner ||
        !strings.Contains(m.Title(), "SPIRAL.BMP") || m.ExitCode != -1 {
        return fmt.Errorf("conversion changed the image window, got %q", m.Title())
    }

    data, err := m.Drive.CopyFile("C:\\COPY.PNG")

    if err != nil {
        return err
    }

    return checkConvertedPNG(source, data)
}

// chooseOutputFormat uses the same Tk selection event as a mouse selection.
func (w *window) chooseOutputFormat(prefix string) error {
    for _, field := range w.guest.Canvas().Fields {
        for index, choice := range field.Choices {
            if !strings.HasPrefix(choice, prefix) {
                continue
            }

            widget := ".paper.view.f" + num(field.Handle)

            call("set", "::pending", "")
            call(widget, "current", num(index))
            call("event", "generate", widget, "<<ComboboxSelected>>")
            call("update")

            return w.dispatchClientInput()
        }
    }

    return fmt.Errorf("output format %q is unavailable", prefix)
}

// checkConvertedPNG decodes both images independently and compares all channels.
func checkConvertedPNG(source, exported []byte) error {
    original, err := bmp.Decode(bytes.NewReader(source))

    if err != nil {
        return err
    }

    converted, err := png.Decode(bytes.NewReader(exported))

    if err != nil {
        return err
    }

    bounds := original.Bounds()

    if converted.Bounds() != bounds {
        return fmt.Errorf("conversion changed %v to %v", bounds, converted.Bounds())
    }

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            r, g, b, a := original.At(x, y).RGBA()
            red, green, blue, alpha := converted.At(x, y).RGBA()

            if red != r || green != g || blue != b || alpha != a {
                return fmt.Errorf("conversion changed pixel (%d,%d)", x, y)
            }
        }
    }

    return nil
}

// checkFirstSelection drags on a fresh client, then verifies the Show menu
// and repeats the gesture after Tk has released the menu grab.
func (w *window) checkFirstSelection() error {
    const (
        show = `
set ::pending {}
lassign $::item(1126) branch row
set parent [winfo parent $branch]

pmMenu::open [winfo parent $parent]
pmMenu::highlight 0 [$parent index Show] 0
pmMenu::expand 0
update
`
        closeMenu = `
if {![llength [.pmMenu1.rows find withtag check$row]]} {
    error "the first Show submenu had no Selection Info checkmark"
}

pmMenu::close
# Let Tk finish releasing the menu grab before the next physical press.
update
`
    )

    if err := w.checkSelectionPalette(); err != nil {
        return err
    }

    if _, err := evalScript(show); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if w.guest.FloatingWindow() != nil {
        return fmt.Errorf("opening a submenu created a tool before selection")
    }

    if _, err := evalScript(closeMenu); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    return w.checkSelectionPalette()
}

// checkSelectionPalette checks the actual window order as well as visibility.
// A mapped palette behind the image is invisible when the image fills the screen.
func (w *window) checkSelectionPalette() error {
    const drag = `
event generate .paper.view <ButtonPress-1> -x [px 90] -y [px 86]
event generate .paper.view <B1-Motion> -x [px 210] -y [px 163]
event generate .paper.view <ButtonRelease-1> -x [px 210] -y [px 163]
update
`

    focus := call("focus")

    if _, err := evalScript(drag); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if w.guest.FloatingWindow() == nil || call("winfo", "viewable", ".pmTool") != "1" ||
        call("grab", "current", ".") != "" || w.guest.Modal() {
        return fmt.Errorf("the first selection failed to show a modeless palette")
    }

    if call("tk", "windowingsystem") == "win32" &&
        call("wm", "stackorder", ".pmTool", "isabove", ".") != "1" {
        return fmt.Errorf("Selection Info is behind its document")
    }

    if call("focus") != focus {
        return fmt.Errorf("Selection Info took focus from the image")
    }

    if err := w.clickClient(341, 240); err != nil {
        return err
    }

    if w.guest.DisplayDrawing() != w.guest.Drawing || w.guest.FloatingWindow() != nil {
        return fmt.Errorf("the first selection could not be cleared")
    }

    return nil
}

// checkSubmenuLayout hovers over each dynamic cascade and measures the
// rendered rows after the trial has installed its keyboard shortcuts.
func (w *window) checkSubmenuLayout() error {
    const (
        hover = `
apply {{heading caption} {
    pmMenu::open .bar.b$heading
    update

    set row [$::pmMenu::source(0) index $caption]
    set y [expr {[lindex $::pmMenu::bounds(0) $row]+6}]

    event generate .pmMenu0.rows <Motion> -x 24 -y $y
    after 220 {set ::endHover 1}
    vwait ::endHover
    update

    if {$::pmMenu::count != 2 || ![winfo ismapped .pmMenu1]} {
        error "$caption did not expand on hover"
    }
}} $::headingIndex $::branchCaption
`
        measure = `
apply {{} {
    set rows .pmMenu1.rows
    set entries $::pmMenu::source(1)
    set shortcuts 0

    for {set i 0} {$i <= [$entries index end]} {incr i} {
        if {[$entries type $i] eq "separator"} {continue}

        set right 0

        foreach item [$rows find withtag row$i] {
            if {[$rows type $item] ne "image" ||
                ![string match "pmMenuText*" [$rows itemcget $item -image]]} {continue}

            lassign [$rows bbox $item] left top end bottom

            if {$left < $right || $end > [winfo width $rows]} {
                error "clipped or overlapping text in row $i"
            }

            if {$right > 0} {incr shortcuts}

            set right $end
        }
    }

    if {!$shortcuts} {error "no dynamic keyboard shortcuts"}
}}
`
    )

    type cascade struct {
        heading int // File, Edit and View positions in the English trial.
        caption string
    }

    const (
        copyImage = 1041 // Edit > Copy in the English trial.
        paste     = 1217 // Edit > Paste.
    )

    menus := []cascade{
        {0, "Next/Previous"},
        {1, "Paste"},
        {4, "Page"},
        {4, "Zoom"},
    }

    if call("set", "::itemState(" + num(paste) + ")") != "false false" {
        return fmt.Errorf("Paste is enabled with an empty clipboard")
    }

    if err := w.guest.Command(copyImage); err != nil {
        return err
    }

    w.refresh()
    call("update")

    for _, branch := range menus {
        call("set", "::headingIndex", num(branch.heading))
        call("set", "::branchCaption", branch.caption)

        if _, err := evalScript(hover); err != nil {
            return err
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if _, err := evalScript(measure); err != nil {
            return fmt.Errorf("%s layout, %w", branch.caption, err)
        }

        call("pmMenu::close")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if w.guest.Stopped() {
            return fmt.Errorf("PMView exited when leaving %s", branch.caption)
        }
    }

    return nil
}

// checkImageDrag delivers physical Tk mouse events over the live bitmap.
// A frame rebuild during a move would reset the native picture or focus.
func (w *window) checkImageDrag() error {
    const client = ".paper.view"

    original := call("winfo", "id", client)
    geometry := call("wm", "geometry", ".")
    focus := call("focus")

    call("set", "::imageUnmaps", "0")
    call("bind", client, "<Unmap>", "incr ::imageUnmaps")

    defer call("bind", client, "<Unmap>", "")

    for i, point := range [][2]int{{80, 80}, {120, 130}, {340, 240}, {280, 200}, {280, 200}} {
        action := "<B1-Motion>"

        switch i {
            case 0:
                action = "<ButtonPress-1>"

            case 4:
                action = "<ButtonRelease-1>"
        }

        call("set", "::pending", "")
        call(
            "event",
            "generate",
            client,
            action,
            "-x",
            num(pixels(point[0], w.dpi)),
            "-y",
            num(pixels(point[1], w.dpi)),
        )
        call("update")

        for call("llength", call("set", "::pending")) != "0" {
            event := strings.Fields(call("nextEvent"))

            if event[0] == "beginDrag" || event[0] == "drag" {
                if err := w.dispatch(event); err != nil {
                    return err
                }

                w.refresh()
                call("update")
            }
        }

        if call("winfo", "id", client) != original ||
            call("wm", "geometry", ".") != geometry ||
            call("set", "::imageUnmaps") != "0" ||
            call("focus") != focus || w.guest.Modal() {
            return fmt.Errorf(
                "selection at %v changed window %s to %s, geometry %s to %s, focus %q to %q (unmaps %s, modal %t)",
                point,
                original,
                call("winfo", "id", client),
                geometry,
                call("wm", "geometry", "."),
                focus,
                call("focus"),
                call("set", "::imageUnmaps"),
                w.guest.Modal(),
            )
        }

        if i > 0 && (w.guest.DisplayDrawing() == w.guest.Drawing ||
            call("winfo", "ismapped", ".pmTool") != "1") {
            return fmt.Errorf("selection or its tool disappeared at %v", point)
        }
    }

    if err := w.checkImagePointers(); err != nil {
        return err
    }

    if err := w.checkSelectionMenu(); err != nil {
        return err
    }

    if err := w.checkToolWindow(); err != nil {
        return err
    }

    const toolMenu = `
set ::pending {}
set icon .pmTool.bar.icon
set toolBounds [wm geometry .pmTool]
set ownerBounds [wm geometry .]

if {[$icon cget -image] ne "pm-system-0"} {error "missing tool system icon"}

event generate $icon <Enter>
if {[$icon cget -relief] ne "raised"} {error "tool icon did not respond to hover"}
event generate $icon <ButtonPress-1>
event generate $icon <ButtonRelease-1>
update
if {![winfo ismapped [pmMenu::panel 0]] || $::pmMenu::source(0) ne ".toolSystem"} {
    error "tool icon opened the wrong menu"
}
pmMenu::key Escape
if {[grab current .] ne "" || $::pmMenu::count} {error "tool menu kept capture"}

if {[tk windowingsystem] eq "aqua"} {
    set documentTags [bindtags .paper.view]
    set toolTags [bindtags .pmTool.view]
    set originalFocus [focus]

    foreach action {escape image palette image escape palette} {
        iconPress $icon
        update
        set panel [pmMenu::panel 0]
        if {[winfo toplevel $panel] ne ".pmTool" || ![winfo ismapped $panel]} {
            error "tool menu opened another transient"
        }

        if {$action eq "escape"} {
            event generate [focus] <KeyPress-Escape>
        } else {
            set target [expr {$action eq "image" ? ".paper.view" : ".pmTool.view"}]
            set right [expr {[winfo width $target]-[px 8]}]
            set bottom [expr {[winfo height $target]-[px 8]}]
            event generate $target <ButtonPress-1> -x $right -y $bottom
            event generate $target <ButtonRelease-1> -x $right -y $bottom
        }
        update

        if {[grab current .] ne "" || $::pmMenu::count || [winfo ismapped $panel] ||
            $::pmMenu::pointerTimer ne "" || [bindtags .paper.view] ne $documentTags ||
            [bindtags .pmTool.view] ne $toolTags || [focus] ne $originalFocus ||
            [info exists ::toolPress]} {
            error "tool menu blocked input after $action: grab=[grab current .], count=$::pmMenu::count,\
                mapped=[winfo ismapped $panel], timer=$::pmMenu::pointerTimer,\
                doc=[bindtags .paper.view] was $documentTags, tool=[bindtags .pmTool.view] was $toolTags,\
                focus=[focus] was $originalFocus, press=[info exists ::toolPress]"
        }

        # Verify that a real action-bar mnemonic still opens after each dismissal.
        set first [lindex [winfo children .bar] 0]
        if {![image inuse [$first cget -image]] || ![pmMenu::shortcut f] ||
            $::pmMenu::heading ne $first} {
            error "missing File mnemonic after $action"
        }
        pmMenu::key Escape
        update
    }
}
set ::pending {}

iconPress $icon
pmMenu::key Down
pmMenu::key Return
pmMenu::key Down
update
if {[wm geometry .pmTool] eq $toolBounds} {error "the Move command did not move the tool"}
pmMenu::key Escape
update
if {[wm geometry .pmTool] ne $toolBounds || [wm geometry .] ne $ownerBounds} {
    error "canceling Move changed tool $toolBounds to [wm geometry .pmTool] or owner $ownerBounds to [wm geometry .]"
}

iconPress $icon
pmMenu::key Up
pmMenu::key Return
if {[grab current .] ne "" || $::pmMenu::count || $::pmMenu::pointerTimer ne ""} {
    error "the tool system menu kept tracking after Close"
}
`

    if _, err := evalScript(toolMenu); err != nil {
        return err
    }

    if call("llength", call("set", "::pending")) == "0" {
        return fmt.Errorf("no Close command from the Selection Info menu")
    }

    if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if call("winfo", "ismapped", ".pmTool") != "0" || w.guest.DisplayDrawing() == w.guest.Drawing {
        return fmt.Errorf("Selection Info close changed the image")
    }

    //keep the click inside the fitted bitmap at 150% display scaling
    if err := w.clickClient(341, 240); err != nil {
        return err
    }

    if w.guest.DisplayDrawing() != w.guest.Drawing || call("grab", "current", ".") != "" {
        return fmt.Errorf("a click outside the selection did not release the image")
    }

    return w.checkInterruptedDrag()
}

// checkInterruptedDrag opens the system menu while a drag is live. Menu
// tracking must release the image at its last position. A late button-up
// over the bitmap must leave the rectangle alone.
func (w *window) checkInterruptedDrag() error {
    const start = `
set ::pending {}
event generate .paper.view <ButtonPress-1> -x [px 90] -y [px 86]
event generate .paper.view <B1-Motion> -x [px 210] -y [px 163]
update
`

    if _, err := evalScript(start); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    call("iconPress")
    call("update")

    if checkWindowRoles != nil {
        if err := checkWindowRoles(w); err != nil {
            return err
        }
    }

    call("pmMenu::close")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    selected := w.guest.DisplayDrawing()

    if selected == w.guest.Drawing || call("info", "exists", "::dragOrigin") != "0" {
        return fmt.Errorf("menu did not finish the captured selection")
    }

    call(
        "event",
        "generate",
        ".paper.view",
        "<ButtonRelease-1>",
        "-x",
        num(pixels(341, w.dpi)),
        "-y",
        num(pixels(240, w.dpi)),
    )

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if _, err := w.guest.MovePointer(341, 240); err != nil {
        return err
    }

    if w.guest.DisplayDrawing() != selected || call("grab", "current", ".") != "" {
        return fmt.Errorf("menu dismissal left the selection captured")
    }

    return nil
}

// checkSelectionMenu dismisses the system menu over the image and toggles
// PMView's Selection Info twice using the guest's actual menu command.
func (w *window) checkSelectionMenu() error {
    const (
        dismiss = `
set ::pending {}

event generate .caption.icon <ButtonPress-1> -x 6 -y 6
event generate .caption.icon <ButtonRelease-1> -x 6 -y 6
update

if {![winfo ismapped .pmMenu0]} {error "system menu did not open"}

set x [expr {[winfo rootx .paper.view] + [px 341]}]
set y [expr {[winfo rooty .paper.view] + [px 240]}]

pmMenu::pointer press $x $y
event generate .paper.view <ButtonRelease-1> -x [px 341] -y [px 240]
update

if {[grab current .] ne "" || $::pmMenu::count} {error "system menu kept capture"}

foreach pendingInput $::pending {
    if {[lindex $pendingInput 0] in {click beginDrag drag}} {error "stray image event $pendingInput"}
}
`
        toggle = `
set ::pending {}
lassign $::item(1126) menu index

$menu invoke $index
`
    )

    drawing := w.guest.DisplayDrawing()
    focus := call("focus")

    if checkWindowRoles != nil {
        if err := checkWindowRoles(w); err != nil {
            return err
        }
    }

    if _, err := evalScript(dismiss); err != nil {
        return err
    }

    for _, visible := range []string{"0", "1"} {
        if _, err := evalScript(toggle); err != nil {
            return err
        }

        event := strings.Fields(call("nextEvent", "0"))

        if len(event) != 2 || event[0] != "command" || event[1] != "1126" {
            return fmt.Errorf("Selection Info command missing, got %v", event)
        }

        if err := w.dispatch(event); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.guest.Modal() || w.guest.DisplayDrawing() != drawing ||
            call("winfo", "ismapped", ".pmTool") != visible ||
            call("grab", "current", ".") != "" || call("focus") != focus {
            return fmt.Errorf("Selection Info changed the image, focus or capture on toggle %s", visible)
        }
    }

    return nil
}

// checkBitmapPointer verifies the guest image and hotspot at a client point
// in PM pels. It returns the Tk cursor expected beneath the native cursor
// or canvas overlay, or an error if the selected artwork was lost.
func (w *window) checkBitmapPointer(client string, x, y int) (string, error) {
    const (
        nativeFallback = "arrow"     // AppKit supplies the actual cursor.
        hideSystem     = "none"      // The portable canvas draws the cursor itself.
        photoName      = "pmPointer" // Shared Tk photo and canvas item tag.
    )

    artwork, hotspot := w.guest.PointerImage()

    if artwork == nil || artwork != w.cursor.pixels || hotspot != w.cursor.hotspot {
        return "", fmt.Errorf("the client lost its guest pointer or hotspot")
    }

    if w.cursor.native != nil {
        return nativeFallback, nil
    }

    //synthetic motion does not move the system pointer into the test window
    dx, dy := pixels(x, w.dpi), pixels(y, w.dpi)

    call("event", "generate", client, "<Motion>", "-x", num(dx), "-y", num(dy))

    coords := call(client, "coords", photoName)
    size := artwork.Bounds().Size()

    var left, top float64

    if _, err := fmt.Sscan(coords, &left, &top); err != nil {
        return "", fmt.Errorf("missing canvas pointer at (%d, %d): %w", dx, dy, err)
    }

    if left != float64(dx - hotspot.X) || top != float64(dy - hotspot.Y) ||
        call(client, "itemcget", photoName, "-image") != photoName ||
        call("image", "width", photoName) != num(size.X) ||
        call("image", "height", photoName) != num(size.Y) {
        return "", fmt.Errorf("unexpected pointer image at %s with hotspot %v", coords, hotspot)
    }

    return hideSystem, nil
}

// checkImagePointers sends motion through the native queue at 150% scale.
// Cursor changes must not remap the image, replace it or move keyboard focus.
func (w *window) checkImagePointers() error {
    const (
        client = ".paper.view"
        move   = "fleur"
        bitmap = "bitmap" // Original custom pointer outside the selection.
    )

    session := nativeSession{documentWindow: documentWindow{window: w}}
    drawing := w.guest.DisplayDrawing()
    focus := call("focus")
    horizontal, vertical := "sb_h_double_arrow", "sb_v_double_arrow"

    if call("tk", "windowingsystem") == "win32" {
        horizontal, vertical = "size_we", "size_ns"
    }

    nw, ne := call(".edgenw", "cget", "-cursor"), call(".edgene", "cget", "-cursor")

    for _, point := range []struct {
        x, y   int
        cursor string
    }{
        {80, 80, nw},
        {180, 80, vertical},
        {280, 80, ne},
        {280, 140, horizontal},
        {280, 200, nw},
        {180, 200, vertical},
        {80, 200, ne},
        {80, 140, horizontal},
        {140, 150, move},
        {330, 245, bitmap}, // Tk's fallback under PMView's native bitmap cursor.
        {80, 80, nw},
        {-1, -1, ""},
    } {
        call("set", "::pending", "")

        if point.x < 0 {
            call("event", "generate", client, "<Leave>")
        } else {
            call(
                "event",
                "generate",
                client,
                "<Motion>",
                "-x",
                num(pixels(point.x, w.dpi)),
                "-y",
                num(pixels(point.y, w.dpi)),
            )
        }

        call("after", "35", "set ::pointerReady 1")
        call("vwait", "::pointerReady")

        for call("llength", call("set", "::pending")) != "0" {
            event := strings.Fields(call("nextEvent"))

            if event[0] == "move" {
                if _, _, err := session.step(event, noSession, noSessionSlots); err != nil {
                    return err
                }
            }
        }

        expected := point.cursor

        if expected == bitmap {
            var err error

            expected, err = w.checkBitmapPointer(client, point.x, point.y)

            if err != nil {
                return err
            }
        }

        cursor := call(client, "cget", "-cursor")

        if cursor != expected || w.guest.DisplayDrawing() != drawing ||
            call("set", "::imageUnmaps") != "0" || call("focus") != focus {
            return fmt.Errorf(
                "image hover at %v selected %q, drawing changed %t, unmaps %s, focus %q to %q",
                point,
                cursor,
                w.guest.DisplayDrawing() != drawing,
                call("set", "::imageUnmaps"),
                focus,
                call("focus"),
            )
        }
    }

    return nil
}

// ownerGeometry reads an existing owner's live dimensions and position.
// A missing or hidden owner returns an empty string.
func (w *window) ownerGeometry(level int) string {
    if level <= 0 || level > len(w.owners) {
        return ""
    }

    if host := w.owners[level - 1].host; host != nil {
        var bounds string

        host.withParent(func() {
            if call("winfo", "ismapped", ".") == "1" {
                bounds = call("wm", "geometry", ".")
            }
        })

        return bounds
    }

    name := call("ownerWindow", num(level))

    if call("winfo", "exists", name) != "1" || call("winfo", "ismapped", name) != "1" {
        return ""
    }

    return call("wm", "geometry", name)
}

// ownerPixel samples the real parent when native dialog windows are
// available and the retained client image on portable Tk hosts. The flag
// indicates whether the requested pixel was available.
func (w *window) ownerPixel(x, y int) ([3]byte, bool) {
    var rgb [3]byte

    dx, dy := pixels(x, w.dpi), pixels(y, w.dpi)

    if host := w.dialogHost(); host != nil {
        var sampled bool

        host.withParent(func() {
            left := number(call("winfo", "rootx", ".paper.view")) - number(call("winfo", "rootx", "."))
            top := number(call("winfo", "rooty", ".paper.view")) - number(call("winfo", "rooty", "."))

            const maxFramePixels = 16_000_000 // Existing frame capture budget for Windows.

            if frame := frameImage(maxFramePixels); frame != nil {
                pixel := frame.RGBAAt(left + dx, top + dy)
                rgb = [3]byte{pixel.R, pixel.G, pixel.B}
                sampled = pixel.A != 0
            } else if call("tk", "windowingsystem") == "aqua" {
                //the actual Mac owner draws a Tk photo at the guest's image origin
                origin := call(".paper.view", "coords", "bitmap")

                var ox, oy float64

                if _, err := fmt.Sscan(origin, &ox, &oy); err != nil {
                    return
                }

                value := call("picture", "get", num(dx - int(ox)), num(dy - int(oy)))
                _, err := fmt.Sscan(value, &rgb[0], &rgb[1], &rgb[2])
                sampled = err == nil
            }
        })

        return rgb, sampled
    }

    value := call("modalOwner1", "get", num(dx), num(dy))
    _, err := fmt.Sscan(value, &rgb[0], &rgb[1], &rgb[2])

    return rgb, err == nil
}

// checkSolarizeOwner samples a light corner and a dark center of SPIRAL.BMP.
// The two Solarize modes put every color component in opposite halves of
// its range. A stale, unfiltered image can match either sample in isolation.
func (w *window) checkSolarizeOwner(source *pm.Drawing, bright bool) error {
    for _, point := range [][2]int{{6, 12}, {source.W / 2, source.H / 2}} {
        rgb, sampled := w.ownerPixel(source.X + point[0], source.Y + point[1])

        if !sampled {
            return fmt.Errorf("missing owner pixel at %v", point)
        }

        for _, channel := range rgb {
            if (channel >= 128) != bright {
                return fmt.Errorf(
                    "unexpected Solarize preview at %v, got %v, brighten=%t",
                    point,
                    rgb,
                    bright,
                )
            }
        }
    }

    return nil
}

// checkFilterPreview samples Tk's actual owner image as PMView changes
// the filter. Cancel must put the original pixels back in the active client.
func (w *window) checkFilterPreview(owner string) error {
    m := w.guest
    source := m.Drawing

    if source == nil {
        return fmt.Errorf("missing PMView image")
    }

    x := source.W / 2
    y := source.H / 2
    before := source.Image.At(x, y)

    if err := m.Command(1086); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if bounds := w.ownerGeometry(1); bounds == "" || w.dialogHost() != nil && bounds != owner {
        return fmt.Errorf("filter changed owner bounds from %s to %s", owner, bounds)
    }

    if err := w.checkSolarizeOwner(source, false); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Brighten"); err != nil {
        return err
    }

    if err := w.checkSolarizeOwner(source, true); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Cancel"); err != nil {
        return err
    }

    if m.Modal() || m.Drawing == nil || m.Drawing.Image.At(x, y) != before {
        return fmt.Errorf("cancel did not restore the unfiltered image")
    }

    return nil
}

// checkSaveOptions compares active client dimensions against the guest's
// logical bounds and checks that both ancestors stay visible.
func (w *window) checkSaveOptions(outer string) error {
    if err := w.clickGuestLabel("Options..."); err != nil {
        return err
    }

    nested := w.guest.Canvas()

    if nested == nil || len(w.owners) != 2 ||
        w.ownerGeometry(1) == "" || w.ownerGeometry(2) == "" ||
        number(call("winfo", "width", ".paper.view")) != pixels(nested.Width, w.dpi) ||
        number(call("winfo", "height", ".paper.view")) != pixels(nested.Height, w.dpi) {
        return fmt.Errorf("missing owner or incorrect nested client size")
    }

    if err := w.checkDialogThemes(); err != nil {
        return err
    }

    bounds := w.ownerGeometry(2)

    if call("tk", "windowingsystem") == "win32" && bounds != outer {
        return fmt.Errorf("inactive file dialog moved from %s to %s", outer, bounds)
    }

    if err := w.clickGuestLabel("Cancel"); err != nil {
        return err
    }

    if call("wm", "geometry", ".") != outer || len(w.owners) != 1 ||
        w.ownerGeometry(2) != "" || w.guest.Title() != "File Save" {
        return fmt.Errorf("save options did not restore the file dialog")
    }

    return nil
}

// clickGuestLabel clicks a PM-drawn caption using its current guest coordinates.
func (w *window) clickGuestLabel(label string) error {
    client, _, _ := w.frameContent()

    for _, run := range client.Runs {
        if run.Text == label {
            return w.clickClient(run.Left() + 3, run.Y + 4)
        }
    }

    return fmt.Errorf("missing caption %q", label)
}

// clickClient delivers a physical click, including any edit committed by
// the focus change. Synthetic configure events must not change the test DPI.
func (w *window) clickClient(x, y int) error {
    //an Aqua synthetic press alone does not activate a background test window
    if call("tk", "windowingsystem") == "aqua" && call("focus") == "" {
        call("focus", "-force", ".")
        call("update")
    }

    call("set", "::pending", "")

    for _, event := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
        call(
            "event", "generate", ".paper.view", event,
            "-x", num(pixels(x, w.dpi)),
            "-y", num(pixels(y, w.dpi)),
        )
        call("update")
    }

    return w.dispatchClientInput()
}

// nextClientInput polls the test window in queue order. When a worker has
// yielded, wait for the actual Tk timer or return its timeout error. An
// empty event means that both the input queue and the guest are idle.
func (w *window) nextClientInput() ([]string, error) {
    const noWait = "0" // Poll the Tcl queue before waiting for a worker.

    event := strings.Fields(call("nextEvent", noWait))

    if len(event) != 0 || !w.guest.Busy() {
        return event, nil
    }

    return nextEvent("resume")
}

// dispatchClientInput drains input, menu and worker events, skipping synthetic
// configure notifications. Refreshing after each event preserves focus order.
// Return any input or worker error before inspecting the resulting files.
func (w *window) dispatchClientInput() error {
    for {
        event, err := w.nextClientInput()

        if err != nil {
            return err
        }

        if len(event) == 0 {
            break
        }

        if event[0] == "resume" && !w.guest.Busy() {
            continue
        }

        if event[0] == "choiceBar" {
            if err := w.scrollChoices(event); err != nil {
                return err
            }

            continue
        }

        if event[0] == "editor" {
            w.editorEvent(event)

            continue
        }

        if event[0] != "resume" &&
            event[0] != "focusField" && event[0] != "entryKey" && event[0] != "entryEdit" &&
            event[0] != "field" && event[0] != "listRow" && event[0] != "press" &&
            event[0] != "click" && event[0] != "key" &&
            event[0] != "beginDrag" && event[0] != "drag" &&
            event[0] != "repeatScroll" && event[0] != "submenu" &&
            event[0] != "dialogTab" && event[0] != "toolPress" &&
            event[0] != "toolClick" && event[0] != "trackButton" &&
            event[0] != "doubleClick" && event[0] != "editDone" &&
            event[0] != "command" && event[0] != "popupSubmenu" && event[0] != "dismissPopup" &&
            event[0] != "toolbarPointer" && event[0] != "toolbarKey" {
            continue
        }

        if err := w.dispatch(event); err != nil {
            return err
        }

        w.refresh()
    }

    call("update")

    return nil
}
