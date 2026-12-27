package pm

import (
    "strconv"
    "strings"
)

// atom retains a case-insensitive system name for this guest process only.
type atom struct {
    id, references int
    spelling       string // Original case used by WinQueryAtomName.
}

// systemAtom handles the shared PM atom table without consulting the host.
func (m *Machine) systemAtom(api string, p params) int {
    const table = 1

    if api == "WinQuerySystemAtomTable" {
        return table
    }

    if p[0] != table {
        return 0
    }

    if api == "WinQueryAtomName" {
        if p[1] == 0 || p[2] == 0 || p[3] == 0 {
            return 0
        }

        if p[1] < 0xc000 {
            return m.putText(p[2], "#" + strconv.Itoa(p[1]), p[3])
        }

        for _, entry := range m.atoms {
            if entry.id == p[1] {
                return m.putText(p[2], entry.spelling, p[3])
            }
        }

        return 0
    }

    if api == "WinDeleteAtom" {
        for key, entry := range m.atoms {
            if entry.id == p[1] {
                entry.references--

                if entry.references == 0 {
                    delete(m.atoms, key)
                } else {
                    m.atoms[key] = entry
                }

                return 0
            }
        }

        return p[1]
    }

    spelling := m.text(p[1])
    name := strings.ToUpper(spelling)

    if strings.HasPrefix(name, "#") {
        id, err := strconv.ParseUint(name[1:], 10, 16)

        if err == nil && id < 0xc000 {
            return int(id)
        }
    }

    if len(name) == 0 || len(name) > 255 {
        return 0
    }

    entry := m.atoms[name]

    if api == "WinFindAtom" {
        return entry.id
    }

    if entry.id == 0 {
        if m.nextAtom >= 0x3fff {
            return 0
        }

        if m.atoms == nil {
            m.atoms = make(map[string]atom)
        }

        entry.id = 0xc000 + m.nextAtom
        entry.spelling = spelling

        m.nextAtom++
    }

    entry.references++

    m.atoms[name] = entry

    return entry.id
}

// systemAtomTable and the atom range describe one private OS/2 table.
// Integer atoms are below the range reserved for case-insensitive text.
const (
    systemAtomTable = 1
    firstStringAtom = 0xc000
    maxStringAtoms  = wordMask - firstStringAtom // Leave the all-ones value unused.
    maxAtomBytes    = 255                        // Atom names fit a single-byte length.
    noAtom          = 0                          // Missing or invalid atom.
)
