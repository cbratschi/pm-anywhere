package pm

import (
    "strconv"
    "strings"
    "unicode/utf8"
)

// atom stores one live name and its WinAddAtom reference count.
type atom struct {
    spelling   string
    references int
}

// atomTables owns the virtual system table and private HATOMTBL slots.
// Shared by all PM frames in this guest process.
type atomTables struct {
    system  atomTable
    private [maxPrivateAtomTables]*atomTable
}

// atomTable maps exact CP850 names to string atoms in one namespace.
// Integer atoms need no storage. The zero value represents an empty table.
type atomTable struct {
    byName  map[string]int
    byID    map[int]atom
    buckets int // WinCreateAtomTable lookup hint, applied at first insertion.
    next    int // Next candidate offset from firstStringAtom, wrapping at maxStringAtoms.
    used    int // Guest bytes for the strings and their entries, excluding the table header.
}

// systemAtomTable and the atom limits follow the PM4 descriptions of
// string and integer atoms. Storage sizes count guest bytes.
const (
    systemAtomTable   = 1 // Virtual handle returned by WinQuerySystemAtomTable.
    firstStringAtom   = 0xc000
    maxStringAtoms    = wordMask - firstStringAtom + 1
    maxAtomBytes      = 255
    atomTableBytes    = 60 << 10 // 60 KiB including the table header.
    atomTableHeader   = 32
    atomEntryBytes    = 8
    maxAtomDigits     = 5                        // PM permits one to five ASCII digits after '#'.
    integerAtomLength = len("#") + maxAtomDigits // WinQueryAtomLength always reserves all digits.
    integerAtomUsage  = wordMask                 // WinQueryAtomUsage reports 65535 for every integer atom.
    initialAtomUsage  = 1                        // WinAddAtom retains each new string once.
    noAtom            = 0                        // Missing or invalid atom.
)

// firstPrivateAtomTable starts a process-local HATOMTBL range above
// the low-word PM handles and graphics tags 1 through 10. The slot cap
// keeps at most 960 KiB of private guest table data plus the host indexes.
const (
    firstPrivateAtomTable = 11 << wordBits
    maxPrivateAtomTables  = 16
)

// lookup resolves a handle only in the creating process. A free slot or
// a different kind of PM handle cannot address the system table.
func (tables *atomTables) lookup(handle int) *atomTable {
    if handle == systemAtomTable {
        return &tables.system
    }

    slot := handle - firstPrivateAtomTable

    if slot < 0 || slot >= len(tables.private) {
        return nil
    }

    return tables.private[slot]
}

// winCreateAtomTable allocates an empty process-owned table. Warp 3 and
// later ignore cbInitial. The hash hint cannot exceed the number of
// one-character names that fit in the table, regardless of the input ULONG.
func (m *Machine) winCreateAtomTable(p params) int {
    const (
        selectDefault  = 0                                        // Use the default hash size.
        defaultBuckets = 37                                       // PM2 specifies this default when cBuckets is zero.
        smallestEntry  = atomEntryBytes + singleUnit + singleUnit // One character plus NUL.
        maxBuckets     = (atomTableBytes - atomTableHeader) / smallestEntry
    )

    buckets := int(min(uint32(p[1]), maxBuckets))

    if buckets == selectDefault {
        buckets = defaultBuckets
    }

    for slot, table := range m.atoms.private {
        if table == nil {
            m.atoms.private[slot] = &atomTable{buckets: buckets}

            return firstPrivateAtomTable + slot
        }
    }

    return nullHandle
}

// winDestroyAtomTable frees a private table and all its references.
// NULLHANDLE is a successful no-op. Failure returns the original handle.
// PM allows a future creation to reuse the freed slot.
func (m *Machine) winDestroyAtomTable(p params) int {
    handle := p[0]

    if handle == nullHandle {
        return nullHandle
    }

    if handle == systemAtomTable || m.atoms.lookup(handle) == nil {
        m.pmFailure(pmerrInvalidHAtomTbl)

        return handle
    }

    m.atoms.private[handle - firstPrivateAtomTable] = nil

    return nullHandle
}

// winQuerySystemAtomTable returns the system atom table for this virtual process.
func (m *Machine) winQuerySystemAtomTable(_ params) int {
    return systemAtomTable
}

// integerAtomName formats a PM integer atom without leading zeros.
// WinQueryClassName and WinQueryAtomName return the same decimal form.
func integerAtomName(id int) string {
    return "#" + strconv.Itoa(id)
}

// atomStorage counts the table entry and its NUL-terminated name.
// Each decoded CP850 character occupies one guest byte.
func atomStorage(name string) int {
    return atomEntryBytes + utf8.RuneCountInString(name) + singleUnit
}

// retain increments an existing atom or allocates a free string ID.
// A full table still accepts another reference to an existing name.
func (t *atomTable) retain(name string) int {
    if id := t.byName[name]; id != noAtom {
        entry := t.byID[id]

        entry.references++

        t.byID[id] = entry

        return id
    }

    size := atomStorage(name)

    if size > atomTableBytes - atomTableHeader - t.used || len(t.byID) >= maxStringAtoms {
        return noAtom
    }

    if t.byID == nil {
        t.byName = make(map[string]int, t.buckets)
        t.byID = make(map[int]atom)
    }

    for {
        id := firstStringAtom + t.next
        t.next = (t.next + 1) % maxStringAtoms

        if _, inUse := t.byID[id]; !inUse {
            t.byName[name] = id
            t.byID[id] = atom{spelling: name, references: initialAtomUsage}
            t.used += size

            return id
        }
    }
}

