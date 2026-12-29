package pm

import (
    "bytes"
    "strings"
)

// maxMenuItems limits both resource and program-built PM menus per level.
const maxMenuItems = 256

// message selects the PM notification encoded in the menu item's style.
func (item Menu) message() int {
    if item.style & misSysCommand != 0 {
        return wmSysCommand
    }

    if item.style & misHelp != 0 {
        return wmHelp
    }

    return command
}

// RightAligned reports whether a PM action bar entry belongs at the right
// edge. Keep the Help cascade there even when the resource only specifies
// MIS_SUBMENU. Its mnemonic and the host's language can vary independently.
func (item Menu) RightAligned() bool {
    if item.style & misButtonSeparator != 0 {
        return true
    }

    if item.style & misSubmenu == 0 && len(item.Children) == 0 {
        return false
    }

    name := strings.TrimSpace(strings.ReplaceAll(item.Label, "~", ""))

    return strings.EqualFold(name, "Help") || strings.EqualFold(name, "Hilfe")
}

// parseMenu decodes nested RT_MENU records, retaining command IDs and mnemonic
// markers. Each submenu has its own inclusive length and item count.
func parseMenu(r *reader, depth int) []Menu {
    check(depth <= 8, "menu nesting")

    start := r.p
    end := start + r.u16()

    r.take(4)

    header := r.u16()
    count := r.u16()
    itemsEnd := end

    //a MENUTEMPLATE with presentation parameters stores their offset at byte ten
    if header == 12 {
        if offset := r.u16(); offset != 0 {
            itemsEnd = start + offset

            check(itemsEnd >= r.p && itemsEnd + 4 <= end, "invalid menu parameter offset")
        }
    }

    check(count <= maxMenuItems, "too many menu items")

    var items []Menu

    for range count {
        style := r.u16()
        flags := r.u16()
        item := Menu{ID: r.u16(), attributes: flags, style: style}

        if style & misSeparator == 0 {
            n := bytes.IndexByte(r.data[r.p:], 0)

            check(n >= 0 && n <= 256, "bad menu text")

            item.Label = decode(r.take(n))

            r.u8()
        }

        if style & misSubmenu != 0 {
            item.Children = parseMenu(r, depth + 1)
        }

        items = append(items, item)
    }

    check(r.p == itemsEnd, "invalid menu size")

    if itemsEnd != end {
        size := r.u32()

        check(size == end - r.p, "invalid menu parameter size")
        r.take(size)
    }

    return items
}
