package pm

// collectBookPages separates program-built notebook children from their
// enclosing dialog. Drawing and hit testing then use the same active page
// and the same coordinates as a notebook loaded from a dialog resource.
func (m *Machine) collectBookPages() {
    pages := make(map[int]bool)

    for _, item := range m.dialogItems {
        book := m.books[item.Handle]

        if book == nil {
            continue
        }

        if book.active == 0 && len(book.pages) > 0 {
            book.active = 1
        }

        for _, page := range book.pages {
            if page.window != 0 {
                pages[page.window] = true
            }
        }
    }

    if len(pages) == 0 {
        return
    }

    if m.pages == nil {
        m.pages = make(map[int][]dialogItem)
    }

    for page := range pages {
        delete(m.pages, page)
    }

    outer := m.dialogItems[:0]

    for _, item := range m.dialogItems {
        if pages[item.Handle] {
            continue
        }

        pos := m.origins[item.Handle]
        parent := m.parents[item.Handle]

        for depth := 0; parent != 0 && !pages[parent] && depth < 64; depth++ {
            pos[0] += m.origins[parent][0]
            pos[1] += m.origins[parent][1]
            parent = m.parents[parent]
        }

        if !pages[parent] {
            outer = append(outer, item)

            continue
        }

        item.X, item.Y = pos[0], pos[1]
        size := m.sizes[parent]
        size[0] = max(size[0], item.X + item.W)
        size[1] = max(size[1], item.Y + item.H)
        m.sizes[parent] = size
        m.pages[parent] = append(m.pages[parent], item)
    }

    m.dialogItems = outer
}
