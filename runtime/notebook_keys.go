package pm

import (
    "strings"
    "unicode"
    "unicode/utf8"
)

// Notebook page IDs start at one. A zero cursor follows the current sheet.
const (
    firstBookPage  = 1
    followBookPage = 0
)

// sectionPage returns the one-based ID of the first sheet of a section.
// A section can start with the first sheet even without BKA_MAJOR.
func (b *notebook) sectionPage(id int) int {
    for id > firstBookPage && b.pages[id - 1].style & bkaMajor == 0 {
        id--
    }

    return id
}

// cursorPage resolves the current selection cursor without turning the page.
// A tabbed dialog folds every minor sheet into its major tab.
func (b *notebook) cursorPage(tabbed bool) int {
    id := b.cursor

    if id == followBookPage {
        id = b.active
    }

    if !tabbed && b.pages[id - 1].style & bkaMinor != 0 {
        return id
    }

    return b.sectionPage(id)
}

// moveBookCursor follows PM Reference III, WM_CHAR in Notebook Controls.
// Arrows move within the current row without wrapping or changing sheets.
func (b *notebook) moveBookCursor(tabbed bool, step int) {
    current := b.cursorPage(tabbed)
    minor := !tabbed && b.pages[current - 1].style & (bkaMajor | bkaMinor) == bkaMinor

    for id := current + step; id >= firstBookPage && id <= len(b.pages); id += step {
        style := b.pages[id - 1].style

        if minor {
            if style & bkaMajor != 0 {
                break
            }

            if style & bkaMinor == 0 {
                continue
            }
        } else if style & bkaMajor == 0 {
            continue
        }

        b.cursor = id
        b.reveal = true

        break
    }
}

// bookCharacter handles WM_CHAR for an enabled notebook. Only a page turn
// sends BKN_PAGESELECTEDPENDING and loads a deferred page. Other keys retain
// normal dialog and owner processing.
func (m *Machine) bookCharacter(book *notebook, flags, code int) bool {
    if book.active < firstBookPage || flags & (kcKeyUp | kcCtrl) != 0 ||
        m.windowDisabled(book.handle) {
        return false
    }

    style := m.values[pair{book.handle, qwlStyle}]
    tabbed := m.tabbed(dialogItem{Style: style})
    key := noVirtualKey

    if flags & kcVirtualKey != 0 {
        key = code >> wordBits & wordMask
    }

    if flags & kcChar != 0 {
        char := singleBytePages[m.queueEncoding()].DecodeByte(byte(code))

        if char == ' ' {
            key = vkSpace
        } else {
            for i, page := range book.pages {
                _, suffix, marked := strings.Cut(page.tab, "~")

                if marked && suffix != "" {
                    letter, _ := utf8.DecodeRuneInString(suffix)

                    if unicode.ToUpper(letter) == unicode.ToUpper(char) {
                        m.turnPage(book, i + 1)

                        return true
                    }
                }
            }
        }
    }

    if flags & kcShift != 0 || flags & kcAlt != 0 && key != vkPageDown && key != vkPageUp {
        return false
    }

    const (
        previous = -1 // One position toward the start of the row or book.
        next     = 1
    )

    switch key {
        case vkLeft, vkUp:
            book.moveBookCursor(tabbed, previous)

        case vkRight, vkDown:
            book.moveBookCursor(tabbed, next)

        case vkEnter, vkNewline, vkSpace:
            m.turnPage(book, book.cursorPage(tabbed))

        case vkHome:
            m.turnPage(book, firstBookPage)

        case vkEnd:
            m.turnPage(book, len(book.pages))

        case vkPageUp:
            m.turnPage(book, max(firstBookPage, book.active + previous))

        case vkPageDown:
            m.turnPage(book, min(len(book.pages), book.active + next))

        default:
            return false
    }

    return true
}
