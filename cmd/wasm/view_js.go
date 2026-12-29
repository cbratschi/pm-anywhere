package main

import (
    "image"
    "image/draw"
    "syscall/js"

    "pmanywhere/internal/diagnostic"
    "pmanywhere/internal/pmfont"
    pm "pmanywhere/runtime"
)

// lastBitmap identifies the browser texture that is already resident.
var lastBitmap image.Image

// baseDPI specifies the PM density. The rasterizer scales up to four pixels per
// axis. Limit RGBA text transfer to 2 MiB at base density per paint batch.
const (
    baseDPI         = 96 // PM pels per logical inch.
    maxDPI          = 4 * baseDPI
    textPixelBudget = 512 * 1024 // Logical pixels before device scaling.
)

// displayDPI returns the logical PM density scaled for the browser's
// backing store, bounded by the control rasterizer's supported range.
func displayDPI() int {
    if ratio := js.Global().Get("devicePixelRatio"); ratio.Type() == js.TypeNumber {
        return min(maxDPI, max(baseDPI, int(ratio.Float() * baseDPI + 0.5)))
    }

    return baseDPI
}

// lastPreview tracks the image frozen beneath the active modal dialog.
var lastPreview *pm.Drawing

// paintedButtons identifies the surfaces already installed in the browser.
var paintedButtons []pm.Button

// paintedIcon tracks WM_SETICON changes between browser updates.
var paintedIcon int

// paintedFrame invalidates the toolbar cache on a modal frame transition.
var paintedFrame int

// straightPixels returns tightly packed RGBA bytes with unassociated alpha for
// a synchronous browser upload. Set opaque only for a fully painted source
// with every alpha byte at full intensity. The result may alias the source. Callers
// must treat it as read-only and finish copying before the image changes.
func straightPixels(im image.Image, opaque bool) []byte {
    bounds := im.Bounds()
    row := bounds.Dx() * 4
    length := row * bounds.Dy()

    //opaque colors have the same bytes in both alpha representations
    switch src := im.(type) {
        case *image.RGBA:
            if src.Stride == row && (opaque || src.Opaque()) {
                return src.Pix[:length:length]
            }

        case *image.NRGBA:
            if src.Stride == row {
                return src.Pix[:length:length]
            }
    }

    data := image.NewNRGBA(image.Rectangle{Max: bounds.Size()})

    draw.Draw(data, data.Bounds(), im, bounds.Min, draw.Src)

    return data.Pix
}

// pixels copies the source into a browser-owned RGBA surface for Canvas or WebGL.
func pixels(im image.Image) map[string]any {
    return uploadPixels(im, false)
}

// uploadPixels skips the alpha scan only when the producer guarantees
// a complete opaque source. Padded rows still require a packed copy.
func uploadPixels(im image.Image, opaque bool) map[string]any {
    size := im.Bounds().Size()
    data := straightPixels(im, opaque)
    pixels := js.Global().Get("Uint8ClampedArray").New(len(data))

    js.CopyBytesToJS(pixels, data)

    return map[string]any{"width": size.X, "height": size.Y, "data": pixels}
}

// menuRow captures all exported properties of a menu entry. Child counts
// preserve the tree shape even if consecutive entries share a command ID.
type menuRow struct {
    id, defaultID, children        int
    label                          string
    enabled, checked, rightAligned bool
}

// menuSnapshot holds one read-only browser tree and its last guest state.
// Video and timer updates can reuse the tree without crossing into JavaScript
// once per menu property on every repaint.
type menuSnapshot struct {
    rows []menuRow
    tree js.Value
}

// menuBar caches the last exported frame menu. Context menus are independent.
var menuBar menuSnapshot

