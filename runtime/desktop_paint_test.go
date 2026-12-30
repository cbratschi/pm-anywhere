package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestSurfaceBitmapMarkBudget checks that a small multicolor bitmap remains
// complete when too few strokes remain for even its first scan line.
func TestSurfaceBitmapMarkBudget(t *testing.T) {
    const (
        side = 4 // A four-color strip needs more than one mark per row.
        room = 1 // The final available mark can still retain one raster.
        ink  = 0x102030
    )

    for _, limit := range []int{maxWindowMarks, maxSessionMarks} {
        p := newPresentation()
        h := p.clientHWND
        bounds := image.Rect(0, 0, side, side)
        pixels := image.NewRGBA(bounds)

        p.sizes[h] = pair{side + room, side}
        p.markCount = limit - room

        if limit == maxWindowMarks {
            p.marks[h] = make([]Mark, p.markCount)

            for i := range p.marks[h] {
                p.marks[h][i] = Mark{X: side, W: room, H: side, RGB: i}
            }
        }

        for y := range side {
            for x := range side {
                pixels.SetRGBA(x, y, rasterColor(ink + x + y * side))
            }
        }

        p.retainPixels(h, bounds, pixels)

        if got := p.windowPixels(h, bounds); !bytes.Equal(got.Pix, pixels.Pix) ||
            p.markCount > maxSessionMarks || len(p.marks[h]) > maxWindowMarks {
            t.Fatal("partial bitmap or exceeded the mark budget", limit)
        }
    }
}

// TestMiniPointerPS draws a mini-only RT_POINTER through a cached HPS.
// The drawing must still belong to the window after WinReleasePS.
func TestMiniPointerPS(t *testing.T) {
    const (
        mini    = 0x0004  // DP_MINI
        side    = 16      // Standard low-resolution miniature in pels.
        depth   = 4       // Four-bit CI bitmap.
        palette = 14 + 58 // Array prefix and paired mask and color headers.
        mask    = palette + 3 * (1 << depth)
        colors  = mask + side * maskHalves * dwordBytes // One padded mask DWORD per row.
        first   = 0x3179af                          // Blue-green first palette entry.
        oneIcon = 1
    )

    m := modulePointerMachine(t)
    file := make([]byte, colors + side * side * depth / byteBits)

    putIconHeader(file, side, depth, mask, colors)
    copy(file[palette:], []byte{0xaf, 0x79, 0x31})

    m.Image.resources[resourceID{rtPointer, moduleResourceID}] = file

    h := m.clientHWND
    pointer := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, moduleResourceID)
    ps := callOrdinal(t, m, "PMWIN.757", h)

    if ps == nullHandle || ps == h || pointer == nullHandle ||
        callOrdinal(t, m, "PMWIN.732", ps, 0, 0, pointer, mini) != pmTrue {
        t.Fatal("could not draw the miniature on a cached PS")
    }

    m.winReleasePS(params{ps})

    if len(m.icons) != oneIcon || m.icons[0].Window != h {
        t.Fatal("retained the PS instead of its drawing window")
    }

    art := m.Image.PointerIcon(m.icons[0])

    if art == nil || art.Bounds().Size() != image.Pt(side, side) || packedRGB(art.At(0, 0)) != first {
        t.Fatal("missing miniature plane")
    }
}

// TestFBCenterVolume checks the original program's subclassed scrollbar.
// Its own WM_PAINT and click handler implement a vertical level meter.
func TestFBCenterVolume(t *testing.T) {
    const (
        speakerID   = 100 // RT_POINTER displayed next to the guest clock.
        noModifiers = 0
        low         = 7  // Click close to the bottom of the meter.
        high        = 95 // Click close to the top of the meter.
        centerX     = 25 // Logical client coordinates in the original Volume dialog.
        bottomY     = 125
        topY        = 23
    )

    m := centerSession(t)

    for _, icon := range m.Canvas().Icons {
        if icon.Resource == speakerID && m.Image.PointerIcon(icon) != nil {
            if err := m.DoubleClick(icon.X + icon.W / 2, icon.Y + icon.H / 2, noModifiers); err != nil {
                t.Fatal(err)
            }

            break
        }
    }

    if m.Title() != "Volume" || len(m.Canvas().ScrollControls) != 0 {
        t.Fatal("the volume meter did not paint before the first click")
    }

    for _, click := range []struct{ y, want int }{{bottomY, low}, {topY, high}} {
        if _, err := m.PressControl(centerX, click.y, noModifiers); err != nil {
            t.Fatal(err)
        }

        if err := m.Click(centerX, click.y); err != nil {
            t.Fatal(err)
        }

        if got := m.services.masterPercent(); got != click.want {
            t.Fatalf("meter at y=%d set %d%%, want %d%%", click.y, got, click.want)
        }
    }
}

// TestFBCenterMenuArt checks every guest-painted bitmap on the first click.
// The caption strip has its own gradient, so sample only the menu icon column.
func TestFBCenterMenuArt(t *testing.T) {
    const (
        iconX   = 55 // Start menu bitmap column in logical pels.
        side    = 24 // GpiWCBitBlt destination width and height.
        entries = 8  // Programs through Shutdown in File Browser Center 1.00.
        caption = "FBCenter"
    )

    m := centerSession(t)
    at := centerStart(t, m)

    if err := m.Click(at.X, at.Y); err != nil {
        t.Fatal(err)
    }

    popup := m.Canvas().Popup

    if popup == nil {
        t.Fatal("Start did not display its menu on the first click")
    }

    view := ClientView{Width: popup.W, Height: popup.H, Marks: popup.Marks}
    frame := image.NewRGBA(image.Rect(0, 0, popup.W, popup.H))

    view.PaintAtDPI(frame, logicalDPI)

    checked := 0

    for _, run := range popup.Runs {
        if run.Text == caption {
            continue
        }

        center := run.Y + run.Font.Metrics().Height() / 2
        colors := make(map[int]bool)

        for y := center - side / 2; y < center + side / 2; y++ {
            for x := iconX; x < iconX + side; x++ {
                colors[packedRGB(frame.RGBAAt(x, y))] = true
            }
        }

        if len(colors) <= 1 {
            t.Errorf("missing guest bitmap next to %q", run.Text)
        }

        checked++
    }

    if checked != entries {
        t.Fatalf("checked %d menu entries, want %d", checked, entries)
    }
}
