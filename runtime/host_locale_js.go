package pm

import "syscall/js"

// hostLocaleName queries the browser's date formatter. A runtime without
// Intl can still start a guest with the standard fallback locale.
func hostLocaleName() string {
    intl := js.Global().Get("Intl")

    if intl.Type() != js.TypeObject {
        return ""
    }

    format := intl.Get("DateTimeFormat")

    if format.Type() != js.TypeFunction {
        return ""
    }

    return format.New().Call("resolvedOptions").Get("locale").String()
}
