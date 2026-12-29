package pm

import (
    "fmt"
    "image"

    "pmanywhere/internal/pmfont"
)

// frame and the related constants identify built-in PM windows and message numbers.
const (
    frame  = 256
    client = 257
    menu   = 258

    create   = 1
    destroy  = 2
    size     = 7
    command  = 32
    paint    = 35
    closeMsg = 41
    quit     = 42
)

// Menu is one OS/2 menu resource entry. A tilde marks the mnemonic.
type Menu struct {
    ID         int    // Command ID, or the submenu ID for a parent.
    Label      string // CP850 text decoded to UTF-8. Empty for separators.
    Children   []Menu // Entries in resource order.
    DefaultID  int    // Default command of a conditional cascade, or zero.
    style      int    // MIS flags from the MENUITEM record.
    submenu    int    // Window handle assigned when the owner queries the cascade.
    data       int    // Owner-defined hItem value.
    attributes int    // Per-instance MIA flags for a menu loaded by WinLoadMenu.
}

// Button links a toolbar control to its bitmap resource and WM_COMMAND ID.
type Button struct {
    Face      *image.RGBA // Complete immutable surface drawn by the guest during BN_PAINT.
    OwnerDraw bool        // BS_USERBUTTON requests owner-drawn presentation.
    Handle    int         // Window handle used by WinEnableWindow.
    Resource  int         // RT_BITMAP identifier in the guest image, zero for a text button.
    Label     string      // Window text supplied by the guest for a text button.
    Command   int         // ID to deliver through Machine.Command.
    X, Y      int         // Lower-left corner in toolbar pixels.
    W, H      int         // Size requested by the guest in WinCreateWindow.
}

// Drawing describes the last WinDrawBitmap destination in client pixels.
// The host may retain the immutable source while drawing or scaling it.
type Drawing struct {
    Image   image.Image // Original GPI bitmap.
    X, Y    int         // Top-left destination, converted from PM coordinates.
    W, H    int         // Destination size, which may differ from the source size.
    Stretch bool        // The guest requested DBM_STRETCH.
    Opaque  bool        // The producer has verified every pixel is fully opaque.
}

// Dialog contains a decoded WinMessageBox caption and body for the host.
type Dialog struct {
    Title string
    Text  string
}

// event stores HWND, message ID, MPARAM1 and MPARAM2 in QMSG order.
type event [4]int

// pair holds a compound handle key or a width and height in client pixels.
type pair [2]int

// visibleLevel and initialCursorLevel are PM hide counts. A newly created
// insertion point stays hidden until its owner calls WinShowCursor.
const (
    visibleLevel       = 0
    initialCursorLevel = 1
)

// cursor is the insertion point in PM coordinates, relative to its owner.
type cursor struct {
    window, x, y, width, height int
    style                       int // CURSOR_FRAME, CURSOR_HALFTONE and CURSOR_FLASH bits.
    hideLevel                   int // SV_CURSORLEVEL, including nested WinShowCursor calls.
}

