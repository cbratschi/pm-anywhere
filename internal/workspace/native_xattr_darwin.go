//go:build darwin && cgo

package workspace

/*
#include <sys/types.h>
#include <sys/xattr.h>
#include <errno.h>
#include <stdlib.h>
*/
import "C"

import (
    "fmt"
    "os"
    "syscall"
    "unsafe"
)

// nativeStatusAttribute owns one private binary OS/2 metadata record on
// each saved C file. Other application and Finder attributes are untouched.
const nativeStatusAttribute = "com.pm-anywhere.os2-status"

// readOS2Status reads the exact packed guest record from a confined file
// descriptor. Missing or unsupported xattrs use the profile manifest.
func readOS2Status(file *os.File) ([]byte, error) {
    const maxStatusBytes = 1 << 20 // Bound malformed native metadata before allocation.

    name := C.CString(nativeStatusAttribute)

    defer C.free(unsafe.Pointer(name))

    size, err := C.fgetxattr(C.int(file.Fd()), name, nil, 0, 0, 0)

    if size < 0 {
        if err == syscall.ENOATTR || err == syscall.ENOTSUP {
            return nil, nil
        }

        return nil, err
    }

    if size == 0 || size > maxStatusBytes {
        return nil, fmt.Errorf("invalid saved OS/2 xattr size")
    }

    raw := make([]byte, int(size))
    got, err := C.fgetxattr(C.int(file.Fd()), name, unsafe.Pointer(&raw[0]), C.size_t(len(raw)), 0, 0)

    if got != size {
        return nil, fmt.Errorf("OS/2 xattr changed while reading: %v", err)
    }

    return raw, nil
}

// writeOS2Status attaches exactly the current guest metadata to a native
// file. Unsupported filesystems retain the same bytes in the manifest.
func writeOS2Status(file *os.File, raw []byte) error {
    if len(raw) == 0 {
        return nil
    }

    name := C.CString(nativeStatusAttribute)

    defer C.free(unsafe.Pointer(name))

    result, err := C.fsetxattr(C.int(file.Fd()), name, unsafe.Pointer(&raw[0]), C.size_t(len(raw)), 0, 0)

    if result != 0 && err != syscall.ENOTSUP {
        return err
    }

    return nil
}
