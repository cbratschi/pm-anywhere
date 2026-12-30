//go:build darwin && cgo

package pm

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>

// Read the user's region even when a GUI process inherits a POSIX shell locale.
static void pmLocaleIdentifier(char *output, CFIndex capacity) {
    CFLocaleRef locale = CFLocaleCopyCurrent();

    if (locale != NULL) {
        if (!CFStringGetCString(CFLocaleGetIdentifier(locale), output, capacity, kCFStringEncodingUTF8)) {
            output[0] = '\0';
        }

        CFRelease(locale);
    }
}
*/
import "C"

// hostLocaleName returns the current macOS regional identifier or an empty
// string if Core Foundation cannot provide it.
func hostLocaleName() string {
    const identifierBytes = 256 // Space for the locale, optional keywords and a terminating NUL.

    var name [identifierBytes]C.char

    C.pmLocaleIdentifier(&name[0], C.CFIndex(len(name)))

    return C.GoString(&name[0])
}
