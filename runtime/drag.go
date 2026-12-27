package pm

import "strings"

// Sizes of the OS/2 32-bit DRAGINFO header, DRAGITEM and DRAGTRANSFER.
const (
    dragHeaderSize   = 20
    dragItemSize     = 36
    dragTransferSize = 28
)

// dragBlock records the allocation's capacity separately from writable
// guest fields. Only the original base can release an entire array.
type dragBlock struct {
    count    int
    transfer bool
}

// dragState keeps string handles and control blocks private to one program.
type dragState struct {
    strings map[int]string
    blocks  map[int]dragBlock
}

// allocateDrag creates a bounded array of transfer descriptors or a
// DRAGINFO followed by its inline item array. A zero result means failure.
func (m *Machine) allocateDrag(count int, transfer bool) int {
    if count < 1 || count > 4096 || len(m.drag.blocks) >= 128 {
        return 0
    }

    size := dragHeaderSize + count * dragItemSize

    if transfer {
        size = count * dragTransferSize
    }

    address := m.allocatePMBlock(size)

    if address == 0 {
        return 0
    }

    if m.drag.blocks == nil {
        m.drag.blocks = make(map[int]dragBlock)
    }

    m.drag.blocks[address] = dragBlock{count: count, transfer: transfer}

    if transfer {
        data := make([]byte, size)

        for i := range count {
            le.PutUint32(data[i * dragTransferSize:], dragTransferSize)
        }

        m.write(address, data)
    } else {
        m.words(address, size, dragItemSize, 0, 0, count)
    }

    return address
}

// dragCount validates the guest's item count and stride before indexing.
func (m *Machine) dragCount(address int) int {
    block, ok := m.drag.blocks[address]

    if !ok || block.transfer {
        return 0
    }

    count := m.word(address + 16) & 65535

    if count > block.count || m.word(address + 4) & 65535 != dragItemSize ||
        m.word(address) < dragHeaderSize + count * dragItemSize {
        return 0
    }

    return count
}

// dragTransfer checks a pointer to any individual element of a transfer
// array. The receiver gets the identical guest address in its message.
func (m *Machine) dragTransfer(address int) bool {
    for start, block := range m.drag.blocks {
        offset := address - start

        if block.transfer && offset >= 0 && offset < block.count * dragTransferSize &&
            offset % dragTransferSize == 0 {
            return m.word(address) == dragTransferSize
        }
    }

    return false
}

// dragItem copies a DRAGITEM or returns a pointer to it in the guest block.
// Query and set have different buffer and size argument positions.
func (m *Machine) dragItem(api string, p params) int {
    index := p[3]

    if api == "DrgQueryDragitemPtr" {
        index = p[1]
    }

    if index < 0 || index >= m.dragCount(p[0]) {
        return 0
    }

    address := p[0] + dragHeaderSize + index * dragItemSize

    if api == "DrgQueryDragitemPtr" {
        return address
    }

    if api == "DrgSetDragitem" {
        if p[2] < dragItemSize || p[1] == 0 {
            return 0
        }

        m.write(address, m.read(p[1], dragItemSize))
    } else {
        if p[1] < dragItemSize || p[2] == 0 {
            return 0
        }

        m.write(p[2], m.read(address, dragItemSize))
    }

    return 1
}

// dragItemAddress checks an item index against the allocation rather
// than trusting a count written by guest code. It returns a guest pointer.
func (m *Machine) dragItemAddress(base, index int) int {
    if index < 0 || index >= m.dragCount(base) {
        return nullPointer
    }

    return base + dragHeaderSize + index * dragItemSize
}

// drgQueryDragitemPtr returns the guest address of the indexed DRAGITEM.
func (m *Machine) drgQueryDragitemPtr(p params) int {
    return m.dragItemAddress(p[0], p[1])
}

// drgSetDragitem copies a complete DRAGITEM into a checked guest slot.
func (m *Machine) drgSetDragitem(p params) int {
    address := m.dragItemAddress(p[0], p[3])

    if address == nullPointer || p[2] < dragItemSize || p[1] == nullPointer {
        return pmFalse
    }

    m.write(address, m.read(p[1], dragItemSize))

    return pmTrue
}

// drgQueryDragitem copies a DRAGITEM into a guest buffer with sufficient space.
func (m *Machine) drgQueryDragitem(p params) int {
    address := m.dragItemAddress(p[0], p[3])

    if address == nullPointer || p[1] < dragItemSize || p[2] == nullPointer {
        return pmFalse
    }

    m.write(p[2], m.read(address, dragItemSize))

    return pmTrue
}

// dragMatches compares one string with a comma-separated OS/2 type list.
// A null argument in DrgVerifyRMF accepts any format or mechanism.
func dragMatches(list, wanted string) bool {
    for item := range strings.SplitSeq(list, ",") {
        if wanted == "" || strings.EqualFold(strings.TrimSpace(item), wanted) {
            return true
        }
    }

    return false
}

