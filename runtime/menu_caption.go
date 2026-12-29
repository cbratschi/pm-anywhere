package pm

import (
    "image"
    "image/draw"
    "strings"

    "pmanywhere/internal/pmfont"
)

// MenuLabel retains the caption, an optional shortcut column and the index
// of the mnemonic in Unicode characters, independent of the host toolkit.
type MenuLabel struct {
    Text     string
    Shortcut string
    Key      int
}

// NoMenuKey marks a menu without a mnemonic. Both hosts preserve the
// original PM key instead of inferring it from the first character.
const NoMenuKey = -1

// DecodeMenuLabel separates a PM accelerator and interprets the same tilde
// escapes as WinDrawText with DT_MNEMONIC. A trailing tilde stays literal.
func DecodeMenuLabel(raw string) MenuLabel {
    label := MenuLabel{Key: NoMenuKey}

    if split := strings.IndexAny(raw, "\b\t"); split >= 0 {
        label.Shortcut = raw[split + 1:]
        raw = raw[:split]
    }

    chars := []rune(raw)
    text := chars[:0]

    for i := 0; i < len(chars); i++ {
        if chars[i] == '~' && i + 1 < len(chars) {
            i++

            if chars[i] != '~' {
                label.Key = len(text)
            }
        }

        text = append(text, chars[i])
    }

    label.Text = string(text)

    return label
}

// MenuStrip carries a measured PM text run and the device rectangle of
// its mnemonic. The accelerator in the second column has no underline.
type MenuStrip struct {
    TextStrip
    stroke image.Rectangle
}

// Strips measures a guest action-bar heading or popup row at the requested
// density. The visible label and shortcut share a single transfer budget.
// Insufficient space leaves the full label available to the host fallback.
func (label MenuLabel) Strips(heading bool, dpi int, remaining *int) (MenuStrip, MenuStrip) {
    const (
        //the large WarpSans screen strike matches the 7, 8 and 10 pel
        //F, V and H advances on the original Warp 4 action bar
        menuEm = 15
        //the reference captions leave two clear pels below the baseline
        mnemonicGap = 2
    )

    if dpi < logicalDPI || dpi > maxControlDPI {
        return MenuStrip{}, MenuStrip{}
    }

    face := pmfont.Default
    face.Em, face.Bold = menuEm, heading

    budget := *remaining
    run := TextRun{Text: label.Text, Font: face}
    strip, ok := run.Strip(dpi, &budget)

    if !ok {
        return MenuStrip{}, MenuStrip{}
    }

    name := MenuStrip{TextStrip: strip}

    var accelerator MenuStrip

    if label.Shortcut != "" {
        run.Text = label.Shortcut
        accelerator.TextStrip, ok = run.Strip(dpi, &budget)

        if !ok {
            return MenuStrip{}, MenuStrip{}
        }
    }

    *remaining = budget

    chars := []rune(label.Text)

    if label.Key >= 0 && label.Key < len(chars) {
        metrics := face.Metrics()
        start := metrics.Width(string(chars[:label.Key]))
        end := metrics.Width(string(chars[:label.Key + 1]))
        y := min(textPixel(metrics.Ascent + mnemonicGap, dpi), textPixel(strip.Size.Y, dpi) - 1)

        //snap both advance edges independently and keep the rule one device pixel thick
        name.stroke = image.Rect(textPixel(start, dpi), y, textPixel(end, dpi), y + 1)
    }

    return name, accelerator
}

// Draw paints a whole menu run without splitting the text at the mnemonic.
// The host selects Ink for the current menu state, retaining the PM spacing.
func (s MenuStrip) Draw(painter *pmfont.Painter) *image.RGBA {
    layer := s.TextStrip.Draw(painter)

    if !s.stroke.Empty() {
        draw.Draw(layer, s.stroke, image.NewUniform(rasterColor(s.Ink)), image.Point{}, draw.Src)
    }

    return layer
}
