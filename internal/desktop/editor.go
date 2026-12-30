package desktop

import (
    "errors"
    "fmt"
    "image"
    "image/draw"
    "math"
    "strings"

    pm "pmanywhere/runtime"
)

// editorSurface retains the PM layout for a single live Tk input widget.
// A widget token distinguishes delayed events after handle or class reuse.
type editorSurface struct {
    field              pm.FieldView
    path, token, image string
    layout             pm.EditorLayout
    active             bool
    painted            bool
}

// syncEditors preserves unchanged glyphs and retires every closed widget's
// backing store. Native-themed inputs and lists keep their own class painter.
func (w *window) syncEditors(client, strip *pm.ClientView) {
    for _, surface := range w.editors {
        surface.active = false
    }

    for _, view := range []*pm.ClientView{client, strip} {
        if view == nil {
            continue
        }

        for _, field := range view.Fields {
            if field.Choices != nil && !field.Editable {
                continue
            }

            w.attachEditor(call("fieldPath", num(field.Handle)), field)
        }
    }

    for handle, surface := range w.editors {
        if !surface.active {
            call("pmEditor::detach", surface.path, surface.token)

            w.forgetEditor(surface)
            delete(w.editors, handle)
        }
    }
}

// attachEditor applies the PM byte limit to every single-line widget.
// Painted fields also share the same layout, IME and selection handling.
func (w *window) attachEditor(path string, field pm.FieldView) {
    if !field.Multiline {
        call("pmEditor::limit", path, num(field.Handle), num(field.Limit))
        call(
            "pmEditor::applySelection",
            path,
            field.Text,
            num(field.Anchor),
            num(field.Cursor),
            num(int(field.SelectSerial)),
        )
    }

    if w.Theme == "native" {
        return
    }

    if w.editors == nil {
        w.editors = make(map[int]*editorSurface)
    }

    token := call("pmEditor::attach", path, num(field.Handle))
    surface := w.editors[field.Handle]

    if surface == nil || surface.token != token {
        if surface != nil {
            w.forgetEditor(surface)
        }

        surface = &editorSurface{
            path:  path,
            token: token,
            image: "pmEntry" + token,
        }
        w.editors[field.Handle] = surface
    }

    surface.active = true
    surface.field = field

    w.paintEditor(surface, "refresh", image.Point{}, false)
}

// forgetEditor drops the Tk image and its matching native backing.
func (w *window) forgetEditor(surface *editorSurface) {
    if surface.painted {
        call("image", "delete", surface.image)
        w.editorRasters.discard(surface.image)

        surface.painted = false
    }
}

// dispatchEntryEdit gives the focused single-line owner the complete draft
// and proposed edit. A refusal is a normal PM outcome. Painting reads the
// actual result of EN_OVERFLOW, including any owner changes or retry.
func (w *window) dispatchEntryEdit(id, sequence string) error {
    //pmEditor::takeEntry returns two consecutive editor drafts
    const (
        text = iota
        anchor
        cursor
        draftWidth
    )

    path := call("fieldPath", id)
    edit := call("pmEditor::takeEntry", path, sequence)

    if edit == "" {
        return nil
    }

    draft := func(offset int) pm.EditorDraft {
        return pm.EditorDraft{
            Text:   call("lindex", edit, num(offset + text)),
            Anchor: number(call("lindex", edit, num(offset + anchor))),
            Cursor: number(call("lindex", edit, num(offset + cursor))),
        }
    }

    err := w.guest.TryEntryEdit(number(id), draft(0), draft(draftWidth))

    if errors.Is(err, pm.ErrEntryOverflow) {
        err = nil
    }

    if err != nil && !w.guest.Stopped() {
        Alert(err.Error())

        return nil
    }

    if err == nil && w.frameID == w.guest.FrameHandle() && w.dialogID == w.guest.DialogHandle() {
        w.entrySource = path
    }

    return err
}

// editorEvent handles only numeric host state, never a guest callback.
// A late pointer event must not move the caret of a replacement editor.
func (w *window) editorEvent(event []string) {
    const (
        handle = 1 + iota // pmEditor::notify arguments following "editor".
        token
        action
        x
        y
        extend
        count
    )

    if len(event) != count {
        return
    }

    surface := w.editors[number(event[handle])]

    if surface == nil || surface.token != event[token] {
        return
    }

    point := image.Pt(number(event[x]), number(event[y]))

    w.paintEditor(surface, event[action], point, number(event[extend]) != 0)
}