// dragFormat accepts explicit <mechanism,format> pairs and the abbreviated
// (mechanisms)x(formats) representation used by PM drag sources.
func dragFormat(list, mechanism, format string) bool {
    for entry := range strings.SplitSeq(list, ">") {
        _, pair, found := strings.Cut(entry, "<")

        if found {
            left, right, ok := strings.Cut(pair, ",")

            if ok && dragMatches(left, mechanism) && dragMatches(right, format) {
                return true
            }
        }
    }

    groups := strings.Split(list, ")")

    if len(groups) >= 3 {
        left := strings.TrimPrefix(strings.TrimSpace(groups[0]), "(")
        _, right, ok := strings.Cut(groups[1], "(")

        return ok && dragMatches(left, mechanism) && dragMatches(right, format)
    }

    return false
}

// dragAPI routes dynamic data exchange only to windows in this guest.
// Asynchronous posts are queued, synchronous sends retain the receiver's result.
func (m *Machine) dragAPI(api string, p params) int {
    switch api {
        case "DrgAllocDraginfo", "DrgAllocDragtransfer":
            return m.allocateDrag(p[0], api == "DrgAllocDragtransfer")

        case "DrgFreeDraginfo", "DrgFreeDragtransfer":
            block, present := m.drag.blocks[p[0]]

            if !present || block.transfer != (api == "DrgFreeDragtransfer") ||
                m.memoryAPI("DosFreeMem", p[0], 0, 0) != 0 {
                return 0
            }

        case "DrgAccessDraginfo":
            if m.dragCount(p[0]) == 0 {
                return 0
            }

        case "DrgQueryDragitemCount":
            return m.dragCount(p[0])

        case "DrgSetDragitem", "DrgQueryDragitem", "DrgQueryDragitemPtr":
            return m.dragItem(api, p)

        case "DrgAddStrHandle":
            if p[0] == 0 || len(m.drag.strings) >= 4096 {
                return 0
            }

            if m.drag.strings == nil {
                m.drag.strings = make(map[int]string)
            }

            handle := m.next()
            m.drag.strings[handle] = m.text(p[0])

            return handle

        case "DrgDeleteStrHandle":
            if _, ok := m.drag.strings[p[0]]; !ok {
                return 0
            }

            delete(m.drag.strings, p[0])

        case "DrgDeleteDraginfoStrHandles":
            count := m.dragCount(p[0])

            if count == 0 {
                return 0
            }

            for i := range count {
                item := p[0] + dragHeaderSize + i * dragItemSize

                for offset := 8; offset <= 24; offset += 4 {
                    delete(m.drag.strings, m.word(item + offset))
                }
            }

        case "DrgQueryStrName":
            return m.putText(p[2], m.drag.strings[p[0]], p[1])

        case "DrgQueryStrNameLen":
            return len([]rune(m.drag.strings[p[0]]))

        case "DrgVerifyRMF":
            if p[0] == 0 ||
                !dragFormat(m.drag.strings[m.word(p[0] + 12)], m.text(p[1]), m.text(p[2])) {
                return 0
            }

        case "DrgVerifyType":
            if p[0] == 0 || p[1] == 0 ||
                !dragMatches(m.drag.strings[m.word(p[0] + 8)], m.text(p[1])) {
                return 0
            }

        case "DrgPostTransferMsg", "DrgSendTransferMsg":
            if m.pmAPI("WinIsWindow", params{0, p[0]}) == 0 {
                return 0
            }

            if api == "DrgSendTransferMsg" {
                return m.sendToOwner(p)
            }

            if p[4] != 0 || !m.dragTransfer(p[2]) || len(m.queue) >= 256 {
                return 0
            }

            m.post(event{p[0], p[1], p[2], p[3]})
    }

    return 1
}

// dragTypeOffset through dragTargetOffset delimit the five DRAGITEM
// string handles. Each field occupies a four-byte guest HSTR.
const (
    dragTypeOffset   = 8  // hstrType
    dragRMFOffset    = 12 // hstrRMF
    dragTargetOffset = 24 // hstrTargetName
)

// drgAllocDraginfo allocates a DRAGINFO header and bounded item array.
func (m *Machine) drgAllocDraginfo(p params) int {
    return m.allocateDrag(p[0], false)
}

// drgAllocDragtransfer allocates a bounded array of transfer records.
func (m *Machine) drgAllocDragtransfer(p params) int {
    return m.allocateDrag(p[0], true)
}

// drgFreeDraginfo releases only a complete DRAGINFO allocation.
func (m *Machine) drgFreeDraginfo(p params) int {
    return m.freeDrag(p[0], false)
}

