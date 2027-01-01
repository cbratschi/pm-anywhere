//go:build amd64 || arm64

package pm

import "golang.org/x/sys/unix"

// hostMemoryBytes reads installed RAM in bytes. A failed query selects
// the portable resource model.
func hostMemoryBytes() uint64 {
    memory, err := unix.SysctlUint64("hw.memsize")

    if err != nil {
        return unknownHostRAM
    }

    return memory
}
