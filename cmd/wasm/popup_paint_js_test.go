package main

import (
    "testing"

    pm "pmanywhere/runtime"
)

// TestPopupControlPixels checks that a popup requiring a raster is painted
// through the same device-scale renderer as the enclosing PM client.
func TestPopupControlPixels(t *testing.T) {
    const (
        side  = 8 // Logical extent of the marked desktop child.
        scale = 2 // Two device pixels per logical pel.
    )

    batch := paintBatch{dpi: baseDPI * scale}
    popup := &pm.PopupView{
        ControlBox: pm.ControlBox{W: side, H: side},
        Marks:      []pm.Mark{{W: side, H: side, Disk: true}},
    }

    data := batch.popup(popup)
    layer, ok := data["controls"].(map[string]any)

    if !ok || layer["width"] != side * scale || layer["height"] != side * scale {
        t.Fatal("popup lost its device-scale control layer")
    }
}
