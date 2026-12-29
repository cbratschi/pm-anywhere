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
    guest        *pm.Machine
    audio        *audioOutput
    painter      pmfont.Painter
    vectorText   bool     // Aqua renders outlines at the display's backing scale.
    warpOutlines bool     // Both private WarpSans display families are registered.
    caption      stripKey // Repaint the Warp 4 title only after text or DPI changes.
    strips       []stripKey
    popups       []popupImage // Retained guest pixels at each visible menu depth.
    surface      surface
    owners       []ownerFrame // Suspended parents in bottom-to-top order.
    dialogID     int          // Current guest dialog client, even for shared frames.
    menuIDs      []int
    menuLabels   map[int]string // Installed captions, separate from the menu's check and enable bits.
    menuRevision uint64         // Last guest caption revision installed in the native menu.
    menuHandle   int            // FID_MENU installed for the current document mode.
    fixed        bool           // The current client uses the dimensions of a dialog template.
    dialogSize   image.Point    // Last requested fixed client size in logical PM pixels.
    pendingSize  bool           // Remeasure the live client when the guest finishes a busy slice.
    videoInput   bool           // Deliver scan codes and both key transitions while video is active.
    screen       bool           // The guest has removed the frame controls for full-screen display.
    frameID      int            // Guest frame currently represented by the native window.
    iconID       int            // Active PM icon resource, including changes on an existing frame.
    buttons      []pm.Button    // Guest controls installed in the current toolbar.
    toolMarks    []pm.Mark      // Last painted background of the guest toolbar.
    dpi          int            // Device pixels per logical inch on the current monitor.
}

// dockIconActive indicates that AppKit owns the process icon instead of Tk.
var dockIconActive bool

// initialize starts Tcl/Tk once and loads the embedded host scripts.
// Normalize CRLF so Tcl continuation lines work with Windows checkouts.
var initialize = sync.OnceValue(func() error {
    enableDPI()
    registerDisplayFonts()

    if err := initTk(); err != nil {
        return err
    }

    dockIconActive = installDockIcon(nil)

    return loadWindowScripts()
})

// loadWindowScripts installs the shared frame definitions and trusted host
// commands for one Tk interpreter. It returns the first initialization error.
func loadWindowScripts() error {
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

    source := strings.Join([]string{script, warp, themeScript, browserScript, menuScript}, "\n")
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

    if err := initialize(); err != nil {
        return err
    }

    group := sessionGroup{nextID: 16}

    defer group.closeAll(activeInterpreter())

    //the initial frame is ready and the native event loop can now schedule worker wakes
    m.AsyncWorkers = true

    if err := group.open(m, opts, false); err != nil {
        return err
    }

    return group.run()
}

