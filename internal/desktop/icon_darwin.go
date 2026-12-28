//go:build darwin && cgo

package desktop

/*
#include <stddef.h>
int pmSetDockIcon(const unsigned char *png, size_t length);
*/
import "C"

import (
    "bytes"
    _ "embed"
)

// dockIcon is the PM Anywhere fallback for programs without application art.
//
//go:embed pm-anywhere.png
var dockIcon []byte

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