// compare walks entries in display order and updates the retained rows
// in place. It returns the next row index and reports any changed fields.
func (s *menuSnapshot) compare(items []pm.Menu, index int) (int, bool) {
    changed := false

    for _, item := range items {
        enabled, checked := guest.MenuState(item.ID)
        row := menuRow{
            id:           item.ID,
            defaultID:    item.DefaultID,
            children:     len(item.Children),
            label:        item.Label,
            enabled:      enabled,
            checked:      checked,
            rightAligned: item.RightAligned(),
        }

        if index == len(s.rows) {
            s.rows = append(s.rows, row)
            changed = true
        } else if s.rows[index] != row {
            s.rows[index] = row
            changed = true
        }

        next, updated := s.compare(item.Children, index + 1)

        index = next
        changed = changed || updated
    }

    return index, changed
}

// export rebuilds the JavaScript menu only when its appearance or behavior
// changes. Former snapshots may still be visible under modal dialogs.
func (s *menuSnapshot) export(items []pm.Menu) js.Value {
    count, changed := s.compare(items, 0)

    if changed || count != len(s.rows) || s.tree.IsUndefined() {
        clear(s.rows[count:])

        s.rows = s.rows[:count]
        s.tree = js.ValueOf(menus(items))
    }

    return s.tree
}

// menus serializes the original command hierarchy and current item states.
func menus(items []pm.Menu) []any {
    out := make([]any, 0, len(items))

    for _, item := range items {
        enabled, checked := guest.MenuState(item.ID)
        out = append(out, map[string]any{
            "id":           item.ID,
            "label":        item.Label,
            "enabled":      enabled,
            "checked":      checked,
            "children":     menus(item.Children),
            "defaultID":    item.DefaultID,
            "rightAligned": item.RightAligned(),
        })
    }

    return out
}

// marks shares GPI geometry between the native and browser canvases.
func marks(src []pm.Mark) []any {
    out := make([]any, 0, len(src))

    for _, r := range src {
        row := []any{r.X, r.Y, r.W, r.H, r.RGB, r.Dotted, r.Disk}

        if triangle := r.Triangle(); triangle != nil {
            var vertices []any

            for _, point := range triangle {
                vertices = append(vertices, []any{point.X, point.Y})
            }

            row = append(row, vertices)
        }

        out = append(out, row)
    }

    return out
}

// box passes the guest-supplied toolbar geometry in PM coordinates.
func box(b pm.ControlBox) map[string]any {
    return map[string]any{"x": b.X, "y": b.Y, "width": b.W, "height": b.H, "text": b.Text}
}

// The browser keeps an accessible text alternative for each strip. Glyphs
// use the guest's measured advances even when zoom changes the device ratio.
var painter pmfont.Painter

// paintBatch bounds the text transferred during a single presentation pass.
type paintBatch struct {
    dpi    int // Host pixels per inch.
    budget int // Remaining logical pixels available to text strips.
}

// strip rasterizes a guest run or returns nil when the transfer budget is exhausted.
func (b *paintBatch) strip(r pm.TextRun) any {
    metrics := r.Font.Metrics()
    width, height := min(8192, r.Width()), metrics.Height()

    if width < 1 || width * height > b.budget {
        return nil
    }

    b.budget -= width * height
    data := pixels(painter.Draw(r.Font, r.Text, r.RGB(), b.dpi, width))
    data["w"], data["h"] = width, height

    return data
}

// textRuns preserves the command coordinates and decoded string for hit
// testing and accessibility. The last element contains the rendered glyphs.
func (b *paintBatch) textRuns(src []pm.TextRun) []any {
    out := make([]any, 0, len(src))

    for _, r := range src {
        out = append(out, []any{r.Left(), r.Y, r.Color, r.Text, r.RGB(), b.strip(r)})
    }

    return out
}

