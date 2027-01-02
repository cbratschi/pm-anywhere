package main

import (
    "unsafe"

    "golang.org/x/sys/windows"
)

// processMemoryCounters follows the Windows PROCESS_MEMORY_COUNTERS ABI.
// The SIZE_T fields use the native width of the host process.
type processMemoryCounters struct {
    size, faults                   uint32
    peakWorkingSet, workingSet     uintptr
    peakPagedPool, pagedPool       uintptr
    peakNonPagedPool, nonPagedPool uintptr
    pageFile, peakPageFile         uintptr
}

// getProcessMemoryInfo asks Kernel32 for read-only process statistics.
var getProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// residentBytes reports the current working set. A process that exited or
// cannot be queried supplies no reading.
func residentBytes(pid int) int64 {
    const failed = 0 // Win32 FALSE from K32GetProcessMemoryInfo.

    handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))

    if err != nil {
        return unavailableMemory
    }

    defer windows.CloseHandle(handle)

    var info processMemoryCounters

    info.size = uint32(unsafe.Sizeof(info))
    ok, _, _ := getProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&info)), uintptr(info.size))

    if ok == failed {
        return unavailableMemory
    }

    return int64(info.workingSet)
}
