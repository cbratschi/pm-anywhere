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

        m.selectInitialPage(book)

        for _, page := range book.pages {
            if page.window != nullHandle {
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

    //keep controls already loaded by a template or moved on a previous pass
    //several notebook pages can share the same application window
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
        //a child can extend beyond its page without resizing the parent HWND
        m.pages[parent] = append(m.pages[parent], item)
    }

    m.dialogItems = outer
}