// Presentation stores the PM state of one guest frame. Hosts inspect its controls
// after Run returns and send changes through the Machine event methods.
type Presentation struct {
    sliderLabels                    map[pair]string       // Scale text by slider handle and increment.
    sliderTicks                     map[pair]int          // Tick length in pels, with SMA_SETALLTICKS as the default.
    workerFrame                     bool                  // Temporary PM window owned by a cooperative worker.
    entries                         map[int]*multiline    // Text buffers for WC_MLE controls.
    surface                         *rasterSurface        // Active offscreen or full-window GPI target.
    frameFlags                      int                   // Standard frame decorations outside the virtual client.
    previous                        *Presentation         // Suspended frame in the same guest process.
    sender                          *Presentation         // Active frame at the start of a synchronous cross-frame message.
    bandSurface                     *image.RGBA           // Mutable only during the current execution slice.
    clipSessions                    map[int][]clipSession // Temporary visible regions from WinGetClipPS.
    paintClips                      []paintClip           // Application clips suspended by WinBeginPaint.
    overlay                         pictureOverlay        // Reversible GPI operations above the guest's image child.
    floating                        int                   // Modeless tool belonging to the active document.
    bandTarget                      int                   // Child window receiving incremental WinDrawBitmap calls.
    buttonPaint                     *buttonPaint          // Active owner-drawn control, scoped to its callback.
    ecs                             bool                  // eComStation uses the lighter dialog surface of its frame.
    warp3                           bool                  // Warp 3 uses bound notebooks even when an application requests Warp 4 tabs.
    manualFrame                     bool                  // The application assembles a WC_FRAME and its children itself.
    owners                          map[int]int           // Owners explicitly supplied to WinCreateWindow.
    systemClasses                   map[int]int           // Numeric class atoms retained after subclassing.
    pointers                        map[int][]byte        // POINTERINFO for indirect guest pointers.
    frameHWND, clientHWND, menuHWND int                   // Unique PM handles for this frame.
    hotWindow                       int                   // Child that received the last WM_MOUSEMOVE.
    paintSerial                     uint64                // Updated by guest paint calls to skip idle motion frames.

    Context                  *ContextMenu // Most recent WinPopupMenu request, until selection or dismissal.
    loadedMenus              map[int][]Menu
    defaults                 map[int]int // Default item by PM menu handle.
    pointer                  pair        // Last pointer position in PM desktop coordinates.
    pressed                  int         // Push button currently drawn with a depressed bevel.
    buttonOrigin             int         // Enabled button under the initial press, or zero elsewhere.
    buttonTool               int         // Modeless frame tracking this press, or zero for the main client.
    spinStep                 int         // Pressed half of a WC_SPINBUTTON. Zero for a push button.
    trackingButton           bool        // Includes presses that began outside every push button.
    sliderDrag               int         // WC_SLIDER that owns the captured pointer.
    caret                    cursor
    activeWindow             int  // Frame activated by WinSetActiveWindow, if still open.
    clientOwner              int  // Explicit owner for frame commands.
    hasCaret                 bool // A PM text client can hide its insertion point between paints.
    checks                   map[int]int
    controls                 map[int]*standardControl // Standard controls created by WinCreateWindow.
    popupTimers              map[int]popupTimer       // Pending hover timers for popups and PM controls.
    objectTimers             map[pair]objectTimer     // WM_TIMER deadlines by object window and timer ID.
    timerSerial              int
    dialogItems              []dialogItem
    modal                    *modalDialog
    viewer                   *helpWindow // Independent IPF document with no suspended LX program.
    containers               map[int]*containerView
    books                    map[int]*notebook
    pages                    map[int][]dialogItem
    spins                    map[int]*spinControl
    accels                   map[int]int          // Frame HWND to accelerator table handle.
    tables                   map[int][]byte       // Packed OS/2 ACCELTABLE records.
    frameTables              map[int]bool         // Local resource tables, true once assigned to this frame.
    fonts                    map[pair]pmfont.Face // Presentation parameter or logical font by PS and set ID.
    marks                    map[int][]Mark
    positions                map[int]pair
    markCount                int
    pendingLayout, formatted bool         // Coalesce WM_UPDATEFRAME until the guest yields.
    Menu                     []Menu       // Top-level entries in the active frame menu.
    MenuRevision             uint64       // Changes when the guest replaces a frame menu caption.
    Buttons                  []Button     // Toolbar layout in creation order.
    Disabled                 map[int]bool // Control state keyed by HWND.
    ResourceID               int          // Frame ID shared by RT_MENU and RT_POINTER.
    missingDialogIcon        bool         // The dialog template ID has no matching RT_POINTER.
    Drawing                  *Drawing     // Most recent client paint. Nil denotes a blank client.

    enumerations  map[int][]int             // Snapshot of child HWNDs for WinGetNextWindow.
    parents       map[int]int               // HWND hierarchy within this session.
    origins       map[int]pair              // Bottom-left positions relative to parent windows.
    icons         []IconRun                 // Copied pointer artwork, ordered by paint.
    planes        map[int]IconRun           // Selected pointer planes per off-screen bitmap.
    Labels        []TextRun                 // Text emitted by character-based GPI drawing calls.
    classes       map[string]windowClass    // Process-wide WinRegisterClass definitions.
    fields        map[int]windowFields      // Application bytes belong to a single HWND.
    fieldBytes    int                       // Bytes allocated for this presentation's window data.
    procs         map[int]int               // Installed window procedure for each HWND.
    regions       map[int]image.Rectangle   // Device bounds of each GPI region.
    bands         map[int][]image.Rectangle // Disjoint rectangles for nonrectangular regions.
    spaces        map[int]*graphicsSpace    // Extended GPI state, allocated on first use.
    pictureBudget pictureBudget             // Retained segments across this presentation's spaces.
    palettes      map[int][]int             // Guest RGB entries with high-byte palette flags.
    devices       map[int]int               // Device context type per DevOpenDC handle.
    recorders     map[int]*metafilePage     // Drawing orders keyed by open metafile DC.
    windowDCs     map[int]bool              // Windows with an explicit WinOpenWindowDC call.
    values        map[pair]int              // System styles and private presentation state.
    children      map[pair]int              // Child HWND by parent and control ID.
    sizes         map[int]pair              // Window dimensions in pixels.
    titles        map[int]string
    bitmaps       map[int]image.Image // Live GPI bitmap handles.
    bitmapDepths  map[int]int         // Guest depth survives conversion to writable host pixels.
    destroying    map[int]bool        // Guards against recursive WM_DESTROY.
    attributes    map[int]int         // PM menu flags keyed by command ID.
    dialogs       []Dialog
    queue         []event
    clientRequest pair                 // Pending logical client size requested by a subscribed PM frame.
    visibility    map[int]bool         // WinSetVisibleRegionNotify subscriptions and their last enabled state.
    updates       map[int]windowUpdate // Pending PM damage survives removal of WM_PAINT.
    serial        int                  // Last handle assigned by next.
    inks          map[int]int          // Current foreground color per presentation space.
    scrollbars    map[int]scrollbar    // WC_SCROLLBAR ranges, positions and thumb proportions.
    thumbDrag     *scrollDrag          // Captured arrow, page or thumb of the vertical frame control.
    choiceDrag    *scrollDrag          // Capture in one list box or an expanded combo list.
    restoreBars   int                  // Combined bar height before the frame detached its controls.
    fullScreen    bool                 // A borderless frame has requested the entire desktop.
    pointerLevel  int                  // Outstanding WinShowPointer hide calls, clamped at zero.
    pointerShape  int                  // Last HPOINTER assigned by WinSetPointer.
    windows       windowState
    dragModifiers int    // KC_SHIFT, KC_CTRL and KC_ALT while captured.
    dragBorder    []Mark // Inverted outline above the latest directory paint.
    dragTarget    int    // Window that accepted the current primary-button drag.
    capture       int    // Mouse capture within the guest window tree.
    focus         int    // HWND that receives keyboard input.
    pendingFocus  int    // Sibling HWND requested before the current callback returns.
}

