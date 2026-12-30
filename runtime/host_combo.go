package pm

import "image"

// HostComboAtDPI paints a closed CBS_DROPDOWNLIST at device density.
// Width and height describe the visible field in logical PM pels. The
// half-open text rectangle uses the same units from the top left. Invalid
// dimensions, an unsupported density or an oversized surface return nil
// and an empty rectangle.
func HostComboAtDPI(theme string, width, height, dpi int) (*image.RGBA, image.Rectangle) {
    const (
        handle = 1 // Private drawing target without a guest window.
        top    = 0 // The closed field occupies the entire image.
    )

    //leave room for both text insets and a complete system arrow
    if width <= comboArrowStrip + 2 * comboRim || height < 2 * comboRim + systemArrowHeight {
        return nil, image.Rectangle{}
    }

    layer := hostBacking(width, height, dpi)

    if layer == nil {
        return nil, image.Rectangle{}
    }

    p := Presentation{warp3: theme == "warp3", ecs: theme == "ecs"}
    item := dialogItem{Handle: handle, Class: wcComboBox, Style: cbsDropdownList, W: width, H: height}
    view := ClientView{Width: width, Height: height, face: p.controlFace()}

    p.comboFrame(&view, item, top, height)
    view.PaintAtDPI(layer, dpi)

    //the static selection field starts one margin below the inner bevel
    text := image.Rect(comboRim, comboRim + comboMargin, item.comboEntryWidth(width) - comboRim, height - comboRim)

    return layer, text
}
