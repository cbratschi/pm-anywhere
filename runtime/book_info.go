package pm

import (
    "bytes"
    "unicode/utf8"
)

// PMSTDDLG.H assigns these application page attributes and scalar query errors.
const (
    bkaStatusTextOn          = 0x0001 // BKA_STATUSTEXTON
    bkaMinor                 = 0x0080 // BKA_MINOR
    bookErrInvalidParameters = -1     // BOOKERR_INVALID_PARAMETERS
)

// BOOKPAGEINFO.fl selects each attribute independently. BFA_BIDIINFO is
// reserved by the Toolkit and cannot be requested as a page attribute.
const (
    noBookFields           = 0      // Empty request without any selected page attributes.
    bfaPageData            = 0x0001 // BFA_PAGEDATA
    bfaPageFromHWND        = 0x0002 // BFA_PAGEFROMHWND
    bfaPageFromDlgTemplate = 0x0004 // BFA_PAGEFROMDLGTEMPLATE
    bfaPageFromDlgRes      = 0x0008 // BFA_PAGEFROMDLGRES
    bfaStatusLine          = 0x0010 // BFA_STATUSLINE
    bfaMajorTabBitmap      = 0x0020 // BFA_MAJORTABBITMAP
    bfaMinorTabBitmap      = 0x0040 // BFA_MINORTABBITMAP
    bfaMajorTabText        = 0x0080 // BFA_MAJORTABTEXT
    bfaMinorTabText        = 0x0100 // BFA_MINORTABTEXT

    bookMajorFields  = bfaMajorTabBitmap | bfaMajorTabText
    bookMinorFields  = bfaMinorTabBitmap | bfaMinorTabText
    bookWindowFields = bfaPageFromHWND | bfaPageFromDlgTemplate | bfaPageFromDlgRes
    bookFields       = bfaPageData | bookWindowFields | bfaStatusLine | bookMajorFields | bookMinorFields
)

// BOOKPAGEINFO contains nineteen 32-bit fields in the OS/2 Toolkit. Even
// the BOOL, handles and pointers occupy one ULONG each in the guest.
const (
    bpiSize        = iota * dwordBytes // cb
    bpiFlags                           // fl
    bpiLoadDialog                      // bLoadDlg
    bpiData                            // ulPageData
    bpiWindow                          // hwndPage
    bpiProcedure                       // pfnPageDlgProc
    bpiDialogID                        // idPageDlg
    bpiModule                          // hmodPageDlg
    bpiCreation                        // pPageDlgCreateParams
    bpiTemplate                        // pdlgtPage
    bpiStatusSize                      // cbStatusLine
    bpiStatusText                      // pszStatusLine
    bpiMajorBitmap                     // hbmMajorTab
    bpiMinorBitmap                     // hbmMinorTab
    bpiMajorSize                       // cbMajorTab
    bpiMajorText                       // pszMajorTab
    bpiMinorSize                       // cbMinorTab
    bpiMinorText                       // pszMinorTab
    bpiBidi                            // pBidiInfo
    bookPageInfoBytes
)

// bookInfo is a private copy of the caller's packed BOOKPAGEINFO.
type bookInfo []byte

// value reads a full guest ULONG, including at unaligned record addresses.
func (info bookInfo) value(offset int) int {
    return int(le.Uint32(info[offset:]))
}

// store replaces one requested field without touching any other bytes.
func (info bookInfo) store(offset, value int) {
    le.PutUint32(info[offset:], uint32(value))
}

// bookLabels maps the three BFA_* text selectors to their length and PSZ.
var bookLabels = [...]struct{ flag, length, pointer int }{
    {bfaStatusLine, bpiStatusSize, bpiStatusText},
    {bfaMajorTabText, bpiMajorSize, bpiMajorText},
    {bfaMinorTabText, bpiMinorSize, bpiMinorText},
}

