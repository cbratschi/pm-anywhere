package pm

// HELPTABLE is packed on a word boundary in PMHELP.H. The second field is
// either a guest pointer or a resource ID with the high word set to 0xffff.
const (
    helpResourceTag = 0xffff
    helpSubOffset   = wordBytes
    helpPanelOffset = helpSubOffset + dwordBytes
    helpItemBytes   = helpPanelOffset + wordBytes
    helpPairBytes   = 2 * wordBytes // Field ID and panel ID, before optional data.
    helpTableLimit  = 64 << 10      // IBM IPF reference, Setting Up the IPF Help Tables.
)

// helpTable keeps guest-owned memory live or pins the original LX resource
// and its module. All subtables in a resource table belong to the same image.
type helpTable struct {
    address int
    module  *Image
    records []byte
}

// resourceHelpTable resolves an RT_HELPTABLE from the indicated HMODULE.
// NULLHANDLE selects the executable. A missing DLL cannot use the EXE's IDs.
func (m *Machine) resourceHelpTable(handle, id int) (helpTable, bool) {
    source := m.dialogModule(handle)

    if source == nil || id < 0 || id > wordMask {
        return helpTable{}, false
    }

    data := source.Resource(rtHelpTable, id)

    if len(data) < wordBytes || len(data) > helpTableLimit ||
        le.Uint16(data) != 0 && len(data) < helpItemBytes {
        return helpTable{}, false
    }

    return helpTable{module: source, records: data}, true
}

// memoryHelpTable validates the supplied address before replacing the
// current table. Applications can later edit individual records in place.
func (m *Machine) memoryHelpTable(at int) (helpTable, bool) {
    return helpTable{address: at}, m.helpRows(at, false) != nil
}

// helpRows copies a terminated array from guest memory. The first USHORT
// of a subtable gives its record width in words. Both arrays end at an ID
// of zero. Stop on that word even if it ends exactly at a page boundary.
func (m *Machine) helpRows(at int, subtable bool) []byte {
    offset, stride := 0, helpItemBytes

    if subtable {
        if !m.guestBuffer(at, wordBytes, readAccess) {
            return nil
        }

        offset = wordBytes
        stride = int(le.Uint16(m.read(at, wordBytes))) * wordBytes

        if stride < helpPairBytes || stride > helpTableLimit - offset {
            return nil
        }
    }

    var rows []byte

    for len(rows) < helpTableLimit {
        address := at + len(rows)
        count := min(page - address % page, helpTableLimit - len(rows))

        if !m.guestBuffer(address, count, readAccess) {
            return nil
        }

        rows = append(rows, m.read(address, count)...)

        for offset + wordBytes <= len(rows) {
            if le.Uint16(rows[offset:]) == 0 {
                return rows[:offset + wordBytes]
            }

            offset += stride
        }
    }

    return nil
}

// replaceTable changes one help instance only after a successful lookup.
// HM messages return an error code. The two exported APIs return BOOL.
func (h *helpInstance) replaceTable(table helpTable, ok bool) int {
    if !ok {
        return helpMissingTable
    }

    h.table = table

    return rcOK
}

// winLoadHelpTable implements HELPMGR.55 for an EXE or guest DLL resource.
func (m *Machine) winLoadHelpTable(p params) int {
    h := m.services.help[p[0]]

    if h == nil {
        return pmFalse
    }

    return guestBool(h.replaceTable(m.resourceHelpTable(p[2], p[1])) == rcOK)
}

// winCreateHelpTable implements HELPMGR.56 for an application-owned table.
func (m *Machine) winCreateHelpTable(p params) int {
    h := m.services.help[p[0]]

    if h == nil {
        return pmFalse
    }

    return guestBool(h.replaceTable(m.memoryHelpTable(p[1])) == rcOK)
}

// tablePanel finds the requested window's control-specific help panel,
// falling back to its extended help panel if no subitem matched.
func (m *Machine) tablePanel(table helpTable, window, item int) uint16 {
    if window == nullHandle {
        return 0
    }

    records := table.records

    if table.address != nullPointer {
        records = m.helpRows(table.address, false)
    }

    for len(records) >= helpItemBytes {
        record := records[:helpItemBytes]
        records = records[helpItemBytes:]
        id := int(le.Uint16(record))

        if id == 0 {
            break
        }

        if id != window {
            continue
        }

        if item > 0 {
            sub := int(le.Uint32(record[helpSubOffset:]))

            var entries []byte

            if table.module != nil && sub >> wordBits == helpResourceTag {
                entries = table.module.Resource(rtHelpSubTable, sub & wordMask)
            } else if table.address != nullPointer && sub != nullPointer {
                entries = m.helpRows(sub, true)
            }

            if panel := subtablePanel(entries, item); panel != 0 {
                return panel
            }
        }

        return le.Uint16(record[helpPanelOffset:])
    }

    return 0
}

// subtablePanel reads a HELPSUBTABLE with a record width in words.
// Extra words in each entry are application-defined and do not name topics.
func subtablePanel(entries []byte, item int) uint16 {
    if len(entries) < wordBytes {
        return 0
    }

    step := int(le.Uint16(entries)) * wordBytes

    if step < helpPairBytes {
        return 0
    }

    for pos := wordBytes; pos + step <= len(entries); pos += step {
        id := le.Uint16(entries[pos:])

        if id == 0 {
            break
        }

        if int(id) == item {
            return le.Uint16(entries[pos + wordBytes:])
        }
    }

    return 0
}
