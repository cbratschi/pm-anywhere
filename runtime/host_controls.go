package pm

import (
    "image"
)

// HostNotebook is a host-only notebook drawn by exactly the same PM
// presentation renderer as original guest WC_NOTEBOOK controls.
type HostNotebook struct {
    Image             *image.RGBA
    Content           image.Rectangle // Interior for the host page's native widgets.
    tabs              []bookTab
    tabHeight, height int
}

// RenderHostNotebook paints the current native workplace page backing using
// the original Warp 4 tab and sheet contours, or Warp 3's bound notebook.
// No virtual CPU, guest memory or guest window is created.
func RenderHostNotebook(theme string, labels []string, active, width, height int) *HostNotebook {
    return RenderHostNotebookAtDPI(theme, labels, active, width, height, logicalDPI)
}

// RenderHostNotebookAtDPI paints the same logical page at the requested
// device density. Content and PageAt stay in PM pels for host placement
// and hit testing. Invalid dimensions or an oversized backing return nil.
func RenderHostNotebookAtDPI(
    theme string,
    labels []string,
    active, width, height, dpi int,
) *HostNotebook {
    const (
        handle          = 1 // Host-only presentation identifier.
        minimumWidth    = 500
        minimumHeight   = 220
        boundTabPadding = 24 // Horizontal space beside a classic bound tab label.
        boundTabHeight  = 28
    )

    if len(labels) == 0 || active < 0 || active >= len(labels) || width < minimumWidth ||
        height < minimumHeight {
        return nil
    }

    layer := hostBacking(width, height, dpi)

    if layer == nil {
        return nil
    }

    p := newPresentation()
    p.warp3 = theme == "warp3"
    p.ecs = theme == "ecs"

    item := dialogItem{Handle: handle, Style: bksTabbedDialog, W: width, H: height}
    book := notebook{handle: handle, active: active + 1, reveal: true, height: boundTabHeight}

    for _, label := range labels {
        book.pages = append(book.pages, bookPage{style: bkaMajor, tab: label})
        book.width = max(book.width, p.face(handle).Metrics().Width(label) + boundTabPadding)
    }

    p.values[pair{handle, qwlStyle}] = item.Style

    tabs, _ := p.bookLayout(item, &book)
    view := ClientView{Width: width, Height: height, face: p.controlFace()}

    p.drawBook(&view, item, &book)

    view.PaintAtDPI(layer, dpi)

    insets := p.pageInsets(&book)
    content := image.Rect(insets.lower.X, insets.upper.Y, width - insets.upper.X, height - insets.lower.Y)
    tabHeight := 0

    if p.tabbed(item) {
        tabHeight = p.tabHeight(item)
    }

    return &HostNotebook{Image: layer, Content: content, tabs: tabs, tabHeight: tabHeight, height: height}
}

// PageAt applies the shared notebook's original sloped-tab and fold hit
// testing, returning a zero-based page, or -1 outside a page control.
func (n *HostNotebook) PageAt(x, y int) int {
    const outside = -1 // No selectable tab under the pointer.

    if n == nil {
        return outside
    }

    for i := len(n.tabs) - 1; i >= 0; i-- {
        tab := n.tabs[i]

        if tab.part != scrollTabs && tab.hit(x, n.height - 1 - y, n.tabHeight, false) {
            return tab.page - 1
        }
    }

    return outside
}

// HostPushButton renders a host action with the identical PM push button
// rim, text metrics, default indicator and pressed/disabled appearance.
func HostPushButton(theme, label string, width, height int, pressed, disabled, defaultButton bool) *image.RGBA {
    return HostPushButtonAtDPI(theme, label, width, height, pressed, disabled, defaultButton, logicalDPI)
}

// HostPushButtonAtDPI paints a WC_BUTTON directly in device pixels while
// preserving its logical PM text, edges and interaction states. Invalid
// dimensions or an oversized backing return nil.
func HostPushButtonAtDPI(
    theme, label string,
    width, height int,
    pressed, disabled, defaultButton bool,
    dpi int,
) *image.RGBA {
    const handle = 1 // Host-only presentation identifier.

    layer := hostBacking(width, height, dpi)

    if layer == nil {
        return nil
    }

    p := newPresentation()
    p.ecs = theme == "ecs"
    p.warp3 = theme == "warp3"
    p.titles[handle] = label
    p.Disabled[handle] = disabled

    item := dialogItem{Handle: handle, Class: wcButton, Style: bsPushButton, W: width, H: height}

    if defaultButton {
        item.Style |= bsDefault
    }

    if pressed {
        p.pressed = handle
    }

    view := ClientView{Width: width, Height: height, face: p.controlFace()}

    p.drawItem(&view, item)

    view.PaintAtDPI(layer, dpi)

    return layer
}

// HostCheckboxAtDPI draws a standard PM checkbox at device resolution.
// The caller places the adjacent label in its own host text layout.
func HostCheckboxAtDPI(theme string, selected bool, dpi int) (*image.RGBA, int) {
    layer := hostBacking(choiceSide, choiceSide, dpi)

    if layer == nil {
        return nil, choiceSide
    }

    p := newPresentation()
    p.warp3 = theme == "warp3"
    p.ecs = theme == "ecs"
    view := ClientView{Width: choiceSide, Height: choiceSide, face: p.controlFace()}
    state := unchecked

    if selected {
        state = checked
    }

    view.choiceButton(0, 0, choiceSide, bsAutoCheckbox, state, false)
    view.PaintAtDPI(layer, dpi)

    return layer, choiceSide
}

// hostBacking checks logical bounds before scaling and caps the final
// device surface independently. A Retina page can exceed the budget for
// a single logical control even at the normal launcher size.
func hostBacking(width, height, dpi int) *image.RGBA {
    if dpi < logicalDPI || dpi > maxControlDPI ||
        width < 1 || height < 1 || width > maxSurfaceAxis || height > maxSurfaceAxis ||
        width > maxControlPixels / height {
        return nil
    }

    size := image.Pt(textPixel(width, dpi), textPixel(height, dpi))

    if size.X > maxSurfaceAxis || size.Y > maxSurfaceAxis || size.X > maxSurfacePixels / size.Y {
        return nil
    }

    return image.NewRGBA(image.Rectangle{Max: size})
}
