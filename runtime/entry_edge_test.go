package pm

import (
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestEntryFractionalRim compares the editor paper with its unfocused
// background. The second hairline must stop at the first editable pixel.
func TestEntryFractionalRim(t *testing.T) {
    const (
        narrow = logicalDPI * 5 / 4 // At 125 percent a one-pel line rounds down.
        dpi    = logicalDPI * 3 / 2 // A one-pel line rounds to two device pixels.
        origin = 0                  // A border starting at an even coordinate exercises the half-pixel edge.
        text   = "Élan.jpg"
    )

    p, field := editorFixture(wcEntryField, entryMargin, pmfont.Default)
    field.X, field.Y = origin, origin
    p.titles[field.Handle] = text

    view := ClientView{Width: field.W, Height: field.H}
    item := dialogItem{
        Handle: field.Handle,
        Class:  wcEntryField,
        Style:  entryMargin | wsVisible,
        W:      field.W,
        H:      field.H,
    }

    p.drawItem(&view, item)

    //an opaque field must cover gaps between individually rounded hairlines
    if layer := view.ControlLayer(narrow); layer == nil || !layer.Opaque() {
        t.Fatal("entry field exposed the parent through its recessed border")
    }

    var editor EditorLayout
    var painter pmfont.Painter

    if !editor.Update(p, field, EditorDraft{Text: text}, dpi) {
        t.Fatal("missing editor")
    }

    layer := editor.Draw(&painter)
    inactive := image.NewRGBA(view.deviceClient(dpi))

    view.PaintAtDPI(inactive, dpi)

    if layer == nil {
        t.Fatal("missing active text layer")
    }

    at := editor.Interior().Min

    for y := range layer.Rect.Dy() {
        for x := range layer.Rect.Dx() {
            if layer.RGBAAt(x, y) != inactive.RGBAAt(at.X + x, at.Y + y) {
                t.Fatalf("editor changed its background or text upon focus at %d,%d", x, y)
            }
        }
    }
}
