package pm

import "strings"

// somRuntime owns a single guest's SOM names, class objects and method tables.
// Guest-visible values are 32-bit addresses, never Go pointers.
type somRuntime struct {
    next, end int // Unused bytes of the current guest metadata allocation.

    persistent  int            // Nesting depth of static identifier registration.
    names       map[string]int // Case-insensitive name to canonical SOM key.
    strings     map[int]int    // Key to the first spelling in guest memory.
    handles     map[int]bool   // Owned somIdFromString cells, distinct from static IDs.
    unused      []int          // Released cells available for the next caller.
    hooks       map[string]int // Writable cells for replaceable system callbacks.
    initializer int            // Conventional SOMInitModule export name.

    classes somClasses
}

// somState creates the process-local name tables on first use.
func (m *Machine) somState() *somRuntime {
    if m.services.som == nil {
        m.services.som = &somRuntime{
            names:   make(map[string]int),
            strings: make(map[int]int),
            handles: make(map[int]bool),
            hooks:   make(map[string]int),
        }
    }

    return m.services.som
}

// somStorage allocates aligned, zero-filled metadata for the lifetime of
// the process. Small records share pages instead of costing a DOS allocation
// per method or identifier. Guest heap capacity bounds the entire pool.
func (m *Machine) somStorage(size int) int {
    const alignment = dwordBytes // SOM ID cells and method tokens are flat pointers.

    check(size > 0 && size <= maxAllocationBytes, "invalid SOM allocation size %d", size)

    state := m.somState()
    size = (size + alignment - 1) & -alignment

    if size > state.end - state.next {
        capacity := max(tileBytes, size)
        address := m.mapPages(capacity, false)

        check(address != nullPointer, "insufficient guest memory for SOM metadata")

        state.next = address
        state.end = address + capacity
    }

    address := state.next
    state.next += size

    return address
}

// somString stores a NUL-terminated copy of a guest byte string.
func (m *Machine) somString(data []byte) int {
    const terminator = 1 // The allocated trailing byte is already zero.

    address := m.somStorage(len(data) + terminator)

    m.write(address, data)

    return address
}

// somIntern registers a string and returns its canonical record and whether
// the spelling was new. Persistent strings remain owned by the guest module.
// The IBM ABI distinguishes a record from an unregistered string by its
// leading NUL, followed by the aligned pointer to the original spelling.
func (m *Machine) somIntern(address int) (int, bool) {
    const (
        namePointer = dwordBytes
        recordBytes = 3 * dwordBytes // Marker, ASCIIZ pointer and reserved word.
    )

    if address == nullPointer {
        return nullPointer, false
    }

    state := m.somState()

    if _, registered := state.strings[address]; registered {
        return address, false
    }

    data := m.stringBytes(address, maxGuestText)

    if len(data) == 0 || len(data) == maxGuestText {
        return nullPointer, false
    }

    key := strings.ToUpper(decode(data))

    if known := state.names[key]; known != nullPointer {
        return known, false
    }

    if state.persistent == 0 {
        address = m.somString(data)
    }

    record := m.somStorage(recordBytes)
    state.names[key] = record
    state.strings[record] = address

    m.words(record + namePointer, address)

    return record, true
}

// somNormalize accepts either a static char ** or an already canonical
// somId. IBM's single-inheritance bindings reuse the original cell.
func (m *Machine) somNormalize(id int) (int, bool) {
    if !m.guestBuffer(id, dwordBytes, readAccess) {
        return nullPointer, false
    }

    value := m.word(id)
    key, fresh := m.somIntern(value)

    if key != nullPointer && value != key && m.guestBuffer(id, dwordBytes, writeAccess) {
        m.words(id, key)
    }

    return key, fresh
}

// somBeginPersistentIds allows static module strings to be retained in place.
func (m *Machine) somBeginPersistentIds(_ params) int {
    m.somState().persistent++

    return rcOK
}

// somEndPersistentIds restores copying for subsequently registered IDs.
func (m *Machine) somEndPersistentIds(_ params) int {
    state := m.somState()

    if state.persistent > 0 {
        state.persistent--
    }

    return rcOK
}

// somIdFromString returns an independently releasable cell for a shared name.
func (m *Machine) somIdFromString(p params) int {
    key, _ := m.somIntern(p[0])

    if key == nullPointer {
        return nullPointer
    }

    state := m.somState()

    var id int

    if last := len(state.unused) - 1; last >= 0 {
        id = state.unused[last]
        state.unused = state.unused[:last]
    } else {
        id = m.somStorage(dwordBytes)
    }

    state.handles[id] = true

    m.words(id, key)

    return id
}

// somCheckId normalizes an identifier and returns its original address.
func (m *Machine) somCheckId(p params) int {
    if key, _ := m.somNormalize(p[0]); key == nullPointer {
        return nullPointer
    }

    return p[0]
}

// somCompareIds compares the canonical keys of two registered names.
func (m *Machine) somCompareIds(p params) int {
    left, _ := m.somNormalize(p[0])
    right, _ := m.somNormalize(p[1])

    if left != nullPointer && left == right {
        return pmTrue
    }

    return pmFalse
}

// somRegisterId returns true only on the first registration of this name.
func (m *Machine) somRegisterId(p params) int {
    if _, fresh := m.somNormalize(p[0]); fresh {
        return pmTrue
    }

    return pmFalse
}

// somStringFromId returns the canonical ASCIIZ spelling of the identifier.
func (m *Machine) somStringFromId(p params) int {
    key, _ := m.somNormalize(p[0])

    return m.somState().strings[key]
}

// somTotalRegIds counts unique strings, not the cells referring to them.
func (m *Machine) somTotalRegIds(_ params) int {
    return len(m.somState().names)
}

// somUniqueKey returns the same process-local record for equivalent IDs.
func (m *Machine) somUniqueKey(p params) int {
    key, _ := m.somNormalize(p[0])

    return key
}