// dispatch forwards application events to PM and applies host preferences
// without restarting the guest or discarding its drive. Submenu tracking
// requests the guest's current command state before a cascade is used.
func (w *window) dispatch(event []string) error {
    switch event[0] {
        case "choiceBar":
            w.scrollChoices(event)

        case "submenu":
            _, err := w.guest.TrackSubmenu(number(event[1]), event[2] == "1")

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
            call("beginScale")

            if w.updateScale() {
                w.controls()
            }

            call("finishScale")

        case "density":
            if w.dialogHost() == nil {
                prepareTaskbar()
            }

            if w.updateScale() {
                w.controls()
            }

        case "size":
            return w.guest.Resize(number(event[1]), number(event[2]))

        case "workerWake":
            if w.guest.WakeDelay() > 0 {
                return w.guest.Run()
            }

        case "resume":
            if w.guest.Busy() {
                return w.guest.Run()
            }

        case "scroll":
            const axisArgument = 3 // Optional axis after the direction and step size.

            horizontal := len(event) > axisArgument && event[axisArgument] == "horizontal"

            return w.guest.ScrollAxis(event[1] == "down", event[2] == "page", horizontal)

        case "navigate":
            if w.guest.Context != nil {
                if err := w.guest.DismissContext(); err != nil {
                    return err
                }
            }

            if w.guest.Browser().Popup != nil {
                if err := w.guest.DismissPopup(); err != nil {
                    return err
                }
            }

            return w.guest.Command(number(event[1]))

        case "context":
            return w.guest.ContextAt(number(event[1]), number(event[2]))

        case "dismissContext":
            if c := w.guest.Context; c != nil && c.Handle == number(event[1]) {
                return w.guest.DismissContext()
            }

            return nil

        case "field", "editDone":
            h := number(event[1])
            path := ".paper.view.f" + event[1]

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

            return w.guest.SetField(h, call("takeFieldText", path), index)

        case "repeatScroll":
            return w.guest.RepeatScroll()

        case "beginDrag":
            return w.guest.BeginDrag(number(event[1]), number(event[2]), number(event[3]))

        case "drag":
            return w.guest.DragTo(number(event[1]), number(event[2]), number(event[3]) != 0)

        case "bookmarks":
            return w.guest.Bookmarks()

        case "buttonMenu":
            return w.guest.ButtonMenu(number(event[1]))

        case "popupMove":
            return w.guest.PopupMove(number(event[1]), number(event[2]), number(event[3]))

        case "pointerTimeout":
            return w.guest.PointerTimeout(number(event[1]), number(event[2]))

        case "popupClickAt":
            return w.guest.PopupClickAt(number(event[1]), number(event[2]), number(event[3]))

        case "popupContextAt":
            return w.guest.PopupContextAt(number(event[1]), number(event[2]), number(event[3]))

        case "dismissPopup":
            return w.guest.DismissPopup()

        case "popupTimeout":
            return w.guest.PopupTimeout(number(event[1]), number(event[2]))

        case "history":
            return w.guest.ToggleHistory()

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

        case "address":
            return w.enterAddress(call(".tools.address", "get"))

        case "drives":
            return w.chooseDrive()

        case "import":
            return w.importDocument()

        case "toolPress":
            _, err := w.guest.PressToolControl(number(event[1]), number(event[2]), number(event[3]))

            return err

        case "toolClick":
            return w.guest.ClickTool(number(event[1]), number(event[2]), number(event[3]))

        case "toolClose":
            return w.guest.CloseTool(number(event[1]))

        case "command":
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
        call(".caption.icon", "configure", "-image", "")

        return
    }

    side := pixels(16, w.dpi)

    call("smallIcon", "configure", "-data", photo(resample(im, side, side)), "-format", "png")
    call(".caption.icon", "configure", "-image", "smallIcon")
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
    w.frameID = w.guest.FrameHandle()
    w.dialogID = w.guest.DialogHandle()
    w.menuRevision = w.guest.MenuRevision
    w.menuHandle = w.guest.MenuHandle()
    w.menuIDs = w.menuIDs[:0]
    w.menuLabels = make(map[int]string)
    w.popups = nil
    w.vectorText = call("set", "::pmOutlines") == "1"
    w.warpOutlines = call("set", "::warpOutlines") == "1"
    w.buttons = slices.Clone(w.guest.Buttons)
    w.toolMarks = nil

    w.bindGuest()

    content := w.guest.Canvas()
    w.fixed = content != nil && content.Dialog
    w.screen = w.guest.FullScreen()
    w.videoInput = w.guest.VideoInput()

    call("videoInput", strconv.FormatBool(w.videoInput))

    call("frameMode", strconv.FormatBool(w.fixed), strconv.FormatBool(w.screen), num(w.dialogID))
    call("set", "::choiceBarWidth", num(pm.ChoiceBarWidth))
    w.updateIcon()

    if w.Theme != "native" {
        prepareCaption(w.Theme, w.dpi)
    }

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
    )

    label := guestCaption

    if w.translatesMenu(w.guest.Menu) {
        label = w.label
    }

    for i, menu := range w.guest.Menu {
        name := call(
            "topMenu",
            num(i),
            label(menu.Label),
            strconv.FormatBool(menu.RightAligned()),
        )

        w.fillMenu(name, menu.Children, label)
    }

    w.toolbar()
    w.paintToolbarBackground()

    if w.guest.StandardDialogs && !w.guest.InBrowser() {
        call("hostImport", w.label("Import…"))
    }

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

// paintToolbarBackground uses the guest's own nested toolbar borders when
// available. A resize can change the strip without recreating any buttons.
func (w *window) paintToolbarBackground() {
    if w.Theme == "native" {
        return
    }

    marks := w.guest.ToolbarMarks()

    if slices.Equal(marks, w.toolMarks) {
        return
    }

    w.toolMarks = marks

    call("toolbarBackground", strconv.FormatBool(len(marks) != 0))

    if len(marks) != 0 {
        paintMarks(".tools.background", marks)
    }
}

// toolbar lays out the original PM buttons and reserves enough frame
// width for the last one, including controls created after startup.
func (w *window) toolbar() {
    const labelRGB = 0x000000 // Black text on an owner-drawn toolbar button.

    height := w.guest.ToolbarHeight()
    view := w.guest.Browser()
    extent := 0

    for _, button := range w.guest.Buttons {
        extent = max(extent, button.X + button.W)
    }

    call("toolbarSize", num(height), num(extent), strconv.FormatBool(view != nil))

    for _, button := range w.guest.Buttons {
        data := w.guest.Image.ButtonIcon(button.Resource)

        if button.Face != nil {
            data = button.Face
        }

        art := buttonImage(data, w.dpi)
        muted := ""

        if data != nil && w.Theme != "native" && call("tk", "windowingsystem") == "aqua" {
            muted = buttonImage(disabledIcon(data), w.dpi)
        }

        if button.Label != "" && button.OwnerDraw {
            if w.vectorText && w.Theme != "native" &&
                (w.warpOutlines || pmfont.Default.Metrics().Source == "Workplace Sans") {
                art = ""
            } else {
                art = photo(w.painter.Draw(pmfont.Default, button.Label, labelRGB, w.dpi, button.W))
            }
        }

        call(
            "toolbarButton",
            num(button.Handle),
            num(button.Command),
            num(button.X),
            num(height - button.Y - button.H),
            num(button.W),
            num(button.H),
            art,
            muted,
            button.Label,
            strconv.FormatBool(button.OwnerDraw),
            strconv.FormatBool(button.Face != nil),
        )
    }

    if view != nil {
        entry, field := view.Entry, view.Field

        call(
            "browserTools",
            w.label("Drives…"),
            w.label("Import…"),
            num(entry.X),
            num(height - entry.Y - entry.H),
            num(entry.W),
            num(entry.H),
            num(field.X + field.W),
            num(view.Caption.X),
            num(view.Caption.W),
        )
    }
}

