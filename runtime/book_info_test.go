package pm

import (
    "bytes"
    "testing"
)

// The flat TOOLKIT header has nineteen ULONG-sized fields. Start one byte
// into a scratch page and leave room for three nonoverlapping text buffers.
const (
    bookTestRecord   = rasterPage + singleUnit
    bookTestBytes    = 76 // sizeof(BOOKPAGEINFO) in PMSTDDLG.H.
    bookTestText     = bookTestRecord + bookTestBytes + dwordBytes
    bookTestCapacity = 32
    bookTestMajor    = bookTestText + bookTestCapacity
    bookTestMinor    = bookTestMajor + bookTestCapacity
    bookTestFirst    = 1 // BKM_INSERTPAGE assigns the first page ID.
    bookTestNoPage   = 0 // No reference ID is needed for BKA_LAST.
    bookTestSizeOnly = 0 // Omit the destination and request text length.
)

// testNotebook creates one page in a stock control shared by both adapters.
func testNotebook(t *testing.T, m *Machine, style int) int {
    t.Helper()

    const (
        id     = 381 // Synthetic control ID.
        origin = 0
        width  = registryWidth * 3
        height = registryHeight * 4
    )

    h := m.addSystemControl(id, wcNotebook, bksTabbedDialog, "", origin, origin, width, height)

    if got := m.send(h, bkmInsertPage, bookTestNoPage, style | bkaLast << wordBits); got != bookTestFirst {
        t.Fatalf("unexpected initial page ID %d", got)
    }

    return h
}

// TestNotebookPageInfo submits a literal BOOKPAGEINFO to WinSendMsg, then
// reads its data through the scalar messages and a second packed record.
// Two distinct tab labels and two HBITMAPs must survive the round trip.
func TestNotebookPageInfo(t *testing.T) {
    const (
        send      = "PMWIN.920" // WinSendMsg.
        setInfo   = 0x0367      // PMSTDDLG.H message IDs independent of runtime registration.
        queryInfo = 0x0368
        labelID   = 382 // Child window to associate with the page.
        origin    = 0
        active    = bookTestFirst
        record    = bookTestRecord
        status    = "Printer"
        major     = "~Tools"
        minor     = "Layout"
        guard     = 0x5a5a5a5a // Unselected fields and trailing guard word.
        all       = bfaPageData | bfaPageFromHWND | bfaStatusLine |
            bfaMajorTabText | bfaMinorTabText | bfaMajorTabBitmap | bfaMinorTabBitmap
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor | bkaMinor | bkaStatusTextOn)
    window := m.addSystemControl(labelID, wcStatic, ssText, "", origin, origin, registryWidth, registryHeight)
    _, first := bitmapTestSpace(t, m, bitmapBGR)
    _, second := bitmapTestSpace(t, m, bitmapBGR)
    data := uint32(0xfedcba98) // Application ULONG with the high bit set.

    m.putText(bookTestText, status, bookTestCapacity)
    m.putText(bookTestMajor, major, bookTestCapacity)
    m.putText(bookTestMinor, minor, bookTestCapacity)
    m.words(record, bookTestBytes, all, pmFalse, int(data), window,
        guard, guard, guard, guard, guard, len(status), bookTestText,
        first, second, len(major), bookTestMajor, len(minor), bookTestMinor, guard, guard)

    if callOrdinal(t, m, send, h, setInfo, active, record) != pmTrue ||
        uint32(m.send(h, bkmQueryPageData, active, unusedParam)) != data ||
        m.send(h, bkmQueryPageWindowHWND, active, unusedParam) != window ||
        m.send(h, bkmQueryTabBitmap, active, unusedParam) != first {
        t.Fatal("BKM_SETPAGEINFO did not update the scalar page attributes")
    }

    m.write(bookTestText, bytes.Repeat([]byte{'?'}, 3 * bookTestCapacity))
    m.words(record, bookTestBytes, all, guard, guard, guard,
        guard, guard, guard, guard, guard, bookTestCapacity, bookTestText,
        guard, guard, bookTestCapacity, bookTestMajor, bookTestCapacity, bookTestMinor, guard, guard)

    if callOrdinal(t, m, send, h, queryInfo, active, record) != pmTrue ||
        uint32(m.word(record + bpiData)) != data || m.word(record + bpiWindow) != window ||
        m.word(record + bpiMajorBitmap) != first || m.word(record + bpiMinorBitmap) != second ||
        m.word(record + bpiStatusSize) != len(status) || m.queueText(bookTestText) != status ||
        m.word(record + bpiMajorSize) != len(major) || m.queueText(bookTestMajor) != major ||
        m.word(record + bpiMinorSize) != len(minor) || m.queueText(bookTestMinor) != minor ||
        m.word(record + bpiLoadDialog) != guard || m.word(record + bpiBidi) != guard ||
        m.word(record + bookTestBytes) != guard {
        t.Fatal("BKM_QUERYPAGEINFO lost page data or changed unselected fields")
    }

    m.words(record, bookTestText, bookTestCapacity)

    if m.send(h, bkmQueryTabText, active, record) != len(major) || m.queueText(bookTestText) != major ||
        m.send(h, bkmQueryStatusLineText, active, record) != len(status) || m.queueText(bookTestText) != status {
        t.Fatal("BOOKTEXT queries disagreed with the combined record")
    }
}