// label locates the string for one selector. A minor-only page uses the
// primary label for both its displayed tab and its scalar text query.
func (page *bookPage) label(flag int) *string {
    switch flag {
        case bfaStatusLine:
            return &page.status

        case bfaMajorTabText:
            if page.style & bkaMajor != 0 {
                return &page.tab
            }

        case bfaMinorTabText:
            if page.style & bkaMinor != 0 {
                if page.style & bkaMajor != 0 {
                    return &page.minorTab
                }

                return &page.tab
            }
    }

    return nil
}

// setBookText updates a single status string or every tab on this page.
// A page with two tabs can later give them separate labels via BOOKPAGEINFO.
func (m *Machine) setBookText(page *bookPage, msg, address int) int {
    if msg == bkmSetStatusLineText && page.style & bkaStatusTextOn == 0 ||
        msg == bkmSetTabText && page.style & (bkaMajor | bkaMinor) == 0 {
        return pmFalse
    }

    text, ok := m.pmStringAt(address, m.queueEncoding())

    if !ok {
        return pmFalse
    }

    if msg == bkmSetStatusLineText {
        page.status = text
    } else {
        page.tab = text

        if page.style & bkaMajor != 0 && page.style & bkaMinor != 0 {
            page.minorTab = text
        }
    }

    return pmTrue
}

// setBookBitmap associates the same guest bitmap with every tab on the
// page. A null handle clears the association without deleting the bitmap.
func (m *Machine) setBookBitmap(page *bookPage, handle int) int {
    if page.style & (bkaMajor | bkaMinor) == 0 || handle != nullHandle && m.bitmaps[handle] == nil {
        return pmFalse
    }

    if page.style & bkaMajor != 0 {
        page.majorBitmap = handle
    }

    if page.style & bkaMinor != 0 {
        page.minorBitmap = handle
    }

    return pmTrue
}

// bookTextCopy plans a bounded ASCIIZ result. A zero capacity requests the
// length alone. The supported PM queue code pages use a single byte per character.
type bookTextCopy struct {
    address, capacity, length int
    text                      string
}

// planBookText checks the exact output span before any part of a query
// reaches guest memory. Length excludes the terminator.
func (m *Machine) planBookText(address, capacity int, text string) (bookTextCopy, bool) {
    const lengthOnly = 0 // BOOKTEXT.textLen requests a size query.

    length := utf8.RuneCountInString(text)
    result := bookTextCopy{address: address, text: text, length: length}

    if capacity == lengthOnly {
        return result, true
    }

    result.capacity = int(min(uint32(capacity), uint32(length + singleUnit)))

    return result, m.guestBuffer(address, result.capacity, writeAccess)
}

// queryBookText handles BKM_QUERYTABTEXT and BKM_QUERYSTATUSLINETEXT.
// The BOOKTEXT input contains a guest PSZ followed by an ULONG capacity.
func (m *Machine) queryBookText(address int, text string) int {
    const (
        lengthOffset  = dwordBytes
        bookTextBytes = lengthOffset + dwordBytes
    )

    if !m.guestBuffer(address, bookTextBytes, readAccess) {
        return bookErrInvalidParameters
    }

    result, ok := m.planBookText(m.word(address), m.word(address + lengthOffset), text)

    if !ok {
        return bookErrInvalidParameters
    }

    if result.capacity > 0 {
        return m.putQueueText(result.address, result.text, result.capacity)
    }

    return result.length
}

// readBookLabel honors the caller's byte count and an earlier terminator.
// A PSZ without an explicit count is still bounded by the PM text limit.
func (m *Machine) readBookLabel(address, length int) (string, bool) {
    const omittedLength = 0

    if length == omittedLength {
        if address == nullPointer {
            return "", true
        }

        return m.pmStringAt(address, m.queueEncoding())
    }

    if length > maxGuestText + singleUnit || !m.guestBuffer(address, length, readAccess) {
        return "", false
    }

    raw := m.read(address, length)

    if end := bytes.IndexByte(raw, stringTerminator); end >= 0 {
        raw = raw[:end]
    }

    if len(raw) > maxGuestText {
        return "", false
    }

    return dialogCaption(raw, m.queueEncoding()), true
}

