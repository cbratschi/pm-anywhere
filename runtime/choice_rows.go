package pm

import (
    "image"
    "image/draw"

    "pmanywhere/internal/pmfont"
)

// ChoiceRows describes the text area of a WC_LISTBOX or expanded WC_COMBOBOX.
// Dimensions and the amount clipped from the first row are in logical pels.
// The application retains the committed selection while a combo is open.
type ChoiceRows struct {
    Handle        int
    Width, Height int
    First, Offset int // First row index and its hidden upper part.
    Highlight     int // Pending combo selection, or LIT_NONE for an unmatched draft.
    Focused       bool
}

// choiceColors resolves the PM list presentation parameters. IBM PM Reference
// volume II, chapter 14 uses the field and selection brushes for text lists.
func (p *Presentation) choiceColors(handle int, disabled bool) editorColors {
    const (
        ppDisabledForegroundColor      = 9  // PP_DISABLEDFOREGROUNDCOLOR
        ppDisabledForegroundColorIndex = 10 // PP_DISABLEDFOREGROUNDCOLORINDEX
    )

    brushes := p.editorColors(handle)

    if disabled {
        ink, set := p.presentationColor(handle, ppDisabledForegroundColor, ppDisabledForegroundColorIndex)

        if !set {
            ink = p.systemColor(sysClrButtonDark)
        }

        brushes.ink, brushes.selectedInk = ink, ink
    }

    return brushes
}

// ChoiceImage paints only visible rows with the shared GPI text painter and
// PM focus pen. The caller supplies the current host viewport. This operation
// never commits a combo preview or sends a selection notification. A stale
// handle, unprepared owner-drawn list or out-of-budget image returns nil.
func (p *Presentation) ChoiceImage(view ChoiceRows, dpi int, painter *pmfont.Painter) *image.RGBA {
    c := p.fieldControl(view.Handle)

    if c == nil || c.Class != wcListBox && c.Class != wcComboBox ||
        c.ownerList() && c.port.page == nil ||
        view.First < 0 || view.First > len(c.items) || view.Offset < 0 ||
        view.Width <= 0 || view.Height <= 0 || dpi < logicalDPI || dpi > maxControlDPI ||
        view.Width > maxSurfaceAxis * logicalDPI / dpi || view.Height > maxSurfaceAxis * logicalDPI / dpi {
        return nil
    }

    px := func(n int) int {
        return textPixel(n, dpi)
    }
    bounds := image.Rect(0, 0, px(view.Width), px(view.Height))
    face := p.face(view.Handle)
    rowHeight := p.listCellHeight(view.Handle, c)

    if view.Offset >= rowHeight || bounds.Dx() > maxControlPixels / bounds.Dy() ||
        px(rowHeight) > maxControlPixels / bounds.Dx() {
        return nil
    }

    disabled := p.windowDisabled(view.Handle)
    brushes := p.choiceColors(view.Handle, disabled)
    paper := image.NewUniform(rasterColor(brushes.paper))
    selected := image.NewUniform(rasterColor(brushes.selectedPaper))
    imageRows := image.NewRGBA(bounds)
    active, cursor := c.selection, c.selection
    left, _ := face.Overhang()
    textX := px(listInset - left - c.port.left)
    limit := view.Width - listInset + left + c.port.left

    if c.Class == wcComboBox && !c.simpleCombo() {
        active, cursor = view.Highlight, litNone
    } else if c.multipleList() && c.list != nil {
        cursor = c.list.cursor
    }

    draw.Draw(imageRows, bounds, paper, image.Point{}, draw.Src)

    if c.ownerList() {
        p.paintListPage(c, view, imageRows, dpi, brushes.paper)
    }

    for row := view.First; row < len(c.items); row++ {
        top := (row - view.First) * rowHeight - view.Offset

        if top >= view.Height {
            break
        }

        marked := row == active

        if page := c.port.page; page != nil && row >= page.layout.top &&
            row < page.layout.limit && page.rows[row - page.layout.top].drawn {
            continue
        }

        if c.multipleList() && c.list != nil {
            marked = c.selectedItem(row)
        }

        textTop := top + (rowHeight - face.Metrics().Height()) / 2
        origin := image.Pt(textX, px(textTop))
        area := image.Rect(0, px(top), bounds.Dx(), px(top + rowHeight)).Intersect(bounds)
        ink := brushes.ink

        if marked {
            ink = brushes.selectedInk

            draw.Draw(imageRows, area, selected, image.Point{}, draw.Src)
        } else if c.ownerList() {
            // A previous successful draw must disappear when the owner declines a row.
            draw.Draw(imageRows, area, paper, image.Point{}, draw.Src)
        }

        if limit > 0 && c.items[row] != "" {
            glyphs := painter.Draw(face, c.items[row], ink, dpi, limit)
            target := glyphs.Bounds().Add(origin).Intersect(area)

            draw.Draw(imageRows, target, glyphs, target.Min.Sub(origin), draw.Over)
        }

        if view.Focused && !disabled && row == cursor {
            var outline ClientView

            outline.dottedRect(0, top, view.Width, rowHeight, ink)
            outline.paintControls(imageRows, dpi)
        }
    }

    return imageRows
}
