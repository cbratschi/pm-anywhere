package desktop

import (
    "slices"

    pm "pmanywhere/runtime"
)

// noDialog is the DialogHandle value for a document without a dialog client.
const noDialog = 0

// documentWindow retains a standard PM frame and its own native input queue.
// A dialog temporarily replaces the interpreter without creating a document.
type documentWindow struct {
    window     *window
    view       *pm.Presentation // Standard frame to paint while a sibling owns the guest.
    interp     uintptr
    temporary  bool // The initial interpreter is reused by Run and VP2.
    disconnect func()
}

// openDocument builds the active frame in the selected interpreter. A sibling
// inherits the calling window's scale and opens next to its caption. Guest
// layout errors are returned before the first visible paint.
func (s *nativeSession) openDocument(m *pm.Machine, opts Options, temporary bool, bounds string) error {
    w := &window{
        Options: opts,
        guest:   m,
        audio:   &s.audio,
    }
    s.documentWindow = documentWindow{
        window:    w,
        view:      m.Presentation,
        interp:    activeInterpreter(),
        temporary: temporary,
    }

    defer s.remember()

    w.updateScale()
    call("buildWindow")
    w.controls()

    if err := w.fitInitialPicture(); err != nil {
        return err
    }

    w.refresh()

    if w.dialogHost() == nil {
        if bounds != "" {
            call("set", "::documentAnchor", bounds)
        }

        showApplication()
    }

    if m.InBrowser() {
        s.disconnect = installMouseNavigation()
    }

    return nil
}

// fitInitialPicture gives an image client its requested drawing area before
// the first visible frame. A guest may have subtracted its toolbar and status
// bar from the initial size even though Tk packs both outside the canvas.
// Return any guest layout error without mapping an incomplete window.
func (w *window) fitInitialPicture() error {
    m := w.guest

    if w.fixed || w.screen || m.Busy() || m.Drawing == nil || !m.TracksImagePointer() {
        return nil
    }

    width := (number(call("winfo", "reqwidth", ".paper.view")) * logicalDPI + w.dpi / 2) / w.dpi
    height := (number(call("winfo", "reqheight", ".paper.view")) * logicalDPI + w.dpi / 2) / w.dpi
    client := m.Canvas()

    if client == nil || width == client.Width && height == client.Height {
        return nil
    }

    if err := m.Resize(width, height); err != nil {
        return err
    }

    call("set", "::currentSize", num(width) + " " + num(height))

    return nil
}

// closeDocument releases the native resources of one frame. Its siblings
// keep using the same machine, virtual drive and handle table.
func (d documentWindow) closeDocument() {
    const noOwners = 0 // Unwind the entire stack of suspended dialogs.

    selectInterpreter(d.interp)

    if d.disconnect != nil {
        d.disconnect()
    }

    d.window.closeOwners(noOwners)
    d.window.surface.layer.close()
    call("wm", "withdraw", ".")

    if d.temporary {
        deleteInterpreter(activeInterpreter())
    }
}

// nextDocumentEvent polls each document fairly. Do not change the active
// presentation while a worker is running or the guest owns a dialog.
func (s *nativeSession) nextDocumentEvent() string {
    const (
        active     = 0   // The current document precedes the inactive windows.
        activeOnly = 1   // Only the running presentation can service events.
        noWait     = "0" // Poll Tk without blocking the other queues.
    )

    m := s.window.guest
    count := len(s.others) + 1

    if m.Busy() || m.DialogHandle() != noDialog || m.HostFrame() != m.FrameHandle() {
        count = activeOnly
    }

    for range count {
        index := s.cursor % count
        s.cursor = index + 1
        current := s.documentWindow

        if index != active {
            current = s.others[index - 1]
        }

        selectInterpreter(current.interp)

        event := call("nextEvent", noWait)

        if event == "" {
            continue
        }

        if index != active {
            if !m.ActivateFrame(current.window.frameID) {
                continue
            }

            s.others[index - 1], s.documentWindow = s.documentWindow, current

            s.window.bindGuest()
        }

        return event
    }

    return ""
}

