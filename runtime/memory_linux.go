//go:build amd64 || arm64

package pm

import (
    "os"
    "strconv"
    "strings"

    "golang.org/x/sys/unix"
)

// hostMemoryBytes reads sysinfo RAM in mem_unit units and respects a
// smaller memory limit exposed at the root of a container's cgroup.
func hostMemoryBytes() uint64 {
    const (
        decimalBase = 10 // Both cgroup versions publish byte limits in decimal.
        limitBits   = 64 // Parse the full unsigned byte count before limiting guest RAM.
    )

    var info unix.Sysinfo_t

    if unix.Sysinfo(&info) != nil {
        return unknownHostRAM
    }

    memory := info.Totalram * uint64(info.Unit)

    for _, file := range []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"} {
        data, err := os.ReadFile(file)

        if err != nil {
            continue
        }

        limit, err := strconv.ParseUint(strings.TrimSpace(string(data)), decimalBase, limitBits)

        if err == nil && limit != 0 {
            memory = min(memory, limit)
        }
    }

    return memory
}