// bookPageInfo validates the packet before accessing any selected member.
// The caller has already checked the one-based page identifier.
func (m *Machine) bookPageInfo(book *notebook, id, address int, query bool) int {
    access := readAccess

    if query {
        access |= writeAccess
    }

    if !m.guestBuffer(address, bookPageInfoBytes, access) {
        return pmFalse
    }

    info := bookInfo(m.read(address, bookPageInfoBytes))
    flags := info.value(bpiFlags)

    if info.value(bpiSize) != bookPageInfoBytes || flags == noBookFields || flags &^ bookFields != 0 {
        return pmFalse
    }

    page := &book.pages[id - 1]

    if query {
        return m.queryBookInfo(page, address, info, flags)
    }

    return m.setBookInfo(book, id, info, flags)
}

// setBookInfo commits only after all requested strings and handles have
// been validated. Unrequested fields can hold stale guest pointers.
func (m *Machine) setBookInfo(book *notebook, id int, info bookInfo, flags int) int {
    next := book.pages[id - 1]

    if flags & bookMajorFields != 0 && next.style & bkaMajor == 0 ||
        flags & bookMinorFields != 0 && next.style & bkaMinor == 0 ||
        flags & bfaStatusLine != 0 && next.style & bkaStatusTextOn == 0 {
        return pmFalse
    }

    if flags & bfaPageData != 0 {
        next.data = info.value(bpiData)
    }

    if !m.setBookWindow(&next, book.handle, flags & bookWindowFields, info) {
        return pmFalse
    }

    if flags & bfaMajorTabBitmap != 0 {
        next.majorBitmap = info.value(bpiMajorBitmap)

        if next.majorBitmap != nullHandle && m.bitmaps[next.majorBitmap] == nil {
            return pmFalse
        }
    }

    if flags & bfaMinorTabBitmap != 0 {
        next.minorBitmap = info.value(bpiMinorBitmap)

        if next.minorBitmap != nullHandle && m.bitmaps[next.minorBitmap] == nil {
            return pmFalse
        }
    }

    for _, field := range bookLabels {
        if flags & field.flag == 0 {
            continue
        }

        text, ok := m.readBookLabel(info.value(field.pointer), info.value(field.length))

        if !ok {
            return pmFalse
        }

        *next.label(field.flag) = text
    }

    book.pages[id - 1] = next

    if flags & bfaPageFromHWND != 0 {
        m.associatePage(book, id)
    } else if flags & (bfaPageFromDlgTemplate | bfaPageFromDlgRes) != 0 && info.value(bpiLoadDialog) != pmFalse {
        m.loadBookPage(book, id)
    }

    return pmTrue
}

// queryBookInfo returns only the attributes selected by the caller. Check
// every destination before writing the first label or the output record.
func (m *Machine) queryBookInfo(page *bookPage, address int, info bookInfo, flags int) int {
    if flags & bfaPageData != 0 {
        info.store(bpiData, page.data)
    }

    if flags & bookWindowFields != 0 {
        info.store(bpiWindow, page.window)
    }

    if flags & bfaMajorTabBitmap != 0 {
        info.store(bpiMajorBitmap, page.majorBitmap)
    }

    if flags & bfaMinorTabBitmap != 0 {
        info.store(bpiMinorBitmap, page.minorBitmap)
    }

    var outputs []bookTextCopy

    for _, field := range bookLabels {
        if flags & field.flag == 0 {
            continue
        }

        text := ""

        if label := page.label(field.flag); label != nil {
            text = *label
        }

        result, ok := m.planBookText(info.value(field.pointer), info.value(field.length), text)

        if !ok {
            return pmFalse
        }

        info.store(field.length, result.length)

        outputs = append(outputs, result)
    }

    for _, output := range outputs {
        m.putQueueText(output.address, output.text, output.capacity)
    }

    m.write(address, info)

    return pmTrue
}