// shareDocumentOptions applies the active host preference to every sibling
// without changing guest activation order. Restore the input interpreter
// and file callbacks even if the host rejects a preference.
func (s *nativeSession) shareDocumentOptions(setting string) error {
    if len(s.others) == 0 {
        return nil
    }

    var event []string
    var scale string

    switch setting {
        case "theme":
            event = []string{setting, s.window.Theme}

        case "language":
            event = []string{setting, s.window.Language}

        case "scale":
            scale = call("set", "::pmPercent")
            event = []string{setting}

        default:
            return nil
    }

    m := s.window.guest
    active, interp := m.Presentation, activeInterpreter()

    defer func() {
        m.Presentation = active

        selectInterpreter(interp)
        s.window.bindGuest()
    }()

    //each restyled menu needs the complete list from the active presentation
    s.listed = nil

    for _, sibling := range s.others {
        m.Presentation = sibling.view

        selectInterpreter(sibling.interp)

        if scale != "" {
            call("set", "::pmPercent", scale)
        }

        if err := sibling.window.dispatch(event); err != nil {
            return err
        }

        sibling.window.paintFrame()
    }

    return nil
}

// frameMenu rebuilds the system menu's document list in activation order.
// A window keeps its own selection even when a sibling was active last.
func (w *window) frameMenu(frames []pm.FrameInfo) {
    const singleDocument = 1 // Omit the switcher for the only remaining frame.

    call("clearFrameEntries")

    if len(frames) <= singleDocument {
        return
    }

    for i, item := range frames {
        call("frameEntry", num(item.Handle), num(i + 1), item.Title)
    }

    call("set", "::activeFrame", num(w.frameID))
}

// syncFrameMenus updates addresses and closed handles without recreating a
// sibling's toolbar or discarding a partially typed address.
func (s *nativeSession) syncFrameMenus() {
    if len(s.others) == 0 && len(s.listed) == 0 {
        return
    }

    m := s.window.guest

    if m.DialogHandle() != noDialog || m.HostFrame() != m.FrameHandle() {
        return
    }

    var frames []pm.FrameInfo

    if len(s.others) != 0 {
        frames = m.Frames()
    }

    if slices.Equal(frames, s.listed) {
        return
    }

    s.listed = frames

    defer selectInterpreter(activeInterpreter())

    s.window.frameMenu(frames)

    for _, other := range s.others {
        selectInterpreter(other.interp)
        other.window.frameMenu(frames)
    }
}

// refreshDocument maps a newly created standard frame to a separate native
// window. Closing or selecting a sibling restores its own existing widgets.
// It returns the initialization error if a new interpreter cannot be created.
func (s *nativeSession) refreshDocument() error {
    defer s.syncFrameMenus()

    w := s.window
    m := w.guest

    if w.frameID == m.FrameHandle() || w.dialogID != noDialog ||
        m.DialogHandle() != noDialog || m.HostFrame() != m.FrameHandle() ||
        !m.HasPreviousFrame() && len(s.others) == 0 {
        w.refresh()

        return nil
    }

    frames := m.Frames()
    remains := slices.ContainsFunc(frames, func(f pm.FrameInfo) bool {
        return f.Handle == w.frameID
    })

    for index, other := range s.others {
        if other.window.frameID != m.FrameHandle() {
            continue
        }

        if remains {
            s.others[index] = s.documentWindow
        } else {
            s.others = slices.Delete(s.others, index, index + 1)

            s.closeDocument()
        }

        s.documentWindow = other

        selectInterpreter(s.interp)
        s.window.bindGuest()
        s.window.refresh()
        call("wm", "deiconify", ".")
        call("raise", ".")
        activateWindow()

        return nil
    }

    if !remains {
        w.refresh()

        return nil
    }

    bounds := call("mappedFrameBounds")
    scale := call("set", "::pmPercent")
    interp, err := newWindowInterpreter()

    if err != nil {
        return err
    }

    s.others = append(s.others, s.documentWindow)

    selectInterpreter(interp)
    call("set", "::pmPercent", scale)

    return s.openDocument(m, w.Options, true, bounds)
}
