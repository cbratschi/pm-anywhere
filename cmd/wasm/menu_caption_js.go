package main

import (
    "syscall/js"

    pm "pmanywhere/runtime"
)

// menuCaptions resolves one guest action bar or popup using the same PM
// runs as Tk. Reopening a branch requests its current text, including any
// new accelerators the guest installed while handling WM_INITMENU.
func menuCaptions(names js.Value, heading bool) []any {
    dpi := displayDPI()
    remaining := pm.TextPixelBudget
    rows := make([]any, names.Length())

    for i := range rows {
        label := pm.DecodeMenuLabel(names.Index(i).String())
        title, key := label.Strips(heading, dpi, &remaining)
        row := map[string]any{
            "text":     label.Text,
            "index":    label.Key,
            "shortcut": label.Shortcut,
        }

        if title.Text != "" {
            row["title"] = pixels(title.Draw(&painter))
        }

        if key.Text != "" {
            row["accelerator"] = pixels(key.Draw(&painter))
        }

        rows[i] = row
    }

    return rows
}