// defaultClientWidth and defaultClientHeight are the initial dimensions in
// logical pixels until the guest or host requests a different size.
const (
    defaultClientWidth  = 640
    defaultClientHeight = 420
)

// newPresentation initializes the first frame, client area and message queue.
func newPresentation() *Presentation {
    initialSize := pair{defaultClientWidth, defaultClientHeight}

    return &Presentation{
        sliderLabels:  make(map[pair]string),
        sliderTicks:   make(map[pair]int),
        owners:        make(map[int]int),
        systemClasses: make(map[int]int),
        pointers:      make(map[int][]byte),
        frameHWND:     frame,
        clientHWND:    client,
        menuHWND:      menu,
        loadedMenus:   make(map[int][]Menu),
        defaults:      make(map[int]int),
        controls:      make(map[int]*standardControl),
        popupTimers:   make(map[int]popupTimer),
        checks:        make(map[int]int),
        accels:        make(map[int]int),
        tables:        make(map[int][]byte),
        frameTables:   make(map[int]bool),

        fonts:      make(map[pair]pmfont.Face),
        marks:      make(map[int][]Mark),
        positions:  make(map[int]pair),
        planes:     make(map[int]IconRun),
        scrollbars: make(map[int]scrollbar),
        inks:       make(map[int]int),

        origins:      make(map[int]pair),
        parents:      make(map[int]int),
        classes:      make(map[string]windowClass),
        fields:       make(map[int]windowFields),
        procs:        map[int]int{},
        updates:      make(map[int]windowUpdate),
        regions:      make(map[int]image.Rectangle),
        bands:        make(map[int][]image.Rectangle),
        spaces:       make(map[int]*graphicsSpace),
        palettes:     make(map[int][]int),
        devices:      make(map[int]int),
        windowDCs:    make(map[int]bool),
        values:       map[pair]int{},
        children:     map[pair]int{},
        sizes:        map[int]pair{frame: initialSize, client: initialSize},
        titles:       map[int]string{},
        bitmaps:      map[int]image.Image{},
        bitmapDepths: make(map[int]int),
        destroying:   map[int]bool{},

        serial:     512,
        focus:      client,
        Disabled:   map[int]bool{},
        attributes: map[int]int{},
    }
}

