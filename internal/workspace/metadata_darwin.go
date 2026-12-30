//go:build darwin && cgo

package workspace

/*
#include <sys/acl.h>
*/
import "C"

import (
    "fmt"
    "strings"
    "syscall"
    "unsafe"
)

// checkHostAccess refuses ACLs and special BSD flags. Ordinary mode bits
// cannot represent these restrictions on a newly created inode.
func checkHostAccess(fd int, stat *syscall.Stat_t) error {
    if stat.Flags != 0 {
        return fmt.Errorf("cannot preserve BSD file flags")
    }

    acl, err := C.acl_get_fd_np(C.int(fd), C.ACL_TYPE_EXTENDED)

    if acl == nil {
        if err == syscall.ENOENT {
            return nil
        }

        return fmt.Errorf("cannot verify macOS access controls: %v", err)
    }

    C.acl_free(unsafe.Pointer(acl))

    return fmt.Errorf("cannot preserve extended macOS access controls")
}

// copyableAttribute excludes filesystem-managed storage and signature data.
func copyableAttribute(name string) bool {
    if strings.HasPrefix(name, "com.apple.cs.") {
        return false
    }

    switch name {
        case "com.apple.decmpfs", "com.apple.rootless", "com.apple.system.Security":
            return false

        default:
            return true
    }
}