// TestNotebookScalarLabels verifies the opposite direction, including
// code-page conversion, size-only queries and buffers ending at the page edge.
func TestNotebookScalarLabels(t *testing.T) {
    const (
        record   = bookTestRecord
        active   = bookTestFirst
        pi       = 0xe3           // CP437 Greek small pi.
        capacity = 2 * singleUnit // One byte and a terminating NUL.
        last     = rasterPage + page - capacity
        labels   = bfaMajorTabText | bfaMinorTabText
        old      = 714 // Previous application-defined page data.
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMajor | bkaMinor)
    _, bitmap := bitmapTestSpace(t, m, bitmapBGR)

    m.write(last, []byte{pi, stringTerminator})

    if m.winSetCp(params{pmQueue, pcCodePage}) != pmTrue ||
        m.send(h, bkmSetTabText, active, last) != pmTrue ||
        m.send(h, bkmSetTabBitmap, active, bitmap) != pmTrue ||
        m.send(h, bkmSetPageData, active, old) != pmTrue {
        t.Fatal("failed to initialize tab labels or application data")
    }

    m.words(record, nullPointer, bookTestSizeOnly)

    if m.send(h, bkmQueryTabText, active, record) != singleUnit ||
        m.send(h, bkmQueryStatusLineText, active, record) != bookTestSizeOnly {
        t.Fatal("a scalar size query counted a terminator")
    }

    m.words(record, bookTestBytes, labels | bfaMajorTabBitmap | bfaMinorTabBitmap)
    m.words(record + bpiMajorSize, bookTestSizeOnly, nullPointer, bookTestSizeOnly, nullPointer)

    if m.send(h, bkmQueryPageInfo, active, record) != pmTrue ||
        m.word(record + bpiMajorSize) != singleUnit || m.word(record + bpiMinorSize) != singleUnit ||
        m.word(record + bpiMajorBitmap) != bitmap || m.word(record + bpiMinorBitmap) != bitmap {
        t.Fatal("a scalar setter updated only one of the two tabs")
    }

    m.write(last, make([]byte, capacity))
    m.words(record + bpiMajorSize, capacity, last, capacity, bookTestMinor)

    if m.send(h, bkmQueryPageInfo, active, record) != pmTrue || m.queueText(last) != "π" ||
        m.queueText(bookTestMinor) != "π" || m.send(h, bkmQueryPageData, active, unusedParam) != old {
        t.Fatal("queue text or unrelated application data changed on query")
    }

    m.words(record, bookTestBytes, bfaMinorTabText)
    m.words(record + bpiMajorSize, bookTestCapacity, virtualAddressLimit - singleUnit, capacity, bookTestMinor)
    m.putText(bookTestMinor, "X", capacity)

    if m.send(h, bkmSetPageInfo, active, record) != pmTrue {
        t.Fatal("an ignored pointer prevented a partial update")
    }

    m.words(record + bpiFlags, labels)
    m.words(record + bpiMajorSize, capacity, last, capacity, bookTestMinor)

    if m.send(h, bkmQueryPageInfo, active, record) != pmTrue || m.queueText(last) != "π" ||
        m.queueText(bookTestMinor) != "X" || m.bitmaps[bitmap] == nil {
        t.Fatal("minor tab update changed the major tab or freed a guest bitmap")
    }
}