// next assigns a session-local handle. IDs below 512 are reserved for core windows.
func (p *Presentation) next() int {
    p.serial++

    check(p.serial < 65536, "PM handle limit")

    return p.serial
}

// ToolbarHeight fits the tallest button with its original PM bottom margin
// mirrored at the top. PMApp creates the toolbar before formatting the frame.
func (p *Presentation) ToolbarHeight() int {
    height := 0

    for _, b := range p.Buttons {
        height = max(height, b.H + 2 * b.Y)
    }

    return height
}

// FrameInfo identifies a standard PM frame in the host's window list.
type FrameInfo struct {
    Handle int
    Title  string // Current address when available, otherwise the window title.
}

// Frames lists open standard frames in most recently active order.
func (p *Presentation) Frames() []FrameInfo {
    var frames []FrameInfo

    for current := p; current != nil; current = current.previous {
        title := current.Title()

        if entry, _ := current.browserWindows(); entry != 0 && current.titles[entry] != "" {
            title = current.titles[entry]
        }

        frames = append(frames, FrameInfo{Handle: current.frameHWND, Title: title})
    }

    return frames
}

// FrameHandle returns the active standard frame's unique session handle.
func (p *Presentation) FrameHandle() int {
    return p.frameHWND
}

// ActivateFrame selects a live presentation between guest calls. All frames
// share a process, handle sequence and virtual drive. A stale handle leaves
// the current frame unchanged.
func (m *Machine) ActivateFrame(handle int) bool {
    if m.frameHWND == handle {
        return true
    }

    if m.modal != nil || m.workerFrame {
        return m.HostFrame() == handle
    }

    for parent := m.Presentation; parent.previous != nil; parent = parent.previous {
        next := parent.previous

        if next.frameHWND != handle {
            continue
        }

        parent.previous = next.previous
        next.previous = m.Presentation
        next.serial = m.serial
        next.timerSerial = m.timerSerial
        m.Presentation = next

        return true
    }

    return false
}

// HasPreviousFrame reports whether closing this frame can return to another
// guest window without ending the session.
func (p *Presentation) HasPreviousFrame() bool {
    return p.previous != nil
}

// Title returns the latest frame caption supplied by the guest.
func (p *Presentation) Title() string {
    if p.modal != nil && p.modal.frame != 0 {
        return p.titles[p.modal.frame]
    }

    return p.titles[p.frameHWND]
}

// post routes an asynchronous event to its frame. A plain WM_PAINT from
// layout or input supersedes any smaller invalidation for the same window.
func (p *Presentation) post(e event) {
    if e[0] != nullHandle {
        p = p.messageFrame(e[0])
    }

    if e[1] == paint && p.liveWindow(e[0]) {
        p.invalidateAll(e[0])
    }

    p.enqueue(e)
}

// enqueue coalesces paints and quits before checking the queue budget.
// An existing paint can still cover a larger area when the queue is full.
func (p *Presentation) enqueue(e event) {
    if e[1] == paint || e[1] == quit {
        for _, old := range p.queue {
            if old == e {
                return
            }
        }
    }

    check(len(p.queue) < maxQueuedMessages, "message queue full")

    p.queue = append(p.queue, e)
}

