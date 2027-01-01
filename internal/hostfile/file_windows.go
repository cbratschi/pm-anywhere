//go:build windows && (amd64 || arm64)

package hostfile

import (
    "crypto/rand"
    "math"
    "os"
    "path/filepath"
    "runtime"
    "unsafe"

    "golang.org/x/sys/windows"
)

// Native enables file-backed storage on supported 64-bit hosts.
const Native = true

// Usage reports the calling account's available bytes on the selected volume.
func Usage(directory string) (Space, error) {
    path, err := windows.UTF16PtrFromString(directory)

    if err != nil {
        return Space{}, err
    }

    var available, total uint64

    if err := windows.GetDiskFreeSpaceEx(path, &available, &total, nil); err != nil {
        return Space{}, err
    }

    total = min(total, math.MaxInt)

    return Space{Total: int(total), Free: int(min(available, total))}, nil
}

// temporary creates an exclusive scratch file that also disappears on
// abnormal exit. Sparse allocation is optional on older filesystems.
func temporary() (*os.File, error) {
    name := filepath.Join(os.TempDir(), "pm-drive-" + rand.Text())
    path, err := windows.UTF16PtrFromString(name)

    if err != nil {
        return nil, err
    }

    const (
        access                    = windows.GENERIC_READ | windows.GENERIC_WRITE | windows.DELETE
        flags                     = windows.FILE_ATTRIBUTE_TEMPORARY | windows.FILE_FLAG_DELETE_ON_CLOSE
        exclusive                 = 0 // No sharing with other processes.
        noTemplate windows.Handle = 0 // Attributes come from flags, never an existing file.
    )

    handle, err := windows.CreateFile(path, access, exclusive, nil, windows.CREATE_NEW, flags, noTemplate)

    if err != nil {
        return nil, err
    }

    var returned uint32

    windows.DeviceIoControl(handle, windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil)

    return os.NewFile(uintptr(handle), name), nil
}

// copySparse requests the portable streaming path when extents are unavailable.
func copySparse(dst *os.File, offset int, src *os.File, size int) (bool, error) {
    return false, nil
}

// mapReadOnly makes a non-executable view of the complete private file.
// Windows retains the mapping while the view is live.
func mapReadOnly(file *os.File, size int) ([]byte, error) {
    mapping, err := windows.CreateFileMapping(windows.Handle(file.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)

    runtime.KeepAlive(file)

    if err != nil {
        return nil, err
    }

    defer windows.CloseHandle(mapping)

    address, err := windows.MapViewOfFile(mapping, windows.FILE_MAP_READ, 0, 0, uintptr(size))

    if err != nil {
        return nil, err
    }

    //x/sys returns the native LPVOID in a pointer-sized integer slot
    //read that slot as a byte pointer while Windows owns the entire view
    base := *(**byte)(unsafe.Pointer(&address))

    return unsafe.Slice(base, size), nil
}

// unmap releases one complete mapped range.
func unmap(data []byte) error {
    return windows.UnmapViewOfFile(uintptr(unsafe.Pointer(unsafe.SliceData(data))))
}
