package pm

import (
    "image"
    "image/draw"
    "math"
    "slices"
    "strconv"
    "strings"

    xdraw "golang.org/x/image/draw"

    "pmanywhere/internal/chrome"
    "pmanywhere/internal/pmfont"
)

// captionButton holds a button's logical artwork until the host supplies
// its actual DPI. Only original PM icon resources are sampled as images.
type captionButton struct {
    theme, kind string
    icon        image.Image
}

// draw preserves the unclipped device origin when a frame extends beyond
// a client edge or only a tracking strip is being repainted.
func (b *captionButton) draw(dst *image.RGBA, clip image.Rectangle, a, z image.Point, dpi int) {
    px := func(n int) int {
        return int(math.Round(float64(n) * float64(dpi) / logicalDPI))
    }
    box := image.Rect(px(a.X), px(a.Y), px(z.X), px(z.Y))
    visible := box.Intersect(clip)

    if visible.Empty() {
        return
    }

    if b.icon != nil {
        target := dst.SubImage(visible).(*image.RGBA)

        xdraw.ApproxBiLinear.Scale(target, box, b.icon, b.icon.Bounds(), draw.Over, nil)

        return
    }

    button := chrome.Control(b.theme, b.kind, max(box.Dx(), box.Dy()), false)

    draw.Draw(dst, visible, button, visible.Min.Sub(box.Min), draw.Over)
}

// captionControl records a button alongside the other PM control paths.
func (v *ClientView) captionControl(x, y, side int, button captionButton) {
    v.paths = append(v.paths, controlPath{
        before:  len(v.Marks),
        points:  []image.Point{image.Pt(x, y), image.Pt(x + side, y + side)},
        caption: &button,
    })
}

// childFrameStyle selects the shared Seamless frame colors for this client.
func (p *Presentation) childFrameStyle() chrome.FrameStyle {
    theme := "warp4"

    if p.ecs {
        theme = "ecs"
    } else if p.warp3 {
        theme = "warp3"
    }

    styles := chrome.FrameStyles()

    for _, style := range styles {
        if style.Theme == theme {
            return style
        }
    }

    return styles[0]
}

// containingFrame returns the first enclosing child frame up to FID_CLIENT.
func (p *Presentation) containingFrame(h int) int {
    for i := 0; h != nullHandle && h != p.clientHWND && i < maxWindowDepth; i++ {
        if p.childFrame(h) != nil {
            return h
        }

        h = p.parents[h]
    }

    return nullHandle
}

// compareFrameItems preserves creation order within each sibling group
// while allowing another frame to move above all of its descendants.
func (p *Presentation) compareFrameItems(a, b dialogItem) int {
    order := func(h int) int {
        if frame := p.containingFrame(h); frame != nullHandle {
            return p.windowOrder(frame)
        }

        return h
    }

    if diff := order(a.Handle) - order(b.Handle); diff != 0 {
        return diff
    }

    return a.Handle - b.Handle
}

// coverFrame suspends the previous frame's host editor until the guest
// activates it again. The common stack already clips the painted text,
// buttons and scroll fragments, including portions on both sides.
func (v *ClientView) coverFrame(box image.Rectangle) {
    v.Fields = slices.DeleteFunc(v.Fields, func(field FieldView) bool {
        return box.Overlaps(field.bounds())
    })
    v.ScrollControls = slices.DeleteFunc(v.ScrollControls, func(strip ControlBox) bool {
        return strip.bounds().In(box)
    })
    v.scrollChildren = slices.DeleteFunc(v.scrollChildren, func(child scrollChild) bool {
        return child.box.bounds().In(box)
    })
}

// drawChildFrame draws only PM frame furniture. The live FID_CLIENT and
// its controls are painted afterwards through the usual control path.
func (p *Presentation) drawChildFrame(v *ClientView, item dialogItem, y int) {
    const (
        textInset = 3  // Logical pels between the caption edge and first glyph.
        hexBase   = 16 // Shared frame styles use #RRGGBB.
        rgbBits   = 24
    )

    frame := item.Handle
    state := p.childFrame(frame)
    face := p.controlFace()
    x, w, h := item.X, item.W, item.H

    v.fillControl(x, y, w, h, face)

    if item.Style & wsMinimized != 0 {
        if state.icon != nil {
            side := min(systemValue(svCxIcon), w, h)

            v.captionControl(x + (w - side) / 2, y, side, captionButton{icon: state.icon})
        }

        v.Runs = append(v.Runs, TextRun{
            Window:    frame,
            X:         x,
            Y:         y + h - systemValue(svCyTitleBar),
            Text:      p.titles[frame],
            Color:     clrBlack,
            Font:      p.face(frame),
            clipWidth: w,
        })

        return
    }

    if state.flags & (fcfSizeBorder | fcfDlgBorder) != 0 {
        v.frameBorder(x, y, w, h, face)
    } else if state.flags & fcfBorder != 0 {
        v.controlEdge(x, y, w, h, pmColor(clrBlack), pmColor(clrBlack))
    }

    style := p.childFrameStyle()
    title := p.children[pair{frame, fidTitleBar}]
    tw, th := p.sizes[title][0], p.sizes[title][1]

    if title == nullHandle || tw < 1 || th < 1 || th > h {
        return
    }

    left := x + p.origins[title][0]
    top := y + h - p.origins[title][1] - th
    background, ink := style.Inactive, clrWhite

    if p.containingFrame(p.focus) == frame {
        background = style.Active
    } else if style.Inactive == style.Face {
        ink = clrBlack
    }

    rgb, _ := strconv.ParseUint(strings.TrimPrefix(background, "#"), hexBase, rgbBits)

    v.fillControl(left, top, tw, th, int(rgb))

    if tw > 2 * textInset {
        v.Runs = append(v.Runs, TextRun{
            Window:    frame,
            X:         left + textInset,
            Y:         top + (th - pmfont.Caption.Metrics().Height()) / 2,
            Text:      p.titles[frame],
            Color:     ink,
            Font:      pmfont.Caption,
            clipWidth: tw - 2 * textInset,
        })
    }

    if state.flags & fcfSysMenu != 0 {
        v.captionControl(left - th, top, th, captionButton{theme: style.Theme, kind: chrome.ToolMenu, icon: state.icon})
    }

    right := left + tw

    if state.flags & fcfMinButton != 0 {
        v.captionControl(right, top, th, captionButton{theme: style.Theme, kind: "min"})

        right += th
    }

    if state.flags & fcfMaxButton != 0 {
        kind := "max"

        if item.Style & wsMaximized != 0 {
            kind = "restore"
        }

        v.captionControl(right, top, th, captionButton{theme: style.Theme, kind: kind})
    }
}
