package pm

import (
    "unsafe"

    "golang.org/x/sys/windows"
)

// hostLocaleName reads the Windows user format locale independently of the
// display language. The length returned by the system includes the NUL.
func hostLocaleName() string {
    const (
        maxName = 85 // LOCALE_NAME_MAX_LENGTH in winnls.h, in UTF-16 code units.
        failed  = 0  // GetUserDefaultLocaleName did not return a name.
    )

    var name [maxName]uint16

    getName := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
    length, _, _ := getName.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))

    if length == failed {
        return ""
    }

    return windows.UTF16ToString(name[:length])
}