// fillMenu installs command IDs under parent using the same label function
// throughout the tree. It tracks entries for later enabled and checked updates.
func (w *window) fillMenu(parent string, items []pm.Menu, label func(string) string) {
    for _, item := range items {
        if item.Label == "" {
            call(parent, "add", "separator")

            continue
        }

        name := call(
            "menuItem",
            parent,
            num(item.ID),
            label(item.Label),
            strconv.FormatBool(len(item.Children) > 0),
        )

        if len(item.Children) > 0 {
            w.fillMenu(name, item.Children, label)

            if item.DefaultID != 0 {
                call("defaultMenuItem", name, num(item.DefaultID))
            }
        }

        w.menuIDs = append(w.menuIDs, item.ID)
        w.menuLabels[item.ID] = item.Label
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

        if exists && before != item.Label {
            call("setItemLabel", num(item.ID), guestCaption(item.Label))

            w.menuLabels[item.ID] = item.Label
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

    //closing a modal window can destroy its interpreter and all its timers
    if m.Busy() {
        call("after", "1", "post resume")
    } else if delay := m.WakeDelay(); delay > 0 {
        call("wakeAfter", num(delay))
    }

    w.paintFrame()

    if width, height := m.TakeClientSize(); width > 0 && height > 0 && !w.fixed && !w.screen {
        call("sizeDocument", num(width), num(height))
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
    }

    w.showNotifications()
}

// paintFrame updates one active Tk surface. A new startup dialog may need
// its owner painted before the dialog itself is made visible.
func (w *window) paintFrame() {
    m := w.guest

    if w.frameID != m.FrameHandle() ||
        w.menuHandle != m.MenuHandle() ||
        w.dialogID != m.DialogHandle() ||
        w.fixed != m.FixedDialog() ||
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
    if !slices.Equal(m.Buttons, w.buttons) {
        if m.InBrowser() {
            for _, b := range w.buttons {
                call("destroy", ".tools.b" + num(b.Handle))
            }

            w.buttons = slices.Clone(m.Buttons)

            w.toolbar()
        } else {
            w.controls()
        }
    }

    w.paintToolbarBackground()

    title := m.Title()

    if w.Theme == "warp4" {
        const (
            captionInk = 0xffffff // White Warp 4 title text.
            titleLimit = 4096     // Clip excessively long titles in logical PM pixels.
        )

        key := stripKey{pmfont.Caption, title, captionInk, w.dpi, titleLimit}

        if w.caption != key {
            if w.outlineFamily(key) != "" {
                call("set", "::outlineTitle", "1")
            } else {
                call("set", "::outlineTitle", "0")
                w.textStrip("warpCaption", key)
            }

            w.caption = key

            call("paintTitle")
        }
    }

    call("setTitle", title)
    w.updateClientPointer()

    for _, id := range w.menuIDs {
        enabled, checked := m.MenuState(id)

        call("setItem", num(id), strconv.FormatBool(enabled), strconv.FormatBool(checked))
    }

    for _, b := range m.Buttons {
        call("enableButton", num(b.Handle), strconv.FormatBool(!m.Disabled[b.Handle]))
    }

    worker := !m.Modal() && m.FrameHandle() != m.HostFrame()

    w.surface.video = w.videoInput

    w.surface.render(m.DisplayDrawing(), w.dpi, worker)
    w.renderClient()
    w.renderTool()
}

// updateClientPointer applies the current PM pointer independently of the
// image and dialog layers, keeping hover changes out of the paint path.
func (w *window) updateClientPointer() {
    m := w.guest

    call(
        "clientPointer",
        strconv.FormatBool(m.PointerHidden()),
        strconv.FormatBool(m.TracksClientPointer()),
        m.ResizeCursor(),
    )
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
    names := w.guest.Documents()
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

    if name == "" || strings.ContainsAny(name, "\\/:") {
        return ""
    }

    return "C:\\" + name
}
