package pm

// Record positions and flags use the packed 32-bit RECORDCORE layout.
const (
    recordFlagsOffset  = dwordBytes // flRecordAttr follows cb.
    recordLabelOffset  = 20         // pszIcon used in a plain text view.
    containerRowGap    = 4          // Vertical space between simple text rows, in pixels.
    containerTextInset = 6          // Text origin for a plain container row, in pixels.
    containerInset     = 2          // Inset inside the detail view bevel.
    containerSelection = 0x000080   // Dark blue PM selection background.
    containerEdge      = 1          // Width of each PM bevel edge in logical pels.
    containerLight     = 0xffffff   // Highlight on the lower and right edges.
    containerShade     = 0x808080   // Shadow on the upper and left edges.
    containerRows      = 128        // Bound guest reads during each record snapshot.
    containerColumns   = 32         // Limit the strings retained per snapshotted row.
    minCellClip        = 1          // One pel. TextRun.clipWidth zero would disable clipping.
    splitPair          = 2          // The divider separates the left and right detail fields.
    caDetailViewTitles = 0x8000     // CA_DETAILSVIEWTITLES
)

// refreshContainer copies visible field values while the guest owns the
// records. The host can repaint without dereferencing guest memory.
func (m *Machine) refreshContainer(view *containerView) {
    view.headings = nil
    view.columns = nil
    view.rows = nil
    view.rowRecords = nil
    view.rowFlags = nil
    view.dirty = true

    if view.attributes & cvDetail == 0 {
        for _, record := range view.records[:min(len(view.records), containerRows)] {
            if label := m.text(m.word(record + recordLabelOffset)); label != "" {
                view.rows = append(view.rows, []string{label})
                view.rowRecords = append(view.rowRecords, record)
                view.rowFlags = append(view.rowFlags, m.word(record + recordFlagsOffset))
            }
        }

        return
    }

    if len(view.fields) == 0 {
        return
    }

    for _, field := range view.fields[:min(len(view.fields), containerColumns)] {
        m.readDetailColumn(view, field)
    }

    if len(view.columns) == 0 {
        return
    }

    for _, record := range view.records[:min(len(view.records), containerRows)] {
        row := make([]string, len(view.columns))

        for i, column := range view.columns {
            row[i] = m.detailCell(record, column)
        }

        view.rows = append(view.rows, row)
        view.rowRecords = append(view.rowRecords, record)
        view.rowFlags = append(view.rowFlags, m.word(record + recordFlagsOffset))
    }
}

// rowLayout shares the first text baseline offset and row pitch between
// hit testing and painting. Column headings are never selectable records.
func (c *containerView) rowLayout(height int) (int, int) {
    if len(c.headings) == 0 {
        return containerRowGap, height + containerRowGap
    }

    first := containerInset

    if c.attributes & caDetailViewTitles != 0 {
        first += height + containerInset
    }

    return first, height
}

// recordInk paints selection behind an entire row or one detail cell.
func (c *containerView) recordInk(v *ClientView, row, x, y, width, height int) int {
    if row >= len(c.rowFlags) || c.rowFlags[row] & craSelected == 0 {
        return clrBlack
    }

    v.fillControl(x, y, width, height, containerSelection)

    return clrWhite
}

// drawContainer paints a detail view with its column titles, split point
// and formatted cells. Text remains in the same logical units as other controls.
func (p *Presentation) drawContainer(v *ClientView, item dialogItem, x, y int) {
    view := p.containers[item.Handle]

    v.fillControl(x, y, item.W, item.H, containerLight)
    v.controlEdge(x, y, item.W, item.H, containerShade, containerLight)

    if view == nil {
        return
    }

    if view.attributes & cvTree != 0 {
        p.drawTree(v, item, view, x, y)

        return
    }

    font := p.face(item.Handle)
    height := font.Metrics().Height()
    first, pitch := view.rowLayout(height)

    if len(view.headings) == 0 {
        for i, row := range view.rows {
            line := y + first + i * pitch

            if line + height > y + item.H {
                break
            }

            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         x + containerTextInset,
                Y:         line,
                Text:      row[0],
                Color:     view.recordInk(v, i, x + containerInset, line, item.W - 2 * containerInset, height),
                Font:      font,
                clipWidth: max(minCellClip, item.W - containerTextInset - 2 * containerInset),
            })
        }

        return
    }

    titles := view.attributes & caDetailViewTitles != 0
    left := x + containerEdge
    limit := x + item.W - containerEdge

    for index, caption := range view.headings {
        if left >= limit {
            break
        }

        var column detailColumn

        if index < len(view.columns) {
            column = view.columns[index]
        }

        right := min(limit, left + view.detailWidth(index, column, font))

        if index == 0 && len(view.headings) == splitPair && view.split > containerEdge && x + view.split < limit {
            right = x + view.split
        }

        width := right - left

        if titles {
            v.fillControl(left, y + containerEdge, width, height + containerInset, p.controlFace())
            v.controlEdge(left, y + containerEdge, width, height + containerInset, containerLight, containerShade)

            title := TextRun{
                Window: item.Handle,
                X:      left,
                Y:      y + containerInset,
                Text:   caption,
                Color:  clrBlack,
                Font:   font,
            }

            v.Runs = append(v.Runs, detailRun(title, column.title, width))
        }

        for i, row := range view.rows {
            line := y + first + i * pitch

            if line + height > y + item.H {
                break
            }

            cell := TextRun{
                Window: item.Handle,
                X:      left,
                Y:      line,
                Text:   row[index],
                Color:  view.recordInk(v, i, left, line, width, height),
                Font:   font,
            }

            v.Runs = append(v.Runs, detailRun(cell, column.data, width))
        }

        left = right
    }
}
