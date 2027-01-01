//go:build (!linux && !windows && !darwin) || (!amd64 && !arm64)

package pm

// The browser holds the CPU and guest in bounded linear memories. Preserve
// the original per-request and total mapping budgets on portable targets.
const (
    nativeHeap          = false
    maxLXPages          = 8192 // Retain the portable LX page-table budget.
    virtualAddressLimit = tileAddressLimit
    maxAllocationBytes  = 32 * bytesPerMiB
    heapBytes           = referenceRAM - systemResidentBytes + maxAllocationBytes
)

// hostMemoryBytes leaves the browser host's physical RAM private.
func hostMemoryBytes() uint64 {
    return referenceRAM
}