// resize reserves the standard frame bars before packing the old and new
// client sizes into WM_SIZE. The shared corner belongs to neither control.
func (p *Presentation) resize(w, h int) {
    if len(p.visibility) > 0 && p.sizes[p.frameHWND] != (pair{w, h}) {
        p.changeVisibility(p.frameHWND, false)

        defer p.changeVisibility(p.frameHWND, true)
    }

    if p.formatted {
        p.sizes[p.frameHWND] = pair{w, h}
        p.pendingLayout = true

        return
    }

    p.sizes[p.frameHWND] = pair{w, h}

    bottom := p.horizontalControl()
    strip := 0

    if bottom != nullHandle {
        strip = min(systemValue(svCyHScroll), max(0, h - 1))
        h -= strip
        p.thumbDrag = nil
    }

    if bar := p.verticalControl(); bar != nullHandle {
        width := min(systemValue(svCxVScroll), max(0, w - 1))
        w -= width
        p.origins[bar] = pair{w, strip}
        p.sizes[bar] = pair{width, h}
        p.thumbDrag = nil
    }

    if bottom != nullHandle {
        p.origins[bottom] = pair{}
        p.sizes[bottom] = pair{w, strip}
        p.origins[p.clientHWND] = pair{0, strip}
    }

    old := p.sizes[p.clientHWND]
    p.sizes[p.clientHWND] = pair{w, h}

    p.post(event{p.clientHWND, size, old[0] | old[1] << wordBits, w | h << wordBits})
    p.post(event{p.clientHWND, paint})
}

// Resize fits the guest client and any frame scrollbar into the logical
// host area and sends WM_SIZE and WM_PAINT. Invalid extents return an error.
func (m *Machine) Resize(w, h int) error {
    if w < 1 || h < 1 || w > maxSurfaceAxis || h > maxSurfaceAxis {
        return fmt.Errorf("invalid window size")
    }

    if len(m.dialogItems) > 0 {
        return nil
    } // Fixed dialog units are independent of the host frame.

    m.resize(w, h)

    return m.Run()
}

// Command delivers a menu, toolbar, or dialog button ID to the guest window
// procedure. Default buttons notify their owners in both modal and modeless
// dialog frames, just as they do on a pointer click.
func (m *Machine) Command(id int) error {
    if m.Context != nil {
        return m.contextCommand(id)
    }

    if m.standardDialogFrame() {
        handle := m.children[pair{m.clientHWND, id}]
        button := m.controls[handle]

        if button != nil && button.Class == wcButton &&
            button.Style & buttonKindMask == bsPushButton {
            if m.Disabled[handle] || button.Style & wsVisible == 0 {
                return nil
            }

            m.post(event{button.owner, command, id, cmdSrcPushButton})

            return m.Run()
        }
    }

    // Direct WC_BUTTON IDs notify their PM parent. PMApp buttons whose
    // IDs encode translated menu commands follow the client menu path.
    for _, b := range m.Buttons {
        parent := m.parents[b.Handle]

        if b.Command == id && m.children[pair{parent, id}] == b.Handle {
            if m.Disabled[b.Handle] {
                return nil
            }

            m.post(event{parent, command, id, cmdSrcPushButton})

            return m.Run()
        }
    }

    target := m.commandTarget()
    message := command

    if items, i := findMenuItem(&m.Menu, id, true); i >= 0 {
        message = (*items)[i].message()

        if message == wmSysCommand && target == m.clientHWND {
            target = m.frameHWND
        }
    }

    m.post(event{target, message, id, cmdSrcMenu})

    return m.Run()
}

// Quit sends SC_CLOSE to secondary frames and WM_CLOSE to ordinary clients.
// Subclassed frames can hide or release their own resources before dismissal.
func (m *Machine) Quit() error {
    if track := m.windows.tracking; track != nil {
        track.done, track.cancel = true, true
    }

    if m.modal != nil && m.modal.modeless {
        m.post(event{m.modal.frame, wmSysCommand, scClose})
    } else {
        m.post(event{m.commandTarget(), closeMsg})
    }

    return m.Run()
}

