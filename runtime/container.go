package pm

import (
    "image"
    "slices"
)

// containerView owns the guest's WC_CONTAINER field and record chains.
type containerView struct {
    blocks     map[int]*containerBlock // Record or field chains keyed by guest allocation address.
    fields     []int
    headings   []string
    rows       [][]string // Snapshotted guest strings in record order.
    rowRecords []int      // Guest record for each displayed row, omitting blank records.
    rowFlags   []int      // Emphasis snapshot for painting without reading the guest.
    records    []int
    attributes int
    split      int
    parents    map[int]int // Tree parents indexed by guest record address.
    iconSize   pair        // Bitmap or icon dimensions in client pixels.
    treeSize   pair        // Width and height reserved for the expansion marker.
    indent     int         // Horizontal step per level in a tree view.
    spacing    int         // Extra logical pixels between record rows.
    tree       []treeRecord
    dirty      bool        // Rebuild records at a safe PM callback boundary.
    target     *image.RGBA // Clipped destination while WM_DRAWITEM runs.
}

// containerBlock tracks records allocated together. PM permits individual
// records to be freed in a different order from their original linked list.
type containerBlock struct {
    stride    int // Bytes between adjacent elements in guest memory.
    freed     []bool
    remaining int
}

// freeContainerItem releases one element without unmapping its siblings.
// It rejects stale pointers and addresses inside application-defined data.
func (m *Machine) freeContainerItem(c *containerView, address int) bool {
    for base, block := range c.blocks {
        offset := address - base

        if offset < 0 || offset >= block.stride * len(block.freed) || offset % block.stride != 0 {
            continue
        }

        index := offset / block.stride

        if block.freed[index] {
            return false
        }

        if block.remaining == 1 {
            if m.freePages(base) != rcOK {
                return false
            }

            delete(c.blocks, base)
        } else {
            block.freed[index] = true

            block.remaining--
        }

        return true
    }

    return false
}

// removeContainerItems detaches one field or record list. A zero count
// selects all items even when an array address is present. Only CMA_FREE
// transfers ownership of the removed elements back to the control.
func (m *Machine) removeContainerItems(c *containerView, records bool, array, options int) int {
    list := &c.fields

    if records {
        list = &c.records
    }

    count := options & wordMask

    if count > maxContainerItems || count > 0 && array == 0 {
        return -1
    }

    removed := make(map[int]bool, count)

    for i := range count {
        removed[m.word(array + 4 * i)] = true
    }

    kept := (*list)[:0]

    for _, address := range *list {
        if count > 0 && !removed[address] {
            kept = append(kept, address)

            continue
        }

        if records {
            delete(c.parents, address)
        }

        if options & (cmaFree << wordBits) != 0 {
            m.freeContainerItem(c, address)
        }
    }

    *list = kept

    m.refreshContainer(c)

    return len(kept)
}

// containerChain allocates a linked list of FIELDINFO or RECORDCORE structures
// in the guest heap and returns the first address, or zero on failure.
func (m *Machine) containerChain(view *containerView, count, stride, link int) int {
    if count < 1 || count > maxContainerItems ||
        stride < miniRecordCoreSize || stride > maxRecordStride ||
        len(view.blocks) >= maxContainerBlocks || count * stride > maxContainerBytes {
        return 0
    }

    address := m.allocatePMBlock(count * stride)

    if address == 0 {
        return 0
    }

    view.blocks[address] = &containerBlock{
        stride:    stride,
        freed:     make([]bool, count),
        remaining: count,
    }

    for i := 0; i < count; i++ {
        base := address + i * stride

        m.words(base, stride)

        if i + 1 < count {
            m.words(base + link, base + stride)
        }
    }

    return address
}

