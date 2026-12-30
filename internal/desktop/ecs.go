package desktop

import "pmanywhere/internal/chrome"

// captionCell gives guest and host frames the theme's logical button size.
func captionCell(theme string) int {
    for _, style := range chrome.FrameStyles() {
        if style.Theme == theme {
            return style.Cell
        }
    }

    return chrome.CaptionCell
}

// prepareCaption caches caption controls and menu arrows at monitor DPI.
func prepareCaption(theme string, dpi int) {
    size := pixels(captionCell(theme), dpi)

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
