package pm

import (
    "fmt"
    "image"
    "slices"

    "pmanywhere/internal/chrome"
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

// Button describes a guest toolbar control. Activate its Handle through
// Machine.ToolbarButton or Machine.ToolbarKey so duplicate IDs remain valid.
type Button struct {
    Face           *image.RGBA     // Legacy logical bitmap. ToolbarSurface also replays scalable text.
    OwnerDraw      bool            // BS_USERBUTTON requests owner-drawn presentation.
    Highlighted    bool            // Current pressed state from tracking or BM_SETHILITE.
    Default        bool            // BS_DEFAULT reserves the outer rim for the default indicator.
    NoPointerFocus bool            // BS_NOPOINTERFOCUS keeps the active editor on a pointer press.
    Disabled       bool            // The button or an ancestor is disabled.
    Handle         int             // Window handle used by WinEnableWindow.
    Resource       int             // RT_BITMAP identifier in the guest image, zero for a text button.
    Label          string          // Window text supplied by the guest for a text button.
    Command        int             // QWS_ID of this control. A menu can use the same ID.
    X, Y           int             // Lower-left corner in toolbar pixels.
    W, H           int             // Size requested by the guest in WinCreateWindow.
    Clip           image.Rectangle // Envelope of visible local pels. Zero spans the original face.
    region         *buttonRegion   // Immutable revision when the envelope contains covered pels.
    surface        *ClientView     // Immutable BN_PAINT revision, including retained runs and marks.
}

// Drawing describes the last WinDrawBitmap destination in client pixels.
// The host may retain the immutable source while drawing or scaling it.
type Drawing struct {
    Image   image.Image // Original GPI bitmap.
    X, Y    int         // Top-left destination, converted from PM coordinates.
    W, H    int         // Destination size, which may differ from the source size.
    Stretch bool        // The guest requested DBM_STRETCH.
    Opaque  bool        // The producer has verified every pixel is fully opaque.
    video   *diveImage  // Source association of a visible DIVE transfer, if any.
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
    sliderLabels                    map[pair]string      // Scale text by slider handle and increment.
    sliderTicks                     map[pair]int         // Tick length in pels, with SMA_SETALLTICKS as the default.
    workerFrame                     bool                 // Temporary PM window owned by a cooperative worker.
    entries                         map[int]*multiline   // Text buffers for WC_MLE controls.
    surface                         *rasterSurface       // Active offscreen or full-window GPI target.
    frameFlags                      int                  // Standard frame decorations outside the virtual client.
    previous                        *Presentation        // Suspended frame in the same guest process.
    sender                          *Presentation        // Active frame at the start of a synchronous cross-frame message.
    bandSurface                     *image.RGBA          // Mutable only during the current execution slice.
    paintClips                      []paintClip          // Application clips suspended by WinBeginPaint.
    overlay                         pictureOverlay       // Reversible GPI operations above the guest's image child.
    floating                        int                  // Modeless tool belonging to the active document.
    bandTarget                      int                  // Child window receiving incremental WinDrawBitmap calls.
    buttonPaint                     *buttonPaint         // Active owner-drawn control, scoped to its callback.
    buttonImages                    buttonBitmapCache    // Immutable BS_BITMAP surfaces by module and ID.
    ecs                             bool                 // eComStation uses the lighter dialog surface of its frame.
    warp3                           bool                 // Warp 3 uses bound notebooks even when an application requests Warp 4 tabs.
    manualFrame                     bool                 // The application assembles a WC_FRAME and its children itself.
    owners                          map[int]int          // Owners explicitly supplied to WinCreateWindow.
    systemClasses                   map[int]int          // Numeric class atoms retained after subclassing.
    pointers                        map[int]guestPointer // Snapshots of caller-owned GPI bitmaps.
    pointerCopies                   map[int]pointerCopy  // Process-wide resource copies indexed by slot and ID.
    resourceShape                   int                  // Tagged source of the last decoded RT_POINTER.
    resourceArtwork                 pointerArtwork       // Cached cursor in original PM pels.
    frameHWND, clientHWND, menuHWND int                  // Unique PM handles for this frame.
    desktopWindow                   int                  // Unframed HWND_DESKTOP child projected as the current client.
    hotWindow                       int                  // Child that received the last WM_MOUSEMOVE.
    paintSerial                     uint64               // Updated by guest paint calls to skip idle motion frames.

    Context                  *ContextMenu // Most recent WinPopupMenu request, until selection or dismissal.
    loadedMenus              map[int][]Menu
    defaults                 map[int]int // Default item by PM menu handle.
    pointer                  pair        // Last pointer position in PM desktop coordinates.
    pressed                  int         // Push button currently drawn with a depressed bevel.
    buttonOrigin             int         // Enabled button under the initial press, or zero elsewhere.
    buttonTool               int         // Capturing tool or frame strip, or a null handle for the main client.
    pressPart                int         // Spin half or scrollbar command. Zero for a push button.
    trackingButton           bool        // Includes presses that began outside every push button.
    sliderDrag               int         // WC_SLIDER that owns the captured pointer.
    caret                    cursor
    activeWindow             int  // Frame activated by WinSetActiveWindow, if still open.
    clientOwner              int  // Explicit owner for frame commands.
    hasCaret                 bool // A PM text client can hide its insertion point between paints.
    checks                   map[int]int
    controls                 map[int]*standardControl // Standard controls created by WinCreateWindow.
    forwardedKeys            map[event]bool           // Active WM_CHAR sends to owners, including nested combo boxes.
    selectedTimer            pair                     // Matching timer for the current Get/Peek request.
    windowTimers             map[pair]windowTimer     // WM_TIMER deadlines by HWND and timer ID.
    timerSerial              int
    dismissed                *dismissedWindows // Hidden caller-owned templates in the process.
    dialogItems              []dialogItem
    templateWindow           bool // The current client is itself a DLGTEMPLATE root, even without children.
    dialogResult             int  // Full ULONG reply across WinDismissDlg and a later WinProcessDlg.
    modal                    *modalDialog
    viewer                   *helpWindow // Independent IPF document with no suspended LX program.
    find                     *findWindow // Independent Workplace Shell search with no guest CPU.
    containers               map[int]*containerView
    books                    map[int]*notebook
    pages                    map[int][]dialogItem
    spins                    map[int]*spinControl
    accels                   map[int]int          // Frame HWND to accelerator table handle.
    tables                   map[int][]byte       // Packed OS/2 ACCELTABLE records.
    frameTables              map[int]bool         // Local resource tables, true once assigned to this frame.
    fonts                    map[pair]pmfont.Face // Presentation parameter or logical font by PS and set ID.
    marks                    map[int][]Mark
    inversions               inverseRegions // DB_DESTINVERT updates in PM device coordinates.
    positions                map[int]pair
    markCount                int
    pendingClientPosition    positionChange // Host resize delivered on the next guest turn.
    pendingLayout, formatted bool           // Coalesce WM_UPDATEFRAME until the guest yields.
    Menu                     []Menu         // Top-level entries in the active frame menu.
    MenuRevision             uint64         // Changes when the guest replaces a frame menu caption.
    Buttons                  []Button       // Toolbar layout in creation order.
    Disabled                 map[int]bool   // Control state keyed by HWND.
    ResourceID               int            // Frame ID shared by RT_MENU and RT_POINTER.
    resourceModule           int            // HMODULE for the frame or dialog resource ID.
    missingDialogIcon        bool           // The dialog template ID has no matching RT_POINTER.
    Drawing                  *Drawing       // Most recent client paint. Nil denotes a blank client.

    enumerations  map[int]*windowEnumeration // Frozen top-to-bottom snapshots.
    parents       map[int]int                // HWND hierarchy within this session.
    origins       map[int]pair               // Bottom-left positions relative to parent windows.
    icons         []IconRun                  // Copied pointer artwork, ordered by paint.
    planes        map[int]IconRun            // Selected pointer planes per off-screen bitmap.
    Labels        []TextRun                  // Text emitted by character-based GPI drawing calls.
    fixedEdit     *fixedCells                // Pending direct replacement of one fixed-width row.
    classes       map[string]windowClass     // Process-wide WinRegisterClass definitions.
    fields        map[int]windowFields       // Application bytes belong to a single HWND.
    fieldBytes    int                        // Bytes allocated for this presentation's window data.
    procs         map[int]int                // Installed window procedure for each HWND.
    regions       map[int]image.Rectangle    // Device bounds of each GPI region.
    bands         map[int][]image.Rectangle  // Disjoint rectangles for nonrectangular regions.
    cachedSpaces  map[int]windowPS           // Borrowed window PS handles and system clips.
    clipRevision  uint64                     // Geometry revision for cached PS visibility.
    cacheFree     []int                      // Reuse PM cache handles across redraws.
    sparePS       *graphicsSpace             // One cleared micro PS, local to this presentation.
    psSerial      uint64                     // Distinguish consecutive loans of the same handle.
    spaces        map[int]*graphicsSpace     // Extended GPI state, allocated on first use.
    pictureBudget pictureBudget              // Retained segments across this presentation's spaces.
    palettes      map[int][]int              // Guest RGB entries with high-byte palette flags.
    devices       map[int]int                // Device context type per DevOpenDC handle.
    recorders     map[int]*metafilePage      // Drawing orders keyed by open metafile DC.
    windowDCs     map[int]bool               // Windows with an explicit WinOpenWindowDC call.
    values        map[pair]int               // System styles and private presentation state.
    children      map[pair]int               // Child HWND by parent and control ID.
    sizes         map[int]pair               // Window dimensions in pixels.
    titles        map[int]string
    bitmaps       map[int]image.Image // Live GPI bitmap handles.
    bitmapDepths  map[int]int         // Guest depth survives conversion to writable host pixels.
    bitmapSizes   map[int]pair        // Optional HBITMAP dimensions in tenths of a millimeter.
    destroying    map[int]bool        // Guards against recursive WM_DESTROY.
    attributes    map[int]int         // PM menu flags keyed by command ID.
    dialogs       []Dialog
    queue         []queuedMessage
    windowQueues  map[int]int          // HWND to creating thread's HMQ when several PM threads share a frame.
    workerSeen    map[int]uint64       // Last inspected posting serial for each secondary HMQ.
    startupSize   uint64               // Synthetic startup WM_SIZE serial until the first explicit resize.
    queueSerial   uint64               // Monotonic post order even when several QMSG times are equal.
    queueSeen     uint64               // Last post visible to an inspection by WinGetMsg or WinPeekMsg.
    queueWait     messageFilter        // Active WinGetMsg or WinWaitMsg filter while the PM thread sleeps.
    moveFrame     bool                 // Unconsumed SWP_MOVE for a manually positioned desktop frame.
    clientRequest pair                 // Pending logical client size requested by a PM window.
    visibility    map[int]bool         // WinSetVisibleRegionNotify subscriptions and their last enabled state.
    updates       map[int]windowUpdate // Pending PM damage survives removal of WM_PAINT.
    serial        int                  // Last handle assigned by next.
    inks          map[int]int          // Current foreground color per presentation space.
    scrollbars    map[int]scrollbar    // WC_SCROLLBAR ranges, positions and thumb proportions.
    thumbDrag     *scrollDrag          // Captured arrow, page or thumb of the vertical frame control.
    choiceDrag    *scrollDrag          // Capture in one list box or an expanded combo list.
    upperInset    int                  // Last WM_FORMATFRAME height before a strip detaches for full screen.
    restoreBars   int                  // Combined bar height before the frame detached its controls.
    fullScreen    bool                 // A borderless frame has requested the entire desktop.
    pointerLevel  int                  // Outstanding WinShowPointer hide calls, clamped at zero.
    pointerShape  int                  // Last HPOINTER assigned by WinSetPointer.
    windows       windowState
    dragModifiers int            // KC_SHIFT, KC_CTRL and KC_ALT while captured.
    dragBorder    []Mark         // Temporary WinTrackRect overlay, independent of guest drawing.
    dragTarget    int            // Window that accepted the current primary-button drag.
    gesture       primaryGesture // A delivered physical press can outlive a change in capture.
    capture       int            // Mouse capture within the guest window tree.
    focus         int            // HWND that receives keyboard input.
    focusRevision uint64         // Distinguishes a deliberate NULLHANDLE request during activation.
    popupFocus    int            // Live focus target before entering a guest popup chain.
    pendingFocus  int            // Sibling HWND requested before the current callback returns.
    inputFocus    int            // Pending input target for the next protected PM turn.
    changingFocus bool           // A synchronous WM_FOCUSCHANGE pair is in progress.
}

// defaultClientWidth and defaultClientHeight are the initial dimensions in
// logical pixels until the guest or host requests a different size.
const (
    defaultClientWidth  = chrome.ClientWidth
    defaultClientHeight = chrome.ClientHeight
)

// newPresentation initializes the first frame, client area and message queue.
func newPresentation() *Presentation {
    initialSize := pair{defaultClientWidth, defaultClientHeight}

    return &Presentation{
        sliderLabels:  make(map[pair]string),
        sliderTicks:   make(map[pair]int),
        owners:        make(map[int]int),
        systemClasses: make(map[int]int),
        pointers:      make(map[int]guestPointer),
        pointerCopies: make(map[int]pointerCopy),
        frameHWND:     frame,
        clientHWND:    client,
        menuHWND:      menu,
        loadedMenus:   make(map[int][]Menu),
        defaults:      make(map[int]int),
        controls:      make(map[int]*standardControl),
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
        bitmapSizes:  make(map[int]pair),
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

// ToolbarHeight returns the visible upper frame strip height in logical PM
// pels. A modal client cannot inherit the owning frame's controls.
func (p *Presentation) ToolbarHeight() int {
    return p.sizes[p.toolbarHandle()][1]
}

// FrameInfo identifies a standard PM frame in the host's window list.
type FrameInfo struct {
    Handle int
    Title  string // The guest caption of this frame, independent of child controls.
}

// Frames lists open standard frames in most recently active order. A modal
// dialog or editable toolbar field cannot replace its owner's caption.
func (p *Presentation) Frames() []FrameInfo {
    var frames []FrameInfo

    for current := p; current != nil; current = current.previous {
        handle := current.frameHWND
        frames = append(frames, FrameInfo{Handle: handle, Title: current.hostCaption()})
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

    return p.hostCaption()
}

// hostCaption ignores a temporary dialog in the current presentation.
// An unframed surface uses the current title of its own top-level HWND.
func (p *Presentation) hostCaption() string {
    if p.desktopWindow != nullHandle {
        return p.titles[p.desktopWindow]
    }

    return p.titles[p.frameHWND]
}

// post routes an asynchronous event to its frame. A plain WM_PAINT from
// layout or input supersedes any smaller invalidation for the same window.
func (p *Presentation) post(e event) {
    at := p.pointer

    if e[0] != nullHandle {
        p = p.messageFrame(e[0])
    }

    if e[1] == paint && p.liveWindow(e[0]) {
        p.invalidateAll(e[0])
    }

    p.enqueue(e, at)
}

// enqueue coalesces paints and quits before checking the queue budget.
// An existing paint can still cover a larger area when the queue is full.
func (p *Presentation) enqueue(e event, at pair) {
    p.enqueueFor(e, at, nullHandle)
}

// enqueueFor preserves the target HMQ for posts without a window. The
// default queue's thread messages use the same route as host requests.
func (p *Presentation) enqueueFor(e event, at pair, target int) {
    if target == pmQueue {
        target = nullHandle
    }

    if e[1] == paint || e[1] == quit {
        for _, old := range p.queue {
            if old.event == e && old.target == target {
                return
            }
        }
    }

    check(len(p.queue) < maxQueuedMessages, "message queue full")

    p.queueSerial++

    item := stampMessage(e, at, p.queueSerial)
    item.target = target
    p.queue = append(p.queue, item)
}

// noSizeMessage marks the absence of a queued size. Queue serials start at one.
const noSizeMessage = 0

// discardInitialSize retires only an unobserved startup notification.
// Other WM_SIZE messages, including guest posts, keep their position.
func (p *Presentation) discardInitialSize() {
    if p.startupSize > p.queueSeen {
        for i, message := range p.queue {
            if message.serial == p.startupSize {
                p.queue = slices.Delete(p.queue, i, i + 1)

                break
            }
        }
    }

    p.startupSize = noSizeMessage
}

// resize queues a host resize and returns its WM_SIZE serial. The first
// host size can be superseded by a guest request before the queue is read.
func (p *Presentation) resize(w, h int) uint64 {
    if len(p.visibility) > 0 && p.sizes[p.frameHWND] != (pair{w, h}) {
        p.changeVisibility(p.frameHWND, false)

        defer p.changeVisibility(p.frameHWND, true)
    }

    change, ready := p.layoutSurface(w, h)

    if !ready {
        return noSizeMessage
    }

    p.post(change)

    serial := p.queueSerial

    p.post(event{p.clientHWND, paint})

    return serial
}

// layoutSurface reserves the standard frame bars and packs the old and new
// client sizes into WM_SIZE. A custom frame defers its own client layout.
func (p *Presentation) layoutSurface(w, h int) (event, bool) {
    p.sizes[p.frameHWND] = pair{w, h}

    p.layoutActionBar(p.frameHWND, 0, h, w)

    if p.formatted {
        p.pendingLayout = true

        return event{}, false
    }

    side, strip := p.frameScrollInsets(w, h)
    w -= side
    h -= strip

    if bar := p.verticalControl(); bar != nullHandle {
        p.origins[bar] = pair{w, strip}
        p.sizes[bar] = pair{side, h}
        p.thumbDrag = nil
    }

    if bottom := p.horizontalControl(); bottom != nullHandle {
        p.origins[bottom] = pair{}
        p.sizes[bottom] = pair{w, strip}
        p.origins[p.clientHWND] = pair{0, strip}
        p.thumbDrag = nil
    }

    old := p.sizes[p.clientHWND]
    p.sizes[p.clientHWND] = pair{w, h}

    return event{p.clientHWND, size, old[0] | old[1] << wordBits, w | h << wordBits}, true
}

// ValidClientSize checks the drawing bounds for an explicit host resize.
func ValidClientSize(extent image.Point) bool {
    return extent.X > 0 && extent.X <= maxSurfaceAxis &&
        extent.Y > 0 && extent.Y <= maxSurfaceAxis &&
        extent.X * extent.Y <= maxSurfacePixels
}

// SetInitialClientSize applies a host-selected size after initial guest
// layout. Ordinary PM resize messages reach the guest. Any subsequent
// request made by the guest while handling them takes precedence.
func (m *Machine) SetInitialClientSize(extent image.Point) error {
    if !ValidClientSize(extent) {
        return fmt.Errorf("invalid initial client dimensions")
    }

    if m.Presentation == nil || m.clientHWND == nullHandle || m.FixedDialog() ||
        m.DesktopClient() || m.FullScreen() || m.Modal() {
        return nil
    }

    m.clientRequest = pair{extent.X, extent.Y}

    return m.Resize(extent.X, extent.Y)
}

// Resize fits the guest client and any frame scrollbar into the logical
// host area and sends WM_SIZE and WM_PAINT. Invalid extents return an error.
// A dialog or an unframed desktop window owns its dimensions in PM.
func (m *Machine) Resize(w, h int) error {
    if w < 1 || h < 1 || w > maxSurfaceAxis || h > maxSurfaceAxis {
        return fmt.Errorf("invalid window size")
    }

    if m.FixedDialog() || m.DesktopClient() {
        return nil
    }

    if m.manualFrame && !m.formatted && m.pendingClientPosition.window == nullHandle {
        m.pendingClientPosition = m.trackPosition(m.clientHWND)
    }

    m.resize(w, h)

    return m.Run()
}

// Command delivers a menu or dialog button ID to the guest window
// procedure. Default buttons notify their owners in both modal and modeless
// dialog frames, just as they do on a pointer click.
func (m *Machine) Command(id int) error {
    if m.Context != nil {
        return m.contextCommand(id)
    }

    if m.standardDialogFrame() {
        handle := m.children[pair{m.clientHWND, id}]
        button := m.controls[handle]

        if button != nil && button.pushButton() {
            if m.windowDisabled(handle) || button.Style & wsVisible == 0 {
                return nil
            }

            m.postControl(m.pushNotification(button.dialogItem, false))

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
    if msg == wmAdjustWindowPos && m.procs[hwnd] == nullPointer {
        switch m.systemClasses[hwnd] {
            case wcEntryField:
                return m.adjustEntryPosition(hwnd, a)

            case wcListBox:
                return m.adjustListPosition(hwnd, a)
        }
    }

    if (msg == wmHScroll || msg == wmVScroll || msg == wmInitMenu) && m.procs[hwnd] == nullPointer &&
        m.systemClasses[hwnd] == wcFrame {
        return m.frameMessage(params{hwnd, msg, a, b})
    }

    if msg == wmQueryBorderSize && m.procs[hwnd] == nullPointer {
        return m.queryFrameBorder(hwnd, a)
    }

    if m.procs[hwnd] == nullPointer &&
        (msg == wmChar && m.dialogKey(hwnd, a, b) || msg == wmSetAccelTable || msg == wmQueryAccelTable) {
        if m.systemClasses[hwnd] == wcFrame {
            return m.frameMessage(params{hwnd, msg, a, b})
        }

        return m.defaultMessage(params{hwnd, msg, a, b}, false)
    }

    if msg == wmFocusChange && m.procs[hwnd] == nullPointer {
        return m.defaultFocusChange(hwnd, a, b)
    }

    if m.procs[hwnd] == nullPointer &&
        (msg == wmMouseMove || msg == wmControlPointer || msg == wmHitTest) {
        if msg == wmHitTest && m.systemClasses[hwnd] == wcStatic {
            return m.staticHit(hwnd)
        }

        return m.defaultMessage(params{hwnd, msg, a, b}, false)
    }

    if m.procs[hwnd] == nullPointer && m.systemClasses[hwnd] == wcFrame && m.childFrame(hwnd) != nil {
        return m.childFrameMessage(hwnd, msg, a, b)
    }

    if hwnd == m.frameHWND && m.procs[hwnd] == nullPointer &&
        (msg == command || msg == wmSysCommand || msg == hmQueryKeys ||
            msg == updateFrame || msg == queryFrameCtlCount || msg == formatFrame) {
        return m.defaultFrame(hwnd, msg, a, b)
    }

    if msg == wmHelp && m.procs[hwnd] == nullPointer {
        return m.defaultHelp(hwnd, a, b)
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

    if m.procs[hwnd] == nullPointer &&
        (m.systemClasses[hwnd] == wcContainer && (msg == wmContextMenu || msg == wmButton1Click) ||
            m.books[hwnd] != nil && msg == wmContextMenu) {
        return m.defaultMessage(params{hwnd, msg, a, b}, false)
    }

    if book := m.books[hwnd]; book != nil &&
        msg >= bkmCalcPageRect && msg <= bkmQueryPageInfo {
        return m.bookMessage(book, msg, a, b)
    }

    if spin := m.spins[hwnd]; spin != nil &&
        msg >= spbmQueryLimits && msg <= spbmSetCurrentValue {
        return m.spinMessage(hwnd, spin, msg, a, b)
    }

    //stock children created with WinCreateWindow have no guest subclass
    if m.procs[hwnd] == nullPointer && (m.systemClasses[hwnd] == wcMLE ||
        m.systemClasses[hwnd] == wcSlider || m.systemClasses[hwnd] == wcButton) {
        return m.defaultMessage(params{hwnd, msg, a, b}, false)
    }

    if m.procs[hwnd] == nullPointer {
        if value, ok := m.stockControlMessage(hwnd, msg, a, b); ok {
            return value
        }
    }

    if _, ok := m.loadedMenus[hwnd]; ok &&
        (msg >= mmInsertItem && msg <= mmQueryItemRect ||
            msg == mmQueryDefaultItemID || msg == mmSetDefaultItemID) {
        return m.menuMessage(hwnd, msg, a, b)
    }

    if hwnd != nullHandle && hwnd == m.menuHWND {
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
    Align     int             // Horizontal GPI alignment, including TA_CENTER and TA_RIGHT.
    Color     int             // GPI color index at paint time.
    resolved  int             // Optional RGB value plus one so black differs from an unset color.
    Font      pmfont.Face     // Font at paint time, before subsequent PS changes.
    clipWidth int             // Pixels available to the right of Left. Zero is unbounded.
    clip      image.Rectangle // Logical clip within a child or entry. Empty keeps the whole strip.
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
        Text:   m.graphicsString(hwnd, raw),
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
        at[1] += metrics.Width(run.Text)
    } else {
        at[0] += metrics.Width(run.Text)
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

    if len(p.Labels) >= maxWindowLabels && p.fixedEdit == nil {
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

    p.retainText(run, true)

    if underline {
        p.underline(run, 0, run.Font.Metrics().Width(run.Text))
    }
}

// retainText records visible PM text in device order. A complete overpaint
// can replace an earlier draw of the same glyphs. An update outside the PS
// clip contributes no ink, even if the guest redraws the entire line.
func (p *Presentation) retainText(run TextRun, complete bool) {
    space := run.Window
    run.Window = p.drawingWindow(space)
    visible, covered := p.textCoverage(space, run)

    if !visible {
        return
    }

    p.paintSerial++

    edit := p.fixedEdit
    p.fixedEdit = nil
    complete = complete && covered

    if complete && edit != nil && p.restoreFixedRow(edit, space, run) {
        return
    }

    if complete && p.replaceGlyphs(space, run) {
        return
    }

    if len(p.Labels) < maxWindowLabels {
        p.Labels = append(p.Labels, run)
    }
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
