package desktop

import (
    "strings"

    pm "pmanywhere/runtime"
)

// translations contains only host-rendered labels. Guest resources stay unchanged.
var translations = map[string]map[string]string{
    "de": {
        "Drives…": "Laufwerke…",
        "Read-write (changes synchronize on exit)":                        "Lesen und Schreiben (Änderungen beim Beenden synchronisieren)",
        "Save workspace and sync writable drives":                         "Arbeitsbereich speichern und Laufwerke synchronisieren",
        "Mount folder…":                                                   "Ordner einbinden…",
        "Remember this folder for future sessions (read-only by default)": "Ordner für weitere Sitzungen merken (standardmässig schreibgeschützt)",
        "Read-only copy for this session":                                 "Schreibgeschützte Kopie für diese Sitzung",
        "Virtual drives":                                                  "Virtuelle Laufwerke",
        "~File":                                                           "~Datei",
        "~New":                                                            "~Neu",
        "~Open...":                                                        "Ö~ffnen...",
        "~Quit":                                                           "~Beenden",
        "~Bitmap":                                                         "~Bitmap",
        "~Stretch":                                                        "~Strecken",
        "~Next":                                                           "~Weiter",
        "~Previous":                                                       "~Zurück",
        "~Help":                                                           "~Hilfe",
        "~About":                                                          "~Info",
        "Save":                                                            "Speichern",
        "~Save":                                                           "~Speichern",
        "S~ave as...":                                                     "Speichern ~unter...",
        "Import…":                                                         "Importieren…",
        "Open":                                                            "Öffnen",
        "Cancel":                                                          "Abbrechen",
        "Virtual drive":                                                   "Virtuelles Laufwerk",
        "Window":                                                          "Fenster",
        "Host window":                                                     "Systemfenster",
        "Minimize":                                                        "Minimieren",
        "Maximize":                                                        "Maximieren",
        "Restore":                                                         "Wiederherstellen",
        "Close":                                                           "Schliessen",
    },
}

// guestCaption preserves the original PM mnemonic and shortcut in a menu.
func guestCaption(raw string) string {
    return raw
}

// translatesMenu reports whether the host can translate every caption in
// the menu tree. A partial translation could change just a few mnemonics.
func (o Options) translatesMenu(items []pm.Menu) bool {
    labels := translations[o.Language]

    if len(labels) == 0 {
        return false
    }

    for _, item := range items {
        name, _, _ := strings.Cut(item.Label, "\b")

        if name != "" && labels[name] == "" {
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

    if text := translations[o.Language][caption]; text != "" {
        if hasShortcut {
            return text + "\b" + shortcut
        }

        return text
    }

    return key
}
