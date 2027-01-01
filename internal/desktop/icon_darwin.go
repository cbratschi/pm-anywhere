//go:build darwin && cgo

package desktop

/*
#include <stddef.h>
#include <stdlib.h>
void pmSetApplicationName(const char *name);
int pmSetDockIcon(const unsigned char *png, size_t length);
*/
import "C"

import (
    "bytes"
    "strings"
    "unicode"
    "unsafe"
)

// applicationMenuName is the stable host label for the lifetime of this process.
// A document title can contain a file name and can change during an edit.
var applicationMenuName = "PM Anywhere"

// SetApplicationName selects the application menu label on the startup thread.
// Call it before opening a window. Empty or invalid names retain the host label.
func SetApplicationName(name string) {
    name = strings.TrimSpace(name)

    if name != "" && strings.IndexFunc(name, unicode.IsControl) < 0 {
        applicationMenuName = name
    }
}

// prepareApplicationMenu supplies AppKit's name before Tk builds its default
// About, Hide and Quit actions. Changing the Tcl interpreter name is too late.
func prepareApplicationMenu() {
    name := C.CString(applicationMenuName)

    defer C.free(unsafe.Pointer(name))

    C.pmSetApplicationName(name)
}

// activeDockIcon retains the last PNG accepted by AppKit on the Tk thread.
var activeDockIcon []byte

// installDockIcon uses the original application's icon across all its dialogs.
// AppKit copies the PNG data before returning to Go. Rebuilding a menu or
// changing the display scale should leave identical artwork in place.
func installDockIcon(art []byte) bool {
    if len(art) == 0 {
        art = dockIcon
    }

    if len(art) == 0 {
        return false
    }

    if bytes.Equal(activeDockIcon, art) {
        return true
    }

    if C.pmSetDockIcon((*C.uchar)(&art[0]), C.size_t(len(art))) == 0 {
        return false
    }

    activeDockIcon = art

    return true
}
