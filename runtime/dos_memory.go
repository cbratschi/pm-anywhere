package pm

// maxGuestBlocks and the heap limits cap guest allocations independent of
// the host. No allocation receives execute permission from a DOS flag.
const (
    maxGuestBlocks     = 1024            // Bound the process-local allocation and page tables.
    heapBytes          = 48 << 20        // Private allocation arena in guest bytes.
    maxAllocationBytes = 32 << 20        // One allocation must leave room for PM buffers.
    heapPermissions    = dataPermissions // Unicorn read and write.
    allocationFlags    = 0x1f            // Access, guard and commit bits of DosAllocMem.
    objGettable        = 0x100           // OBJ_GETTABLE
    objGiveable        = 0x200           // OBJ_GIVEABLE
)