// drgFreeDragtransfer releases only a complete DRAGTRANSFER allocation.
func (m *Machine) drgFreeDragtransfer(p params) int {
    return m.freeDrag(p[0], true)
}

// freeDrag validates the allocation base and record kind before returning pages to
// the guest heap.
func (m *Machine) freeDrag(addr int, transfer bool) int {
    block, present := m.drag.blocks[addr]

    if !present || block.transfer != transfer {
        return pmFalse
    }

    return guestBool(m.freePages(addr) == rcOK)
}

// drgAccessDraginfo checks whether a valid array has accessible items.
func (m *Machine) drgAccessDraginfo(p params) int {
    if m.dragCount(p[0]) == 0 {
        return pmFalse
    }

    return pmTrue
}

// drgQueryDragitemCount returns the number of accessible items.
func (m *Machine) drgQueryDragitemCount(p params) int {
    return m.dragCount(p[0])
}

// drgAddStrHandle retains a guest drag string and returns an opaque handle.
func (m *Machine) drgAddStrHandle(p params) int {
    const maxDragStrings = 4096 // Bound live HSTR values in this guest.

    if p[0] == nullPointer || len(m.drag.strings) >= maxDragStrings {
        return nullHandle
    }

    if m.drag.strings == nil {
        m.drag.strings = make(map[int]string)
    }

    handle := m.next()
    m.drag.strings[handle] = m.text(p[0])

    return handle
}

// drgDeleteStrHandle releases a valid drag string.
func (m *Machine) drgDeleteStrHandle(p params) int {
    if _, ok := m.drag.strings[p[0]]; !ok {
        return pmFalse
    }

    delete(m.drag.strings, p[0])

    return pmTrue
}

// drgDeleteDraginfoStrHandles releases all string handles associated with the
// supplied items.
func (m *Machine) drgDeleteDraginfoStrHandles(p params) int {
    count := m.dragCount(p[0])

    if count == 0 {
        return pmFalse
    }

    for i := range count {
        item := p[0] + dragHeaderSize + i * dragItemSize

        for offset := dragTypeOffset; offset <= dragTargetOffset; offset += dwordBytes {
            delete(m.drag.strings, m.word(item + offset))
        }
    }

    return pmTrue
}

// drgQueryStrName copies a retained drag string into the supplied buffer.
func (m *Machine) drgQueryStrName(p params) int {
    return m.putText(p[2], m.drag.strings[p[0]], p[1])
}

// drgQueryStrNameLen returns the character length of the retained string.
func (m *Machine) drgQueryStrNameLen(p params) int {
    return len([]rune(m.drag.strings[p[0]]))
}

// drgVerifyRMF checks the requested mechanism and format against the item's list.
func (m *Machine) drgVerifyRMF(p params) int {
    if p[0] == nullPointer ||
        !dragFormat(m.drag.strings[m.word(p[0] + dragRMFOffset)], m.text(p[1]), m.text(p[2])) {
        return pmFalse
    }

    return pmTrue
}

// drgVerifyType checks whether a requested type occurs in the drag item's type list.
func (m *Machine) drgVerifyType(p params) int {
    if p[0] == nullPointer || p[1] == nullPointer ||
        !dragMatches(m.drag.strings[m.word(p[0] + dragTypeOffset)], m.text(p[1])) {
        return pmFalse
    }

    return pmTrue
}

// drgSendTransferMsg sends synchronously to a validated owner and preserves the
// receiver's result.
func (m *Machine) drgSendTransferMsg(p params) int {
    if m.winIsWindow(params{nullHandle, p[0]}) == pmFalse {
        return pmFalse
    }

    return m.sendToOwner(p)
}

// drgPostTransferMsg queues a transfer only if both the receiver and the drag block
// are valid.
func (m *Machine) drgPostTransferMsg(p params) int {
    if m.winIsWindow(params{nullHandle, p[0]}) == pmFalse {
        return pmFalse
    }

    if p[4] != 0 || !m.dragTransfer(p[2]) || len(m.queue) >= maxQueuedMessages {
        return pmFalse
    }

    m.post(event{p[0], p[1], p[2], p[3]})

    return pmTrue
}

// drgQueryDragStatus reports no external drag source in the sandbox.
func (m *Machine) drgQueryDragStatus(_ params) int {
    return nullHandle
}

// drgDrag returns no drop target outside the virtual session.
func (m *Machine) drgDrag(_ params) int {
    return nullHandle
}

// drgReleasePS acknowledges release of the borrowed drag presentation space.
func (m *Machine) drgReleasePS(_ params) int {
    return pmTrue
}

// drgGetPS borrows the window presentation space for a drag operation.
func (m *Machine) drgGetPS(p params) int {
    return m.winGetPS(p)
}
