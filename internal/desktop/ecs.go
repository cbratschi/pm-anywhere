package desktop

import "pmanywhere/internal/chrome"

// prepareCaption caches one set of shared caption controls at monitor DPI.
func prepareCaption(theme string, dpi int) {
    size := pixels(18, dpi)

    if theme == "ecs" {
        size = pixels(24, dpi)
    }

    if call("setControlSize", theme, num(size)) == "cached" {
        return
    }

    for _, kind := range []string{"close", "min", "max", "restore"} {
        for state := range 2 {
            call("controlPhoto", kind, num(state), photo(chrome.Control(theme, kind, size, state == 1)))
        }
    }
}
