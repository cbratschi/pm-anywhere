package desktop

import "pmanywhere/internal/chrome"

// prepareCaption caches caption controls and menu arrows at monitor DPI.
func prepareCaption(theme string, dpi int) {
    cell := chrome.CaptionCell

    for _, style := range chrome.FrameStyles() {
        if style.Theme == theme {
            cell = style.Cell

            break
        }
    }

    size := pixels(cell, dpi)

    if call("setControlSize", theme, num(size)) == "cached" {
        return
    }

    arrowSize := pixels(chrome.MenuCell, dpi)

    call("controlPhoto", "cascade", "0", photo(chrome.MenuArrow(arrowSize, false)))
    call("controlPhoto", "cascade", "1", photo(chrome.MenuArrow(arrowSize, true)))

    for _, kind := range []string{"close", "min", "max", "restore", chrome.ToolMenu} {
        for state := range 2 {
            call("controlPhoto", kind, num(state), photo(chrome.Control(theme, kind, size, state == 1)))
        }
    }
}