// TestNotebookPageInfoErrors checks rejection of inaccessible or inconsistent
// records before any selected output or previously stored attribute changes.
func TestNotebookPageInfoErrors(t *testing.T) {
    const (
        record      = bookTestRecord
        active      = bookTestFirst
        absent      = active + 1
        reserved    = 0x0200 // BFA_BIDIINFO is reserved in PMSTDDLG.H.
        earlier     = 386    // Application data distinguishes the committed page.
        replacement = 387
        truncated   = rasterPage + page - bookTestBytes + singleUnit
        invalid     = virtualAddressLimit - singleUnit
        guard       = 0x62354178
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMinor | bkaStatusTextOn)

    m.send(h, bkmSetPageData, active, earlier)
    m.putText(bookTestText, "One", bookTestCapacity)
    m.send(h, bkmSetTabText, active, bookTestText)

    for _, msg := range []int{bkmSetPageInfo, bkmQueryPageInfo} {
        m.words(record, bookTestBytes - singleUnit, bfaPageData)

        if m.send(h, msg, active, record) != pmFalse ||
            m.send(h, msg, active, nullPointer) != pmFalse ||
            m.send(h, msg, active, truncated) != pmFalse {
            t.Fatal("invalid or truncated structure accepted")
        }

        for _, flags := range []int{noBookFields, reserved} {
            m.words(record, bookTestBytes, flags)

            if m.send(h, msg, active, record) != pmFalse {
                t.Fatalf("unsupported information flags %#x accepted", flags)
            }
        }

        m.words(record, bookTestBytes, bfaPageData)

        if m.send(h, msg, absent, record) != pmFalse {
            t.Fatal("invalid page ID accepted")
        }
    }

    for _, invalidFlag := range []int{bfaMajorTabText, bfaPageFromHWND, bfaMinorTabBitmap, bfaMinorTabText} {
        m.words(record, bookTestBytes, bfaPageData | invalidFlag, pmFalse, replacement, invalid)
        m.words(record + bpiMinorBitmap, invalid)
        m.words(record + bpiMinorSize, bookTestCapacity, invalid)

        if m.send(h, bkmSetPageInfo, active, record) != pmFalse ||
            m.send(h, bkmQueryPageData, active, unusedParam) != earlier {
            t.Fatalf("invalid flag %#x left a partial update", invalidFlag)
        }
    }

    m.words(record + bpiFlags, bfaPageData | bfaStatusLine | bfaMinorTabText)
    m.words(record + bpiStatusSize, bookTestCapacity, bookTestText)
    m.words(bookTestText, guard)

    before := m.read(record, bookTestBytes)

    if m.send(h, bkmQueryPageInfo, active, record) != pmFalse ||
        !bytes.Equal(before, m.read(record, bookTestBytes)) || m.word(bookTestText) != guard {
        t.Fatal("invalid last buffer caused a partial query")
    }

    m.words(record, bookTestText, bookTestCapacity)

    if m.send(h, bkmQueryTabText, active, record) != len("One") || m.queueText(bookTestText) != "One" ||
        m.send(h, bkmQueryTabText, absent, record) != bookErrInvalidParameters ||
        m.send(h, bkmQueryStatusLineText, active, invalid) != bookErrInvalidParameters ||
        m.send(h, bkmQueryPageWindowHWND, absent, unusedParam) != bookErrInvalidParameters {
        t.Fatal("the original minor label or scalar error result was lost")
    }
}

// TestNotebookTextCapacity checks style prerequisites, required lengths,
// partial copies and the NUL terminator for a small guest buffer.
func TestNotebookTextCapacity(t *testing.T) {
    const (
        noTab    = 0 // The second page has no tab or status line.
        record   = bookTestRecord
        first    = bookTestFirst
        second   = first + 1
        status   = "Ready"
        prefix   = "Re"
        capacity = len(prefix) + singleUnit
        guard    = 0xb6 // Byte immediately after the requested result.
    )

    m := newAPIMachine(t)
    h := testNotebook(t, m, bkaMinor | bkaStatusTextOn)
    _, bitmap := bitmapTestSpace(t, m, bitmapBGR)

    m.putText(bookTestText, status, bookTestCapacity)
    m.send(h, bkmInsertPage, bookTestNoPage, noTab | bkaLast << wordBits)

    if m.send(h, bkmSetStatusLineText, second, bookTestText) != pmFalse ||
        m.send(h, bkmSetTabText, second, bookTestText) != pmFalse ||
        m.send(h, bkmSetTabBitmap, second, bitmap) != pmFalse ||
        m.send(h, bkmSetStatusLineText, first, bookTestText) != pmTrue ||
        m.send(h, bkmSetTabBitmap, first, bitmap) != pmTrue ||
        m.send(h, bkmQueryTabBitmap, first, unusedParam) != bitmap {
        t.Fatal("scalar setters ignored the page's tab and status attributes")
    }

    m.words(record, nullPointer, bookTestSizeOnly)

    if m.send(h, bkmQueryStatusLineText, first, record) != len(status) {
        t.Fatal("status line length included the terminator")
    }

    m.write(bookTestText, bytes.Repeat([]byte{guard}, capacity + singleUnit))
    m.words(record, bookTestText, capacity)

    if m.send(h, bkmQueryStatusLineText, first, record) != len(prefix) ||
        m.queueText(bookTestText) != prefix || m.read(bookTestText + capacity, singleUnit)[0] != guard {
        t.Fatal("scalar text query returned an incorrect short string")
    }

    m.words(record, bookTestBytes, bfaStatusLine)
    m.words(record + bpiStatusSize, capacity, bookTestText)
    m.write(bookTestText, bytes.Repeat([]byte{guard}, capacity + singleUnit))

    if m.send(h, bkmQueryPageInfo, first, record) != pmTrue || m.word(record + bpiStatusSize) != len(status) ||
        m.queueText(bookTestText) != prefix || m.read(bookTestText + capacity, singleUnit)[0] != guard {
        t.Fatal("the page query lost the required size or wrote past the buffer")
    }
}
