//go:build (linux || windows || darwin) && (amd64 || arm64)

package pm

// Native 64-bit hosts use all the low space before the video and thread
// slots. A single allocation can occupy an entire contiguous arena.
const (
    nativeHeap          = true
    maxLXPages          = imageLimit / page // Accommodate the complete loadable low image region.
    virtualAddressLimit = warpAddressLimit
    heapBytes           = tileAddressLimit - heap - diveGuardBytes - diveApertureBytes - maxWorkerThreads * workerSlotBytes
    maxAllocationBytes  = virtualAddressLimit - tileAddressLimit
)
