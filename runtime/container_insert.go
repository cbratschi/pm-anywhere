package pm

import "slices"

// OS/2 PMSTDDLG.H defines six 32-bit fields in RECORDINSERT. The array
// form supplies one guest pointer per record, independent of preccNext.
const (
    recordInsertBytes            = 6 * dwordBytes
    recordOrderAt                = dwordBytes
    recordParentAt               = 2 * dwordBytes
    recordCountAt                = 5 * dwordBytes
    recordLinkAt                 = 4 * dwordBytes // RECORDCORE and MINIRECORDCORE.preccNext.
    pmerrRecordCurrentlyInserted = 0x1f04         // PMERR_RECORD_CURRENTLY_INSERTED
)

// insertContainerRecords accepts a linked list or an array of guest addresses.
// Validate the whole request before publishing the new order to the owner.
// Existing record links belong to the guest and can serve another container.
func (m *Machine) insertContainerRecords(h int, view *containerView, source, request int, array bool) int {
    if source == nullPointer || request == nullPointer || !m.guestBuffer(request, recordInsertBytes, readAccess) {
        return pmFalse
    }

    count := m.word(request + recordCountAt)

    if count < 1 || count > maxContainerItems - len(view.records) ||
        array && !m.guestBuffer(source, count * dwordBytes, readAccess) {
        return pmFalse
    }

    parent := m.word(request + recordParentAt)
    order := m.word(request + recordOrderAt)
    at := len(view.records)

    switch order {
        case cmaFirst:
            at = 0

        case cmaEnd, cmaLast, nullPointer:
            //append to the end of the list

        default:
            index := slices.Index(view.records, order)

            if index < 0 || view.parents[order] != parent {
                return pmFalse
            }

            at = index + 1
    }

    style := m.values[pair{h, qwlStyle}]
    core := recordCoreSize

    if style & ccsMiniRecordCore != 0 {
        core = miniRecordCoreSize
    }

    records := make([]int, count)
    seen := make(map[int]bool, count)
    cursor := source

    for i := range records {
        if array {
            cursor = m.word(source + i * dwordBytes)
        }

        if cursor == nullPointer || !m.guestBuffer(cursor, core, readAccess | writeAccess) {
            return pmFalse
        }

        if style & ccsVerifyPointers != 0 {
            if _, exists := view.parents[cursor]; exists || seen[cursor] {
                return m.pmFailure(pmerrRecordCurrentlyInserted)
            }

            seen[cursor] = true
        }

        records[i] = cursor

        if !array {
            cursor = m.word(cursor + recordLinkAt)
        }
    }

    firstBatch := len(view.records) == 0
    view.records = slices.Insert(view.records, at, records...)

    for _, record := range records {
        view.parents[record] = parent
    }

    m.refreshContainer(view)

    if firstBatch {
        m.initialContainerCursor(h, view)
    }

    return count
}
