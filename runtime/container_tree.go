package pm

import (
    "image"
    "image/draw"
    "slices"
    "strings"
)

// treeRecord holds one visible WC_CONTAINER node between guest callbacks.
// Record and bitmap bounds are top-down pixels relative to the control.
type treeRecord struct {
    address  int
    label    string
    flags    int
    children bool
    line     image.Rectangle
    icon     image.Rectangle
    text     image.Rectangle
    pixels   *image.RGBA
}

// prepareContainers schedules owner drawing only after insertions, removals
// and worker callbacks have completed. Canvas rendering never runs guest code.
func (m *Machine) prepareContainers() {
    if len(m.containers) == 0 {
        return
    }

    for _, item := range m.clientItems() {
        c := m.containers[item.Handle]

        if c == nil || !c.dirty || c.attributes & cvTree == 0 || item.W <= 0 || item.H <= 0 {
            continue
        }

        c.dirty = false

        m.layoutTree(item, c)

        if c.attributes & caOwnerDraw != 0 {
            for i := range c.tree {
                if c.dirty {
                    //a drawing callback changed the record chain
                    break
                }

                row := &c.tree[i]

                if !row.icon.Empty() {
                    m.drawRecordIcon(item, c, row)
                }
            }
        }
    }
}

// layoutTree resolves expanded records and the bitmap, caption and hit bounds
// from CNRINFO. A bounded traversal also tolerates cyclic guest parent links.
func (m *Machine) layoutTree(item dialogItem, c *containerView) {
    c.tree = nil

    children := make(map[int][]int)

    for _, record := range c.records {
        parent := c.parents[record]
        children[parent] = append(children[parent], record)
    }

    font := m.face(item.Handle).Metrics()
    width := min(128, max(0, c.iconSize[0]))
    height := min(128, max(0, c.iconSize[1]))
    marker := min(128, max(11, c.treeSize[0]))

    const (
        treeTop          = 3   // Clearance above the first record, in PM pixels.
        treeMarkerLimit  = 128 // Matches the existing per-icon size limit.
        recordPadding    = 2   // Vertical clearance between tree records in PM pixels.
        recordTreeOffset = 52  // RECORDCORE.pszTree in the full 32-bit record.
    )

    top := treeTop
    graphicHeight := max(height, min(treeMarkerLimit, c.treeSize[1]))
    indent := max(marker + 2, c.indent)

    type entry struct {
        record int
        level  int
    }

    var stack []entry

    for i := len(children[0]) - 1; i >= 0; i-- {
        stack = append(stack, entry{record: children[0][i]})
    }

    seen := make(map[int]bool)

    for len(stack) != 0 && len(c.tree) < 128 {
        current := stack[len(stack) - 1]
        stack = stack[:len(stack) - 1]
        record := current.record

        if seen[record] {
            continue
        }

        seen[record] = true
        flags := m.word(record + recordFlagsOffset)

        if flags & (craIgnore | craFiltered) != 0 {
            continue
        }

        label := m.word(record + recordLabelOffset)

        if item.Style & ccsMiniRecordCore == 0 && m.word(record) >= recordCoreSize {
            if tree := m.word(record + recordTreeOffset); tree != nullPointer {
                label = tree
            }
        }

        left := 4 + current.level * indent
        caption := strings.ReplaceAll(m.text(label), "\r\n", "\n")
        textHeight := (strings.Count(caption, "\n") + 1) * font.Height()
        line := max(textHeight, graphicHeight) + c.spacing + recordPadding

        if top + line > item.H - 1 {
            break
        }

        if left >= item.W - 2 {
            continue
        }

        row := treeRecord{
            address:  record,
            label:    caption,
            flags:    flags,
            children: len(children[record]) != 0,
            line:     image.Rect(left, top, item.W - 2, top + line),
        }

        x, y := left + marker + 2, top + (line - height) / 2

        if x + width < item.W - 1 && height > 0 && width > 0 {
            row.icon = image.Rect(x, y, x + width, y + height)
            x += width + 3
        }

        y = top + (line - textHeight) / 2

        if x < item.W - containerInset {
            textWidth := 0

            for part := range strings.SplitSeq(caption, "\n") {
                textWidth = max(textWidth, font.Width(part))
            }

            row.text = image.Rect(x, y, min(item.W - containerInset, x + textWidth), y + textHeight)
        }

        c.tree = append(c.tree, row)
        top += line

        if flags & craExpanded != 0 {
            sub := children[record]

            for i := len(sub) - 1; i >= 0; i-- {
                stack = append(stack, entry{record: sub[i], level: current.level + 1})
            }
        }
    }
}

