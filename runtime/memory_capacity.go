package pm

// OS/2 reserves the low 512 MiB for compatibility with 16:16 tiles.
// Warp's VIRTUALADDRESSLIMIT is in MiB. OBJ_ANY gives a flat 32-bit
// caller access to the additional address space up to 3 GiB.
const (
    bytesPerMiB         = 1 << 20
    tileAddressLimit    = 512 * bytesPerMiB
    warpAddressLimit    = 3072 * bytesPerMiB
    systemResidentBytes = 16 * bytesPerMiB // RAM charged to the virtual system outside the DOS heap.
    unknownHostRAM      = 0                // No physical memory measurement is available.
    referenceRAM        = 64 * bytesPerMiB // Portable guest when physical RAM is unavailable.
    diveGuardBytes      = 4 * bytesPerMiB  // Keep DOS heap accesses away from the video aperture.
    diveApertureBytes   = 12 * bytesPerMiB // Gap reserved for the DIVE screen before worker slots.
)

// physicalMemory is the usable guest RAM, limited by the host and by the
// maximum linear address space that this OS/2 target can represent.
var physicalMemory = usableRAM(hostMemoryBytes())

// usableRAM rounds a host byte count down to a guest page. Some hosts
// provide no physical memory query, including a browser sandbox.
func usableRAM(host uint64) int {
    if host == unknownHostRAM {
        return referenceRAM
    }

    return int(min(host, virtualAddressLimit)) & -page
}

// addressLimit returns the exclusive end of this process's flat OS/2
// address space. An installed system may choose a lower boot limit.
func (m *Machine) addressLimit() int {
    if boot := m.process.boot; boot != nil && boot.addressLimit != 0 {
        return boot.addressLimit
    }

    return virtualAddressLimit
}

// committedHeap counts only backed pages. Internal buffers have no
// explicit page record and are always committed.
func (m *Machine) committedHeap() int {
    total := 0

    for base, size := range m.alloc {
        total += m.allocationPages(base).committedBytes(size)
    }

    return total
}

// freeRAM is the resident amount available for new guest pages. An
// uncommitted reservation consumes address space but no physical pages.
func (m *Machine) freeRAM() int {
    return max(0, physicalMemory - systemResidentBytes - m.committedHeap())
}

// mayCommit checks backing storage separately from the virtual address
// ranges. The browser keeps its existing bounded virtual paging allowance.
func (m *Machine) mayCommit(size int) bool {
    return !nativeHeap || size <= m.freeRAM()
}
