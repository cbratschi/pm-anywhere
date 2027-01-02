package main

import (
    "math"
    "os"
    "strconv"
    "strings"
)

// residentBytes converts the resident page count in procfs to bytes. A
// process can exit between the session scan and this read.
func residentBytes(pid int) int64 {
    const (
        resident  = 1  // Second field of Linux /proc/PID/statm, after virtual size.
        decimal   = 10 // Linux reports page counts as decimal ASCII.
        countBits = 64 // The public byte count is signed and independent of host word size.
    )

    data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/statm")

    if err != nil {
        return unavailableMemory
    }

    fields := strings.Fields(string(data))

    if len(fields) <= resident {
        return unavailableMemory
    }

    pages, err := strconv.ParseInt(fields[resident], decimal, countBits)
    pageSize := int64(os.Getpagesize())

    if err != nil || pages <= 0 || pages > math.MaxInt64 / pageSize {
        return unavailableMemory
    }

    return pages * pageSize
}