// editorPoint converts between Tk screen points and physical backing pixels.
// The same conversion is used for pointer positions and insertion marks.
func editorPoint(pt image.Point, to, from int) image.Point {
    scale := float64(to) / float64(from)

    return image.Pt(
        int(math.Round(float64(pt.X) * scale)),
        int(math.Round(float64(pt.Y) * scale)),
    )
}

// paintEditor reads the native draft only for an active field. Changing
// selection never posts EN_CHANGE, creates undo entries or moves focus.
func (w *window) paintEditor(surface *editorSurface, action string, point image.Point, extend bool) {
    state := strings.Fields(call("pmEditor::selection", surface.path))

    const (
        focus = iota // pmEditor::selection result in normalized host characters.
        anchor
        cursor
        count
    )

    if len(state) != count {
        return
    }

    field := surface.field
    active := number(state[focus]) != 0
    dpi := rasterDPI(w.dpi)
    draft := pm.EditorDraft{
        Text:   field.Text,
        Anchor: number(state[anchor]),
        Cursor: number(state[cursor]),
        Action: action,
        Extend: extend,
    }

    layout := &surface.layout

    if active {
        draft.Text = call("editorText", surface.path)

        if action == "pointer" || action == "drag" || action == "word" || action == "line" {
            draft.Point = editorPoint(point, dpi, w.dpi).Add(layout.Interior().Min)
        }
    } else {
        draft.Action = "idle"
    }

    if !layout.Update(w.guest.Presentation, field, draft, dpi) {
        call("pmEditor::hide", surface.path)

        return
    }

    if !active && field.Editable && call("winfo", "ismapped", surface.path) != "1" {
        return
    }

    if active && (draft.Anchor != layout.Anchor || draft.Cursor != layout.Cursor) {
        call("pmEditor::select", surface.path, num(layout.Anchor), num(layout.Cursor))
    }

    interior := layout.Interior()
    device := interior.Add(image.Pt(pixels(field.X, dpi), pixels(field.Y, dpi)))
    origin := editorPoint(device.Min, w.dpi, dpi)
    size := editorPoint(device.Max, w.dpi, dpi).Sub(origin)
    offset := device.Min.Sub(editorPoint(origin, dpi, w.dpi))
    name := ""

    if layout.Dirty || !surface.painted {
        layer := layout.Draw(&w.painter)

        if layer == nil {
            call("pmEditor::hide", surface.path)

            return
        }

        name = surface.image

        w.uploadEditor(name, layer, dpi, offset)

        surface.painted = true
    }

    caret := image.Rectangle{}

    if active {
        caret = layout.Caret().Sub(interior.Min).Add(offset)
        caret = image.Rectangle{
            Min: editorPoint(caret.Min, w.dpi, dpi),
            Max: editorPoint(caret.Max, w.dpi, dpi),
        }
    }

    ink, paper := layout.Brushes()

    call(
        "pmEditor::paint",
        surface.path,
        name,
        fmt.Sprintf("#%06x", ink),
        fmt.Sprintf("#%06x", paper),
        num(origin.X), num(origin.Y), num(size.X), num(size.Y),
        num(caret.Min.X), num(caret.Min.Y), num(caret.Max.X), num(caret.Max.Y),
    )
}

// uploadEditor pads fractional Tk positions to integer points without
// stretching the glyph advances on a high-density display.
func (w *window) uploadEditor(name string, layer *image.RGBA, dpi int, offset image.Point) {
    points := editorPoint(layer.Rect.Size(), w.dpi, dpi)
    points.X, points.Y = max(1, points.X), max(1, points.Y)
    backing := editorPoint(points, dpi, w.dpi)

    if offset != (image.Point{}) || backing != layer.Rect.Size() {
        aligned := image.NewRGBA(image.Rectangle{Max: backing})

        draw.Draw(aligned, layer.Rect.Add(offset), layer, image.Point{}, draw.Src)

        layer = aligned
    }

    if !w.editorRasters.upload(name, layer, points) {
        scaled := resample(layer, points.X, points.Y)

        call("image", "create", "photo", name, "-data", photo(scaled), "-format", "png")
    }
}