// icons reuses a pointer crop when the guest draws it on multiple rows.
func icons(src []pm.IconRun) []any {
    var out []any

    art := make(map[pm.IconRun]any)

    for _, icon := range src {
        key := icon
        key.Window, key.X, key.Y = 0, 0, 0

        if _, ok := art[key]; !ok {
            if im := guest.Image.PointerIcon(icon); im != nil {
                art[key] = pixels(im)
            }
        }

        if art[key] != nil {
            out = append(out, []any{icon.X, icon.Y, icon.W, icon.H, art[key]})
        }
    }

    return out
}

// popup serializes a single guest-owned menu or history window.
func (b *paintBatch) popup(p *pm.PopupView) map[string]any {
    data := box(p.ControlBox)
    data["marks"], data["runs"], data["icons"] = marks(p.Marks), b.textRuns(p.Runs), icons(p.Icons)
    data["handle"], data["serial"], data["delay"] = p.Handle, p.Serial, p.Delay

    return data
}

// fields serializes visible control values, entry protection and list choices
// for both the desktop client and the active PM dialog.
func fields(src []pm.FieldView) []any {
    var fields []any

    for _, f := range src {
        data := box(f.ControlBox)
        data["handle"], data["limit"], data["selected"] = f.Handle, f.Limit, f.Selected
        data["readOnly"] = f.ReadOnly
        data["multiline"] = f.Multiline
        data["inPlace"] = f.InPlace

        if f.Choices != nil {
            choices := make([]any, len(f.Choices))

            for i, s := range f.Choices {
                choices[i] = s
            }

            data["choices"] = choices
            data["list"] = f.List
            data["rowHeight"] = f.RowHeight
            data["editable"] = f.Editable
        }

        fields = append(fields, data)
    }

    return fields
}

// client prepares the live or suspended control layer at the current
// device scale. Text strips share the paint batch's transfer budget.
func (batch *paintBatch) client(c *pm.ClientView) map[string]any {
    data := map[string]any{
        "width":        c.Width,
        "height":       c.Height,
        "dialog":       c.Dialog,
        "focus":        c.Focus,
        "scrollable":   guest.ScrollableDialog(),
        "scrollWidth":  c.ScrollWidth,
        "scrollDelay":  c.ScrollDelay,
        "textInput":    c.TextInput,
        "fields":       fields(c.Fields),
        "runs":         batch.textRuns(c.Runs),
        "statusHeight": c.StatusHeight,
        "statusMarks":  marks(c.StatusMarks),
        "statusText":   batch.textRuns(c.StatusText),
        "outline":      marks(c.Outline),
    }

    if len(c.ScrollControls) > 0 {
        areas := make([]any, len(c.ScrollControls))

        for i, control := range c.ScrollControls {
            areas[i] = box(control)
        }

        data["scrollControls"] = areas
    }

    if guest.TracksClientPointer() {
        data["imageCursor"] = guest.ResizeCursor()
    }

    if layer := c.ControlLayer(batch.dpi); layer != nil {
        data["controls"] = pixels(layer)
        data["marks"] = marks(c.Marks)
    } else {
        data["marks"] = marks(c.ControlMarks())

        if bar := c.ScrollLayer(batch.dpi); bar != nil {
            data["scrollBar"] = pixels(bar)
            data["scrollLeft"] = bar.Bounds().Min.X
        }
    }

    if picture := c.Picture; picture != nil {
        data["picture"] = map[string]any{
            "x":     picture.X,
            "y":     picture.Y,
            "image": pixels(picture.Image),
        }
    }

    if cur := c.Caret; cur != nil {
        data["caretStyle"] = c.CaretStyle
        data["caret"] = []any{cur.X, cur.Y, cur.W, cur.H}
    }

    return data
}