// drawRecordIcon sends WM_DRAWITEM with an OWNERITEM and CNRDRAWITEMINFO
// in the current callback slot. The guest paints the actual icon and mask.
func (m *Machine) drawRecordIcon(item dialogItem, c *containerView, row *treeRecord) {
    owner := m.controlOwner(item.Handle)

    if owner == 0 || m.procs[owner] == 0 {
        return
    }

    icon := row.icon
    ptr := frameSWP + frameScratchSize + notificationStride * m.depth
    dst := image.NewRGBA(icon)

    draw.Draw(dst, icon, image.White, image.Point{}, draw.Src)
    m.words(ptr, item.Handle, item.Handle, row.flags, 0, 0, 0)
    m.words(ptr + 24, icon.Min.X, item.H - icon.Max.Y, icon.Max.X, item.H - icon.Min.Y)
    m.words(ptr + 40, 0x800, ptr + 48, row.address, 0)

    c.target = dst

    defer func() {
        c.target = nil
    }()

    //the return value controls default drawing. It cannot undo writes
    //already made to the supplied presentation space.
    m.send(owner, wmDrawItem, item.ID, ptr)

    row.pixels = dst
}

// relatedRecord walks a single level of a PM container tree. A client that
// recurses through CMA_FIRSTCHILD must never see the same record a second
// time through its parent's CMA_NEXT. The root level has a null parent.
func (c *containerView) relatedRecord(record, relation int) int {
    if relation == cmaFirst || relation == cmaLast {
        record = 0
    }

    index := slices.Index(c.records, record)

    if record != 0 && index < 0 {
        return 0
    }

    start, step, parent := 0, 1, record

    switch relation {
        case cmaParent:
            return c.parents[record]

        case cmaFirstChild, cmaFirst:
            //the first child and first root both scan forward

        case cmaLastChild, cmaLast:
            start, step = len(c.records) - 1, -1

        case cmaPrev, cmaNext:
            if index < 0 {
                return 0
            }

            if relation == cmaPrev {
                step = -1
            }

            start, parent = index + step, c.parents[record]

        default:
            return 0
    }

    for i := start; i >= 0 && i < len(c.records); i += step {
        other := c.records[i]

        if c.parents[other] == parent {
            return other
        }
    }

    return 0
}

// drawTreeLines connects visible child rows to their parent. Each new
// segment starts at the previous sibling to avoid redrawing the entire trunk.
func (c *containerView) drawTreeLines(v *ClientView, x, y int) {
    ends := make(map[int]image.Point)

    for _, row := range c.tree {
        parent := c.parents[row.address]
        middle := y + row.line.Min.Y + row.line.Dy() / 2
        left := x + row.line.Min.X

        if from, ok := ends[parent]; ok {
            for top := from.Y; top <= middle; top += 2 {
                v.fillControl(from.X, top, 1, 1, 0x808080)
            }

            end := left

            if !row.children && !row.icon.Empty() {
                end = x + row.icon.Min.X
            }

            for column := from.X + 2; column < end; column += 2 {
                v.fillControl(column, middle, 1, 1, 0x808080)
            }

            ends[parent] = image.Pt(from.X, middle + 2)
        }

        ends[row.address] = image.Pt(left + 5, middle + 6)
    }
}

// drawTree paints the PM expansion marker and replays the owner's original
// icon. Labels and focus stay inside the visible part of their control.
func (p *Presentation) drawTree(v *ClientView, item dialogItem, c *containerView, x, y int) {
    font := p.face(item.Handle)

    if c.attributes & caTreeLine != 0 {
        c.drawTreeLines(v, x, y)
    }

    for _, row := range c.tree {
        if row.children && row.line.Min.X + 13 < item.W {
            left := x + row.line.Min.X
            top := y + row.line.Min.Y + (row.line.Dy() - 11) / 2

            v.controlEdge(left, top, 11, 11, 0, 0)
            v.fillControl(left + 2, top + 5, 7, 1, 0)

            if row.flags & craExpanded == 0 {
                v.fillControl(left + 5, top + 2, 1, 7, 0)
            }
        }

        if row.pixels != nil {
            icon := dialogItem{
                icon: row.pixels,
                W:    row.icon.Dx(),
                H:    row.icon.Dy(),
            }

            v.drawStaticIcon(icon, x + row.icon.Min.X, y + row.icon.Min.Y)
        }

        if row.text.Empty() {
            continue
        }

        box := row.text.Add(image.Pt(x, y))
        ink := -1

        if row.flags & craSelected != 0 {
            ink = -2

            v.fillControl(box.Min.X - 1, box.Min.Y, box.Dx() + 2, box.Dy(), 0x000080)
        }

        if row.flags & craCursored != 0 {
            for i := 0; i < box.Dx() + 4; i += 2 {
                v.fillControl(box.Min.X - 2 + i, box.Min.Y - 1, 1, 1, 0)
                v.fillControl(box.Min.X - 2 + i, box.Max.Y, 1, 1, 0)
            }

            for i := 1; i < box.Dy(); i += 2 {
                v.fillControl(box.Min.X - 2, box.Min.Y + i, 1, 1, 0)
                v.fillControl(box.Max.X + 1, box.Min.Y + i, 1, 1, 0)
            }
        }

        top := box.Min.Y

        for part := range strings.SplitSeq(row.label, "\n") {
            v.Runs = append(v.Runs, TextRun{
                Window:    item.Handle,
                X:         box.Min.X,
                Y:         top,
                Text:      part,
                Color:     ink,
                Font:      font,
                clipWidth: box.Dx(),
            })

            top += font.Metrics().Height()
        }
    }
}
