package pm

// refreshContainer copies visible string fields while the guest owns the
// records. The host can repaint without dereferencing guest memory.
func (m *Machine) refreshContainer(view *containerView) {
    view.headings = nil
    view.rows = nil
    view.dirty = true

    if view.attributes & 8 == 0 {
        for _, record := range view.records[:min(len(view.records), 128)] {
            if label := m.text(m.word(record + 20)); label != "" {
                view.rows = append(view.rows, []string{label})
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
    }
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

    if len(view.headings) == 0 {
        for i, row := range view.rows {
            line := y + 4 + i * (height + 4)

            if line + height > y + item.H {
                break
            }

            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         x + 6,
                Y:         line,
                Text:      row[0],
                Color:     -1,
                Font:      font,
                clipWidth: max(1, item.W - 10),
            })
        }

        return
    }

    titles := view.attributes & 0x8000 != 0
    top := y + 2

    if titles {
        top += height + 2
    }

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
            line := top + i * height

            if line + height > y + item.H {
                break
            }

            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         left + 3,
                Y:         line,
                Text:      row[column],
                Color:     -1,
                Font:      cellFont,
                clipWidth: max(1, width - 6),
            })
        }

        left = right
    }
}