// send processes control, menu and Help Manager requests locally or re-enters
// a guest window procedure. Unlike post, it immediately returns the result.
func (m *Machine) send(hwnd, msg, a, b int) int {
    if hwnd == m.frameHWND && m.procs[hwnd] == nullPointer &&
        (msg == wmSysCommand || msg == hmQueryKeys) {
        return m.defaultFrame(hwnd, msg, a, b)
    }

    if msg >= helpMessageFirst && msg <= helpMessageLast {
        if h := m.services.help[hwnd]; h != nil {
            return m.helpMessage(h, msg, a, b)
        }
    }

    if bar, ok := m.scrollbars[hwnd]; ok &&
        (msg >= sbmSetScrollbar && msg <= sbmQueryRange ||
            msg == sbmSetThumbSize || m.procs[hwnd] == 0) {
        return m.scrollMessage(hwnd, msg, a, b, bar)
    }

    if m.systemClasses[hwnd] == wcContainer &&
        msg >= cmAllocDetailFieldInfo && msg <= cmMoveTree {
        return m.containerMessage(hwnd, msg, a, b)
    }

    if m.systemClasses[hwnd] == wcContainer && msg == wmContextMenu && m.procs[hwnd] == nullPointer {
        return m.containerContext(hwnd, a)
    }

    if book := m.books[hwnd]; book != nil &&
        msg >= bkmCalcPageRect && msg <= bkmQueryStatusLineText {
        return m.bookMessage(book, msg, a, b)
    }

    if spin := m.spins[hwnd]; spin != nil &&
        msg >= spbmQueryLimits && msg <= spbmSetCurrentValue {
        return m.spinMessage(hwnd, spin, msg, a, b)
    }

    //stock children created with WinCreateWindow have no guest subclass
    if m.procs[hwnd] == nullPointer && (m.systemClasses[hwnd] == wcMLE || m.systemClasses[hwnd] == wcSlider) {
        return m.defaultMessage(params{hwnd, msg, a, b}, false)
    }

    if c := m.controls[m.controlTarget(hwnd)]; c != nil {
        if value, ok := m.controlMessage(c, msg, a, b); ok {
            return value
        }
    }

    if len(m.dialogItems) > 0 {
        switch msg {
            case bmClick:
                if item, ok := m.activeDialogItem(hwnd); ok && item.Class == wcButton {
                    return m.clickDialogButton(item)
                }

            case bmSetCheck:
                m.checks[hwnd] = a & 3

                return 1 // BM_SETCHECK

            case bmQueryCheck:
                return m.checks[hwnd]

            case lmInsertItem:
                if b != 0 {
                    m.titles[hwnd] = m.text(b)
                }

                return 0 // LM_INSERTITEM

            case lmDeleteAll:
                m.titles[hwnd] = ""

                return 1
        }
    }

    if _, ok := m.loadedMenus[hwnd]; ok &&
        (msg >= mmInsertItem && msg <= mmQueryItemRect ||
            msg == mmQueryDefaultItemID || msg == mmSetDefaultItemID) {
        return m.menuMessage(hwnd, msg, a, b)
    }

    if hwnd == m.menuHWND {
        if msg >= mmInsertItem && msg <= mmIsItemValid &&
            msg != mmQueryItemAttr && msg != mmSetItemAttr {
            return m.menuMessage(hwnd, msg, a, b)
        }

        key := a & wordMask
        attr := m.attributes[key]

        switch msg {
            case mmSetItemAttr:
                m.attributes[key] = attr &^ (b & wordMask) | b >> wordBits

                return 1

            case mmQueryItemAttr:
                return attr & b
        }

        return 0
    }

    return m.invoke(m.procs[hwnd], hwnd, msg, a, b)
}

// TakeDialogs returns the guest message boxes in display order.
func (p *Presentation) TakeDialogs() []Dialog {
    dialogs := p.dialogs
    p.dialogs = nil

    return dialogs
}

// MenuState reports the enabled and checked bits of a PM menu item.
func (p *Presentation) MenuState(id int) (enabled, checked bool) {
    flags := p.attributes[id]

    if p.Context != nil {
        if sub, i := findMenuItem(&p.Context.Items, id, true); i >= 0 {
            flags = (*sub)[i].attributes
        }
    }

    return flags & miaDisabled == 0, flags & miaChecked != 0
}

// TextRun records a string and the bottom of its cell in a window's local coordinate system.
type TextRun struct {
    Window    int
    X, Y      int
    Text      string
    Align     int         // Horizontal GPI alignment, including TA_CENTER and TA_RIGHT.
    Color     int         // GPI color index at paint time.
    resolved  int         // Optional RGB value plus one so black differs from an unset color.
    Font      pmfont.Face // Font at paint time, before subsequent PS changes.
    clipWidth int         // Pixels available to the right of Left. Zero is unbounded.
}

// Width returns the visible glyph strip width in logical pixels.
func (r TextRun) Width() int {
    left, right := r.Font.Overhang()
    width := left + r.Font.Metrics().Width(r.Text) + right

    if r.clipWidth > 0 {
        return min(width, r.clipWidth)
    }

    return width
}

