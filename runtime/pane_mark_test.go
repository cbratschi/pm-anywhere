package pm

import (
    "bytes"
    "image"
    "image/draw"
    "testing"
)

// TestPaneMarkCoverage compares each projected source against a complete
// device raster with only the real obstruction removed. A central sibling
// splits the pane, but a nearby one-pel border must retain its full weight.
func TestPaneMarkCoverage(t *testing.T) {
    const (
        parent     = 712 // Unrelated guest HWNDs.
        child      = 845
        ink        = 0x2575b4
        width      = 38 // Parent extent in PM pels.
        height     = 26
        stroke     = 1 // A logical GPI hairline.
        border     = 3 // Odd origin exposes unequal 150% edge rounding.
        left       = 12
        right      = 22
        top        = 6
        bottom     = 18
        offsetX    = 4
        offsetY    = 2
        fractional = logicalDPI * 3 / 2
        retina     = fractional * 2
        intact     = 1 // One retained operation for the continuous edge.
        split      = 2 // One part above the obstruction and one below.
    )

    offset := image.Pt(offsetX, offsetY)
    box := image.Rect(0, 0, width, height).Add(offset)
    cover := image.Rect(left, top, right, bottom).Add(offset)
    panes := []clientPane{
        {handle: parent, box: box, clip: box},
        {handle: child, box: cover, clip: cover},
    }
    parts := exposedPanes(panes)
    edge := Mark{X: border, W: stroke, H: height, RGB: ink}
    crossing := Mark{X: left, W: stroke, H: height, RGB: ink, Dotted: true}
    fill := Mark{W: width, H: height, RGB: ink}
    partial := fill
    partial.clip = image.Rect(left, border, right, height - border)

    for _, mark := range []Mark{edge, crossing, fill, partial} {
        p := Presentation{marks: map[int][]Mark{parent: {mark}}}

        var clipped ClientView

        p.paintPanes(&clipped, panes, parts)

        if mark == edge && (len(clipped.Marks) != intact || !clipped.Marks[0].clip.Empty()) {
            t.Fatal("a neighboring child fragmented an intact line", clipped.Marks)
        }

        if (mark == crossing || mark == partial) && len(clipped.Marks) != split {
            t.Fatal("the cutout did not retain two independent parts", clipped.Marks)
        }

        mark.X += offset.X
        mark.Y += offset.Y

        if !mark.clip.Empty() {
            mark.clip = mark.clip.Add(offset)
        }

        original := ClientView{Marks: []Mark{mark}}

        for _, dpi := range []int{logicalDPI, fractional, retina} {
            bounds := image.Rect(0, 0, textPixel(box.Max.X, dpi), textPixel(box.Max.Y, dpi))
            hole := image.Rect(
                textPixel(cover.Min.X, dpi),
                textPixel(cover.Min.Y, dpi),
                textPixel(cover.Max.X, dpi),
                textPixel(cover.Max.Y, dpi),
            )
            expected := image.NewRGBA(bounds)
            actual := image.NewRGBA(bounds)

            original.paintControls(expected, dpi)
            draw.Draw(expected, hole, image.Transparent, image.Point{}, draw.Src)
            clipped.paintControls(actual, dpi)

            if !bytes.Equal(actual.Pix, expected.Pix) {
                t.Fatalf("different visible pixels at %d dpi for %+v", dpi, mark)
            }
        }
    }
}
