//go:build amd64 || arm64

package pm

import (
    "unsafe"

    "golang.org/x/sys/windows"
)

// hostMemoryBytes reads Windows MEMORYSTATUSEX. All fields after the two
// DWORDs are DWORDLONG byte counts. Ignore changing host load statistics.
func hostMemoryBytes() uint64 {
    const failed = 0 // GlobalMemoryStatusEx returns FALSE on failure.

    var status struct {
        length, load                   uint32
        physical, available            uint64
        pageFile, freePageFile         uint64
        virtual, freeVirtual, extended uint64
    }

    status.length = uint32(unsafe.Sizeof(status))
    query := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
    ok, _, _ := query.Call(uintptr(unsafe.Pointer(&status)))

    if ok == failed {
        return unknownHostRAM
    }

    return status.physical
}
