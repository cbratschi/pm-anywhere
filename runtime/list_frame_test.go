package pm

import (
    "hash/crc32"
    "image"
    "image/draw"
    "math"
    "testing"
)

// TestListWarpEdges checks every frame and scrollbar pel outside the text
// area. The Warp 4 references are the File list in Open at (218,123) and
// Screen resolution in Display at (23,203). The row-major samples use black,
// white, PM shadow (125/130), shaft (186/195) and face (207), normalized
// to the corresponding system grays before computing the reference CRC.
func TestListWarpEdges(t *testing.T) {
    const (
        listID    = 130 // A test control, independent of any resource ID.
        origin    = 0   // The control occupies the full client.
        only      = 1   // One field and one horizontal child scrollbar.
        rowHeight = 14  // Logical Warp 4 row pitch in Display.
    )

    for _, sample := range []struct {
        name     string
        size     image.Point
        rows     image.Rectangle
        count    int
        checksum uint32
    }{{
        name:     "Open",
        size:     image.Pt(197, 146),
        rows:     image.Rect(2, 2, 181, 130),
        count:    3,
        checksum: 0xa955805b,
    }, {
        name:     "Display",
        size:     image.Pt(160, 74),
        rows:     image.Rect(2, 2, 144, 58),
        count:    5, // Four visible rows and a thumb covering four fifths of the track.
        checksum: 0x34b5dc55,
    }} {
        p := newPresentation()
        style := lsNoAdjustPos | lsHorzScroll
        h := p.addSystemControl(listID, wcListBox, style, "", origin, origin, sample.size.X, sample.size.Y)
        c := p.controls[h]
        view := ClientView{Width: sample.size.X, Height: sample.size.Y}

        c.port.height = rowHeight
        c.items = make([]string, sample.count)

        p.drawItem(&view, c.dialogItem)
        p.addField(&view, c.dialogItem)

        if len(view.Fields) != only || len(view.ScrollControls) != only || view.Fields[0].ListAreas == nil {
            t.Fatalf("%s lost a list component", sample.name)
        }

        areas := view.Fields[0].ListAreas

        if got := areas.Rows.bounds(); got != sample.rows {
            t.Fatalf("%s text bounds %v, want %v", sample.name, got, sample.rows)
        }

        layer := view.ControlLayer(logicalDPI)
        bar := areas.Bar
        request := ChoiceViewport{
            Height:     bar.H,
            Visible:    sample.rows.Dy() / rowHeight,
            Total:      sample.count,
            ListHandle: h,
        }
        vertical, _, _ := p.ChoiceBar(request, logicalDPI, "paint", origin, origin)

        if layer == nil || vertical == nil || vertical.Bounds().Size() != bar.bounds().Size() {
            t.Fatalf("%s missing frame or vertical scrollbar", sample.name)
        }

        view.paintScrollImages(layer, logicalDPI)
        draw.Draw(layer, bar.bounds(), vertical, image.Point{}, draw.Src)

        var gray []byte

        for y := range view.Height {
            for x := range view.Width {
                if image.Pt(x, y).In(sample.rows) {
                    continue
                }

                pixel := layer.RGBAAt(x, y)

                if pixel.R != pixel.G || pixel.R != pixel.B || pixel.A != math.MaxUint8 {
                    t.Fatalf("%s unexpected color at %d,%d: %+v", sample.name, x, y, pixel)
                }

                gray = append(gray, pixel.R)
            }
        }

        if got := crc32.ChecksumIEEE(gray); got != sample.checksum {
            t.Errorf("%s frame gave %#x, want %#x", sample.name, got, sample.checksum)
        }
    }
}
