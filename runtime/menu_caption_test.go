package pm

import (
    "bytes"
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestDecodeMenuLabel covers both accelerator separators and a mnemonic
// after a non-ASCII character. The host indexes characters, not UTF-8 bytes.
func TestDecodeMenuLabel(t *testing.T) {
    cases := []struct {
        raw  string
        want MenuLabel
    }{{
        raw:  "~File",
        want: MenuLabel{Text: "File", Key: 0},
    }, {
        raw:  "Ö~ffnen...\bCtrl+O",
        want: MenuLabel{Text: "Öffnen...", Key: 1, Shortcut: "Ctrl+O"},
    }, {
        raw:  "a~~b~c\tF5",
        want: MenuLabel{Text: "a~bc", Key: 3, Shortcut: "F5"},
    }, {
        raw:  "Name~",
        want: MenuLabel{Text: "Name~", Key: NoMenuKey},
    }}

    for _, tc := range cases {
        if got := DecodeMenuLabel(tc.raw); got != tc.want {
            t.Errorf("label %q: got %+v, want %+v", tc.raw, got, tc.want)
        }
    }
}

// TestMenuStrip checks that only the selected character's device interval
// is underlined, even when its advance crosses a fractional pixel boundary.
func TestMenuStrip(t *testing.T) {
    const (
        enlarged = logicalDPI * 3 / 2 // 150 percent.
        retina   = enlarged * 2       // Two physical pixels per point.
        gap      = 2                  // Blank pels between the baseline and mnemonic.
        disabled = 0x777777           // Disabled menu foreground.
    )

    var painter pmfont.Painter

    for _, dpi := range []int{logicalDPI, enlarged, retina} {
        budget := TextPixelBudget
        label := DecodeMenuLabel("Re~fresh\bF5")
        title, key := label.Strips(false, dpi, &budget)
        metrics := title.Font.Metrics()

        if title.Text != "Refresh" || title.Font.Bold || title.Size.X != metrics.Width("Refresh") ||
            key.Text != "F5" || key.Font != title.Font || key.Size.X != metrics.Width("F5") ||
            !key.stroke.Empty() {
            t.Fatalf("menu advances at %d dpi: %+v, %+v", dpi, title, key)
        }

        title.Ink = disabled

        got := title.Draw(&painter)
        want := title.TextStrip.Draw(&painter)
        left := textPixel(metrics.Width("Re"), dpi)
        right := textPixel(metrics.Width("Ref"), dpi)
        y := textPixel(metrics.Ascent + gap, dpi)

        for x := left; x < right; x++ {
            want.SetRGBA(x, y, rasterColor(disabled))
        }

        if !bytes.Equal(got.Pix, want.Pix) || title.stroke != image.Rect(left, y, right, y + 1) {
            t.Fatalf("mnemonic at %d dpi: %v", dpi, title.stroke)
        }

        heading, empty := DecodeMenuLabel("~File").Strips(true, dpi, &budget)

        if !heading.Font.Bold || heading.Size.X != heading.Font.Metrics().Width("File") ||
            heading.stroke.Dx() != textPixel(heading.Font.Metrics().Width("F"), dpi) ||
            empty.Text != "" {
            t.Fatalf("action-bar heading at %d dpi: %+v", dpi, heading)
        }
    }
}

// TestMenuStripBudget ensures that an oversized shortcut cannot consume
// the space reserved for another row or leave a partially drawn menu.
func TestMenuStripBudget(t *testing.T) {
    label := DecodeMenuLabel("~Open\tCtrl+O")
    budget := TextPixelBudget
    title, _ := label.Strips(false, logicalDPI, &budget)
    titleArea := title.Size.X * title.Size.Y

    for _, dpi := range []int{logicalDPI, logicalDPI - 1, maxControlDPI + 1} {
        available := titleArea
        left, right := label.Strips(false, dpi, &available)

        if left.Text != "" || right.Text != "" || available != titleArea {
            t.Fatal("partial menu row at", dpi, available)
        }
    }
}
