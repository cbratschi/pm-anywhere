package pm

// Record positions and flags use the packed 32-bit RECORDCORE layout.
const (
    recordFlagsOffset  = dwordBytes // flRecordAttr follows cb.
    recordLabelOffset  = 20         // pszIcon used in a plain text view.
    containerRowGap    = 4          // Vertical space between simple text rows, in pixels.
    containerInset     = 2          // Inset inside the detail view bevel.
    containerSelection = 0x000080   // Dark blue PM selection background.
    caDetailViewTitles = 0x8000     // CA_DETAILSVIEWTITLES
)

// refreshContainer copies visible string fields while the guest owns the
// records. The host can repaint without dereferencing guest memory.
func (m *Machine) refreshContainer(view *containerView) {
    view.headings = nil
    view.rows = nil
    view.rowRecords = nil
    view.rowFlags = nil
    view.dirty = true

    if view.attributes & 8 == 0 {
        for _, record := range view.records[:min(len(view.records), 128)] {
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

    fields := view.fields[:min(len(view.fields), 32)]

    for _, field := range fields {
        title := ""

        if m.word(field + 8) & 0x800 != 0 {
            title = m.text(m.word(field + 12))
        }

        view.headings = append(view.headings, title)
    }

    for _, record := range view.records[:min(len(view.records), 128)] {
        row := make([]string, len(fields))

        for i, field := range fields {
            offset := m.word(field + 16)

            if offset <= 65532 && m.word(field + 4) & 0x800 != 0 {
                row[i] = m.text(m.word(record + offset))
            }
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
// and string cells. Text remains in the same logical units as other controls.
func (p *Presentation) drawContainer(v *ClientView, item dialogItem, x, y int) {
    view := p.containers[item.Handle]

    v.fillControl(x, y, item.W, item.H, 0xffffff)
    v.controlEdge(x, y, item.W, item.H, 0x808080, 0xffffff)

    if view == nil {
        return
    }

    if view.attributes & 0x40 != 0 {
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
                X:         x + 6,
                Y:         line,
                Text:      row[0],
                Color:     view.recordInk(v, i, x + containerInset, line, item.W - 2 * containerInset, height),
                Font:      font,
                clipWidth: max(1, item.W - 10),
            })
        }

        return
    }

    titles := view.attributes & caDetailViewTitles != 0
    left := x + 1

    for column, caption := range view.headings {
        right := x + 1 + (column + 1) * (item.W - 2) / len(view.headings)

        if column == 0 && len(view.headings) == 2 && view.split > 0 && view.split < item.W {
            right = x + view.split
        }

        width := right - left
        cellFont := font
        longest := font.Metrics().Width(caption)

        for _, row := range view.rows {
            longest = max(longest, font.Metrics().Width(row[column]))
        }

        if longest > 0 && longest > width - 6 {
            cellFont.BoxWidth = max(6, font.Width() * (width - 6) / longest)
        }

        if titles {
            v.fillControl(left, y + 1, width, height + 2, p.controlFace())
            v.controlEdge(left, y + 1, width, height + 2, 0xffffff, 0x808080)

            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         left + 3,
                Y:         y + 2,
                Text:      caption,
                Color:     -1,
                Font:      cellFont,
                clipWidth: max(1, width - 6),
            })
        }

        for i, row := range view.rows {
            line := y + first + i * pitch

            if line + height > y + item.H {
                break
            }

            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         left + 3,
                Y:         line,
                Text:      row[column],
                Color:     view.recordInk(v, i, left, line, width, height),
                Font:      cellFont,
                clipWidth: max(1, width - 6),
            })
        }

        left = right
    }
}