// containerMessage manages the detail columns and records of a program-built
// PM container. All record data and pointers belong to the guest.
func (m *Machine) containerMessage(hwnd, msg, a, b int) int {
    if m.containers == nil {
        m.containers = make(map[int]*containerView)
    }

    view := m.containers[hwnd]

    if view == nil {
        view = &containerView{
            blocks:  make(map[int]*containerBlock),
            parents: make(map[int]int),
        }
        m.containers[hwnd] = view
    }

    //links and insert parameters use the 32-bit PM container structures
    const (
        recordNext   = 16 // RECORDCORE and MINIRECORDCORE.preccNext.
        fieldNext    = 24 // FIELDINFO.pNextFieldInfo.
        fieldBytes   = 32 // sizeof(FIELDINFO).
        fieldCount   = 12 // FIELDINFOINSERT.cFieldInfoInsert.
        recordParent = 8  // RECORDINSERT.pRecordParent.
        recordCount  = 20 // RECORDINSERT.cRecordsInsert.
    )

    switch msg {
        case cmAllocDetailFieldInfo: // CM_ALLOCDETAILFIELDINFO
            return m.containerChain(view, a & wordMask, fieldBytes, fieldNext)

        case cmAllocRecord: // CM_ALLOCRECORD
            core := recordCoreSize

            if m.values[pair{hwnd, qwlStyle}] & ccsMiniRecordCore != 0 {
                core = miniRecordCoreSize
            }

            return m.containerChain(view, b & wordMask, core + (a & wordMask), recordNext)

        case cmFreeDetailFieldInfo, cmFreeRecord: // CM_FREEDETAILFIELDINFO, CM_FREERECORD
            if a == 0 || b & wordMask > maxContainerItems {
                return 0
            }

            for i := 0; i < b & wordMask; i++ {
                address := m.word(a + i * 4)

                if slices.Contains(view.records, address) || slices.Contains(view.fields, address) ||
                    !m.freeContainerItem(view, address) {
                    return 0
                }
            }

            return 1

        case cmInsertDetailFieldInfo, cmInsertRecord: // CM_INSERTDETAILFIELDINFO, CM_INSERTRECORD
            if a == nullPointer || b == nullPointer {
                return 0
            }

            list := &view.records
            count, link := 0, recordNext

            if msg == cmInsertDetailFieldInfo {
                list = &view.fields
                count, link = m.word(b + fieldCount), fieldNext
            } else {
                count = m.word(b + recordCount)
            }

            if count < 1 || count > maxContainerItems - len(*list) {
                return 0
            }

            firstBatch := msg == cmInsertRecord && len(view.records) == 0
            inserted := 0

            for inserted < count && a != nullPointer {
                if msg == cmInsertRecord {
                    view.parents[a] = m.word(b + recordParent)
                }

                *list = append(*list, a)
                a = m.word(a + link)

                inserted++
            }

            m.refreshContainer(view)

            if firstBatch {
                m.initialContainerCursor(hwnd, view)
            }

            return inserted

        case cmInvalidateDetailFieldInfo, cmInvalidateRecord: // CM_INVALIDATEDETAILFIELDINFO, CM_INVALIDATERECORD
            m.refreshContainer(view)

            return 1

        case cmQueryCnrInfo: // CM_QUERYCNRINFO
            if a == 0 || b < 92 {
                return 0
            }

            m.words(a, 92)
            m.words(a + 20, view.attributes)
            m.words(
                a + 36,
                len(view.records),
                view.iconSize[0],
                view.iconSize[1],
                view.treeSize[0],
                view.treeSize[1],
            )
            m.words(a + 72, view.spacing, view.indent)
            m.words(a + 84, len(view.fields), view.split)

            return 92

        case cmQueryDetailFieldInfo, cmQueryRecord: // CM_QUERYDETAILFIELDINFO, CM_QUERYRECORD
            items := view.records

            if msg == cmQueryDetailFieldInfo {
                items = view.fields
            }

            if msg == cmQueryRecord && view.attributes & cvTree != 0 {
                return view.relatedRecord(a, b & wordMask)
            }

            i := slices.Index(items, a)

            switch b & wordMask {
                case cmaFirst:
                    i = 0

                case cmaLast:
                    i = len(items) - 1

                case cmaPrev:
                    i--

                case cmaNext:
                    i++

                default:
                    return 0
            }

            if i >= 0 && i < len(items) {
                return items[i]
            }

            return 0

        case cmQueryRecordEmphasis: // CM_QUERYRECORDEMPHASIS
            offset := 0

            if a != nullPointer && a != cmaFirst {
                offset = slices.Index(view.records, a) + 1

                if offset == 0 {
                    return nullPointer
                }
            }

            for _, record := range view.records[offset:] {
                if m.word(record + recordFlagsOffset) & b != 0 {
                    return record
                }
            }

            return nullPointer

        case cmQueryRecordFromRect:
            return m.queryRecordFromRect(hwnd, view, a, b)

        case cmQueryRecordRect: // CM_QUERYRECORDRECT
            return m.queryRecordRect(hwnd, view, a, b)

        case cmQueryViewportRect: // CM_QUERYVIEWPORTRECT
            if a == 0 {
                return 0
            }

            bounds := m.sizes[hwnd]

            m.words(a, 0, 0, bounds[0], bounds[1])

            return 1

        case cmRemoveDetailFieldInfo, cmRemoveRecord: // CM_REMOVEDETAILFIELDINFO, CM_REMOVERECORD
            return m.removeContainerItems(view, msg == cmRemoveRecord, a, b)

        case cmSetCnrInfo: // CM_SETCNRINFO
            if a == 0 {
                return 0
            }

            if b & cmaFlWindowAttr != 0 {
                view.attributes = m.word(a + 20)
            }

            if b & cmaLineSpacing != 0 {
                view.spacing = min(m.word(a + 72), maxContainerGap)
            }

            if b & cmaSlBitmapOrIcon != 0 {
                view.iconSize = m.gpiPoint(a + 40)
            }

            if b & cmaCxTreeIndent != 0 {
                view.indent = min(m.word(a + 76), maxContainerGap)
            }

            if b & cmaSlTreeBitmapOrIcon != 0 {
                view.treeSize = m.gpiPoint(a + 48)
            }

            view.dirty = true

            if b & cmaXVertSplitBar != 0 {
                view.split = m.word(a + 88)
            }

            return 1

        case cmSetRecordEmphasis: // CM_SETRECORDEMPHASIS
            return m.setRecordEmphasis(hwnd, view, a, b)

        case cmCollapseTree, cmExpandTree: // CM_COLLAPSETREE, CM_EXPANDTREE
            return m.expandRecord(hwnd, view, a, msg == cmExpandTree)
    }

    return 0
}
