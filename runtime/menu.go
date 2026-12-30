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

// menuHeaderBytes covers the PMWIN.H MT fields preceding the first item.
// In a version 0 template the length's high word is zero. The OS/2 Warp
// PM Programming Reference, volume 2, chapter 31 defines the packed length
// and version as separate USHORTs. Version 1 adds a PRESPARAMS offset.
const (
    menuHeaderBytes   = 5 * wordBytes
    extendedMenuBytes = menuHeaderBytes + wordBytes
    menuVersionBase   = 0
    menuVersionParams = 1

    //bound label scans and recursion across nested guest items
    maxMenuLabelBytes = 256
    maxMenuDepth      = 8
)

// parseMenu decodes one packed MT from RT_MENU or WinCreateMenu. A complete
// empty menu has a non-nil slice. Invalid input returns nil without consuming
// anything. Child templates cannot borrow a terminator or item from a sibling.
func parseMenu(r *reader, depth int) []Menu {
    const (
        itemBytes    = 3 * wordBytes // MTI style, attributes and command ID before the label.
        noParameters = 0             // No trailing PRESPARAMS block.
    )

    data := r.data[r.p:]

    if depth > maxMenuDepth || len(data) < menuHeaderBytes {
        return nil
    }

    size := int(le.Uint16(data))
    version := int(le.Uint16(data[wordBytes:]))

    if size < menuHeaderBytes || size > len(data) ||
        version != menuVersionBase && version != menuVersionParams {
        return nil
    }

    record := reader{data: data[:size], p: dwordBytes}
    codePage := record.u16()
    header := record.u16()
    count := record.u16()

    //version zero also occurs with a reserved word and an inline MTI
    if version == menuVersionParams && header != extendedMenuBytes {
        return nil
    }

    //a MENUTEMPLATE with presentation parameters stores their offset at byte ten
    if header == extendedMenuBytes {
        if size < extendedMenuBytes {
            return nil
        }

        if offset := record.u16(); offset != noParameters {
            if offset < extendedMenuBytes || offset + dwordBytes > size ||
                int(le.Uint32(record.data[offset:])) != size - offset - dwordBytes {
                return nil
            }

            record.data = record.data[:offset]
        }
    }

    if count > maxMenuItems || count * itemBytes > len(record.data) - record.p {
        return nil
    }

    items := make([]Menu, count)

    for i := range items {
        if len(record.data) - record.p < itemBytes {
            return nil
        }

        item := &items[i]
        item.style = record.u16()
        item.attributes = record.u16()
        item.ID = record.u16()

        if item.style & misSeparator == 0 {
            n := bytes.IndexByte(record.data[record.p:], 0)

            if n < 0 || n > maxMenuLabelBytes {
                return nil
            }

            item.Label = dialogCaption(record.take(n), codePage)

            record.u8()
        }

        if item.style & misSubmenu != 0 {
            item.Children = parseMenu(&record, depth + 1)

            if item.Children == nil {
                return nil
            }
        }
    }

    if record.p != len(record.data) {
        return nil
    }

    r.p += size

    return items
}
