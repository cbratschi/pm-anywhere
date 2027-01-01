package pm

import (
    "image"
    "testing"
)

// paintBenchmarkClient lays out ordinary PM button bevels, focus strokes
// and clipped controls once so repeated paints measure only the renderer.
func paintBenchmarkClient() *ClientView {
    const (
        columns      = 6 // Buttons per row of the synthetic panel.
        rows         = 5
        buttonWidth  = 76 // Logical PM pixels before display scaling.
        buttonHeight = 24
        gap          = 4
        margin       = 8
        focusInset   = 5
    )

    view := &ClientView{
        Width:  columns * (buttonWidth + gap) + margin,
        Height: rows * (buttonHeight + gap) + margin,
    }
    p := newPresentation()

    for row := range rows {
        for column := range columns {
            button := dialogItem{
                X: margin + column * (buttonWidth + gap),
                W: buttonWidth,
                H: buttonHeight,
            }
            y := margin + row * (buttonHeight + gap)
            start := len(view.Marks)

            p.drawPushButton(view, button, y, column == row)

            if column == 0 {
                clip := image.Rect(button.X + gap, y, button.X + button.W, y + button.H)

                for i := start; i < len(view.Marks); i++ {
                    view.Marks[i].clip = clip
                }
            }
        }
    }

    view.dottedRect(
        margin + focusInset + buttonWidth + gap,
        margin + focusInset,
        buttonWidth - 2 * focusInset,
        buttonHeight - 2 * focusInset,
        pmColor(clrBlack),
    )

    return view
}

// BenchmarkClientPaint measures repeated full and clipped device paints
// at 150 percent on a retained destination, including the damage boundary.
func BenchmarkClientPaint(b *testing.B) {
    const dpi = logicalDPI + logicalDPI / 2

    view := paintBenchmarkClient()
    full := view.deviceClient(dpi)
    center := full.Inset(full.Dy() / 3)

    for name, bounds := range map[string]image.Rectangle{"full": full, "partial": center} {
        b.Run(name, func(b *testing.B) {
            screen := image.NewRGBA(bounds)

            b.ReportAllocs()

            for b.Loop() {
                view.PaintAtDPI(screen, dpi)
            }
        })
    }
}