// atomArgument decodes a PM name, a decimal integer atom or a tagged
// low word. A tagged string atom must belong to table. A zero-length PSZ
// remains distinct from an unreadable name for WinCreateStdWindow.
// The third result is a PM error code or rcOK.
func (m *Machine) atomArgument(table *atomTable, address int) (string, int, int) {
    const decimal = 10 // Numeric atom names use base ten.

    //the high word of a tagged class or atom is all ones
    if address >= systemClassPrefix {
        id := address & wordMask

        if id == noAtom {
            return "", noAtom, pmerrInvalidIntegerAtom
        }

        if id < firstStringAtom {
            return "", id, rcOK
        }

        name := table.byID[id].spelling

        if name == "" {
            return "", noAtom, pmerrAtomNameNotFound
        }

        return name, noAtom, rcOK
    }

    raw, terminated, ok := m.unicodeUnits(address, maxAtomBytes + singleUnit, singleUnit)

    if !ok || !terminated {
        return "", noAtom, pmerrInvalidAtomName
    }

    name := decode(raw[:len(raw) - singleUnit])

    if !strings.HasPrefix(name, "#") {
        return name, noAtom, rcOK
    }

    number := name[len("#"):]

    if number == "" || len(number) > maxAtomDigits {
        return "", noAtom, pmerrInvalidAtomName
    }

    value, err := strconv.ParseUint(number, decimal, dwordBits)

    if err != nil {
        return "", noAtom, pmerrInvalidAtomName
    }

    if value == noAtom || value >= firstStringAtom {
        return "", noAtom, pmerrInvalidIntegerAtom
    }

    return "", int(value), rcOK
}

// putAtomName writes a single-byte PM name, including its trailing NUL.
// Validate only the bytes that will be written, even at a page boundary.
func (m *Machine) putAtomName(address, capacity int, spelling string) int {
    size := min(capacity, utf8.RuneCountInString(spelling) + singleUnit)

    if !m.guestBuffer(address, size, writeAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    return m.putText(address, spelling, capacity)
}

// queryAtom returns the owning table and a copy of the live entry.
// On error it sets the PM error and returns a nil table and zero entry.
// Integer atoms have fixed usage and canonical decimal spelling.
func (m *Machine) queryAtom(handle, id int) (*atomTable, atom) {
    table := m.atoms.lookup(handle)

    if table == nil {
        m.pmFailure(pmerrInvalidHAtomTbl)

        return nil, atom{}
    }

    if id > noAtom && id < firstStringAtom {
        return table, atom{spelling: integerAtomName(id), references: integerAtomUsage}
    }

    entry, ok := table.byID[id]

    if !ok {
        m.pmFailure(pmerrInvalidAtom)

        return nil, atom{}
    }

    return table, entry
}

// winQueryAtomLength returns the guest byte count without the NUL.
// Integer atoms always report six, even when the name uses fewer digits.
func (m *Machine) winQueryAtomLength(p params) int {
    table, entry := m.queryAtom(p[0], p[1])

    if table == nil {
        return noAtom
    }

    if p[1] < firstStringAtom {
        return integerAtomLength
    }

    return utf8.RuneCountInString(entry.spelling)
}

// winQueryAtomName copies the exact spelling or canonical decimal name
// and returns the number of guest bytes written before the NUL.
func (m *Machine) winQueryAtomName(p params) int {
    table, entry := m.queryAtom(p[0], p[1])

    if table == nil {
        return noAtom
    }

    return m.putAtomName(p[2], p[3], entry.spelling)
}

// winQueryAtomUsage returns the live reference count or zero on error.
func (m *Machine) winQueryAtomUsage(p params) int {
    _, entry := m.queryAtom(p[0], p[1])

    return entry.references
}

// winDeleteAtom releases a string reference and returns the original ID
// on failure. Integer atoms always succeed without changing the table.
func (m *Machine) winDeleteAtom(p params) int {
    id := p[1]
    table, entry := m.queryAtom(p[0], id)

    if table == nil {
        return id
    }

    if id < firstStringAtom {
        return noAtom
    }

    entry.references--

    if entry.references == 0 {
        delete(table.byName, entry.spelling)
        delete(table.byID, id)

        table.used -= atomStorage(entry.spelling)
    } else {
        table.byID[id] = entry
    }

    return noAtom
}

// winFindAtom looks up a numeric or case-sensitive name without retaining it.
func (m *Machine) winFindAtom(p params) int {
    return m.resolveAtom(p[0], p[1], false)
}

// winAddAtom adds or retains an exact name in the selected table.
func (m *Machine) winAddAtom(p params) int {
    return m.resolveAtom(p[0], p[1], true)
}

// resolveAtom returns integer atoms without allocating storage. For
// string atoms only WinAddAtom creates a name or increments its use count.
func (m *Machine) resolveAtom(handle, address int, add bool) int {
    table := m.atoms.lookup(handle)

    if table == nil {
        return m.pmFailure(pmerrInvalidHAtomTbl)
    }

    spelling, id, problem := m.atomArgument(table, address)

    if problem != rcOK {
        return m.pmFailure(problem)
    }

    if id != noAtom {
        return id
    }

    if spelling == "" {
        return m.pmFailure(pmerrInvalidAtomName)
    }

    if add {
        return table.retain(spelling)
    }

    if found := table.byName[spelling]; found != noAtom {
        return found
    }

    return m.pmFailure(pmerrAtomNameNotFound)
}
