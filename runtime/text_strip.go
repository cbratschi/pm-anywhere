package pm

import (
    "image"

    "pmanywhere/internal/pmfont"
)

// TextPixelBudget limits the host transfer to 2 MiB of RGBA glyphs at
// standard density per paint batch. Higher densities keep the same runs.
const TextPixelBudget = 512 * 1024

// textPixel rounds an absolute logical edge once, including negative origins.
func textPixel(pel, dpi int) int {
    if pel < 0 {
        return -textPixel(-pel, dpi)
    }

    return (pel * dpi + logicalDPI / 2) / logicalDPI
}

// TextStrip holds one clipped GPI run ready to paint. Its logical extent
// and device resolution are independent of the canvas receiving the image.
type TextStrip struct {
    Font pmfont.Face
    Text string
    Ink  int             // Resolved RGB, independent of later changes to the color table.
    DPI  int             // Physical device pixels per inch.
    Size image.Point     // Visible width and height in logical PM pels.
    clip image.Rectangle // Visible device pixels relative to the unclipped text.
}

// CaptionRun uses the PM title font and system foreground for Warp 4
// captions. Both adapters pass the literal guest title to this function.
func CaptionRun(title string) TextRun {
    return TextRun{Text: title, Font: pmfont.Caption, Color: clrWhite}
}

// Strip reserves the visible cells of one run from the remaining logical
// pixel budget. A failed reservation leaves room for shorter runs.
func (r TextRun) Strip(dpi int, remaining *int) (TextStrip, bool) {
    width := min(pmfont.MaxStripWidth, r.Width())
    height := r.Font.Metrics().Height()
    area := width * height

    if width <= 0 || height <= 0 || area > *remaining {
        return TextStrip{}, false
    }

    *remaining -= area

    size := image.Pt(width, height)

    if r.Font.Vertical {
        size = image.Pt(height, width)
    }

    var clip image.Rectangle

    if !r.clip.Empty() {
        //round the absolute clipping edges once, preserving the original glyph origin
        density := min(max(dpi, logicalDPI), maxControlDPI)
        left := r.Left()
        origin := image.Pt(textPixel(left, density), textPixel(r.Y, density))
        clip = image.Rect(
            textPixel(left + r.clip.Min.X, density),
            textPixel(r.Y + r.clip.Min.Y, density),
            textPixel(left + r.clip.Max.X, density),
            textPixel(r.Y + r.clip.Max.Y, density),
        ).Sub(origin)
    }

    return TextStrip{
        Font: r.Font,
        Text: r.Text,
        Ink:  r.RGB(),
        DPI:  dpi,
        Size: size,
        clip: clip,
    }, true
}

// Draw rasterizes a whole run with the same PM advances used for layout.
// The painter owns the glyph cache and the caller owns the returned pixels.
func (s TextStrip) Draw(painter *pmfont.Painter) *image.RGBA {
    width := s.Size.X

    if s.Font.Vertical {
        width = s.Size.Y
    }

    layer := painter.Draw(s.Font, s.Text, s.Ink, s.DPI, width)

    if !s.clip.Empty() {
        //the host still places this transparent strip at the original baseline
        visible := s.clip.Intersect(layer.Rect)

        if visible.Empty() {
            clear(layer.Pix)

            return layer
        }

        clear(layer.Pix[:visible.Min.Y * layer.Stride])
        clear(layer.Pix[visible.Max.Y * layer.Stride:])

        if visible.Dx() < layer.Rect.Dx() {
            for y := visible.Min.Y; y < visible.Max.Y; y++ {
                clear(layer.Pix[y * layer.Stride : layer.PixOffset(visible.Min.X, y)])
                clear(layer.Pix[layer.PixOffset(visible.Max.X, y) : (y + 1) * layer.Stride])
            }
        }
    }

    return layer
}
