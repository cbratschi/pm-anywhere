package desktop

import (
    "fmt"
    "image"
    "strconv"
    "strings"

    "pmanywhere/internal/pmfont"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// stripKey identifies reusable Tk images across repeated paints. Position
// and pointer state do not affect glyph coverage.
type stripKey struct {
    font            pmfont.Face
    text            string
    ink, dpi, width int
}

// outlineFamily keeps clipping, transformed glyphs and custom fonts on the
// portable painter. On Aqua an ordinary photo has just one pixel per point.
func (w *window) outlineFamily(key stripKey) string {
    f := key.font

    if !w.vectorText || f.Italic || f.Vertical || f.Shear != 0 || f.Width() != f.Size() {
        return ""
    }

    metrics := f.Metrics()

    if metrics.Width(key.text) > key.width || strings.ContainsAny(key.text, "\r\n\t\x00") {
        return ""
    }

    if family, _ := metrics.WarpVector(); family != "" && w.warpOutlines {
        return family
    }

    switch metrics.Source {
        case "Workplace Sans", "Go Mono":
            return metrics.Source

        case "Go Regular":
            return "Go"

        default:
            return ""
    }
}

// outlineText passes PM character advances separately from the literal guest
// string so Core Text rounding cannot accumulate along a line.
func outlineText(canvas string, x, y int, tag, family string, key stripKey) {
    metrics := key.font.Metrics()
    weight := "normal"

    if metrics.Bold {
        weight = "bold"
    }

    var advances strings.Builder

    for _, r := range key.text {
        advances.WriteString(num(metrics.Width(string(r))))
        advances.WriteByte(' ')
    }

    call(
        "browserText",
        canvas,
        num(x),
        num(y + metrics.Ascent),
        tag,
        family,
        num(key.font.HorizontalEm()),
        weight,
        fmt.Sprintf("#%06x", key.ink),
        key.text,
        advances.String(),
    )
}

// textStrip caches a PM raster under the Tk image name for the current frame.
func (w *window) textStrip(name string, key stripKey) {
    art := w.painter.Draw(key.font, key.text, key.ink, key.dpi, key.width)

    call("image", "create", "photo", name, "-data", photo(art), "-format", "png")
}

// paintOutline inverts the underlying fills in paint order. The last
// intersecting fill determines the stroke color on each selected row.
func paintOutline(view *pm.BrowserView) {
    for _, edge := range view.Outline {
        strip := image.Rect(edge.X, edge.Y, edge.X + edge.W, edge.Y + edge.H)
        edge.RGB ^= 0xcccccc
        parts := []pm.Mark{edge}

        for _, fill := range view.Marks {
            overlap := strip.Intersect(image.Rect(fill.X, fill.Y, fill.X + fill.W, fill.Y + fill.H))

            if overlap.Empty() {
                continue
            }

            parts = append(parts, pm.Mark{
                X:   overlap.Min.X,
                Y:   overlap.Min.Y,
                W:   overlap.Dx(),
                H:   overlap.Dy(),
                RGB: fill.RGB ^ 0xffffff,
            })
        }

        paintMarks(".paper.view", parts)
    }
}

// scrollChoices updates the live list without refreshing the guest
// or committing a selection. A queued event can outlive its list.
func (w *window) scrollChoices(event []string) {
    values := strings.Fields(call("choiceViewport", event[1]))

    if len(values) == 0 {
        return
    }

    //the Tcl choiceViewport procedure returns these fields in logical pels and rows
    const (
        firstRow = iota
        visibleRows
        rowCount
        height
        listHandle
    )

    view := pm.ChoiceViewport{
        First:      number(values[firstRow]),
        Visible:    number(values[visibleRows]),
        Total:      number(values[rowCount]),
        Height:     number(values[height]),
        ListHandle: number(values[listHandle]),
    }
    layer, first, delay := w.guest.ChoiceBar(view, w.dpi, event[2], number(event[3]), number(event[4]))

    if layer != nil {
        call("paintChoiceBar", event[1], photo(layer), num(first), num(delay))
    }
}

// renderClient replays the retained PM drawings. Cache only the current
// frame's strips so traversing directories does not retain old documents.
// Update text and protection on existing widgets without replacing their focus.
func (w *window) renderClient() {
    view, content := w.guest.Browser(), w.guest.Canvas()

    if view == nil && content == nil {
        return
    }

    if content != nil && content.Dialog {
        size := image.Pt(content.Width, content.Height)

        if w.dialogSize != size {
            w.dialogSize = size

            call("resizeDialog", num(size.X), num(size.Y))
        }
    }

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

            call("browserIcon", canvas, num(icon.X), num(icon.Y), name, "link")
        }
    }

    count, budget := 0, 512 * 1024
    stringsAt := func(canvas string, src []pm.TextRun) {
        for _, r := range src {
            width := min(8192, r.Width())
            area := width * r.Font.Metrics().Height()

            if area == 0 || area > budget {
                continue
            }

            budget -= area
            key := stripKey{r.Font, r.Text, r.RGB(), w.dpi, width}
            x := r.Left()
            tag := "text"

            if view != nil && canvas == ".paper.view" {
                treeLink := r.X < view.TreeWidth && r.Y >= view.TreeTop
                fileLink := r.X >= view.TreeWidth + view.Split && (r.Color == 1 || r.Color == 9)

                if treeLink || fileLink {
                    tag = "link"
                }
            }

            if family := w.outlineFamily(key); family != "" {
                outlineText(canvas, x, r.Y, tag, family, key)

                continue
            }

            name := "pmText" + num(count)

            if count == len(w.strips) {
                w.strips = append(w.strips, stripKey{})
            }

            if w.strips[count] != key {
                w.textStrip(name, key)

                w.strips[count] = key
            }

            call("browserIcon", canvas, num(x), num(r.Y), name, tag)

            count++
        }
    }

    var fields []pm.FieldView

    if content != nil {
        fields = content.Fields

        areas := []string{
            "armScroll", num(content.ScrollDelay),
            num(content.Width - content.ScrollWidth), "0", num(content.ScrollWidth), num(content.Height),
        }

        for _, box := range content.ScrollControls {
            areas = append(areas, num(box.X), num(box.Y), num(box.W), num(box.H))
        }

        call(areas...)
        call(".paper.view", "delete", "guest")

        if layer := content.ControlLayer(w.dpi); layer != nil {
            call(
                "image",
                "create",
                "photo",
                "controlLayer",
                "-data",
                photo(layer),
                "-format",
                "png",
            )
            call("browserIcon", ".paper.view", "0", "0", "controlLayer", "controls")
        } else {
            paintMarks(".paper.view", content.ControlMarks())

            if bar := content.ScrollLayer(w.dpi); bar != nil {
                left := content.Width - content.ScrollWidth

                call(
                    "image",
                    "create",
                    "photo",
                    "frameBar",
                    "-data",
                    photo(bar),
                    "-format",
                    "png",
                )
                call("browserIcon", ".paper.view", num(left), "0", "frameBar", "controls")
            }
        }

        if picture := content.Picture; picture != nil {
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

        stringsAt(".paper.view", content.Runs)

        for i, edge := range content.Outline {
            if strip := content.TrackingStrip(edge, w.dpi); strip != nil {
                name := "trackingStrip" + num(i)

                call("image", "create", "photo", name, "-data", photo(strip), "-format", "png")
                call("browserIcon", ".paper.view", num(edge.X), num(edge.Y), name, "tracking")
            }
        }

        if c := content.Caret; c != nil {
            call("paintCaret", num(c.X), num(c.Y), num(c.W), num(c.H), num(content.CaretStyle))
        }

        if content.StatusHeight > 0 {
            call(".fileStatus", "delete", "all")
            paintMarks(".fileStatus", content.StatusMarks)
            stringsAt(".fileStatus", content.StatusText)
        }
    } else {
        call("browserPaint", view.Address)
        call(
            "armScroll",
            num(view.ScrollDelay),
            num(view.Scroll.X),
            num(view.Scroll.Y),
            num(view.Scroll.W),
            num(view.Scroll.H),
        )
        call("browserCursor", w.guest.ResizeCursor())
        call("pointerTimer", num(view.HoverWindow), num(view.HoverSerial), num(view.HoverDelay))

        fields = view.Fields

        paintMarks(".paper.view", view.Marks)
        paintMarks(".tools.gpi", view.ToolMarks)
        paintMarks(".fileStatus", view.StatusMarks)
        stringsAt(".tools.gpi", view.ToolText)
        stringsAt(".fileStatus", view.StatusText)

        if popup := view.Popup; popup != nil {
            for depth, layer := range append(popup.Parents, popup) {
                name := ".pmPopup"

                if depth > 0 {
                    name = ".pmParent" + num(depth)
                }

                call(
                    "popupLevel",
                    name,
                    num(layer.X),
                    num(layer.Y),
                    num(layer.W),
                    num(layer.H),
                    num(layer.Handle),
                )

                if !w.paintPopup(depth, name, layer) {
                    call(name, "delete", "all")
                    paintMarks(name, layer.Marks)
                    icons(name, layer.Icons)
                    stringsAt(name, layer.Runs)
                }
            }

            levels := len(popup.Parents) + 1
            w.popups = w.popups[:levels]

            call("placePopup", num(levels), num(popup.Handle), num(popup.Serial), num(popup.Delay))
        } else {
            w.popups = nil

            call("hidePopup")
        }

        icons(".paper.view", view.Icons)
        stringsAt(".paper.view", view.Runs)
        paintOutline(view)
        paintMarks(".paper.view", view.ScrollMarks)

        if tip := view.Tip; tip != nil {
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

            paintMarks(".paper.view", marks)
            stringsAt(".paper.view", tip.Runs)
        }
    }

    call("set", "::formFields", "")
    call("set", "::fieldRects", "")

    for _, f := range fields {
        args := []string{
            "browserField", num(f.Handle),
            num(f.X), num(f.Y), num(f.W), num(f.H),
            f.Text, num(f.Selected), strconv.FormatBool(f.Choices != nil),
            strconv.FormatBool(f.List), num(f.RowHeight),
            strconv.FormatBool(content != nil && content.Dialog),
            strconv.FormatBool(f.Editable),
            strconv.FormatBool(f.ReadOnly),
            strconv.FormatBool(f.Multiline),
            strconv.FormatBool(f.InPlace),
        }

        call(append(args, f.Choices...)...)
    }

    call("finishFields")

    if content != nil && content.Dialog {
        call("finishTab", num(content.Focus))
    }

    for i := count; i < len(w.strips); i++ {
        call("image", "delete", "pmText" + num(i))
    }

    w.strips = w.strips[:count]
}

