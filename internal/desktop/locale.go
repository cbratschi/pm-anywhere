package desktop

import (
    "strings"

    "pmanywhere/internal/nls"
    pm "pmanywhere/runtime"
)

// guestCaption preserves the original PM mnemonic and shortcut in a menu.
func guestCaption(raw string) string {
    return raw
}

// translatesMenu reports whether the host can translate every caption in
// the menu tree. A partial translation could change just a few mnemonics.
func (o Options) translatesMenu(items []pm.Menu) bool {
    if !nls.HasCaptions(o.Language) {
        return false
    }

    for _, item := range items {
        name, _, _ := strings.Cut(item.Label, "\b")

        if name != "" && nls.Caption(o.Language, name) == "" {
            return false
        }

        if len(item.Children) != 0 && !o.translatesMenu(item.Children) {
            return false
        }
    }

    return true
}

// label looks up a host caption and preserves unrecognized guest wording.
func (o Options) label(key string) string {
    caption, shortcut, hasShortcut := strings.Cut(key, "\b")

    if text := nls.Caption(o.Language, caption); text != "" {
        if hasShortcut {
            return text + "\b" + shortcut
        }

        return text
    }

    return key
}
