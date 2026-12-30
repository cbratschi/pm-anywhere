//go:build !windows && !js && (!darwin || !cgo)

package pm

import "os"

// hostLocaleName uses the POSIX precedence for the user's date and time
// locale. Only the resolved format is exposed to the guest.
func hostLocaleName() string {
    for _, key := range []string{"LC_ALL", "LC_TIME", "LANG"} {
        if name := os.Getenv(key); name != "" {
            return name
        }
    }

    return ""
}
