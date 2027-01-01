package pm

import (
    "strings"
    "unicode"

    "pmanywhere/internal/pmfont"
)

// helpServicesMenu and related menu-only commands are private to the
// reader. Shared commands retain their PMHELP.H control-area IDs.
const (
    helpServicesMenu = helpUserIDBase + iota
    helpOptionsMenu
    helpHelpMenu
    helpExit
    helpShowHistory
    helpShowUsage
    helpShowKeys
)

// menus exposes the supported IPF actions using the standard PM menu path.
// The Toolkit IPF Reference shows Services, Options and Help in topics 19,
// 27 and 38. The unavailable print service stays visibly disabled.
func (w *helpWindow) menus() {
    w.Menu = []Menu{{
        ID:    helpServicesMenu,
        Label: w.label("help.menu.services"),
        Children: []Menu{{
            ID:    helpSearch,
            Label: w.label("help.menu.search"),
        }, {
            ID:         helpPrint,
            Label:      w.label("help.menu.print"),
            attributes: miaDisabled,
        }, {
            style: misSeparator,
        }, {
            ID:    helpExit,
            Label: w.label("help.menu.exit"),
        }},
    }, {
        ID:    helpOptionsMenu,
        Label: w.label("help.menu.options"),
        Children: []Menu{{
            ID:    helpShowContents,
            Label: w.label("help.menu.contents"),
        }, {
            ID:    helpShowIndex,
            Label: w.label("help.menu.index"),
        }, {
            ID:    helpShowHistory,
            Label: w.label("help.menu.viewed"),
        }, {
            style: misSeparator,
        }, {
            ID:    helpPrevious,
            Label: w.label("help.menu.previous"),
        }},
    }, {
        ID:    helpHelpMenu,
        Label: w.label("button.help"),
        Children: []Menu{{
            ID:    helpShowUsage,
            Label: w.label("help.menu.using"),
        }, {
            ID:    helpShowKeys,
            Label: w.label("help.menu.keys"),
        }},
    }}

    for _, item := range w.Menu {
        w.indexMenuAttributes(item)
    }
}

// shortcuts installs a private ACCELTABLE. PM resolves its virtual keys
// before the default dialog procedure interprets Escape as WM_CLOSE.
func (w *helpWindow) shortcuts() {
    const (
        vkF3   = 34            // VK_F3
        header = 2 * wordBytes // ACCELTABLE.cAccel and codepage.
        record = 3 * wordBytes // ACCEL.fs, key and cmd.
    )

    table := make([]byte, header)

    le.PutUint16(table[wordBytes:], guestCodePage)

    add := func(flags, key, action int) {
        table = le.AppendUint16(table, uint16(flags))
        table = le.AppendUint16(table, uint16(key))
        table = le.AppendUint16(table, uint16(action))
    }
    character := func(modifier int, letter rune, action int) {
        add(afChar | modifier, int(unicode.ToLower(letter)), action)
        add(afChar | modifier, int(unicode.ToUpper(letter)), action)
    }

    add(afVirtualKey, vkEsc, helpPrevious)
    add(afVirtualKey, vkF3, helpExit)
    character(kcCtrl, 's', helpSearch)
    character(kcCtrl, 'c', helpShowContents)
    character(kcCtrl, 'i', helpShowIndex)
    character(kcCtrl, 'h', helpShowHistory)

    for _, item := range w.dialogItems {
        if item.Class != wcButton {
            continue
        }

        _, suffix, marked := strings.Cut(w.titles[item.Handle], "~")

        if marked && suffix != "" {
            character(kcAlt, rune(suffix[0]), item.ID)
        }
    }

    le.PutUint16(table, uint16((len(table) - header) / record))

    //pushFrame normally shares the guest's tables. Reader commands have a
    //shorter lifetime and must not leave additional handles in that map
    w.tables = make(map[int][]byte)
    w.accels[w.clientHWND] = w.newAccel(table)
}

// updateActions synchronizes the button and menu states after navigation.
// In application help, Previous on the first page ends the help session.
func (w *helpWindow) updateActions() {
    previous := len(w.previous) != 0 || !w.book.Document

    w.enableAction(helpPrevious, previous)
    w.enableAction(helpShowHistory, len(w.viewed) != 0)
    w.enableAction(helpPrint, false)

    if w.book.Document {
        _, back := w.adjacent(helpBack)
        _, forward := w.adjacent(helpForward)

        w.enableAction(helpBack, back)
        w.enableAction(helpForward, forward)
    }
}

// enableAction changes both the MIA and WS disabled bits for an IPF action.
func (w *helpWindow) enableAction(id int, enabled bool) {
    style := wsDisabled
    w.attributes[id] |= miaDisabled

    if enabled {
        style = 0
        w.attributes[id] &^= miaDisabled
    }

    if handle := w.children[pair{w.clientHWND, id}]; handle != nullHandle {
        w.setWindowStyle(handle, style, wsDisabled)
    }
}

// adjacent follows the visible table of contents in document order. Back
// and Forward move through the book independently of the Previous action.
func (w *helpWindow) adjacent(action int) (int, bool) {
    if !w.book.Document || w.current.topic < 0 {
        return 0, false
    }

    step := 1

    if action == helpBack {
        step = -1
    }

    for i := w.current.topic + step; i >= 0 && i < len(w.book.Topics); i += step {
        if topic := w.book.Topics[i]; !topic.Hidden && topic.Title != "" {
            return i, true
        }
    }

    return 0, false
}

// rememberTopic records every article view in order, including a repeat
// after Previous. IPF limits Viewed pages to the 50 most recent entries.
func (w *helpWindow) rememberTopic() {
    const viewedPageLimit = 50 // Toolkit IPF Reference, Viewed pages.

    if w.current.topic < 0 {
        return
    }

    if len(w.viewed) == viewedPageLimit {
        w.viewed = w.viewed[1:]
    }

    w.viewed = append(w.viewed, w.current.topic)
}

// viewedPages builds links to previously displayed topics in session order.
func (w *helpWindow) viewedPages(page *helpPage) {
    page.title = w.label("help.title.viewed")

    for _, topic := range w.viewed {
        page.text(w.topicTitle(topic), 0, page.height, pmfont.Default, topic)

        page.height += pmfont.Default.Metrics().Height() + helpRowGap
    }
}

// keyInstructions describes the IPF reader's keyboard navigation.
func (w *helpWindow) keyInstructions(page *helpPage) {
    const noLink = -1 // Explanatory lines do not select a book topic.

    page.title = w.label("help.title.keys")
    lines := []string{
        w.label("help.keys.search"),
        w.label("help.keys.contents"),
        w.label("help.keys.index"),
        w.label("help.keys.viewed"),
        w.label("help.keys.previous"),
        w.label("help.keys.using"),
        w.label("help.keys.exit"),
    }

    for _, line := range lines {
        page.text(line, 0, page.height, pmfont.Default, noLink)

        page.height += pmfont.Default.Metrics().Height() + helpRowGap
    }
}