// drawText captures explicitly sized text, advances the pen and returns the
// byte count. The font and baseline survive later edits to the guest buffer.
func (m *Machine) drawText(hwnd, point, length, data int, underscore bool) int {
    if length < 0 || length > maxGPITextBytes || length != 0 && data == nullPointer {
        return gpiAltError
    }

    if length == 0 {
        return length
    }

    at := m.positions[hwnd]

    if point != nullPointer {
        at = m.gpiPoint(point)
    }

    y := 0
    face := m.gpiFace(hwnd)
    metrics := face.Metrics()

    switch m.values[pair{hwnd, psTextAlignY}] {
        case textTop:
            y -= metrics.Height() // TA_TOP

        case textHalf:
            y -= metrics.Height() / 2 // TA_HALF

        case textBottom: // TA_BOTTOM

        default:
            y -= metrics.Descent // TA_NORMAL_VERT and TA_BASE
    }

    raw := m.read(data, length)

    run := TextRun{
        Window: hwnd,
        Y:      y,
        Text:   decode(raw),
        Align:  m.values[pair{hwnd, psTextAlignX}],
        Font:   face,
    }

    m.applyTextColor(&run)

    underline := underscore || face.Underscore
    draw, ok := m.retainOrder(hwnd, graphicOrder{
        kind:       orderText,
        start:      at,
        text:       &run,
        underscore: underline,
    })

    if !ok {
        return gpiAltError
    }

    if draw {
        m.outputText(run, at, underline)
    }

    if face.Vertical {
        at[1] += metrics.Measure(raw)
    } else {
        at[0] += metrics.Measure(raw)
    }

    m.positions[hwnd] = at

    return length
}

// outputText places a captured run at the current view's device baseline.
func (p *Presentation) outputText(run TextRun, at pair, underline bool) {
    position, visible := p.outputPoint(run.Window, at)

    if !visible {
        return
    }

    run.X += position[0]
    run.Y += position[1]

    if page := p.metafileOutput(run.Window); page != nil {
        page.text(run, underline)

        return
    }

    if len(p.Labels) >= maxWindowLabels {
        return
    }

    if space := p.spaces[run.Window]; space != nil && space.segments.mode & retainOnly != 0 {
        size := p.sizes[p.drawingWindow(run.Window)]

        if size[0] > 0 && size[1] > 0 &&
            (run.Left() >= size[0] || run.Left() + run.Width() <= 0 ||
                run.Y >= size[1] || run.Y + run.Font.Metrics().Height() <= 0) {
            return
        }
    }

    p.paintSerial++

    p.retainText(run)

    if underline {
        p.underline(run, 0, run.Font.Metrics().Width(run.Text))
    }
}

// retainText routes a copy to the destination window. The caller still
// needs the original presentation space for the underline and its color.
func (p *Presentation) retainText(run TextRun) {
    run.Window = p.drawingWindow(run.Window)
    p.Labels = append(p.Labels, run)
}

// applyTextColor snapshots the character bundle color before the guest
// can animate a palette or restore a different presentation space.
func (p *Presentation) applyTextColor(run *TextRun) {
    h := run.Window
    run.Color = p.primitiveInk(h, charPrimitive)

    if s := p.spaces[h]; s != nil && s.attrs[charPrimitive - 1].mask & 1 != 0 {
        run.resolved = p.resolveColor(h, run.Color) + 1
    }
}

// underline uses the same baseline and alignment as the GPI text. For a
// mnemonic the interval covers only its glyph, relative to the full string.
func (p *Presentation) underline(r TextRun, left, right int) {
    metrics := r.Font.Metrics()
    y := r.Y + metrics.Descent - metrics.Underline()
    margin, _ := r.Font.Overhang()
    x := r.Left() + margin

    p.mark(r.Window, x + left, y, x + right, y + metrics.UnderlineSize(), r.Color, false)
}

// Left resolves horizontal alignment once in logical pixels, including
// odd-width centered text that would otherwise land between device pixels.
func (r TextRun) Left() int {
    margin, _ := r.Font.Overhang()
    x := r.X - margin

    switch r.Align {
        case 3:
            return x - r.Font.Metrics().Width(r.Text) / 2

        case 4:
            return x - r.Font.Metrics().Width(r.Text)
    }

    return x
}