// enterAddress reports invalid local paths without ending a running session.
func (w *window) enterAddress(path string) error {
    err := w.guest.EnterAddress(path)

    if err != nil && !w.guest.Stopped() {
        Alert(err.Error())

        return nil
    }

    return err
}

// importDocument copies the selected file to the virtual drive. File Browser
// enumerates the root again and keeps its own history and selection. Other
// programs can select the copy in an open file dialog without confirming it.
func (w *window) importDocument() error {
    view := w.guest.Browser()
    path := call("tk_getOpenFile", "-parent", ".")

    if path == "" {
        return nil
    }

    name, err := program.Import(w.guest.Drive, path)

    if err != nil {
        Alert(err.Error())

        return nil
    }

    if view == nil {
        w.guest.SelectImportedFile(name)

        return nil
    }

    if strings.EqualFold(view.Address, "C:\\") {
        return w.guest.Command(105)
    }

    return w.enterAddress("C:\\")
}

// chooseDrive exposes an existing virtual root or takes one snapshot of a
// folder selected through the host. The guest never supplies the host path.
func (w *window) chooseDrive() error {
    choice := call(
        "drivePicker",
        w.guest.Drive.Letters(),
        w.label("Open drive"),
        w.label("Mount folder…"),
        w.label("Read-only copy for this session"),
        w.label("Cancel"),
    )

    if choice == "" {
        return nil
    }

    if letter, ok := strings.CutPrefix(choice, "mount "); ok {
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

        entries, err := program.Snapshot(folder)

        if err == nil {
            err = w.guest.Mount(letter, entries)
        }

        if err != nil {
            if w.guest.Stopped() {
                return err
            }

            Alert(err.Error())

            return nil
        }

        choice = letter
    }

    return w.enterAddress(choice + ":\\")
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
