//go:build darwin || linux

package workspace

import (
    "fmt"
    "os"
    "syscall"
)

// hostFileIdentity binds a saved EA to the file's device and inode across
// native Finder/Explorer-style renames on filesystems that expose them.
func hostFileIdentity(_ *os.File, info os.FileInfo) string {
    if stat, ok := info.Sys().(*syscall.Stat_t); ok {
        return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
    }

    return ""
}
