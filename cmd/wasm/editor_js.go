package main

import (
    "image"
    "math"
    "syscall/js"

    pm "pmanywhere/runtime"
)

// editorLayout caches only the currently focused browser draft. Its field
// comes from the active client, independent of suspended owner snapshots.
var editorLayout pm.EditorLayout

// readDraft copies one text and selection snapshot from a live host editor.
func readDraft(request js.Value) pm.EditorDraft {
    return pm.EditorDraft{
        Text:   request.Get("text").String(),
        Anchor: request.Get("anchor").Int(),
        Cursor: request.Get("cursor").Int(),
    }
}

// editLayer converts the DOM widget selection into PM insertion positions.
// The action is local to the host. It never dispatches a guest message,
// advances a suspended worker or changes the current guest clipboard.
func editLayer(request js.Value) any {
    action := request.Get("action").String()

    if guest == nil || guest.Presentation == nil || action == "close" {
        editorLayout = pm.EditorLayout{}

        return nil
    }

    dpi := displayDPI()
    scale := float64(dpi) / baseDPI
    draft := readDraft(request)
    draft.Action = action
    draft.Extend = request.Get("extend").Bool()
    draft.Point = image.Pt(
        int(math.Round(request.Get("x").Float() * scale)),
        int(math.Round(request.Get("y").Float() * scale)),
    )

    field := pm.FieldView{
        ControlBox: pm.ControlBox{
            X: request.Get("left").Int(),
            Y: request.Get("top").Int(),
            W: request.Get("width").Int(),
            H: request.Get("height").Int(),
        },
        Handle:    request.Get("handle").Int(),
        Multiline: request.Get("multiline").Bool(),
        Limit:     request.Get("limit").Int(),
    }

    if request.Get("committed").Bool() {
        field.Text = draft.Text
    }

    if page := request.Get("viewport"); page.Type() == js.TypeObject {
        field.Viewport = &pm.TextViewport{
            Width:  page.Get("width").Int(),
            Height: page.Get("height").Int(),
            TopRow: page.Get("top").Int() / max(1, page.Get("rowHeight").Int()),
            Left:   page.Get("left").Int(),
        }
    }

    if !editorLayout.Update(guest.Presentation, field, draft, dpi) {
        editorLayout = pm.EditorLayout{}

        return nil
    }

    ink, paper := editorLayout.Brushes()
    interior := editorLayout.Interior()
    caret := editorLayout.Caret().Sub(interior.Min)
    data := map[string]any{
        "shareText": editorLayout.SharesText(field),
        "anchor":    editorLayout.Anchor,
        "cursor":    editorLayout.Cursor,
        "scale":     scale,
        "ink":       ink,
        "paper":     paper,
        "x":         interior.Min.X,
        "y":         interior.Min.Y,
        "width":     interior.Dx(),
        "height":    interior.Dy(),
        "caret":     []any{caret.Min.X, caret.Min.Y, caret.Dx(), caret.Dy()},
    }

    if editorLayout.Dirty {
        layer := editorLayout.Draw(&painter)

        if layer == nil {
            editorLayout = pm.EditorLayout{}

            return nil
        }

        data["image"] = uploadPixels(layer, true)
    }

    return data
}
