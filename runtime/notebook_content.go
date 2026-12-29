package pm

import (
    "image"
    "image/draw"
    "strings"
    "unicode/utf8"

    xdraw "golang.org/x/image/draw"
)

// tabBevel measures the single highlight and double shadow of a Warp 4 tab.
const (
    tabBevel  = 1
    tabShadow = 2 * tabBevel
)

// tabInterior is the largest inset rectangle clear of both beveled sides.
// A bound notebook has square tabs. A tabbed dialog has a sloping shoulder.
func (tab bookTab) tabInterior(height int, tabbed bool) image.Rectangle {
    left, right := tab.x, tab.x + tab.w
    top := height - tab.y - tab.h

    if tabbed {
        left, right = tab.tabSides(0, tab.h)
        right -= tabShadow - tabBevel
    }

    if right <= left || tab.h <= 0 {
        return image.Rectangle{}
    }

    return image.Rect(left, top, right, top + tab.h).Inset(tabBevel)
}

// tabImage snapshots the guest's HBITMAP before the next guest paint.
// Keep the source pixels up to the highest supported host scale and let
// the shared control painter stretch them into the tab at the final DPI.
func (v *ClientView) tabImage(rect image.Rectangle, src image.Image) {
    const scale = maxControlDPI / logicalDPI

    if rect.Empty() || src == nil || src.Bounds().Empty() {
        return
    }

    bounds := src.Bounds()
    width := min(bounds.Dx(), rect.Dx() * scale)
    height := min(bounds.Dy(), rect.Dy() * scale)
    budget := maxPicturePixels

    for _, mark := range v.Marks {
        if mark.pixels != nil {
            budget -= mark.pixels.Rect.Dx() * mark.pixels.Rect.Dy()
        }
    }

    if width > budget / height {
        return
    }

    size := image.Rect(0, 0, width, height)
    pixels := image.NewRGBA(size)

    if size.Size() == bounds.Size() {
        draw.Draw(pixels, size, src, bounds.Min, draw.Src)
    } else {
        xdraw.ApproxBiLinear.Scale(pixels, size, src, bounds, draw.Src, nil)
    }

    v.Marks = append(v.Marks, Mark{
        X:      rect.Min.X,
        Y:      rect.Min.Y,
        W:      rect.Dx(),
        H:      rect.Dy(),
        pixels: pixels,
    })
}

// tabContent draws a label or bitmap and the independent keyboard cursor.
// BKM_SETTABBITMAP fits the image inside the rectangular part of the tab.
// The guest retains both original handles and all of its text.
func (p *Presentation) tabContent(
    v *ClientView,
    item dialogItem,
    book *notebook,
    tab bookTab,
) {
    tabbed := p.tabbed(item)
    rect := tab.tabInterior(v.Height, tabbed)
    page := book.pages[tab.page - 1]

    if tabbed && !tab.front {
        if item.Style & bksMajorTabBottom != 0 {
            rect.Max.Y -= tabBevel
        } else {
            rect.Min.Y += tabBevel
        }
    }

    if rect.Empty() {
        return
    }

    if tab.caption == "" {
        v.tabImage(rect, p.bitmaps[page.tabBitmap()])
    } else {
        font := p.face(item.Handle)
        label := strings.ReplaceAll(page.tab, "~", "")

        const boundInset = 4 // Space between a square tab's rim and its label.

        x := tab.x + boundInset

        if tabbed {
            font = p.tabFont(item, tab.front)
            x = tab.x + (tab.w - font.Metrics().Width(label)) / 2
        }

        metrics := font.Metrics()
        x = max(x, rect.Min.X)
        y := v.Height - tab.y - tab.h + (tab.h - metrics.Height()) / 2
        run := TextRun{
            Window:    item.Handle,
            X:         x,
            Y:         y,
            Text:      label,
            Font:      font,
            Color:     clrBlack,
            clipWidth: rect.Max.X - x,
        }

        if run.clipWidth > 0 {
            v.Runs = append(v.Runs, run)

            if before, after, marked := strings.Cut(page.tab, "~"); marked && after != "" {
                key, _ := utf8.DecodeRuneInString(after)
                left := x + metrics.Width(before)
                width := min(metrics.Width(string(key)), rect.Max.X - left)
                top := y + metrics.Height() - metrics.Descent +
                    max(tabBevel, metrics.Underline() - metrics.UnderlineSize())

                v.fillControl(left, top, width, metrics.UnderlineSize(), run.RGB())
            }
        }
    }

    if p.focus != nullHandle && p.focus == item.Handle && tab.page == book.cursorPage(tabbed) {
        //WM_PRESPARAMCHANGED uses the same highlight brush as the PM editor
        ink := p.editorColors(item.Handle).selectedPaper

        v.dottedRect(rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy(), ink)
    }
}

// tabHeading keeps the active title and the optional page status in separate
// runs above the rule. Old BKS_STATUSTEXT alignment bits do not apply here.
func (p *Presentation) tabHeading(v *ClientView, item dialogItem, book *notebook, y, h int) {
    const (
        inset = 16 // Heading inset from the outside of the sheet, in PM pels.
        gap   = 6  // Space before the status and page fold.
    )

    page := book.pages[book.active - 1]
    title := strings.ReplaceAll(page.tab, "~", "")
    face := p.tabFont(item, true)
    left := item.X + inset
    right := item.X + item.W - inset

    if len(book.pages) > firstBookPage {
        right -= h + gap
    }

    if title != "" && right > left {
        v.Runs = append(v.Runs, TextRun{
            Window:    item.Handle,
            X:         left,
            Y:         y + inset + (h - face.Metrics().Height()) / 2,
            Text:      title,
            Font:      face,
            Color:     clrBlack,
            clipWidth: right - left,
        })

        left += face.Metrics().Width(title) + gap
    }

    if page.style & bkaStatusTextOn != 0 && page.status != "" && left < right {
        font := p.tabFont(item, false)
        start := max(left, right - font.Metrics().Width(page.status))

        v.Runs = append(v.Runs, TextRun{
            Window:    item.Handle,
            X:         start,
            Y:         y + inset + (h - font.Metrics().Height()) / 2,
            Text:      page.status,
            Font:      font,
            resolved:  p.editorColors(item.Handle).ink + 1,
            clipWidth: right - start,
        })
    }
}
