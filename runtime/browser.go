package pm

import (
    "fmt"
    "image"
    "image/draw"
)

// ControlBox describes a PM child relative to its parent. The lower-left
// coordinates and the caption come from WinCreateWindow and WinSetWindowPos.
type ControlBox struct {
    X, Y, W, H     int
    Text           string
    NoPointerFocus bool // BS_NOPOINTERFOCUS on a button preserves the active editor.
}

// controlBox limits uninitialized geometry before handing it to a host.
func (p *Presentation) controlBox(h int) ControlBox {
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

    return ControlBox{X: pos[0], Y: pos[1], W: sz[0], H: sz[1], Text: p.titles[h]}
}

// BrowserView describes a frame with guest-painted siblings of FID_CLIENT.
// Coordinates use the host's top-left origin in unscaled client pixels.
// Text comes from the guest's paint calls, never from a host directory scan.
type BrowserView struct {
    ClientView
    HoverWindow           int // PM handle awaiting a pointer timer, or zero.
    HoverDelay            int // Requested timer interval, in milliseconds.
    HoverSerial           int // Token invalidated on timer restart.
    Address               string
    EntryHandle           int        // Live WC_ENTRYFIELD in the toolbar.
    EntryLimit            int        // Effective entry limit in guest bytes.
    Caption, Field, Entry ControlBox // PMApp label and editable address control.
    Status                []string
    TreeWidth, TreeTop    int         // Left frame-control width and tree input origin.
    Strip                 *ClientView // Upper frame controls, including all live editors.
    ToolMarks             []Mark
    ToolText              []TextRun
    Split                 int // Width of the file information area, zero for a full-width viewer.
}

// browserWindows exposes the single compound entry and largest custom pane
// for inspection by command-line tools and application tests. Neither handle
// participates in frame layout or hit testing.
func (p *Presentation) browserWindows() (entry, body int) {
    _, _, entry = p.navigation()

    return entry, p.customPane(p.clientHWND)
}

// InBrowser reports whether input and drawing use the entire frame band.
// A left inset remains part of the host surface even while the guest hides
// its panels. A registered client with a top strip can also span the frame.
func (m *Machine) InBrowser() bool {
    return m.clientInset() > 0 || m.hasClientPanes() && m.toolbarHandle() != nullHandle
}

// Browser collects a full frame including the upper and lower strips. The
// legacy single-entry properties remain available for inspection. All live
// fields are presented by HWND, even when there is no unique entry.
func (m *Machine) Browser() *BrowserView {
    if !m.InBrowser() {
        return nil
    }

    panes := m.clientPanes(true)
    caption, combo, entry := m.navigation()
    left := m.clientInset()
    view := &BrowserView{
        ClientView:  *m.clientSnapshot(true, panes),
        Address:     m.titles[entry],
        EntryHandle: entry,
        Split:       m.origins[m.customPane(m.clientHWND)][0],
        Strip:       m.ToolbarContent(),
    }

    if c := m.controls[entry]; c != nil {
        view.EntryLimit = c.entryLimit()
    }

    //these legacy measurements describe the left strip for host diagnostics
    for _, pane := range panes {
        if pane.box.Min.X < left && pane.handle != m.clientHWND {
            view.TreeWidth = left
            view.TreeTop = pane.clip.Min.Y
        }
    }

    view.HoverWindow, view.HoverDelay, view.HoverSerial = m.PointerTimer()
    view.Caption, view.Field = m.controlBox(caption), m.controlBox(combo)
    view.Entry = m.controlBox(entry)
    view.Entry.X += view.Field.X
    view.Entry.Y += view.Field.Y

    if view.Strip != nil {
        view.ToolMarks = view.Strip.Marks

        //the legacy inspection fields report entry text separately
        for _, run := range view.Strip.Runs {
            if entry == nullHandle || run.Window != entry {
                view.ToolText = append(view.ToolText, run)
            }
        }
    }

    for _, line := range view.StatusText {
        if line.Text != "" {
            view.Status = append(view.Status, line.Text)
        }
    }

    return view
}

