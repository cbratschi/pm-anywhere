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
// axis so the browser and native clients use the same range.
const (
    baseDPI = 96 // PM pels per logical inch.
    maxDPI  = 4 * baseDPI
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

// paintedButtons and paintedButtonDPI identify the live toolbar surfaces.
// A density change invalidates all device-sized images in the browser.
var paintedButtons []pm.Button
var paintedButtonDPI int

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

// box passes a single guest control rectangle in logical PM coordinates.
func box(b pm.ControlBox) map[string]any {
    return map[string]any{"x": b.X, "y": b.Y, "width": b.W, "height": b.H, "text": b.Text}
}

// controlBoxes exports hit targets for controls painted into the client.
func controlBoxes(controls []pm.ControlBox) []any {
    areas := make([]any, len(controls))

    for i, control := range controls {
        area := box(control)

        if control.NoPointerFocus {
            area["noPointerFocus"] = true
        }

        areas[i] = area
    }

    return areas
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
    strip, ok := r.Strip(b.dpi, &b.budget)

    if !ok {
        return nil
    }

    data := pixels(strip.Draw(&painter))
    data["w"], data["h"] = strip.Size.X, strip.Size.Y

    return data
}

// textRuns preserves the command coordinates, decoded string and rendered
// glyphs. Only editable controls add an owner for hiding an inactive run
// while that field's live draft replaces it.
func (b *paintBatch) textRuns(src []pm.TextRun, fields ...pm.FieldView) []any {
    out := make([]any, 0, len(src))
    editors := make(map[int]bool)

    for _, field := range fields {
        if field.Choices == nil || field.Editable {
            editors[field.Handle] = true
        }
    }

    for _, r := range src {
        glyphs := b.strip(r)

        if data, ok := glyphs.(map[string]any); ok && editors[r.Window] {
            data["editorOwner"] = r.Window
        }

        out = append(out, []any{r.Left(), r.Y, r.Color, r.Text, r.RGB(), glyphs})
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

// popup serializes one desktop child, including its PM stacking rank.
func (b *paintBatch) popup(p *pm.PopupView) map[string]any {
    data := box(p.ControlBox)
    content := &pm.ClientView{Width: p.W, Height: p.H, Marks: p.Marks, Icons: p.Icons}

    //dense GPI bitmaps cannot be represented by solid-color rectangles
    b.clientControls(data, content)

    data["runs"] = b.textRuns(p.Runs)
    data["handle"], data["serial"], data["delay"] = p.Handle, p.Serial, p.Delay
    data["order"] = p.Order

    return data
}

// desktopLayers exports the focused child's owner chain and the independent
// nonactivating layers for either kind of PM client. A dismissed popup
// retains the explicit null value used by existing browser clients.
func (b *paintBatch) desktopLayers(data map[string]any, c *pm.ClientView) {
    data["popup"], data["tip"] = nil, nil

    if p := c.Popup; p != nil {
        layer := b.popup(p)
        parents := make([]any, len(p.Parents))

        for i, parent := range p.Parents {
            parents[i] = b.popup(parent)
        }

        layer["parents"] = parents
        data["popup"] = layer
    }

    if tip := c.Tip; tip != nil {
        layer := b.popup(tip)
        behind := make([]any, len(tip.Behind))

        for i, sibling := range tip.Behind {
            behind[i] = b.popup(sibling)
        }

        layer["behind"] = behind
        data["tip"] = layer
    }
}

// controlClips serializes top-left PM bounds for CSS clipping. An empty
// array retains a captured control with no visible area.
func controlClips(parts []image.Rectangle) []any {
    clips := make([]any, len(parts))

    for i, area := range parts {
        clips[i] = []any{area.Min.X, area.Min.Y, area.Max.X, area.Max.Y}
    }

    return clips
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

        if len(f.Clips) != 0 {
            data["clips"] = controlClips(f.Clips)
        }

        if !f.InPlace && (f.Choices == nil || f.Editable) {
            data["anchor"], data["cursor"] = f.Anchor, f.Cursor
        }

        if f.SelectSerial != 0 {
            data["selectSerial"] = f.SelectSerial
        }

        if f.Multiline && !f.InPlace {
            data["wrap"] = f.Wrap

            if page := f.Viewport; page != nil {
                data["viewport"] = map[string]any{
                    "width":     page.Width,
                    "height":    page.Height,
                    "rowHeight": page.RowHeight,
                    "top":       page.TopRow * page.RowHeight,
                    "left":      page.Left,
                }
            }
        }

        if f.Choices != nil {
            choices := make([]any, len(f.Choices))

            for i, s := range f.Choices {
                choices[i] = s
            }

            data["choices"] = choices
            data["list"] = f.List
            data["rowHeight"] = f.RowHeight

            if f.List {
                data["listTop"] = f.ListTop
                data["disabled"] = f.ListDisabled
                data["rows"] = box(f.ListAreas.Rows)
                data["bar"] = box(f.ListAreas.Bar)
                data["horizontal"] = f.ListAreas.Horizontal
            }

            data["editable"] = f.Editable

            if f.SelectedRows != nil {
                selected := make([]any, len(f.SelectedRows))

                for i, row := range f.SelectedRows {
                    selected[i] = row
                }

                data["selectedRows"] = selected
                data["cursorRow"] = f.CursorRow
            }
        }

        fields = append(fields, data)
    }

    return fields
}

// clientControls transfers the common PM image and its logical hit areas.
// Both embedded children and dialogs keep vector outlines until this step.
func (batch *paintBatch) clientControls(data map[string]any, c *pm.ClientView) {
    data["width"] = c.Width
    data["height"] = c.Height
    data["buttons"] = controlBoxes(c.Buttons)
    data["tabStops"] = c.TabStops
    data["focus"] = c.Focus
    data["icons"] = icons(c.Icons)

    if len(c.ScrollControls) > 0 {
        layers := make([]any, 0, len(c.ScrollControls))

        for _, bar := range c.ScrollImages(batch.dpi) {
            layer := box(bar.ControlBox)
            layer["image"] = pixels(bar.Image)
            layers = append(layers, layer)
        }

        data["scrollControls"] = controlBoxes(c.ScrollControls)
        data["scrollImages"] = layers
    }

    var inversions []any

    for layer := range c.InversionLayers(batch.dpi) {
        data := pixels(layer)
        data["left"], data["top"] = layer.Rect.Min.X, layer.Rect.Min.Y
        inversions = append(inversions, data)
    }

    if len(inversions) > 0 {
        data["inversions"] = inversions
    }

    var bands []any

    for band := range c.ControlBands(batch.dpi) {
        layer := pixels(band.Image)

        if band.Height == c.Height {
            data["controls"] = layer
            data["marks"] = marks(c.Marks)

            return
        }

        layer["top"] = band.Image.Bounds().Min.Y
        bands = append(bands, layer)
    }

    if len(bands) > 0 {
        data["controlBands"] = bands
        data["marks"] = marks(c.Marks)

        return
    }

    data["marks"] = marks(c.ControlMarks())

    if bar := c.ScrollLayer(batch.dpi); bar != nil {
        data["scrollBar"] = pixels(bar)
        data["scrollLeft"] = bar.Bounds().Min.X
    }
}

// client prepares the live or suspended control layer at the current
// device scale. Text strips share the paint batch's transfer budget.
func (batch *paintBatch) client(c *pm.ClientView) map[string]any {
    data := map[string]any{
        "dialog":       c.Dialog,
        "scrollable":   guest.ScrollableDialog(),
        "scrollWidth":  c.ScrollWidth,
        "scrollDelay":  c.ScrollDelay,
        "textInput":    c.TextInput,
        "fields":       fields(c.Fields),
        "runs":         batch.textRuns(c.Runs, c.Fields...),
        "statusHeight": c.StatusHeight,
        "statusMarks":  marks(c.StatusMarks),
        "statusText":   batch.textRuns(c.StatusText),
        "outline":      marks(c.Outline),
    }

    batch.desktopLayers(data, c)

    if guest.TracksClientPointer() {
        data["imageCursor"] = cursorValue()
    }

    batch.clientControls(data, c)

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

    batch := paintBatch{dpi: min(maxDPI, max(baseDPI, dpi)), budget: pm.TextPixelBudget}
    title := guest.Title()
    style := map[string]any{
        "title":   title,
        "caption": batch.strip(pm.CaptionRun(title)),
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
        "title":         guest.HostTitle(),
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

    width, height := guest.TakeClientSize()

    if placement, ok := guest.Placement(); ok {
        result["placement"] = map[string]any{
            "width":   placement.Width,
            "height":  placement.Height,
            "left":    placement.Left,
            "top":     placement.Top,
            "visible": placement.Visible,
        }
    } else if width > 0 && height > 0 {
        result["clientRequest"] = map[string]any{
            "width":  width,
            "height": height,
        }
    }

    if left, top, move := guest.TakeFramePosition(); move {
        result["framePosition"] = map[string]any{"left": left, "top": top}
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

    batch := paintBatch{dpi: displayDPI(), budget: pm.TextPixelBudget}

    var strip *pm.ClientView

    if view := guest.Browser(); view != nil {
        strip = view.Strip

        var cells []any

        for _, str := range view.Status {
            cells = append(cells, str)
        }

        browser := map[string]any{
            "hoverWindow": view.HoverWindow,
            "hoverDelay":  view.HoverDelay,
            "hoverSerial": view.HoverSerial,
            "tree":        view.TreeWidth,
            "cursor":      cursorValue(),
            "treeTop":     view.TreeTop,
            "scrollDelay": view.ScrollDelay,

            "outline":      marks(view.Outline),
            "dialog":       view.Dialog,
            "statusHeight": view.StatusHeight,
            "statusMarks":  marks(view.StatusMarks),
            "statusText":   batch.textRuns(view.StatusText),

            "caption":     box(view.Caption),
            "field":       box(view.Field),
            "entry":       box(view.Entry),
            "entryHandle": view.EntryHandle,
            "entryLimit":  view.EntryLimit,

            "runs":   batch.textRuns(view.Runs, view.Fields...),
            "fields": fields(view.Fields),

            "address": view.Address,
            "split":   view.Split,
            "status":  cells,
        }

        batch.desktopLayers(browser, &view.ClientView)
        batch.clientControls(browser, &view.ClientView)

        result["browser"] = browser
    } else {
        strip = guest.ToolbarContent()
    }

    if strip != nil {
        layer := map[string]any{
            "fields": fields(strip.Fields),
            "runs":   batch.textRuns(strip.Runs, strip.Fields...),
        }

        batch.clientControls(layer, strip)

        result["strip"] = layer

        if browser, ok := result["browser"].(map[string]any); ok {
            browser["toolMarks"] = layer["marks"]
            browser["toolText"] = layer["runs"]
        }
    }

    if tool := guest.FloatingWindow(); tool != nil {
        if screen := tool.Image(batch.dpi); screen != nil {
            result["tool"] = map[string]any{
                "handle": tool.Handle,
                "title":  tool.Title,
                "left":   tool.Left,
                "top":    tool.Top,
                "cursor": cursorValue(),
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
    result["toolbarMinimum"] = guest.ToolbarMinimumWidth()

    var controls, dialogs, files []any

    if first || paintedFrame != guest.FrameHandle() || paintedButtonDPI != batch.dpi {
        paintedButtonDPI = batch.dpi
        paintedFrame = guest.FrameHandle()
        paintedButtons = paintedButtons[:0]
    }

    for i, button := range guest.Buttons {
        data := map[string]any{
            "handle":    button.Handle,
            "id":        button.Command,
            "label":     button.Label,
            "ownerDraw": button.OwnerDraw,
            "disabled":  button.Disabled,
            "x":         button.X,
            "y":         button.Y,
            "width":     button.W,
            "height":    button.H,
        }

        if button.NoPointerFocus {
            data["noPointerFocus"] = true
        }

        if button.Clipped() {
            data["clips"] = controlClips(button.VisibleParts())
        }

        if i >= len(paintedButtons) || button != paintedButtons[i] {
            if surface := guest.ToolbarSurface(button, batch.dpi); surface != nil {
                data["icon"] = pixels(surface)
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

    documents := guest.Documents

    if guest.FileRequest() != "" {
        documents = guest.GuestDocuments
    }

    for _, path := range documents() {
        files = append(files, path)
    }

    result["files"] = files

    if guest.Drive != nil {
        result["letters"] = guest.Drive.Letters()
    }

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

            guest.ReleaseVideoFrame(d)
        }

        result["rect"] = []any{d.X, d.Y, d.W, d.H}
        result["workerDisplay"] = !guest.Modal() && guest.FrameHandle() != guest.HostFrame()
    } else {
        lastBitmap = nil
    }

    return result
}
