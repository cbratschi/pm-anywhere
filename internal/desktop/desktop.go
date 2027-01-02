// Package desktop adapts Presentation Manager events to a native Tk window.
// Run it on the initial OS thread. No interpreter is started for console apps.
package desktop

import (
    _ "embed"
    "encoding/base64"
    "fmt"
    "image"
    "image/draw"
    "slices"
    "strconv"
    "strings"
    "sync"

    "pmanywhere/internal/chrome"
    "pmanywhere/internal/diagnostic"
    "pmanywhere/internal/pmfont"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

//go:embed desktop.tcl
var script string

//go:embed browser.tcl
var browserScript string

// workplaceScript defines the standalone program and drive manager.
//
//go:embed workplace.tcl
var workplaceScript string

// editorScript keeps native text input and the shared PM glyph surface together.
//
//go:embed editor.tcl
var editorScript string

// menuScript tracks and paints guest menus in the selected PM theme.
//
//go:embed menus.tcl
var menuScript string

//go:embed warp.tcl
var warp string

//go:embed themes.tcl
var themeScript string

// dialogHost retains the real parent while a dialog uses its own window.
// Hosts without that capability keep a bounded preview of the parent.
type dialogHost interface {
    present()
    preview(*pm.Drawing)
    restore(*window)
    withParent(func())
}

// ownerFrame identifies one inactive parent and accounts for its Tk image.
type ownerFrame struct {
    view    *pm.Presentation
    host    dialogHost  // Non-nil when the adapter keeps a live owner window.
    drawing *pm.Drawing // Latest image painted on this suspended client.
    pixels  int
    editor  string // Literal Tk list with the active entry, draft and selection.
}

// window connects one guest to a Tk event queue and a cached drawing surface.
type window struct {
    Options
    guest         *pm.Machine
    audio         *audioOutput
    painter       pmfont.Painter
    rasters       rasterCache            // Per-window images at the physical backing resolution.
    listRasters   rasterCache            // The row and scrollbar images for each open list.
    editorRasters rasterCache            // Backing storage for visible PM editor strips.
    editors       map[int]*editorSurface // Keyed by the original PM field handle.
    entrySource   string                 // Widget awaiting the owner's focus decision after editor input.
    caption       stripKey               // Repaint the Warp 4 title only after text or DPI changes.
    strips        []stripKey
    cursor        clientCursor // Current PM artwork for this interpreter.
    popups        []popupImage // Retained guest pixels at each visible menu depth.
    glKeyMonitor  uintptr      // Optional native input route for this plain GL window.
    glPlanes      glPlanes
    glFrame       *image.RGBA // Last immutable plain GL raster uploaded to Tk.
    glSize        image.Point // Point extent of the retained GL canvas image.
    surface       surface
    owners        []ownerFrame // Suspended parents in bottom-to-top order.
    dialogID      int          // Current guest dialog client, even for shared frames.
    menuIDs       []int
    menuBranches  map[int]menuBranch  // Last rows installed under each action bar heading and cascade.
    menuLabels    map[int]menuLabel   // Installed captions, separate from the menu's check and enable bits.
    menuImages    menuImages          // Per-interpreter action-bar and popup text.
    menuRevision  uint64              // Last guest caption revision installed in the native menu.
    menuHandle    int                 // FID_MENU installed for the current document mode.
    fixed         bool                // The current client uses the dimensions of a dialog template.
    dialogSize    image.Point         // Last requested fixed client size in logical PM pixels.
    pendingSize   bool                // Remeasure the live client when the guest finishes a busy slice.
    videoInput    bool                // Deliver scan codes and both key transitions while video is active.
    placement     pm.DesktopPlacement // Relative location of a frameless PM desktop child.
    screen        bool                // The guest has removed the frame controls for full-screen display.
    frameID       int                 // Guest frame currently represented by the native window.
    iconID        int                 // Active PM icon resource, including changes on an existing frame.
    buttons       []pm.Button         // Guest controls installed in the current toolbar.
    toolRasters   rasterCache         // Named button images retained across client repaints.
    toolDPI       int                 // Toolbar backing resolution on the current display.
    toolHeight    int                 // Height of the upper frame control in PM pels.
    combined      bool                // The client shares its view with other frame children.
    dpi           int                 // Device pixels per logical inch on the current monitor.
}

// dockIconActive indicates that AppKit owns the process icon instead of Tk.
var dockIconActive bool

// initialize provides a Dock icon for host windows that have no PM frame.
// Keep the current document icon when an alert opens over a running guest.
func initialize() error {
    if err := initializeToolkit(); err != nil {
        return err
    }

    if !dockIconActive {
        dockIconActive = installDockIcon(nil)
    }

    return nil
}

// initializeToolkit starts Tcl/Tk once and loads the embedded host scripts.
// A document sets its own Dock icon or the fallback in updateIcon before
// the first mapped frame. Avoid installing both icons on guest startup.
// Normalize CRLF so Tcl continuation lines work with Windows checkouts.
var initializeToolkit = sync.OnceValue(func() error {
    prepareApplicationMenu()
    enableDPI()
    registerDisplayFonts()

    if err := initTk(); err != nil {
        return err
    }

    return loadWindowScripts()
})

// loadWindowScripts installs the shared frame definitions and trusted host
// commands for one Tk interpreter. It returns the first initialization error.
func loadWindowScripts() error {
    if _, err := evalWords("set", "::pmApplicationName", applicationMenuName); err != nil {
        return err
    }

    for _, style := range chrome.FrameStyles() {
        key := "pmFrame(" + style.Theme + ")"
        values := []string{style.Face, style.Active, style.Inactive, num(style.Cell)}

        if _, err := evalWords("set", key, strings.Join(values, " ")); err != nil {
            return err
        }
    }

    if _, err := evalWords("set", "pmFrameInset", num(chrome.FrameInset)); err != nil {
        return err
    }

    if _, err := evalWords("set", "pmPaletteInset", num(chrome.PaletteInset)); err != nil {
        return err
    }

    dimensions := []string{
        num(chrome.ClientWidth),
        num(chrome.ClientHeight),
        num(chrome.MinimumWidth),
        num(chrome.MinimumHeight),
    }

    if _, err := evalWords("set", "pmDocument", strings.Join(dimensions, " ")); err != nil {
        return err
    }

    if family := displayFamily(); family != "" {
        if _, err := evalWords("set", "pmDisplayFamily", family); err != nil {
            return err
        }
    }

    source := strings.Join([]string{script, warp, themeScript, browserScript, editorScript, menuScript, workplaceScript}, "\n")
    _, err := evalScript(strings.ReplaceAll(source, "\r\n", "\n"))

    return err
}

// Keep guest strings in literal Tcl arguments. Only the embedded script is code.
func call(words ...string) string {
    result, err := evalWords(words...)

    if err != nil {
        panic(fmt.Errorf("%s: %w", words[0], err))
    }

    return result
}

// num formats an integer as a literal Tk argument.
func num(n int) string {
    return strconv.Itoa(n)
}

// number parses a decimal event field generated by the embedded host script.
func number(s string) int {
    n, err := strconv.Atoi(s)

    if err != nil {
        panic(err)
    }

    return n
}

// Alert shows a diagnostic or console result in a windowed launcher build.
func Alert(message string) {
    if initialize() == nil {
        _, _ = evalWords("tk_messageBox", "-title", "PM Anywhere", "-message", message)
    }
}

// firstNativeSessionID leaves the startup process and its tool PIDs reserved.
const firstNativeSessionID = 16

// Run displays a guest waiting in WinGetMsg and processes any independent
// PM sessions it starts. It returns after the last window closes or a host
// error occurs. The caller remains responsible for closing the first machine.
func Run(m *pm.Machine, opts Options) (err error) {
    defer func() {
        if fault := recover(); fault != nil {
            err = fmt.Errorf("desktop: %v", fault)
        }
    }()

    if m.AudioOnly() {
        if err := playBackground(m); err != nil || m.Stopped() {
            return err
        }
    }

    if err := initializeToolkit(); err != nil {
        return err
    }

    group := sessionGroup{nextID: firstNativeSessionID}

    defer group.closeAll(activeInterpreter())

    //the initial frame is ready and the native event loop can now schedule worker wakes
    m.AsyncWorkers = true

    if err := group.open(m, opts, false); err != nil {
        return err
    }

    if opts.Workspace != nil && len(opts.Workspace.MountWarnings) != 0 {
        Alert(strings.Join(opts.Workspace.MountWarnings, "\n"))
    }

    return group.run()
}

// commitMultiline transfers an active editor's text and selection to PM
// before a menu reads its state, even when Tk retains keyboard focus.
func (w *window) commitMultiline() error {
    field := strings.Fields(call("activeMultiline"))

    if len(field) == 0 {
        return nil
    }

    text := call("editorText", call("fieldPath", field[0]))

    return w.guest.SetMultiline(number(field[0]), text, number(field[1]), number(field[2]))
}

// dispatchEntryKey reads the live Tk editor only while the source owns
// focus. Return can start guest sessions using this event's reservations.
// Report recoverable errors without replacing the user's draft.
func (w *window) dispatchEntryKey(event []string, firstID, slots int) ([]*pm.SessionStart, error) {
    const modifiers = 4 // KC_* flags follow the HWND, widget name and PM virtual key.

    path := event[2]

    if call("winfo", "exists", path) == "0" || call("focus") != path {
        return nil, nil
    }

    ran, starts, err := w.guest.EntryKeyStarts(
        number(event[1]),
        call("editorText", path),
        number(event[3]),
        number(event[modifiers]),
        firstID,
        slots,
    )

    if err != nil && !w.guest.Stopped() {
        Alert(err.Error())

        return nil, nil
    }

    if ran && err == nil && w.frameID == w.guest.FrameHandle() && w.dialogID == w.guest.DialogHandle() {
        w.entrySource = path
    }

    return starts, err
}

// dispatch forwards application events to PM and applies host preferences
// without restarting the guest or discarding its drive. Submenu tracking
// requests the guest's current command state before a cascade is used.
func (w *window) dispatch(event []string) error {
    switch event[0] {
        case "editor":
            w.editorEvent(event)

        case "choiceBar":
            return w.scrollChoices(event)

        case "submenu":
            if event[2] == "1" {
                if err := w.commitMultiline(); err != nil {
                    return err
                }
            }

            id := number(event[1])
            items, err := w.guest.TrackSubmenu(id, event[2] == "1")

            if err == nil && items != nil {
                w.refreshActionBranch(id, items)
            }

            return err

        case "popupSubmenu":
            if c := w.guest.Context; c != nil && c.Handle == number(event[1]) {
                items, err := w.guest.TrackSubmenu(number(event[2]), event[3] == "1")

                if err != nil {
                    return err
                }

                if items != nil && call("resetContextBranch", event[4]) == "1" {
                    w.fillContext(event[4], items)
                }
            }

        case "activateFrame":
            w.guest.ActivateFrame(number(event[1]))

        case "restored":
            if w.dialogHost() == nil {
                activateWindow()
            }

        case "scale":
            w.applyScale()

        case "density":
            if w.dialogHost() == nil {
                prepareTaskbar()
            }

            if w.updateScale() {
                w.controls()
            }

        case "size":
            return w.guest.Resize(number(event[1]), number(event[2]))

        case "resume":
            if w.guest.Busy() {
                return w.guest.Run()
            }

        case "scroll":
            const axisArgument = 3 // Optional axis after the direction and step size.

            if err := w.commitMultiline(); err != nil {
                return err
            }

            horizontal := len(event) > axisArgument && event[axisArgument] == "horizontal"

            return w.guest.ScrollAxis(event[1] == "down", event[2] == "page", horizontal)

        case "context":
            return w.guest.ContextAt(number(event[1]), number(event[2]))

        case "dismissContext":
            if c := w.guest.Context; c != nil && c.Handle == number(event[1]) {
                return w.guest.DismissContext()
            }

            return nil

        case "listPan":
            return w.guest.PanList(number(event[1]), number(event[2]))

        case "listRow":
            const modifiers = 4 // PM KC_* flags follow the handle, row and virtual key.

            return w.guest.SelectListRow(number(event[1]), number(event[2]), number(event[3]), number(event[modifiers]))

        case "entryEdit":
            return w.dispatchEntryEdit(event[1], event[2])

        case "entryKey":
            _, err := w.dispatchEntryKey(event, noSession, noSessionSlots)

            return err

        case "focusField":
            if call("winfo", "exists", event[2]) == "0" || call("focus") != event[2] {
                return nil
            }

            _, err := w.guest.FocusField(number(event[1]))

            return err

        case "field", "editDone":
            h := number(event[1])
            path := call("fieldPath", event[1])

            if call("winfo", "exists", path) == "0" {
                return nil
            }

            index := number(event[2])

            if event[0] == "editDone" {
                return w.guest.FinishEdit(h, call("takeFieldText", path), index != 0)
            }

            if index >= 0 {
                return w.guest.SetField(h, "", index)
            }

            const cursorArgument = 4 // Editors can post anchor and cursor after the field index.

            if len(event) > cursorArgument {
                err := w.guest.SetEditor(
                    h,
                    call("takeFieldText", path),
                    number(event[3]),
                    number(event[cursorArgument]),
                )

                if err == nil && call("focus") == path &&
                    w.frameID == w.guest.FrameHandle() && w.dialogID == w.guest.DialogHandle() {
                    w.entrySource = path
                }

                return err
            }

            return w.guest.SetField(h, call("takeFieldText", path), index)

        case "repeatScroll":
            return w.guest.RepeatScroll()

        case "beginDrag":
            if err := w.commitMultiline(); err != nil {
                return err
            }

            return w.guest.BeginDrag(number(event[1]), number(event[2]), number(event[3]))

        case "drag":
            return w.guest.DragTo(number(event[1]), number(event[2]), number(event[3]) != 0)

        case "popupMove":
            return w.guest.PopupMove(number(event[1]), number(event[2]), number(event[3]))

        case "popupClickAt":
            return w.guest.PopupClickAt(number(event[1]), number(event[2]), number(event[3]))

        case "popupContextAt":
            return w.guest.PopupContextAt(number(event[1]), number(event[2]), number(event[3]))

        case "dismissPopup":
            return w.guest.DismissPopup()

        case "popupClick":
            return w.guest.PopupClick(number(event[1]), number(event[2]))

        case "popupKey":
            return w.guest.PopupKey(number(event[1]))

        case "dialogTab":
            if err := w.guest.TabDialog(number(event[1]), number(event[2]) != 0); err != nil {
                return err
            }

            call("set", "::tabMove", "1")

        case "key":
            return w.guest.Key(rune(number(event[1])), number(event[2]), number(event[3]))

        case "videoButton":
            return w.guest.VideoButton(
                number(event[1]),
                number(event[2]),
                number(event[3]),
                number(event[4]),
                event[5] == "down",
            )

        case "keyUp":
            return w.guest.KeyUp(rune(number(event[1])), number(event[2]), number(event[3]))

        case "releaseKeys":
            return w.guest.ReleaseKeys()

        case "trackButton":
            _, err := w.guest.TrackControl(number(event[1]), number(event[2]))

            return err

        case "press", "click", "doubleClick":
            var flags int

            if len(event) > 3 {
                flags = number(event[3])
            }

            x, y := number(event[1]), number(event[2])

            switch event[0] {
                case "press":
                    _, err := w.guest.PressControl(x, y, flags)

                    return err

                case "doubleClick":
                    return w.guest.DoubleClick(x, y, flags)
            }

            return w.guest.ClickWithModifiers(x, y, flags)

        case "drives":
            return w.chooseDrive()

        case "import":
            return w.importDocument()

        case "toolPlace":
            return w.guest.MoveTool(number(event[1]), number(event[2]), number(event[3]))

        case "toolPress":
            _, err := w.guest.PressToolControl(number(event[1]), number(event[2]), number(event[3]))

            return err

        case "toolClick":
            return w.guest.ClickTool(number(event[1]), number(event[2]), number(event[3]))

        case "toolClose":
            return w.guest.CloseTool(number(event[1]))

        case "toolbarPointer":
            if event[2] == "down" {
                if err := w.commitMultiline(); err != nil {
                    return err
                }
            }

            return w.guest.ToolbarPointer(number(event[1]), event[2], number(event[3]), number(event[4]))

        case "toolbarButton", "toolbarKey":
            if err := w.commitMultiline(); err != nil {
                return err
            }

            if event[0] == "toolbarButton" {
                return w.guest.ToolbarButton(number(event[1]))
            }

            return w.guest.ToolbarKey(number(event[1]))

        case "command":
            if err := w.commitMultiline(); err != nil {
                return err
            }

            return w.guest.Command(number(event[1]))

        case "close":
            return w.guest.Quit()

        case "theme":
            return w.selectTheme(event)

        case "language":
            w.Language = event[1]

            w.controls()
    }

    return nil
}

// closeSurfaces releases all native pixel storage before a window or
// suspended dialog loses its interpreter.
func (w *window) closeSurfaces() {
    w.releaseNativeGLKeys()
    w.cursor.close()
    w.surface.layer.close()
    w.glPlanes.close()
    w.rasters.close()

    w.glFrame = nil

    w.toolRasters.close()
    w.listRasters.close()
    w.editorRasters.close()
    w.menuImages.rasters.close()

    w.editors = nil
}

// updateIcon keeps the document icon in the task switcher while the
// guest can still change or clear the icon in an individual PM caption.
func (w *window) updateIcon() {
    root := w.guest.Presentation

    //a startup dialog can appear before the native owner stack is populated
    for owner := root.DialogOwner(); owner != nil; owner = root.DialogOwner() {
        root = owner
    }

    id := root.FrameIconID()
    im := w.guest.Image.Icon(id)
    art := pngData(im)

    if id > 0 {
        dockIconActive = installDockIcon(art)
    } else {
        dockIconActive = installDockIcon(nil)
    }

    if im != nil {
        call("appIcon", "configure", "-data", base64.StdEncoding.EncodeToString(art), "-format", "png")

        if !dockIconActive {
            call("wm", "iconphoto", ".", "appIcon")
        }
    }

    w.iconID = w.guest.FrameIconID()

    if w.iconID != id {
        im = w.guest.Image.Icon(w.iconID)
    }

    if im == nil {
        symbol := "pm-system-0"

        if w.Theme == "native" {
            symbol = ""
        }

        call("captionIcon", symbol)

        return
    }

    side := pixels(16, w.dpi)

    call("smallIcon", "configure", "-data", photo(resample(im, side, side)), "-format", "png")
    call("captionIcon", "smallIcon")
}

// bindGuest directs file requests and presentation preferences to the
// document receiving input, without recreating its controls.
func (w *window) bindGuest() {
    w.guest.SystemLanguage = w.Language
    w.guest.StandardDialogs = w.Theme != "native"

    if w.guest.StandardDialogs {
        w.guest.Choose, w.guest.ChooseSave = nil, nil
    } else {
        w.guest.Choose, w.guest.ChooseSave = w.choose, w.chooseSave
    }

    w.guest.SetControlTheme(w.Theme)
}

// controls selects system captions and rebuilds the guest's menu and toolbar.
func (w *window) controls() {
    w.glPlanes.close()

    w.glFrame = nil
    w.frameID = w.guest.FrameHandle()
    w.dialogID = w.guest.DialogHandle()
    w.menuRevision = w.guest.MenuRevision
    w.menuHandle = w.guest.MenuHandle()
    w.menuIDs = w.menuIDs[:0]
    w.menuLabels = make(map[int]menuLabel)
    w.menuBranches = make(map[int]menuBranch)
    w.popups = nil
    w.combined = w.guest.InBrowser()
    w.toolHeight = w.guest.ToolbarHeight()

    w.bindGuest()

    w.toolRasters.close()

    w.buttons = nil
    w.caption = stripKey{}

    content, _, _ := w.frameContent()

    w.fixed = w.guest.FixedDialog()
    w.screen = w.guest.FullScreen()
    w.videoInput = w.guest.VideoInput()

    call("videoInput", strconv.FormatBool(w.videoInput))

    placement, placed := w.guest.Placement()
    bounds := ""

    if placed || w.placement != (pm.DesktopPlacement{}) {
        w.updateScale()
    }

    w.placement = placement

    if placed {
        bounds = fmt.Sprintf(
            "%d %d %g %g %t",
            placement.Width,
            placement.Height,
            placement.Left,
            placement.Top,
            placement.Visible,
        )
    }

    call("frameMode", strconv.FormatBool(w.fixed), strconv.FormatBool(w.screen), num(w.dialogID), bounds)
    call("set", "::choiceBarWidth", num(pm.ChoiceBarWidth))

    if w.Theme != "native" {
        prepareCaption(w.Theme, w.dpi)
    }

    w.updateIcon()
    call(
        "setTheme",
        w.Theme,
        w.Language,
        w.label("Host window"),
        w.label("Minimize"),
        w.label("Maximize"),
        w.label("Restore"),
        w.label("Close"),
        w.label("Window"),
        w.label("Scale"),
        w.label("Automatic"),
    )

    w.Options.installSessionMenu(".")
    w.menuImages.clearBranch("")

    w.menuImages.dpi = rasterDPI(w.dpi)
    label := guestCaption

    if w.translatesMenu(w.guest.Menu) {
        label = w.label
    }

    for i, menu := range w.guest.Menu {
        title := pm.DecodeMenuLabel(label(menu.Label))
        art := w.menuImage(".bar:" + num(i), title, true)
        name := call(
            "topMenu",
            num(i),
            num(menu.ID),
            title.Text,
            num(title.Key),
            strconv.FormatBool(menu.RightAligned()),
            art,
        )

        w.fillActionBranch(name, menu, label)
    }

    w.toolbar()
    call("toolbarBackground", strconv.FormatBool(w.toolHeight > 0))

    if content != nil {
        w.dialogSize = image.Pt(content.Width, content.Height)

        call(
            "clientTools",
            strconv.FormatBool(content.Dialog),
            num(content.Width),
            num(content.Height),
            num(content.StatusHeight),
            num(content.ScrollWidth),
        )
    }

    if w.combined {
        call("browserTools")
    }

    if w.guest.Drive != nil {
        call("hostFiles", w.label("Drives…"), w.label("Import…"))
    }

    if w.guest.HasPreviousFrame() && !w.guest.Modal() {
        w.frameMenu(w.guest.Frames())
    }

    call("finishControls")
    call("setNotice", diagnostic.Notice(w.guest, w.Language))

    //changing the frame style can replace the outer Tk window
    if w.dialogHost() == nil {
        prepareTaskbar()
    }
}

// toolbarArt installs the full PM surface under a persistent image name.
// Native themes can request a host bezel for system buttons. Guest paint
// always takes precedence, including the owner-provided disabled image.
func (w *window) toolbarArt(button pm.Button, dpi int) string {
    name := "img" + num(button.Handle)

    if w.Theme == "native" && !button.OwnerDraw {
        data := w.guest.Image.ButtonIcon(button.Resource)

        if data == nil {
            return ""
        }

        call("image", "create", "photo", name, "-data", buttonImage(data, w.dpi), "-format", "png")

        return name
    }

    art := w.guest.ToolbarSurface(button, dpi)

    if art == nil {
        return ""
    }

    top := w.guest.ToolbarHeight() - button.Y - button.H
    size := image.Pt(
        pixels(button.X + button.W, w.dpi) - pixels(button.X, w.dpi),
        pixels(top + button.H, w.dpi) - pixels(top, w.dpi),
    )

    if !w.toolRasters.upload(name, art, size) {
        data := photo(resample(art, size.X, size.Y))

        call("image", "create", "photo", name, "-data", data, "-format", "png")
    }

    return name
}

// placeToolbarButton projects the original face and every exposed part.
// Tk keeps a single keyboard and pointer target for the live HWND.
func (w *window) placeToolbarButton(button pm.Button, dpi int) {
    art := w.toolbarArt(button, dpi)
    args := []string{
        "toolbarButton",
        num(button.Handle),
        num(button.X),
        num(w.guest.ToolbarHeight() - button.Y - button.H),
        num(button.W),
        num(button.H),
        art,
        button.Label,
        strconv.FormatBool(button.OwnerDraw),
        strconv.FormatBool(button.NoPointerFocus),
        strconv.FormatBool(button.Clipped()),
    }

    if button.Clipped() {
        for _, part := range button.VisibleParts() {
            args = append(args, num(part.Min.X), num(part.Min.Y), num(part.Max.X), num(part.Max.Y))
        }
    }

    call(args...)
}

// toolbar keeps each PM button alive while its geometry, clipping and
// artwork change. Remove an old widget only when PM drops the HWND.
func (w *window) toolbar() {
    dpi := rasterDPI(w.dpi)
    previous := make(map[int]pm.Button, len(w.buttons))

    for _, button := range w.buttons {
        previous[button.Handle] = button
    }

    var minimum int

    if w.Theme == "native" {
        minimum = w.guest.ToolbarContentMinimumWidth()
    } else {
        minimum = w.guest.ToolbarMinimumWidth()
    }

    call("toolbarSize", num(w.guest.ToolbarHeight()), num(minimum))

    for _, button := range w.guest.Buttons {
        old, exists := previous[button.Handle]

        delete(previous, button.Handle)

        if !exists || button != old || dpi != w.toolDPI {
            w.placeToolbarButton(button, dpi)
        }
    }

    for handle := range previous {
        call("destroy", ".tools.b" + num(handle))
        w.toolRasters.discard("img" + num(handle))
    }

    w.toolDPI = dpi
    w.buttons = slices.Clone(w.guest.Buttons)
}

// fillMenu installs command IDs under parent using the same label function
// throughout the tree. It tracks entries for later enabled and checked updates.
func (w *window) fillMenu(parent string, items []pm.Menu, label func(string) string) {
    for i, item := range items {
        if item.Label == "" {
            call(parent, "add", "separator")

            continue
        }

        slot := parent + ":" + num(i)
        title := pm.DecodeMenuLabel(label(item.Label))
        art := w.menuImage(slot, title, false)
        name := call(
            "menuItem",
            parent,
            num(item.ID),
            title.Text,
            num(title.Key),
            title.Shortcut,
            strconv.FormatBool(len(item.Children) > 0),
            art,
        )

        if len(item.Children) > 0 {
            w.fillActionBranch(name, item, label)
        }

        w.menuIDs = append(w.menuIDs, item.ID)
        w.menuLabels[item.ID] = menuLabel{raw: item.Label, slot: slot}
    }
}

// updateMenuLabels applies MM_SETITEMTEXT to existing menu entries. A guest
// can change several captions during every mouse move. Rebuilding the frame
// here would unmap the image, destroy the active field and reset focus.
func (w *window) updateMenuLabels(items []pm.Menu) {
    for _, item := range items {
        if len(item.Children) != 0 {
            w.updateMenuLabels(item.Children)
        }

        before, exists := w.menuLabels[item.ID]

        if exists && before.raw != item.Label {
            title := pm.DecodeMenuLabel(guestCaption(item.Label))
            art := w.menuImage(before.slot, title, false)

            call("setItemLabel", num(item.ID), title.Text, num(title.Key), title.Shortcut, art)

            w.menuLabels[item.ID] = menuLabel{raw: item.Label, slot: before.slot}
        }
    }
}

// dialogHost returns the immediate owner of the active native dialog.
func (w *window) dialogHost() dialogHost {
    if len(w.owners) == 0 {
        return nil
    }

    return w.owners[len(w.owners) - 1].host
}

// showOwner synchronizes suspended windows and returns the editor state of
// a resumed owner. A nested dialog may reuse its parent's frame handle.
func (w *window) showOwner() string {
    next := w.guest.DialogOwner()
    count := len(w.owners)

    if count == 0 && next == nil {
        return ""
    }

    if count != 0 && w.owners[count - 1].view == next {
        w.refreshOwnerImages()

        return ""
    }

    var owners []*pm.Presentation

    for p := next; p != nil; p = p.DialogOwner() {
        owners = append(owners, p)
    }

    slices.Reverse(owners)

    common, remaining := 0, 16000000

    for common < min(count, len(owners)) && w.owners[common].view == owners[common] {
        remaining -= w.owners[common].pixels

        common++
    }

    var resume string

    if common < count && common == len(owners) {
        saved := w.owners[common]

        if saved.view.FrameHandle() == w.guest.FrameHandle() &&
            saved.view.DialogHandle() == w.guest.DialogHandle() {
            resume = saved.editor
        }
    }

    w.closeOwners(common)

    for _, owner := range owners[common:] {
        var editor string

        active := w.frameID == owner.FrameHandle() && w.dialogID == owner.DialogHandle()

        if active {
            editor = call("suspendEditor")
        }

        //the guest can paint its first preview while initializing the dialog
        drawing := owner.DisplayDrawing()

        if host := w.openDialogWindow(owner); host != nil {
            if drawing != nil {
                host.preview(drawing)
            }

            w.owners = append(w.owners, ownerFrame{
                view:    owner,
                host:    host,
                drawing: drawing,
                editor:  editor,
            })

            continue
        }

        level := num(len(w.owners) + 1)
        size := 0

        call("saveOwnerBounds", level, strconv.FormatBool(active))

        var frame *image.RGBA

        if active {
            frame = frameImage(remaining)
        }

        if frame != nil {
            size = frame.Rect.Dx() * frame.Rect.Dy()

            call("showModalOwner", level, owner.Title(), photo(frame), "1")

            if drawing != nil {
                w.refreshOwnerClient(level, owner, size)
            }
        } else if snapshot := w.ownerImage(owner, remaining); snapshot != nil {
            size = snapshot.Rect.Dx() * snapshot.Rect.Dy()

            call("showModalOwner", level, owner.Title(), photo(snapshot), "0")
        }

        remaining -= size
        w.owners = append(w.owners, ownerFrame{
            view:    owner,
            drawing: drawing,
            pixels:  size,
            editor:  editor,
        })
    }

    return resume
}

// refreshOwnerImages repaints a filter preview in place, preserving the
// inactive windows' geometry, z-order and focus on the active dialog.
func (w *window) refreshOwnerImages() {
    for i := range w.owners {
        frame := &w.owners[i]
        drawing := frame.view.DisplayDrawing()

        if frame.drawing == drawing {
            continue
        }

        if frame.host != nil {
            frame.host.preview(drawing)
        } else if frame.pixels > 0 {
            w.refreshOwnerClient(num(i + 1), frame.view, frame.pixels)
        }

        frame.drawing = drawing
    }
}

// refreshOwnerClient updates only the client pixels. The suspended frame
// retains its own caption, controls and original monitor coordinates.
func (w *window) refreshOwnerClient(level string, owner *pm.Presentation, limit int) {
    if snapshot := w.ownerImage(owner, limit); snapshot != nil {
        call("updateOwnerPixels", level, photo(snapshot))
    }
}

// closeOwners removes only the layers above keep, releasing their Tk images
// and restoring the geometry of the last dismissed dialog's owner.
func (w *window) closeOwners(keep int) {
    for i := len(w.owners); i > keep; i-- {
        if host := w.dialogHost(); host != nil {
            host.restore(w)
        } else {
            call("closeModalOwner", num(i))
        }

        w.owners[i - 1] = ownerFrame{}
        w.owners = w.owners[:i - 1]
    }
}

// ownerImage renders a suspended client at monitor density. The pixel budget
// applies to all owners of this task and excludes the active client.
func (w *window) ownerImage(owner *pm.Presentation, remaining int) *image.RGBA {
    active := w.guest.Presentation
    w.guest.Presentation = owner
    view := w.guest.Canvas()
    w.guest.Presentation = active

    if view == nil ||
        view.Width < 1 || view.Width > 2048 ||
        view.Height < 1 || view.Height > 1600 {
        return nil
    }

    bounds := image.Rect(0, 0, pixels(view.Width, w.dpi), pixels(view.Height, w.dpi))

    if bounds.Dx() * bounds.Dy() > remaining {
        return nil
    }

    art := image.NewRGBA(bounds)

    view.PaintAtDPI(art, w.dpi)

    for _, d := range []*pm.Drawing{owner.DisplayDrawing(), view.Picture} {
        if d == nil || d.W < 1 || d.H < 1 || d.W > view.Width || d.H > view.Height {
            continue
        }

        bitmap := resample(d.Image, pixels(d.W, w.dpi), pixels(d.H, w.dpi))
        dest := bitmap.Bounds().Add(image.Pt(pixels(d.X, w.dpi), pixels(d.Y, w.dpi)))

        draw.Draw(art, dest, bitmap, bitmap.Bounds().Min, draw.Over)
    }

    return art
}

// refresh reconciles the frame at an idle boundary, restores suspended
// field edits after painting and consumes pending message boxes once.
func (w *window) refresh() {
    m := w.guest

    if w.audio != nil {
        w.audio.mixer.sync(m)
        w.audio.play(m.TakeAudio())
    }

    editor := w.showOwner()
    previousDialog := w.dialogID

    //closing a modal window can destroy its interpreter and all its timers
    if m.Busy() {
        const nextTurn = 1 // Give Tk one millisecond for queued input before a compute continuation.

        call("after", num(max(nextTurn, m.ResumeDelay())), "post resume")
    } else {
        call("wakeAfter", num(m.WakeDelay()))
    }

    w.paintFrame()

    if width, height := m.TakeClientSize(); width > 0 && height > 0 && !w.fixed && !w.screen && !m.DesktopClient() {
        call("sizeDocument", num(width), num(height))
    }

    if left, top, move := m.TakeFramePosition(); move {
        call("positionDocument", fmt.Sprint(left), fmt.Sprint(top))
    }

    if w.pendingSize && !m.Busy() {
        w.pendingSize = false

        call("measureClient")
    }

    if host := w.dialogHost(); host != nil {
        host.present()
    }

    if editor != "" {
        call("restoreEditor", editor)
    } else if w.dialogHost() == nil && previousDialog != w.dialogID && w.dialogID != noDialog {
        //a dialog sharing the owner surface has no separate mapping event
        call("focusMappedField")
    }

    w.showNotifications()
}

// paintFrame updates one active Tk surface. A new startup dialog may need
// its owner painted before the dialog itself is made visible.
func (w *window) paintFrame() {
    m := w.guest

    placement, _ := m.Placement()

    if w.frameID != m.FrameHandle() ||
        w.placement != placement ||
        w.menuHandle != m.MenuHandle() ||
        w.dialogID != m.DialogHandle() ||
        w.fixed != m.FixedDialog() ||
        w.toolHeight != m.ToolbarHeight() ||
        w.combined != m.InBrowser() ||
        w.screen != m.FullScreen() ||
        w.videoInput != m.VideoInput() {
        w.controls()
    } else if w.iconID != m.FrameIconID() {
        w.updateIcon()
    }

    if w.menuRevision != m.MenuRevision {
        w.updateMenuLabels(m.Menu)

        w.menuRevision = m.MenuRevision
    }

    // A PM thread can add or destroy controls long after the first paint.
    if w.toolDPI != rasterDPI(w.dpi) || !slices.Equal(m.Buttons, w.buttons) {
        w.toolbar()
    }

    title := m.HostTitle()

    if w.Theme == "warp4" {
        budget := pm.TextPixelBudget
        run, visible := pm.CaptionRun(title).Strip(rasterDPI(w.dpi), &budget)

        if visible {
            key, _ := placeStrip(run, 0, 0, w.dpi)

            if w.caption != key {
                w.textStrip(&w.toolRasters, "warpCaption", key, &w.caption)
                call("paintTitle")
            }
        }
    }

    call("setTitle", title)

    for _, id := range w.menuIDs {
        enabled, checked := m.MenuState(id)

        call("setItem", num(id), strconv.FormatBool(enabled), strconv.FormatBool(checked))
    }

    for _, b := range m.Buttons {
        call("enableButton", num(b.Handle), strconv.FormatBool(!b.Disabled))
    }

    worker := !m.Modal() && m.FrameHandle() != m.HostFrame()

    w.surface.video = w.videoInput

    drawing := m.DisplayDrawing()

    w.surface.render(drawing, w.dpi, worker)
    m.ReleaseVideoFrame(drawing)
    w.renderClient()
    w.updateClientPointer()
    w.renderTool()
}

// updateClientPointer applies the current PM pointer independently of the
// image and dialog layers, keeping hover changes out of the paint path.
func (w *window) updateClientPointer() {
    m := w.guest

    pixels, hotspot := m.PointerImage()
    shape := m.SystemCursor()

    if m.PointerHidden() {
        pixels = nil
        shape = "none"
    }

    if pixels != nil {
        shape = w.cursor.prepare(pixels, hotspot)
    } else {
        w.cursor.close()
    }

    active := call(
        "clientPointer",
        strconv.FormatBool(m.TracksClientPointer() || m.InBrowser()),
        shape,
        num(hotspot.X),
        num(hotspot.Y),
    )

    w.cursor.show(active == "1")
}

// showNotifications delivers pending menus, alarms and message boxes to
// the live foreground dialog after its control tree is ready.
func (w *window) showNotifications() {
    m := w.guest

    if c := m.Context; c != nil && w.prepareContext(c) {
        call("showContext", num(c.X), num(c.Y), num(c.Handle))
    }

    if m.TakeAlarm() >= 0 {
        call("bell", "-displayof", ".")
    }

    for _, dialog := range m.TakeDialogs() {
        call("tk_messageBox", "-parent", ".", "-title", dialog.Title, "-message", dialog.Text)
    }
}

// prepareContext builds the menu model used by the themed and native
// popups. Its command IDs live only for the duration of this popup.
func (w *window) prepareContext(c *pm.ContextMenu) bool {
    if call("beginContext", num(c.Handle)) != "1" {
        return false
    }

    w.fillContext(".pmContext", c.Items)

    return true
}

// fillContext installs one guest popup branch and its current check marks
// without registering the temporary commands in the main window's menu.
func (w *window) fillContext(parent string, items []pm.Menu) {
    old := len(w.menuIDs)

    w.menuImages.clearBranch(parent)
    call("array", "unset", "::pmMenu::glyphs", parent + ",*")
    call("array", "unset", "::pmMenu::glyphs", parent + ".*")
    w.fillMenu(parent, items, guestCaption)

    for _, id := range w.menuIDs[old:] {
        enabled, checked := w.guest.MenuState(id)

        call("setItem", num(id), strconv.FormatBool(enabled), strconv.FormatBool(checked))
    }

    w.menuIDs = w.menuIDs[:old]
}

// choose presents virtual names first. Only an explicit host import copies
// an additional file into the guest drive. Cancellation returns an empty name.
func (w *window) choose() string {
    names := w.guest.GuestDocuments()
    args := []string{"chooseFile", w.label("Virtual drive"), w.label("Import…"), w.label("Open"), w.label("Cancel")}

    args = append(args, names...)

    result := call(args...)

    if path, ok := strings.CutPrefix(result, "import "); ok {
        name, err := program.Import(w.guest.Drive, path)

        if err != nil {
            Alert(err.Error())

            return ""
        }

        return name
    }

    return result
}

// chooseSave returns only a virtual name. No guest can invoke a native
// file save dialog or direct the host to overwrite a local file.
func (w *window) chooseSave() string {
    name := call("saveName", w.label("Virtual drive"), w.label("Save"), w.label("Cancel"))

    if name == "" {
        return ""
    }

    return w.guest.Drive.SavePath(name)
}
