//go:build darwin && cgo

package desktop

/*
#include <stddef.h>
int pmSetDockIcon(const unsigned char *png, size_t length);
*/
import "C"

import _ "embed"

// dockIcon is the high-resolution PM Anywhere artwork shared by all sessions.
//
//go:embed pm-anywhere.png
var dockIcon []byte

// installDockIcon assigns the process icon once after Aqua initializes.
// AppKit copies the PNG data before returning to Go.
func installDockIcon() bool {
    if len(dockIcon) == 0 {
        return false
    }

    return C.pmSetDockIcon((*C.uchar)(&dockIcon[0]), C.size_t(len(dockIcon))) != 0
}
