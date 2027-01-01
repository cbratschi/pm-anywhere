package desktop

import (
    "fmt"
    "image"
    "image/draw"
    "strconv"
    "strings"

    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/pmfont"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// stripKey identifies PM glyphs and the transparent margins needed to
// position them on the device grid inside an integer-sized Tk image.
type stripKey struct {
    run pm.TextStrip
    rasterPlacement
}

// rasterPlacement keeps the original device pixels inside integer Tk
// coordinates. Leading and trailing padding can differ by a backing pixel.
type rasterPlacement struct {
    points  image.Point // Integer Tk dimensions measured in screen points.
    offset  image.Point // Leading transparent pixels on the backing store.
    backing image.Point // Device pixels including trailing transparent margins.
}

// placeStrip maps a logical run to a Tk origin. On a Retina display a
// half-point origin stays on its exact backing pixel at fractional zoom.
func placeStrip(run pm.TextStrip, x, y, dpi int) (stripKey, image.Point) {
    source := image.Pt(pixels(run.Size.X, run.DPI), pixels(run.Size.Y, run.DPI))
    points := image.Pt(pixels(run.Size.X, dpi), pixels(run.Size.Y, dpi))
    anchor := image.Pt(pixels(x, dpi), pixels(y, dpi))
    position := rasterPlacement{points: points, backing: source}

    if run.DPI > dpi && run.DPI % dpi == 0 {
        origin := image.Pt(pixels(x, run.DPI), pixels(y, run.DPI))
        position, anchor = placeDevice(origin, source, run.DPI / dpi)
    }

    return stripKey{run: run, rasterPlacement: position}, anchor
}

// placeDevice snaps the canvas anchor down to a whole point. A cropped
// strip and the matching area in the complete window keep the same origin.
func placeDevice(origin, size image.Point, scale int) (rasterPlacement, image.Point) {
    offset := origin.Mod(image.Rect(0, 0, scale, scale))
    points := size.Add(offset).Add(image.Pt(scale - 1, scale - 1)).Div(scale)
    position := rasterPlacement{offset: offset, points: points, backing: points.Mul(scale)}

    return position, origin.Sub(offset).Div(scale)
}

// padded adds transparent margins without stretching the source to the
// nearest Tk point. An aligned source needs no extra allocation.
func (position rasterPlacement) padded(source *image.RGBA) *image.RGBA {
    if position.backing == source.Rect.Size() {
        return source
    }

    layer := image.NewRGBA(image.Rectangle{Max: position.backing})

    draw.Draw(layer, layer.Rect, source, source.Rect.Min.Sub(position.offset), draw.Src)

    return layer
}

// raster paints the glyph strip on its device-aligned backing store.
func (key stripKey) raster(painter *pmfont.Painter) *image.RGBA {
    return key.padded(key.run.Draw(painter))
}

// textStrip uploads a changed run to Tk. Reusing a name must also retain
// its AppKit backing until the final canvas item is removed.
func (w *window) textStrip(cache *rasterCache, name string, key stripKey, previous *stripKey) {
    if *previous == key {
        cache.keep(name)

        return
    }

    art := key.raster(&w.painter)

    if !cache.upload(name, art, key.points) {
        scaled := resample(art, key.points.X, key.points.Y)

        call("image", "create", "photo", name, "-data", photo(scaled), "-format", "png")
    }

    *previous = key
}

// releaseStrips deletes unused glyph images and drops their text references.
func (w *window) releaseStrips(used int) {
    for i := used; i < len(w.strips); i++ {
        call("image", "delete", "pmText" + num(i))
    }

    clear(w.strips[used:])

    w.strips = w.strips[:used]
}

// paintInversions places the shared client pixels on top of the visible
// drawing. Input regions and the guest's retained drawing stay unchanged.
func (w *window) paintInversions(view *pm.ClientView, dpi int) {
    index := 0

    for layer := range view.InversionLayers(dpi) {
        name := "trackingLayer" + num(index)
        position, anchor := placeDevice(layer.Rect.Min, layer.Rect.Size(), max(1, dpi / w.dpi))

        if dpi % w.dpi != 0 {
            //at the raster limit, Tk can have a fractional backing ratio
            point := func(p image.Point) image.Point {
                half := image.Pt(dpi / 2, dpi / 2)

                return p.Mul(w.dpi).Add(half).Div(dpi)
            }
            anchor = point(layer.Rect.Min)
            position.points = point(layer.Rect.Max).Sub(anchor)
        }

        if !w.rasters.upload(name, position.padded(layer), position.points) {
            art := resample(layer, position.points.X, position.points.Y)

            call("image", "create", "photo", name, "-data", photo(art), "-format", "png")
        }

        call(
            ".paper.view", "create", "image", num(anchor.X), num(anchor.Y),
            "-image", name, "-anchor", "nw", "-tags", "guest tracking",
        )

        index++
    }
}

// scrollChoices updates the live list without refreshing the guest
// or committing a selection. It returns any guest owner-draw error.
func (w *window) scrollChoices(event []string) error {
    name := "pmChoice" + event[1]
    rowsName := "pmChoiceRows" + event[1]

    if event[2] == "close" {
        w.listRasters.discard(name)
        w.listRasters.discard(rowsName)

        return nil
    }

    if event[2] == "confirm" {
        call("confirmChoice", event[1])

        return nil
    }

    values := strings.Fields(call("choiceViewport", event[1]))

    //choiceViewport returns logical pels for PM and point sizes for the Tk canvases
    const (
        firstRow = iota
        visibleRows
        rowCount
        height
        listHandle
        canvasWidth
        canvasHeight
        fieldHandle
        rowWidth
        rowHeight
        rowCanvasWidth
        rowCanvasHeight
        highlight
        focused
        viewportFields
    )

    if len(values) != viewportFields {
        return nil
    }

    view := pm.ChoiceViewport{
        First:      number(values[firstRow]),
        Visible:    number(values[visibleRows]),
        Total:      number(values[rowCount]),
        Height:     number(values[height]),
        ListHandle: number(values[listHandle]),
    }

    if event[2] == "key" {
        row, first := view.Navigate(number(values[highlight]), number(event[3]))

        if row >= 0 {
            call("previewChoice", event[1], num(row), num(first))
        }

        return nil
    }

    dpi := rasterDPI(w.dpi)
    layer, first, delay := w.guest.ChoiceBar(view, dpi, event[2], number(event[3]), number(event[4]))

    if layer != nil {
        size := image.Pt(number(values[canvasWidth]), number(values[canvasHeight]))

        w.uploadChoice(name, layer, size)
        call("paintChoiceBar", event[1], num(first), num(delay))
    }

    viewport := pm.ChoiceRows{
        Handle:    number(values[fieldHandle]),
        First:     first,
        Width:     number(values[rowWidth]),
        Height:    number(values[rowHeight]),
        Highlight: number(values[highlight]),
        Focused:   values[focused] == "1",
    }

    if err := w.guest.PrepareChoice(viewport.Handle); err != nil {
        return err
    }

    rows := w.guest.ChoiceImage(viewport, dpi, &w.painter)

    if rows != nil {
        size := image.Pt(number(values[rowCanvasWidth]), number(values[rowCanvasHeight]))

        w.uploadChoice(rowsName, rows, size)
    }

    call("paintChoiceRows", event[1], strconv.FormatBool(rows != nil))

    return nil
}

// uploadChoice retains the full device resolution on Aqua. Other Tk
// implementations use a photo at the canvas's requested point size.
func (w *window) uploadChoice(name string, layer *image.RGBA, size image.Point) {
    if !w.listRasters.upload(name, layer, size) {
        art := resample(layer, size.X, size.Y)

        call("image", "create", "photo", name, "-data", photo(art), "-format", "png")
    }
}

// drawRaster keeps device resolution separate from the logical hit target.
// Tk photos use point-sized fallback pixels on hosts without a native bridge.
func (w *window) drawRaster(canvas, name string, frame *image.RGBA, x, y, width, height int, tag string) {
    size := image.Pt(
        pixels(x + width, w.dpi) - pixels(x, w.dpi),
        pixels(y + height, w.dpi) - pixels(y, w.dpi),
    )

    if size.X <= 0 || size.Y <= 0 {
        return
    }

    if !w.rasters.upload(name, frame, size) {
        art := resample(frame, size.X, size.Y)

        call("image", "create", "photo", name, "-data", photo(art), "-format", "png")
    }

    call("browserIcon", canvas, num(x), num(y), name, tag)
}

// bindControlTargets forwards the logical press targets, including the
// BS_NOPOINTERFOCUS policy, independently of the device raster.
func bindControlTargets(client, strip *pm.ClientView) {
    var buttons, noFocus []string

    for _, view := range []*pm.ClientView{client, strip} {
        if view == nil {
            continue
        }

        //button input uses the upper-left corner of FID_CLIENT as its origin
        offset := 0

        if view == strip {
            offset = -view.Height
        }

        for _, box := range view.Buttons {
            area := []string{num(box.X), num(box.Y + offset), num(box.W), num(box.H)}

            buttons = append(buttons, area...)

            if box.NoPointerFocus {
                noFocus = append(noFocus, area...)
            }
        }
    }

    call("set", "::clientButtons", strings.Join(buttons, " "))
    call("set", "::noFocusButtons", strings.Join(noFocus, " "))
}

// paintGLClient bypasses redundant Retina resampling and uploads for a
// plain opaque guest GL framebuffer. Native AppKit scales the original
// guest pels to the canvas extent; other clients retain normal composition.
func (w *window) paintGLClient(client *pm.ClientView) bool {
    const name = "glClientFrame"

    frame := w.guest.OpenGLClientFrame(client)

    if frame == nil {
        w.glPlanes.close()

        w.glFrame = nil

        w.releaseNativeGLKeys()

        call("set", "::plainGLClient", "0")

        return false
    }

    call("set", "::plainGLClient", "1")
    w.installNativeGLKeys()

    size := image.Pt(pixels(client.Width, w.dpi), pixels(client.Height, w.dpi))

    layered := w.glPlanes.active

    if w.glPlanes.present(w, client, frame, size) {
        w.glFrame, w.glSize = frame, size

        return true
    }

    if layered {
        w.glPlanes.close()

        w.glFrame = nil
    }

    if w.glFrame != frame || w.glSize != size {
        w.drawRaster(".paper.view", name, frame, 0, 0, client.Width, client.Height, "controls")

        w.glFrame, w.glSize = frame, size
    } else {
        w.rasters.keep(name)
        call("browserIcon", ".paper.view", "0", "0", name, "controls")
    }

    return true
}

// paintControlImages shares the PM renderer across both frame controls and
// the client. The prefix keeps independent native image names for each.
func (w *window) paintControlImages(canvas, prefix string, content *pm.ClientView, dpi int) {
    painted := false

    for band := range content.ControlBands(dpi) {
        name := prefix + "controlLayer"

        if painted {
            name += num(band.Top)
        }

        w.drawRaster(canvas, name, band.Image, 0, band.Top, content.Width, band.Height, "controls")

        painted = true
    }

    if painted {
        return
    }

    paintMarks(canvas, content.ControlMarks())

    if bar := content.ScrollLayer(dpi); bar != nil {
        left := content.Width - content.ScrollWidth

        w.drawRaster(canvas, prefix + "frameBar", bar, left, 0, content.ScrollWidth, content.Height, "controls")
    }
}

// paintChildScrollbars paints the shared control scrollbars above text
// and icons in either surface. Positions are local to the owning window.
func (w *window) paintChildScrollbars(canvas, prefix string, content *pm.ClientView, dpi int) {
    for i, bar := range content.ScrollImages(dpi) {
        name := prefix + "childBar" + num(i)

        w.drawRaster(canvas, name, bar.Image, bar.X, bar.Y, bar.W, bar.H, "controls")
    }
}

// frameContent returns the client and the independent upper strip for the
// current frame. Either may be absent in a video or bitmap window.
func (w *window) frameContent() (client, strip *pm.ClientView, popup *pm.PopupView) {
    if frame := w.guest.Browser(); frame != nil {
        return &frame.ClientView, frame.Strip, frame.Popup
    }

    client, strip = w.guest.Canvas(), w.guest.ToolbarContent()

    if client != nil {
        popup = client.Popup
    }

    return client, strip, popup
}

// renderClient replaces the retained PM drawings, including when a bitmap
// takes over the client. Cache only the current frame's strips so traversing
// directories does not retain old documents.
// Update text and protection on existing widgets without replacing their focus.
func (w *window) renderClient() {
    defer w.rasters.finish()

    client, strip, popup := w.frameContent()
    source := w.entrySource
    w.entrySource = ""

    bindControlTargets(client, strip)

    if client != nil && client.Dialog {
        size := image.Pt(client.Width, client.Height)

        if w.dialogSize != size {
            w.dialogSize = size

            call("resizeDialog", num(size.X), num(size.Y))
        }
    }

    //the bitmap stays on the canvas even when the new frame has no PM overlay
    call(".paper.view", "delete", "guest")

    if client == nil && strip == nil {
        w.glPlanes.close()

        w.glFrame = nil

        w.releaseNativeGLKeys()

        call("set", "::plainGLClient", "0")
        w.releaseStrips(0)
        w.renderFields(nil, nil)

        return
    }

    dpi := rasterDPI(w.dpi)
    photos := map[pm.IconRun]string{}
    icons := func(canvas string, src []pm.IconRun) {
        for _, icon := range src {
            key := icon
            key.X, key.Y, key.Window = 0, 0, 0
            name, ok := photos[key]

            if !ok {
                if len(photos) >= 64 {
                    continue
                }

                art := w.guest.Image.PointerIcon(icon)

                if art == nil {
                    continue
                }

                name = "rowIcon" + num(len(photos))
                im := resample(art, pixels(icon.W, w.dpi), pixels(icon.H, w.dpi))

                call("image", "create", "photo", name, "-data", photo(im), "-format", "png")

                photos[key] = name
            }

            call("browserIcon", canvas, num(icon.X), num(icon.Y), name, "icon")
        }
    }

    count, budget := 0, pm.TextPixelBudget
    stringsAt := func(canvas string, src []pm.TextRun) {
        for _, r := range src {
            run, ok := r.Strip(dpi, &budget)

            if !ok {
                continue
            }

            key, anchor := placeStrip(run, r.Left(), r.Y, w.dpi)
            name := "pmText" + num(count)

            if count == len(w.strips) {
                w.strips = append(w.strips, stripKey{})
            }

            w.textStrip(&w.rasters, name, key, &w.strips[count])
            call(
                canvas, "create", "image", num(anchor.X), num(anchor.Y),
                "-image", name, "-anchor", "nw", "-tags", "guest glyphs text",
            )

            count++
        }
    }

    if strip != nil {
        const parent = ".tools.background" // Guest-owned frame drawing surface.

        call(parent, "delete", "guest")
        w.paintControlImages(parent, "strip", strip, dpi)
        icons(parent, strip.Icons)
        stringsAt(parent, strip.Runs)
        w.paintChildScrollbars(parent, "strip", strip, dpi)
    }

    if client == nil {
        w.glPlanes.close()

        w.glFrame = nil

        w.releaseNativeGLKeys()

        call("set", "::plainGLClient", "0")
        w.renderFields(nil, strip)
        w.releaseStrips(count)

        return
    }

    areas := []string{
        "armScroll", num(client.ScrollDelay),
        num(client.Width - client.ScrollWidth), "0", num(client.ScrollWidth), num(client.Height),
    }

    for _, box := range client.ScrollControls {
        areas = append(areas, num(box.X), num(box.Y), num(box.W), num(box.H))
    }

    call(areas...)

    if !w.paintGLClient(client) {
        w.paintControlImages(".paper.view", "", client, dpi)
    }

    if picture := client.Picture; picture != nil {
        art := resample(picture.Image, pixels(picture.W, w.dpi), pixels(picture.H, w.dpi))

        call(
            "image",
            "create",
            "photo",
            "clientPicture",
            "-data",
            photo(art),
            "-format",
            "png",
        )
        call("browserIcon", ".paper.view", num(picture.X), num(picture.Y), "clientPicture", "picture")
    }

    if !w.glPlanes.active {
        icons(".paper.view", client.Icons)
        stringsAt(".paper.view", client.Runs)
    }

    w.paintInversions(client, dpi)

    if c := client.Caret; c != nil {
        call("paintCaret", num(c.X), num(c.Y), num(c.W), num(c.H), num(client.CaretStyle))
    }

    if client.StatusHeight > 0 {
        call(".fileStatus", "delete", "all")
        paintMarks(".fileStatus", client.StatusMarks)
        stringsAt(".fileStatus", client.StatusText)
    }

    if layers := popup.Layers(); len(layers) != 0 {
        for depth, layer := range layers {
            name := ".pmPopup"

            if depth > 0 {
                name = ".pmParent" + num(depth)
            }

            name = call(
                "popupLevel",
                name,
                num(layer.X),
                num(layer.Y),
                num(layer.W),
                num(layer.H),
                num(layer.Handle),
            )

            if !w.paintPopup(depth, name, layer) {
                content := &pm.ClientView{Width: layer.W, Height: layer.H, Marks: layer.Marks}

                call(name, "delete", "all")
                w.paintControlImages(name, "popup" + num(depth), content, dpi)
                icons(name, layer.Icons)
                stringsAt(name, layer.Runs)
            }
        }

        levels := len(layers)
        w.popups = w.popups[:levels]

        call("placePopup", num(levels), num(popup.Handle))
    }

    w.paintChildScrollbars(".paper.view", "", client, dpi)
    w.renderFields(client, strip)

    if popup == nil && len(w.popups) != 0 {
        w.popups = nil

        call("hidePopup", num(client.Focus))
    }

    //WinSetFocus in an entry's owner can select another field or a
    //painted button. Never override a popup or a newer widget focus
    if source != "" && popup == nil && call("focus") == source {
        call("focusClientControl", num(client.Focus))
    }

    if popup == nil && (client.Dialog || client.TabStops) {
        call("finishTab", num(client.Focus))
    }

    for _, tip := range client.Tip.Layers() {
        marks := make([]pm.Mark, len(tip.Marks))

        for i, mark := range tip.Marks {
            mark.X += tip.X
            mark.Y += tip.Y
            marks[i] = mark
        }

        for i := range tip.Runs {
            tip.Runs[i].X += tip.X
            tip.Runs[i].Y += tip.Y
        }

        for i := range tip.Icons {
            tip.Icons[i].X += tip.X
            tip.Icons[i].Y += tip.Y
        }

        paintMarks(".paper.view", marks)
        icons(".paper.view", tip.Icons)
        stringsAt(".paper.view", tip.Runs)
    }

    w.releaseStrips(count)
}

// renderFields synchronizes both parents before retiring any field. A guest
// can reparent an entry while preserving its PM window handle.
func (w *window) renderFields(client, strip *pm.ClientView) {
    call("set", "::formFields", "")
    call("set", "::fieldRects", "")
    call("pmClip::begin")

    if client != nil {
        w.placeFields(".paper.view", client)
    }

    if strip != nil {
        w.placeFields(".tools", strip)
    }

    focus := ""

    if client != nil && client.Popup == nil {
        focus = num(client.Focus)
    } else if client == nil && strip != nil {
        focus = num(strip.Focus)
    }

    changed := call("finishFields", focus) == "1"

    w.syncEditors(client, strip)

    if changed {
        call("focusMappedField")
    }
}

// placeFields uses the control's own parent coordinates for painting, input
// and clipping. The same layout and selection protocol serves both parents.
func (w *window) placeFields(parent string, client *pm.ClientView) {
    for _, f := range client.Fields {
        width, height := f.W, f.H

        if page := f.Viewport; page != nil {
            width, height = page.Width, page.Height
        }

        if w.Theme != "native" && len(f.Clips) != 0 {
            args := []string{"pmClip::expose", parent + ".f" + num(f.Handle)}

            for _, area := range f.Clips {
                args = append(args,
                    num(pixels(area.Min.X, w.dpi)),
                    num(pixels(area.Min.Y, w.dpi)),
                    num(pixels(area.Max.X, w.dpi)),
                    num(pixels(area.Max.Y, w.dpi)),
                )
            }

            call(args...)
        }

        selected := num(f.Selected)

        if f.SelectedRows != nil {
            rows := []string{"multiple", num(f.CursorRow)}

            for _, index := range f.SelectedRows {
                rows = append(rows, num(index))
            }

            selected = strings.Join(rows, " ")
        }

        cell := num(f.RowHeight)

        if f.ListAreas != nil {
            rows, bar := f.ListAreas.Rows, f.ListAreas.Bar
            cell = strings.Join([]string{
                cell, num(f.ListTop), strconv.FormatBool(f.ListDisabled),
                num(rows.X), num(rows.Y), num(rows.W), num(rows.H),
                num(bar.X), num(bar.Y), num(bar.W), num(bar.H),
            }, " ")
        }

        combo := f.Choices != nil && !f.List
        args := []string{
            "browserField", parent, num(f.Handle),
            num(f.X), num(f.Y), num(width), num(height),
            f.Text, selected, strconv.FormatBool(combo),
            strconv.FormatBool(f.List), cell,
            strconv.FormatBool(client.Dialog || w.Theme != "native"),
            strconv.FormatBool(f.Editable),
            strconv.FormatBool(f.ReadOnly),
            strconv.FormatBool(f.Multiline),
            strconv.FormatBool(f.InPlace),
        }

        if f.Multiline && !f.InPlace {
            args = append(args, num(f.Anchor), num(f.Cursor), strconv.FormatBool(f.Wrap))

            if page := f.Viewport; page != nil {
                args = append(args, num(page.First), num(page.Left), num(page.TextWidth))
            }
        }

        call(append(args, f.Choices...)...)
    }
}

// importDocument copies a host-selected file to the private drive. A live
// file dialog may select it. The current document and history stay intact.
func (w *window) importDocument() error {
    path := call("tk_getOpenFile", "-parent", ".")

    if path == "" {
        return nil
    }

    name, err := program.Import(w.guest.Drive, path)

    if err != nil {
        Alert(err.Error())

        return nil
    }

    w.guest.SelectImportedFile(name)

    return nil
}

// chooseDrive lists the mounted volumes and offers a read-only snapshot by
// default. Profiles remember the selected folder and access mode.
// The guest owns navigation and never receives the source folder's host path.
func (w *window) chooseDrive() error {
    hint := w.label("Read-only copy for this session")
    rwLabel, syncLabel := "", ""

    if w.Options.Workspace != nil && w.Options.Workspace.MountFolder != nil {
        hint = w.label("Remember this folder for future sessions (read-only by default)")
        rwLabel = w.label("Read-write (changes synchronize on exit)")
        syncLabel = w.label("Save workspace and sync writable drives")
    }

    choice := call(
        "drivePicker",
        w.guest.Drive.Letters(),
        w.label("Virtual drives"),
        w.label("Mount folder…"),
        hint,
        w.label("Cancel"),
        rwLabel,
        syncLabel,
    )

    if choice == "sync" && w.Options.Workspace != nil && w.Options.Workspace.Sync != nil {
        if err := w.Options.Workspace.Sync(w.guest.Drive, true); err != nil {
            Alert(err.Error())
        }

        return nil
    }

    parts := strings.Fields(choice)

    if len(parts) == 0 {
        return nil
    }

    folder := call(
        "tk_chooseDirectory",
        "-parent",
        ".",
        "-mustexist",
        "1",
        "-title",
        w.label("Mount folder…"),
    )

    if folder == "" {
        return nil
    }

    letter := parts[0]
    rw := len(parts) > 1 && parts[1] == "rw"

    var err error

    if w.Options.Workspace != nil && w.Options.Workspace.MountFolder != nil {
        err = w.Options.Workspace.MountFolder(w.guest.Drive, letter, folder, rw)
    } else {
        var views hostfile.Scope

        defer views.Close()

        var entries map[string][]byte

        entries, err = program.SnapshotIn(folder, &views)

        if err == nil {
            err = w.guest.Drive.MountFolderSnapshot(letter, folder, entries, false)
        }
    }

    if err != nil {
        if w.guest.Stopped() {
            return err
        }

        Alert(err.Error())
    }

    return nil
}

// paintMarks batches a window's retained GPI primitives into a single Tcl call.
func paintMarks(canvas string, marks []pm.Mark) {
    const (
        prefix = 2 // Procedure and canvas path.
        fields = 8 // Geometry, ink, dotted line, circular fill and triangle vertices.
    )

    args := make([]string, 0, prefix + fields * len(marks))
    args = append(args, "paintMarks", canvas)

    for _, r := range marks {
        var vertices []string

        for _, point := range r.Triangle() {
            vertices = append(vertices, num(point.X), num(point.Y))
        }

        args = append(
            args,
            num(r.X),
            num(r.Y),
            num(r.W),
            num(r.H),
            fmt.Sprintf("#%06x", r.RGB),
            strconv.FormatBool(r.Dotted),
            strconv.FormatBool(r.Disk),
            strings.Join(vertices, " "),
        )
    }

    call(args...)
}
