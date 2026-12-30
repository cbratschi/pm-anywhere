package pm

import (
    "image"
    "testing"
)

// TestTightChoiceFocus keeps the dotted outline inside a control with
// just enough height to fit its text, even next to another PM child.
func TestTightChoiceFocus(t *testing.T) {
    const (
        clearance = 1                  // One PM pel around the label where space permits.
        enlarged  = logicalDPI * 3 / 2 // A one-pel stroke rounds up at 150 percent.
    )

    p := newPresentation()
    p.titles[parityID] = parityTitle

    for _, style := range []int{bsAutoCheckbox, bsRadioButton, bsAuto3State} {
        item := dialogItem{
            Class:  wcButton,
            Handle: parityID,
            X:      parityLeft,
            Y:      parityBottom,
            W:      parityW,
            H:      parityH,
            Style:  style,
        }
        probe := ClientView{Width: parityWidth, Height: parityHeight}

        p.drawItem(&probe, item)

        row := probe.Runs[0].Font.Metrics().Height()

        for _, height := range []int{row, row + clearance, row + 2 * clearance, parityH} {
            item.H = height
            v := ClientView{Width: parityWidth, Height: parityHeight}

            p.drawItem(&v, item)
            v.focusRect(item)

            label := v.Runs[0]
            bottom := v.Height - item.Y
            box := image.Rect(item.X, bottom - item.H, item.X + item.W, bottom)
            caption := image.Rect(label.Left(), label.Y, label.Left() + label.Width(), label.Y + row)
            want := caption.Inset(-clearance).Intersect(box)

            device := image.Rect(
                textPixel(want.Min.X, enlarged),
                textPixel(want.Min.Y, enlarged),
                textPixel(want.Max.X, enlarged),
                textPixel(want.Max.Y, enlarged),
            )

            var got image.Rectangle

            for _, edge := range v.Marks {
                if edge.Dotted {
                    got = got.Union(image.Rect(edge.X, edge.Y, edge.X + edge.W, edge.Y + edge.H))

                    if stroke := edge.deviceRect(enlarged); !stroke.In(device) {
                        t.Errorf("style %#x at height %d: device stroke %v outside %v", style, height, stroke, device)
                    }
                }
            }

            if got != want {
                t.Errorf("style %#x at height %d: focus %v, want %v inside %v", style, height, got, want, box)
            }
        }
    }
}

// TestDefaultButtonBounds checks the assigned face, full outer pen and
// adjacent background independently of the pressed state.
func TestDefaultButtonBounds(t *testing.T) {
    const (
        narrow      = logicalDPI * 5 / 4 // A one-pel pen rounds down at 125 percent.
        enlarged    = logicalDPI * 3 / 2 // At 150 percent it rounds up instead.
        phases      = 4                  // Cover each quarter-pixel offset, including both half-pixel cases.
        transparent = 0                  // Alpha outside the hit rectangle before host compositing.
    )

    p := newPresentation()
    leading := rasterColor(p.systemColor(sysClrButtonDefault))
    trailing := rasterColor(p.systemColor(sysClrButtonLight))

    for _, dpi := range []int{logicalDPI, narrow, enlarged} {
        pen := textPixel(pushButtonRim, dpi)

        for phase := range phases {
            x, y := parityLeft + phase, parityBottom + phase
            item := dialogItem{
                Class:  wcButton,
                Handle: parityID,
                Style:  bsDefault,
                X:      x,
                W:      parityW,
                H:      parityH,
            }
            box := image.Rect(
                textPixel(x, dpi),
                textPixel(y, dpi),
                textPixel(x + item.W, dpi),
                textPixel(y + item.H, dpi),
            )
            center := box.Min.Add(box.Size().Div(2))

            for _, pressed := range []bool{false, true} {
                v := ClientView{Width: parityWidth, Height: parityHeight, controls: true}

                p.drawPushButton(&v, item, y, pressed)

                layer := v.ControlLayer(dpi)
                face := layer.SubImage(box).(*image.RGBA)

                if !face.Opaque() ||
                    layer.RGBAAt(box.Max.X, center.Y).A != transparent ||
                    layer.RGBAAt(center.X, box.Max.Y).A != transparent {
                    t.Errorf("%d DPI at %v: face has gaps or spills into its neighbor", dpi, box)
                }

                for i := range pen {
                    if layer.RGBAAt(box.Min.X + i, center.Y) != leading ||
                        layer.RGBAAt(center.X, box.Min.Y + i) != leading ||
                        layer.RGBAAt(box.Max.X - 1 - i, center.Y) != trailing ||
                        layer.RGBAAt(center.X, box.Max.Y - 1 - i) != trailing {
                        t.Errorf("%d DPI at %v: wrong default rim with pressed=%v", dpi, box, pressed)
                    }
                }
            }
        }
    }
}
