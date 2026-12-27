package pm

// tlsBase reserves 32 DWORDs in the mapped process environment area. All
// threads see the same virtual addresses with their own contents.
const tlsBase = gdt + 0x8000

// threadStorage records the lengths of live allocations and a private copy
// of the active slots for each suspended guest thread.
type threadStorage struct {
    lengths [32]int
    saved   map[int][]byte
}

// threadMemory allocates consecutive OS/2 thread-local slots and writes
// their common virtual address to out. It returns an OS/2 status code.
func (m *Machine) threadMemory(count, out int) int {
    slots := &m.storage.lengths

    if count < 1 || count > len(slots) || out == 0 {
        return rcInvalidParameter
    }

    for i := 0; i + count <= len(slots); {
        if slots[i] != 0 {
            i += slots[i]

            continue
        }

        end := i + count

        for i < end && slots[i] == 0 {
            i++
        }

        if i == end {
            slots[i - count] = count

            m.words(out, tlsBase + 4 * (i - count))

            return 0
        }
    }

    return rcNotEnoughMemory
}

// freeThreadMemory rejects interior pointers and releases one allocation.
func (m *Machine) freeThreadMemory(address int) int {
    start := address - tlsBase

    if start < 0 || start >= 128 || start % 4 != 0 || m.storage.lengths[start / 4] == 0 {
        return rcInvalidParameter
    }

    size := 4 * m.storage.lengths[start / 4]
    m.storage.lengths[start / 4] = 0

    m.write(address, make([]byte, size))

    for _, data := range m.storage.saved {
        clear(data[start : start + size])
    }

    return 0
}

// switchStorage swaps the fixed guest TLS range during cooperative thread
// switches, including synchronous messages delivered on the owner's stack.
func (m *Machine) switchStorage(from, to int) {
    if m.storage.saved == nil {
        if m.storage.lengths == [32]int{} {
            return
        }

        m.storage.saved = make(map[int][]byte)
    }

    m.storage.saved[from] = m.read(tlsBase, 128)
    data := m.storage.saved[to]

    if data == nil {
        data = make([]byte, 128)
    }

    m.write(tlsBase, data)
}
