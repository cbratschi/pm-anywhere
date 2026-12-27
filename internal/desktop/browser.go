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
            name := "pmText" + num(count)

            if count == len(w.strips) {
                w.strips = append(w.strips, stripKey{})
            }

            if w.strips[count] != key {
                call(
                    "image",
                    "create",
                    "photo",
                    name,
                    "-data",
                    photo(w.painter.Draw(key.font, key.text, key.ink, key.dpi, width)),
                    "-format",
                    "png",
                )

                w.strips[count] = key
            }

            x := r.Left()
            tag := "text"

            if view != nil && canvas == ".paper.view" {
                treeLink := r.X < view.TreeWidth && r.Y >= view.TreeTop
                fileLink := r.X >= view.TreeWidth + view.Split && (r.Color == 1 || r.Color == 9)

                if treeLink || fileLink {
                    tag = "link"
                }
            }

            call("browserIcon", canvas, num(x), num(r.Y), name, tag)

            count++
        }
    }

    var fields []pm.FieldView

    if content != nil {
        fields = content.Fields

        call("armScroll", num(content.ScrollDelay), num(content.Width - content.ScrollWidth))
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
            strconv.FormatBool(f.List),
            strconv.FormatBool(content != nil && content.Dialog),
            strconv.FormatBool(f.Editable),
            strconv.FormatBool(f.ReadOnly),
        }

        call(append(args, f.Choices...)...)
    }

    call("finishFields")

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

// importDocument makes one user-selected copy and asks the guest to enumerate
// its root again. Existing entries, history and selection remain guest-owned.
func (w *window) importDocument() error {
    view := w.guest.Browser()

    if view == nil {
        return nil
    }

    path := call("tk_getOpenFile", "-parent", ".")

    if path == "" {
        return nil
    }

    if _, err := program.Import(w.guest.Drive, path); err != nil {
        Alert(err.Error())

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
    args := make([]string, 0, 2 + 6 * len(marks))
    args = append(args, "paintMarks", canvas)

    for _, r := range marks {
        args = append(
            args,
            num(r.X),
            num(r.Y),
            num(r.W),
            num(r.H),
            fmt.Sprintf("#%06x", r.RGB),
            strconv.FormatBool(r.Dotted),
        )
    }

    call(args...)
}