// ownerStyle redraws one suspended frame without draining its notifications,
// changing bitmap caches or switching focus. Depth one is the bottom owner.
func ownerStyle(depth, dpi int) map[string]any {
    levels := guest.ModalDepth()

    if depth < 1 || depth > levels {
        return nil
    }

    active := guest.Presentation

    defer func() {
        guest.Presentation = active
    }()

    for level := levels; level >= depth; level-- {
        guest.Presentation = guest.ModalOwner()
    }

    batch := paintBatch{dpi: min(maxDPI, max(baseDPI, dpi)), budget: textPixelBudget}
    title := guest.Title()
    style := map[string]any{
        "title":   title,
        "caption": batch.strip(pm.TextRun{Text: title, Font: pmfont.Caption, Color: -2}),
    }

    if c := guest.Canvas(); c != nil {
        style["canvas"] = batch.client(c)
    }

    return style
}

// view exports guest controls and scroll routing. It sends fresh pixels
// only when the guest replaces the source bitmap.
// Window resizes send just the new destination rectangle to the browser.
// This call drains pending audio packets and client size requests.
func view(first bool) map[string]any {
    audio := audioPackets()
    result := map[string]any{
        "title":         guest.Title(),
        "audioOnly":     guest.AudioOnly(),
        "code":          guest.ExitCode,
        "previousFrame": guest.HasPreviousFrame(),
        "frameID":       guest.HostFrame(),
        "modal":         guest.Modal(),
        "modalDepth":    guest.ModalDepth(),
        "dialogID":      guest.DialogHandle(),
        "fullScreen":    guest.FullScreen(),
        "videoInput":    guest.VideoInput(),
        "hidePointer":   guest.PointerHidden(),
        "busy":          guest.Busy(),
        "fileRequest":   guest.FileRequest(),
        "delay":         guest.ResumeDelay(),
        "workerDelay":   guest.WakeDelay(),
        "background":    guest.BackgroundReady() || guest.VideoPending(),
        "output":        guest.Console(),
        "calls":         guest.Calls,
    }

    if width, height := guest.TakeClientSize(); width > 0 && height > 0 {
        result["clientRequest"] = map[string]any{
            "width":  width,
            "height": height,
        }
    }

    if first || guest.Processors() > pm.SingleProcessor {
        result["processors"] = guest.Processors()
    }

    if stats := guest.ParallelStats(); stats.Batches != 0 {
        result["parallelBatches"] = stats.Batches
        result["committedTurns"] = stats.Committed
        result["replayedTurns"] = stats.Replayed
        result["peakWorkers"] = stats.Peak
    }

    if len(audio) != 0 {
        result["audio"] = audio
    }

    if first || paintedIcon != guest.FrameIconID() {
        paintedIcon = guest.FrameIconID()
        result["icon"] = nil

        if icon := guest.Image.Icon(paintedIcon); icon != nil {
            result["icon"] = pixels(icon)
        }
    }

    batch := paintBatch{dpi: displayDPI(), budget: textPixelBudget}

    if view := guest.Browser(); view != nil {
        var cells []any

        for _, str := range view.Status {
            cells = append(cells, str)
        }

        var popup any

        if p := view.Popup; p != nil {
            data := batch.popup(p)

            var parents []any

            for _, parent := range p.Parents {
                parents = append(parents, batch.popup(parent))
            }

            data["parents"] = parents
            popup = data
        }

        var tip any

        if view.Tip != nil {
            tip = batch.popup(view.Tip)
        }

        result["browser"] = map[string]any{
            "hoverWindow": view.HoverWindow,
            "hoverDelay":  view.HoverDelay,
            "hoverSerial": view.HoverSerial,
            "tree":        view.TreeWidth,
            "cursor":      guest.ResizeCursor(),
            "treeTop":     view.TreeTop,
            "scroll":      box(view.Scroll),
            "scrollDelay": view.ScrollDelay,
            "scrollMarks": marks(view.ScrollMarks),

            "marks":       marks(view.Marks),
            "outline":     marks(view.Outline),
            "toolMarks":   marks(view.ToolMarks),
            "toolText":    batch.textRuns(view.ToolText),
            "statusMarks": marks(view.StatusMarks),
            "statusText":  batch.textRuns(view.StatusText),

            "caption": box(view.Caption),
            "field":   box(view.Field),
            "entry":   box(view.Entry),

            "runs":   batch.textRuns(view.Runs),
            "icons":  icons(view.Icons),
            "popup":  popup,
            "tip":    tip,
            "fields": fields(view.Fields),

            "letters": guest.Drive.Letters(),
            "address": view.Address,
            "split":   view.Split,
            "status":  cells,
        }
    }

    if tool := guest.FloatingWindow(); tool != nil {
        if screen := tool.Image(batch.dpi); screen != nil {
            result["tool"] = map[string]any{
                "handle": tool.Handle,
                "title":  tool.Title,
                "width":  tool.Client.Width,
                "height": tool.Client.Height,
                "image":  pixels(screen),
            }
        }
    }

    if c := guest.Canvas(); c != nil {
        result["canvas"] = batch.client(c)
    }

    if c := guest.Context; c != nil {
        result["context"] = map[string]any{"handle": c.Handle, "x": c.X, "y": c.Y, "items": menus(c.Items)}
    }

    result["menus"] = menuBar.export(guest.Menu)
    result["notice"] = diagnostic.Notice(guest, "en")
    result["noticeDE"] = diagnostic.Notice(guest, "de")
    result["toolbarHeight"] = guest.ToolbarHeight()
    result["toolbarMarks"] = marks(guest.ToolbarMarks())

    var controls, dialogs, files []any

    if first || paintedFrame != guest.FrameHandle() {
        paintedFrame = guest.FrameHandle()
        paintedButtons = paintedButtons[:0]
    }

    for i, button := range guest.Buttons {
        data := map[string]any{
            "handle":    button.Handle,
            "id":        button.Command,
            "label":     button.Label,
            "ownerDraw": button.OwnerDraw,
            "disabled":  guest.Disabled[button.Handle],
            "x":         button.X,
            "y":         button.Y,
            "width":     button.W,
            "height":    button.H,
        }

        if button.Label != "" && button.OwnerDraw {
            data["glyphs"] = batch.strip(pm.TextRun{Font: pmfont.Default, Text: button.Label, Color: -1})
        }

        if i >= len(paintedButtons) ||
            button.Handle != paintedButtons[i].Handle ||
            button.Face != paintedButtons[i].Face {
            if button.Face != nil {
                data["icon"] = pixels(button.Face)
            } else if im := guest.Image.ButtonIcon(button.Resource); im != nil {
                data["icon"] = pixels(im)
            }
        }

        controls = append(controls, data)
    }

    paintedButtons = append(paintedButtons[:0], guest.Buttons...)
    result["buttons"] = controls

    for _, dialog := range guest.TakeDialogs() {
        dialogs = append(dialogs, map[string]any{"title": dialog.Title, "text": dialog.Text})
    }

    result["dialogs"] = dialogs

    if alarm := guest.TakeAlarm(); alarm >= 0 {
        result["alarm"] = alarm
    }

    for _, path := range guest.Documents() {
        files = append(files, path)
    }

    result["files"] = files

    if owner := guest.ModalOwner(); owner != nil && owner.Drawing != nil {
        d := owner.Drawing

        if lastPreview != nil && lastPreview != d {
            result["preview"] = pixels(d.Image)
            result["previewRect"] = []any{d.X, d.Y, d.W, d.H}
        }

        lastPreview = d
    } else {
        lastPreview = nil
    }

    if d := guest.DisplayDrawing(); d != nil {
        if d.Image != lastBitmap {
            result["pixels"] = uploadPixels(d.Image, d.Opaque)
            lastBitmap = d.Image
        }

        result["rect"] = []any{d.X, d.Y, d.W, d.H}
        result["workerDisplay"] = !guest.Modal() && guest.FrameHandle() != guest.HostFrame()
    } else {
        lastBitmap = nil
    }

    return result
}