// IconRun records one GPI copy in client coordinates. Source is the
// top-left crop of an RT_POINTER resource or a retained bitmap. Resource
// includes the module slot for a guest DLL, preserving the source across paints.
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

            if (pointerTag(src) != resourceColorTag && src >> wordBits != fileColorTag) ||
                m.bitmaps[dst] == nil {
                return
            }

            first := m.gpiPoint(points + rectBytes)
            last := m.gpiPoint(points + rectBytes + pointBytes)
            rect := image.Rect(first[0], pointerSide - last[1], last[0], pointerSide - first[1])
            icon := IconRun{Source: rect}

            if src >> wordBits == fileColorTag {
                icon.Resource = src - colorPlaneOffset
                icon.artwork = m.services.fileIcons[icon.Resource]

                if icon.artwork == nil {
                    return
                }
            } else {
                key, ok := m.pointerKey(src)

                if !ok {
                    return
                }

                icon.Resource = key
            }

            m.paintIconPlane(dst, to, icon)

        case ropSourceCopy:
            icon, ok := m.planes[src]

            if !ok {
                return
            }

            icon.Window, icon.X, icon.Y = m.drawingWindow(target), to.Min.X, to.Min.Y
            icon.W, icon.H = to.Dx(), to.Dy()

            m.copyIconRun(icon)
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
    if m.gesture.desktop {
        return m.DragTo(x, y, true)
    }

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

    if !m.trackingButton {
        m.clientPress = clientPress{}

        if m.popupWindow() != nullHandle {
            return m.DismissPopup()
        }

        if target, point, hit, handled, err := m.desktopHit(x, y); handled {
            if err != nil || target == nullHandle {
                return err
            }

            return m.clickWindow(target, point, hit, modifiers)
        }

        if hit, err := m.pressScroll(x, y, false); hit {
            return err
        }

        if m.overStrip(y) {
            return m.stripGesture(x, y, modifiers, true)
        }
    }

    if m.stripPress() {
        return m.trackStrip(x, y, true)
    }

    if m.trackingButton || m.usesCanvas() || m.overControl(x, y) {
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

    target, point, hit, err := m.framePointer(x, y)

    if err != nil {
        return err
    }

    return m.clickWindow(target, point, hit, modifiers)
}

// EnterAddress commits the compound toolbar entry through its PM owner,
// then delivers Enter if the field is still active. The guest interprets
// the text. File access always goes through the virtual drive.
func (m *Machine) EnterAddress(text string) error {
    _, _, entry := m.navigation()
    c := m.controls[entry]

    if c == nil || !m.visibleField(c) || m.windowDisabled(entry) || c.readOnly() {
        return fmt.Errorf("no editable toolbar entry")
    }

    m.clearPress()

    if err := m.SetField(entry, text, litNone); err != nil {
        return err
    }

    if _, _, current := m.navigation(); current != entry || m.controls[entry] != c ||
        m.Stopped() || !m.visibleField(c) || m.windowDisabled(entry) {
        return nil
    }

    m.pointerShape = nullHandle

    m.post(event{entry, wmChar, kcVirtualKey, vkEnter << wordBits})

    return m.Run()
}

// clearText drops a window's old drawing when it repaints or is destroyed.
// Other windows keep their drawing while the guest updates a single pane.
func (p *Presentation) clearText(handle int) {
    p.paintSerial++

    p.inversions.replace(handle, nil)

    if p.fixedEdit != nil && p.fixedEdit.original.Window == handle {
        p.fixedEdit = nil
    }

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

// Scroll asks the active client or dialog to move by a line or a page.
// A column view can expose just a horizontal scrollbar.
func (m *Machine) Scroll(down, page bool) error {
    return m.ScrollAxis(down, page, false)
}

// frameWheelBar finds a usable scrollbar belonging to the displayed frame
// client. A nested dialog can share its owner's frame table. In that case
// only controls in the active dialog may receive the wheel request.
func (p *Presentation) frameWheelBar(horizontal bool) scrollTarget {
    if !p.attachedFrameClient() || p.hiddenWindow(p.clientHWND) || p.windowDisabled(p.clientHWND) {
        return scrollTarget{}
    }

    //a single active axis accepts either a wheel or a trackpad gesture
    for _, across := range []bool{horizontal, !horizontal} {
        h, id, message := p.verticalControl(), fidVertScroll, wmVScroll

        if across {
            h, id, message = p.horizontalControl(), fidHorzScroll, wmHScroll
        }

        if h == nullHandle || p.parents[h] != p.frameHWND || p.systemClasses[h] != wcScrollbar ||
            !p.windowShown(h) {
            continue
        }

        bar := p.childBar(p.frameHWND, id, message, 0, 0)

        if bar.bar.length == 0 {
            continue
        }

        return bar
    }

    return scrollTarget{}
}

// ScrollAxis delivers a wheel or trackpad step to the matching frame axis.
// Nested controls receive their own ID and owner, including single-axis views.
func (m *Machine) ScrollAxis(down, page, horizontal bool) error {
    if m.windows.inputDisabled {
        return nil
    }

    code := scrollLineUp

    switch {
        case page && down:
            code = scrollPageDown

        case page:
            code = scrollPageUp

        case down:
            code = scrollLineDown
    }

    if m.ScrollableDialog() {
        m.post(event{m.clientHWND, wmVScroll, fidVertScroll, code << wordBits})

        return m.Run()
    }

    bar := m.frameWheelBar(horizontal)

    if bar.handle == nullHandle {
        bar = m.wheelBar(horizontal)
    }

    if bar.handle != nullHandle {
        if m.systemClasses[bar.handle] == wcListBox {
            return m.scrollList(bar, code, unusedScrollPosition)
        }

        if m.systemClasses[bar.handle] == wcMLE {
            return m.scrollMultiline(bar, code, unusedScrollPosition)
        }

        m.postControl(event{bar.owner, bar.message, bar.id, code << wordBits})

        return m.Run()
    }

    return nil
}
