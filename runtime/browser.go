package pm

import (
    "bytes"
    "fmt"
    "image"
    "image/draw"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// These IDs are defined by PMApp and File Browser's FBWINDOW.PAS. Resolve
// HWNDs through their parents on every request because controls can be rebuilt.
const (
    toolbarID        = 10
    statusID         = 11
    addressCaptionID = 100 // Clickable Address label on the main toolbar.
    addressID        = 101
    entryID          = 100
    filePaneID       = 0xffffffff
    fileHScrollID    = 200 // Horizontal bar in column mode.
    fileVScrollID    = 201 // Vertical bar in the document pane.
)

// ControlBox describes a PM child relative to its parent. The lower-left
// coordinates and the caption come from WinCreateWindow and WinSetWindowPos.
type ControlBox struct {
    X, Y, W, H int
    Text       string
}

// controlBox limits uninitialized geometry before handing it to a host.
func (p *Presentation) controlBox(parent, id int) ControlBox {
    h := p.children[pair{parent, id}]
    pos, sz := p.origins[h], p.sizes[h]

    if sz[0] < 1 ||
        sz[0] > maxSurfaceAxis ||
        sz[1] < 1 ||
        sz[1] > 512 ||
        pos[0] < 0 ||
        pos[0] > maxSurfaceAxis ||
        pos[1] < 0 ||
        pos[1] > 512 {
        return ControlBox{}
    }

    return ControlBox{pos[0], pos[1], sz[0], sz[1], p.titles[h]}
}

// BrowserView describes File Browser's current PM controls and GPI text.
// Coordinates use the host's top-left origin in unscaled client pixels.
// Text comes from the guest's paint calls, never from a host directory scan.
type BrowserView struct {
    HoverWindow                   int // PM handle awaiting a pointer timer, or zero.
    HoverDelay                    int // Minimum time to the next tick, in milliseconds.
    HoverSerial                   int // Token invalidated on timer restart.
    Address                       string
    Caption, Field, Entry         ControlBox // PMApp label and editable address control.
    Status                        []string
    TreeWidth, TreeTop            int        // Left frame-control width and tree input origin.
    Scroll                        ControlBox // Live WC_SCROLLBAR in top-left client coordinates.
    ScrollDelay                   int        // Repeat interval in milliseconds while pressed.
    ScrollMarks                   []Mark     // Above the owner-drawn text and icons.
    Marks, ToolMarks, StatusMarks []Mark
    Outline                       []Mark // Clipped destination inversion above the repainted file list.
    StatusText, ToolText          []TextRun
    Popup                         *PopupView
    Tip                           *PopupView  // Non-activating guest window above a clipped tree label.
    Fields                        []FieldView // Editable standard controls within the client.
    Split                         int         // Width of the file information area, zero for a full-width viewer.
    Runs                          []TextRun
    Icons                         []IconRun // Pointer resource crops painted alongside the text.
}

// browserWindows locates the navigation field and the main owner-drawn pane.
func (p *Presentation) browserWindows() (entry, body int) {
    bar := p.children[pair{p.frameHWND, toolbarID}]
    combo := p.children[pair{bar, addressID}]

    return p.children[pair{combo, entryID}], p.children[pair{p.clientHWND, filePaneID}]
}

// InBrowser reports whether a File Browser frame has completed construction.
func (m *Machine) InBrowser() bool {
    entry, body := m.browserWindows()

    return entry != 0 && body != 0 && m.ResourceID == 1000 && !m.destroying[body]
}

// Browser collects the most recent paint of the client and its visible child
// surfaces. Status text can be painted twice when PMApp centers a cell.
func (m *Machine) Browser() *BrowserView {
    if !m.InBrowser() {
        return nil
    }

    entry, body := m.browserWindows()
    status := m.children[pair{m.frameHWND, statusID}]
    view := &BrowserView{Address: m.titles[entry], Split: m.origins[body][0]}
    bar := m.children[pair{m.frameHWND, toolbarID}]
    view.Caption, view.Field = m.controlBox(bar, addressCaptionID), m.controlBox(bar, addressID)
    width, height := m.sizes[m.clientHWND][0], m.sizes[m.clientHWND][1]
    panel, title, tree := m.treeWindows()
    left := m.origins[m.clientHWND][0]

    if tree != 0 {
        view.TreeWidth = left
        view.TreeTop = height - m.sizes[tree][1]
        view.Marks = offsetMarks(view.Marks, m.marks[panel], 0, 0)
        view.Marks = offsetMarks(view.Marks, m.marks[title], 0, 0)
        view.Marks = offsetMarks(view.Marks, m.marks[tree], 0, view.TreeTop)
    }

    view.Popup = m.popupView()
    scroll := m.fileBar()
    view.Scroll = scroll.bounds
    view.ScrollDelay = scroll.bar.delay
    view.ScrollMarks = scroll.childMarks(m.controlFace())

    if h := m.treeTip(); h != 0 && view.Popup == nil && m.Context == nil {
        view.Tip = m.popupLayer(h)
    }

    if timer, ok := m.popupTimers[m.hotWindow]; ok && view.Popup == nil && m.Context == nil {
        view.HoverWindow = m.hotWindow
        view.HoverDelay = max(16, timer.delay)
        view.HoverSerial = timer.serial
    }

    combo := m.parents[entry]
    caption := m.children[pair{bar, addressCaptionID}]
    view.Entry = m.controlBox(combo, entryID)
    view.Entry.X += view.Field.X
    view.Entry.Y += view.Field.Y
    view.ToolMarks = offsetMarks(nil, m.marks[bar], 0, 0)

    for _, h := range []int{caption, combo} {
        pos := m.origins[h]
        view.ToolMarks = offsetMarks(view.ToolMarks, m.marks[h], pos[0], m.ToolbarHeight() - pos[1] - m.sizes[h][1])
    }

    view.StatusMarks = m.marks[status]
    view.Marks = offsetMarks(view.Marks, m.marks[m.clientHWND], left, 0)
    view.Marks = offsetMarks(
        view.Marks,
        m.marks[body],
        left + view.Split,
        height - m.sizes[body][1] - m.origins[body][1],
    )

    if m.dragTarget == body {
        view.Outline = offsetMarks(
            nil,
            m.dragBorder,
            left + view.Split,
            height - m.sizes[body][1] - m.origins[body][1],
        )
    }

    var treeText []TextRun

    for _, line := range m.Labels {
        if line.Window == caption {
            line.X += view.Caption.X
            line.Y = m.ToolbarHeight() - view.Caption.Y - line.Y - line.Font.Metrics().Height()

            //keep the last draw at each origin because focus and hover repaint the caption in place
            replaced := false

            for i, old := range view.ToolText {
                if old.X == line.X && old.Y == line.Y && old.Text == line.Text {
                    view.ToolText[i] = line
                    replaced = true

                    break
                }
            }

            if !replaced {
                view.ToolText = append(view.ToolText, line)
            }

            continue
        }

        if line.Window == status {
            if line.Text != "" && (len(view.Status) == 0 || view.Status[len(view.Status) - 1] != line.Text) {
                view.Status = append(view.Status, line.Text)
                line.Y = m.sizes[status][1] - line.Y - line.Font.Metrics().Height()
                view.StatusText = append(view.StatusText, line)
            }

            continue
        }

        if tree != 0 && (line.Window == tree || line.Window == title) {
            line.Y = height - line.Y - line.Font.Metrics().Height()

            right := min(left, m.sizes[line.Window][0])
            top := height - m.sizes[line.Window][1]

            if line.Color != 0xcccccc &&
                line.Y >= top &&
                line.Y + line.Font.Metrics().Height() <= height &&
                line.Left() >= 0 &&
                line.Left() < right {
                line.clipWidth = right - line.Left()
                treeText = append(treeText, line)
            }

            continue
        }

        if line.Window == m.clientHWND && view.Split == 0 {
            continue
        }

        h := line.Window

        for depth := 0; h != m.clientHWND && h > 1 && depth < 16; depth++ {
            if m.destroying[h] {
                h = 0

                break
            }

            origin := m.origins[h]
            line.X += origin[0]
            line.Y += origin[1]
            h = m.parents[h]
        }

        if h != m.clientHWND {
            continue
        }

        line.Y = height - line.Y - line.Font.Metrics().Height()

        if line.Y >= -16 && line.Y < height && line.X >= -maxSurfaceAxis && line.X < width {
            line.X += left
            view.Runs = append(view.Runs, line)
        }
    }

    m.drawControls(view, width + left, height)

    view.Runs = append(view.Runs, treeText...)

    var treeIcons []IconRun

    for _, icon := range m.icons {
        if tree != 0 && icon.Window == tree {
            icon.Y = height - icon.Y - icon.H

            bounds := image.Rect(0, view.TreeTop, min(left, m.sizes[tree][0]), height)
            rect := image.Rect(icon.X, icon.Y, icon.X + icon.W, icon.Y + icon.H).Intersect(bounds)

            if !rect.Empty() {
                icon.Source = rect.Sub(image.Pt(icon.X, icon.Y)).
                    Add(icon.Source.Min).
                    Intersect(icon.Source)
                icon.X, icon.Y = rect.Min.X, rect.Min.Y
                icon.W, icon.H = rect.Dx(), rect.Dy()
                treeIcons = append(treeIcons, icon)
            }

            continue
        }

        if icon.Window == body {
            icon.X += m.origins[body][0]
            icon.Y += m.origins[body][1]
        } else if icon.Window != m.clientHWND || view.Split == 0 {
            continue
        }

        icon.Y = height - icon.Y - icon.H

        if icon.Y + icon.H > 0 && icon.Y < height && icon.X >= 0 && icon.X < width {
            icon.X += left
            view.Icons = append(view.Icons, icon)
        }
    }

    view.Icons = append(view.Icons, treeIcons...)

    return view
}

// fileBar maps File Browser's document scrollbar to the visible pane. Text
// viewers scroll vertically. A directory in column view scrolls horizontally.
func (p *Presentation) fileBar() scrollTarget {
    _, body := p.browserWindows()
    pos, size := p.origins[body], p.sizes[body]
    left := p.origins[p.clientHWND][0] + pos[0]
    top := p.sizes[p.clientHWND][1] - pos[1] - size[1]
    vertical := p.childBar(body, fileVScrollID, wmVScroll, left, top)

    if vertical.handle != nullHandle {
        return vertical
    }

    return p.childBar(body, fileHScrollID, wmHScroll, left, top)
}

// IconRun records one GPI copy in client coordinates. Source is the
// top-left crop of an RT_POINTER resource or a retained bitmap.
type IconRun struct {
    artwork          *image.RGBA // Immutable file icon or composited pointer pixels.
    Window, Resource int
    Inverted         bool // WinInvertRect toggles the destination pixels of a selected icon.
    Source           image.Rectangle
    X, Y, W, H       int
}

// pointerSide is the size in pixels of the standard OS/2 color pointer.
// Limit memory for guest bitmaps separately from the number of copies
// that a guest can accumulate in one presentation.
const (
    pointerSide = 32
    maxIconAxis = 128 // Maximum width or height of a displayed pointer in pixels.
    maxIconRuns = 512 // Maximum retained copies per presentation.
)

// copyIcon follows PMApp's three raster passes on a memory PS. The color
// handle identifies the mask and color planes in the same RT_POINTER.
// Full copies can keep a reference to the original resource.
func (m *Machine) copyIcon(p params) {
    const (
        rectanglePoints = 4    // Two corners each for the target and source.
        ropSourcePaint  = 0xee // ROP_SRCPAINT combines the color plane with the masked target.
    )

    if p[2] != rectanglePoints || p[3] == nullPointer {
        return
    }

    target, src, points, rop := p[0], p[1], p[3], p[4]
    low, high := m.gpiPoint(points), m.gpiPoint(points + pointBytes)
    //GpiWCBitBlt includes the last target pixel and excludes the last source pixel
    to := image.Rectangle{Min: image.Pt(low[0], low[1]), Max: image.Pt(high[0] + 1, high[1] + 1)}

    if to.Empty() || to.Dx() > maxIconAxis || to.Dy() > maxIconAxis {
        return
    }

    switch rop {
        case ropSourcePaint:
            dst := m.values[pair{target, psBitmap}]

            if (src >> wordBits != resourceColorTag && src >> wordBits != fileColorTag) ||
                m.bitmaps[dst] == nil {
                return
            }

            first := m.gpiPoint(points + rectBytes)
            last := m.gpiPoint(points + rectBytes + pointBytes)
            rect := image.Rect(first[0], pointerSide - last[1], last[0], pointerSide - first[1])
            icon := IconRun{Resource: src & wordMask, Source: rect}

            if src >> wordBits == fileColorTag {
                icon.Resource = src - colorPlaneOffset
                icon.artwork = m.services.fileIcons[icon.Resource]

                if icon.artwork == nil {
                    return
                }
            }

            m.paintIconPlane(dst, to, icon)

        case ropSourceCopy:
            icon, ok := m.planes[src]

            if !ok || len(m.icons) >= maxIconRuns {
                return
            }

            icon.Window, icon.X, icon.Y = target, to.Min.X, to.Min.Y
            icon.W, icon.H = to.Dx(), to.Dy()
            m.icons = append(m.icons, icon)

            m.paintSerial++
    }
}

// paintIconPlane clips a pointer copy to its memory bitmap. A guest can
// assemble a single frame from several translated copies before displaying
// it. Keep previous window snapshots immutable when the bitmap is reused.
func (m *Machine) paintIconPlane(dst int, to image.Rectangle, icon IconRun) {
    bounds := image.Rectangle{Max: m.bitmaps[dst].Bounds().Size()}

    if to == bounds {
        m.planes[dst] = icon

        return
    }

    if !to.Overlaps(bounds) || to.Size() != icon.Source.Size() ||
        bounds.Dx() > maxIconAxis || bounds.Dy() > maxIconAxis {
        return
    }

    art := m.Image.PointerIcon(icon)

    if art == nil {
        return
    }

    pixels := image.NewRGBA(bounds)

    if previous, ok := m.planes[dst]; ok {
        if base := m.Image.PointerIcon(previous); base != nil {
            draw.Draw(pixels, bounds, base, base.Bounds().Min, draw.Src)
        }
    }

    //convert PM bottom-up rows before clipping to preserve the source offset
    target := image.Rect(to.Min.X, bounds.Max.Y - to.Max.Y, to.Max.X, bounds.Max.Y - to.Min.Y)

    draw.Draw(pixels, target, art, art.Bounds().Min, draw.Src)

    icon.artwork = pixels
    icon.Source = bounds
    m.planes[dst] = icon
}

// Click supplies a PM button-down and button-up at host client coordinates.
// The guest handles its own row hit testing, selection, history and file I/O.
func (m *Machine) Click(x, y int) error {
    return m.ClickWithModifiers(x, y, 0)
}

// ClickWithModifiers preserves KC_SHIFT, KC_CTRL and KC_ALT in the high
// word of the PM button messages. Selection policy belongs to the guest.
// Immediate dispatch returns any guest error. A suspended dialog returns
// nil and lets Run complete the accepted press and report errors on resume.
func (m *Machine) ClickWithModifiers(x, y, modifiers int) error {
    if m.Busy() {
        m.deferRelease(releaseClick, x, y, modifiers)

        return nil
    }

    if m.windows.inputDisabled {
        return nil
    }

    if m.windows.tracking != nil || m.modal != nil && m.dragTarget != nullHandle {
        m.clearPress()

        return m.DragTo(x, y, true)
    }

    if hit, err := m.pressScroll(x, y, false); hit {
        return err
    }

    if m.usesCanvas() {
        m.dragModifiers = modifiers & keyModifiers

        defer func() {
            m.dragModifiers = noModifiers
        }()

        return m.clickClient(x, y)
    }

    if !m.InBrowser() {
        //a queued release can outlive an interactive client or a dialog
        m.clearPress()

        return nil
    }

    if m.popupWindow() != 0 {
        return m.DismissPopup()
    }

    if hit, err := m.clickControl(x, y); hit {
        return err
    }

    flags := (modifiers & keyModifiers) << wordBits
    _, body := m.browserWindows()
    origin, size := m.origins[body], m.sizes[body]
    left := m.origins[m.clientHWND][0]

    if x >= 0 && x < left {
        _, _, tree := m.treeWindows()
        row := m.sizes[m.clientHWND][1] - 1 - y

        if tree != 0 && row >= 0 && row < m.sizes[tree][1] {
            m.post(event{tree, wmButton1Click, x | row << wordBits, flags})
            m.post(event{tree, paint})

            return m.Run()
        }

        return nil
    }

    if x >= left && x < left + origin[0] && y >= 0 && y < m.sizes[m.clientHWND][1] {
        h, pt := m.browserPoint(x, y)

        if h == m.clientHWND {
            m.post(event{h, wmButton1Click, pt, flags})

            return m.Run()
        }

        return nil
    }

    screenX, screenY := x, y
    x -= origin[0] + left
    y = m.sizes[m.clientHWND][1] - 1 - y - origin[1]

    if x < 0 || x >= size[0] || y < 0 || y >= size[1] {
        return nil
    }

    // Prevent known oversized raw previews before dispatch. The guest's
    // fallback hex viewer expands the full binary into per-byte objects.
    view := m.Browser()

    if !m.allowFilePress(view, body, screenX, screenY, modifiers) {
        return nil
    }

    pt := x | y << wordBits
    current := m.Presentation
    serial := m.paintSerial

    m.post(event{body, wmButton1Down, pt, flags})
    m.post(event{body, wmButton1Up, pt, flags})

    if err := m.Run(); err != nil {
        return err
    }

    if current != m.Presentation || m.stopped || serial == m.paintSerial ||
        !m.InBrowser() || m.Browser().Address != view.Address || view.Split == 0 {
        return nil
    }

    //selection redraws the information pane, the directory and the status bar
    m.repaintClient()
    m.post(event{body, paint})

    return m.Run()
}

// allowFilePress checks the same preview limits for clicks and drags
// before either gesture reaches the guest's directory procedure.
func (m *Machine) allowFilePress(view *BrowserView, body, x, y, modifiers int) bool {
    dir := m.Drive.resolve(view.Address)

    if modifiers & kcShift != 0 || !m.Drive.dirs[dir] {
        return true
    }

    for _, r := range view.Runs {
        if r.Window == body &&
            r.X - 25 <= x && x < r.X + r.Width() &&
            y >= r.Y - 2 && y < r.Y + 19 &&
            !m.canPreview(strings.TrimSuffix(dir, "\\") + "\\" + r.Text) {
            return false
        }
    }

    return true
}

// EnterAddress sets the virtual entry field and delivers WM_CHAR/VK_ENTER.
// Only virtual OS/2 paths and guest-defined about: pages can be entered by the host.
func (m *Machine) EnterAddress(text string) error {
    if !m.InBrowser() {
        return fmt.Errorf("no address field")
    }

    text = strings.TrimSpace(text)

    if !strings.HasPrefix(strings.ToLower(text), "about:") {
        text = m.Drive.resolve(text)
    }

    encoded, err := charmap.CodePage850.NewEncoder().Bytes([]byte(text))

    if err != nil ||
        len(encoded) > 230 ||
        text == "" ||
        strings.ContainsAny(text, "\x00\r\n") {
        return fmt.Errorf("use a path on a mounted virtual drive")
    }

    if !m.canPreview(text) {
        return nil
    }

    m.queueAddress(text)

    return m.Run()
}

// queueAddress submits a validated virtual path through the existing PM
// address field. Guest APIs can post it without re-entering the CPU loop.
func (m *Machine) queueAddress(text string) {
    entry, _ := m.browserWindows()
    m.titles[entry] = text

    m.post(event{entry, wmChar, kcVirtualKey, vkEnter << wordBits})
}

// clearText drops a window's old drawing when it repaints or is destroyed.
// Other windows keep their drawing while the guest updates a single pane.
func (p *Presentation) clearText(handle int) {
    p.paintSerial++

    p.markCount -= len(p.marks[handle])

    delete(p.marks, handle)

    live := p.Labels[:0]

    for _, line := range p.Labels {
        if line.Window != handle {
            live = append(live, line)
        }
    }

    p.Labels = live
    icons := p.icons[:0]

    for _, icon := range p.icons {
        if icon.Window != handle {
            icons = append(icons, icon)
        }
    }

    p.icons = icons
}

// canPreview prevents opening a second process or exhausting the guest CPU
// limit converting a large binary to hex. Nothing is removed from the drive.
func (m *Machine) canPreview(name string) bool {
    path := m.Drive.resolve(name)
    data := m.Drive.files[path]
    reason := ""

    switch {
        case strings.HasSuffix(path, ".EXE"):
            reason = "Starting another program from the virtual drive is unavailable. Open an OS/2 EXE in a separate PM Anywhere session."

        case len(data) > 64 << 10 && bytes.IndexByte(data[:4096], 0) >= 0:
            reason = "Large binary previews are unavailable. For BMP files, use Bitmap Viewer."
    }

    if reason == "" {
        return true
    }

    if len(m.dialogs) < 8 {
        m.dialogs = append(m.dialogs, Dialog{"PM Anywhere", path + "\n\n" + reason})
    }

    return false
}

// Scroll asks the active client or dialog to move by a line or a page.
// In column mode File Browser may provide a horizontal scrollbar instead.
func (m *Machine) Scroll(down, page bool) error {
    return m.ScrollAxis(down, page, false)
}

// ScrollAxis delivers a wheel or trackpad step to the matching frame axis.
// File Browser and one-axis dialogs keep their original control routing.
func (m *Machine) ScrollAxis(down, page, horizontal bool) error {
    code := scrollLineUp

    switch {
        case page && down:
            code = scrollPageDown

        case page:
            code = scrollPageUp

        case down:
            code = scrollLineDown
    }

    if m.InBrowser() {
        bar := m.fileBar()

        if bar.handle != nullHandle {
            m.post(event{bar.owner, bar.message, bar.id, code << wordBits})

            return m.Run()
        }

        return nil
    }

    bottom := m.horizontalBar()

    if bottom.handle != nullHandle && (horizontal || m.verticalControl() == nullHandle) {
        m.post(event{bottom.owner, wmHScroll, bottom.id, code << wordBits})

        return m.Run()
    }

    if m.ScrollableDialog() || m.children[pair{m.frameHWND, fidVertScroll}] != nullHandle {
        m.post(event{m.clientHWND, wmVScroll, fidVertScroll, code << wordBits})

        return m.Run()
    }

    for _, item := range m.dialogItems {
        if bar := m.dialogBar(item); bar.handle != nullHandle && !m.Disabled[bar.handle] {
            m.post(event{bar.owner, bar.message, bar.id, code << wordBits})

            return m.Run()
        }
    }

    return nil
}

// Mount installs a read-only snapshot into a running session. File Browser
// enumerates drives only when it constructs the tree. If the tree is already
// open, use its own View command to recreate it at the next idle boundary.
// No synthetic nodes are added. A hidden tree stays hidden.
func (m *Machine) Mount(letter string, entries map[string][]byte) error {
    if err := m.Drive.Mount(letter, entries); err != nil {
        return err
    }

    if m.InBrowser() {
        // The directory viewer owns the tree toggle. Leave text or XML
        // preview through the normal address control before sending it.
        if !m.Drive.dirs[m.Drive.resolve(m.Browser().Address)] {
            if err := m.EnterAddress("C:\\"); err != nil {
                return err
            }
        }

        if _, _, tree := m.treeWindows(); tree != 0 {
            const showTree = 189 // cm_ViewShowTree in FBWindowDef.PAS

            _, body := m.browserWindows()

            for range 2 {
                m.post(event{body, command, showTree, cmdSrcMenu})

                if err := m.Run(); err != nil {
                    return err
                }
            }
        }
    }

    return nil
}
