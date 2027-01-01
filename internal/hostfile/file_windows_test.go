//go:build windows && (amd64 || arm64)

package hostfile

import (
    "bytes"
    "testing"
    "unsafe"

    "golang.org/x/sys/windows"
)

// TestReadOnlyView checks the actual Windows protection at both ends after
// Snapshot has closed the original scratch file and file mapping handles.
func TestReadOnlyView(t *testing.T) {
    const size = MemoryBytes + 1 // First byte beyond the in-memory threshold.

    var views Scope

    defer views.Close()

    data, err := views.Snapshot(bytes.NewReader(make([]byte, size)), size)

    if err != nil {
        t.Fatal(err)
    }

    base := uintptr(unsafe.Pointer(unsafe.SliceData(data)))

    for _, offset := range []int{0, len(data) - 1} {
        var info windows.MemoryBasicInformation

        address := uintptr(unsafe.Pointer(&data[offset]))

        if err := windows.VirtualQuery(address, &info, unsafe.Sizeof(info)); err != nil {
            t.Fatal(err)
        }

        if info.AllocationBase != base || info.State != windows.MEM_COMMIT || info.Protect != windows.PAGE_READONLY {
            t.Fatalf("invalid protection at offset %d: %+v", offset, info)
        }
    }
}
