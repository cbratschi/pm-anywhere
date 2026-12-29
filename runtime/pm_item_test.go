package pm

import "testing"

// TestPMQueueCodePage checks selection, conversion and bounded queue lists.
// The list capacity is an element count even on 64-bit hosts.
func TestPMQueueCodePage(t *testing.T) {
    const (
        query       = "PMWIN.810" // WinQueryCp.
        list        = "PMWIN.811" // WinQueryCpList.
        selectPage  = "PMWIN.857" // WinSetCp.
        installed   = 2           // Western European and US PC queue encodings.
        firstOnly   = 1           // Room for just the default page.
        sizeOnly    = 0           // Return the count without writing entries.
        unavailable = 1252        // Windows conversion table, unavailable to PM queues.
        output      = rasterPage
        guard       = 0xa5a55a5a // Detect a stray second ULONG.
    )

    m := newAPIMachine(t)

    m.words(output, guard, guard)

    if callOrdinal(t, m, list, pmAnchor, sizeOnly, nullPointer) != installed ||
        callOrdinal(t, m, list, pmAnchor, firstOnly, output) != installed ||
        m.word(output) != guestCodePage || m.word(output + dwordBytes) != guard {
        t.Fatal("code-page query wrote the wrong number of entries")
    }

    if callOrdinal(t, m, list, pmAnchor, installed, output) != installed ||
        m.word(output + dwordBytes) != pcCodePage ||
        callOrdinal(t, m, selectPage, pmQueue, pcCodePage) != pmTrue ||
        callOrdinal(t, m, query, pmQueue) != pcCodePage {
        t.Fatal("missing PC code page or failed queue switch")
    }

    //CP437 PI occupies the same byte as CP850 LATIN CAPITAL LETTER O WITH GRAVE
    m.write(output, []byte{0xe3, 0})

    if m.queueText(output) != "π" || m.text(output) != "Ò" {
        t.Fatal("PM and DOS encodings did not remain independent")
    }

    if callOrdinal(t, m, selectPage, pmQueue, guestCodePage) != pmTrue ||
        callOrdinal(t, m, query, pmQueue) != guestCodePage {
        t.Fatal("installed code page rejected")
    }

    if callOrdinal(t, m, selectPage, pmQueue, unavailable) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrResourceNotFound ||
        callOrdinal(t, m, query, pmQueue) != guestCodePage {
        t.Fatal("unavailable code page replaced the queue encoding")
    }

    if callOrdinal(t, m, selectPage, pmAnchor, guestCodePage) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHMQ ||
        callOrdinal(t, m, list, pmAnchor, installed, nullPointer) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrParameterRange {
        t.Fatal("invalid queue or list pointer accepted")
    }
}

// TestPMWindowPointers verifies guest-width storage, procedure replacement
// and the boundary between pointer slots and the read-only system fields.
func TestPMWindowPointers(t *testing.T) {
    const (
        set       = "PMWIN.876" // WinSetWindowPtr.
        query     = "PMWIN.839" // WinQueryWindowPtr.
        byteIndex = 1           // Deliberately unaligned application bytes.
        address   = 0x81234567  // High bit set, never dereferenced by the test.
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    if callOrdinal(t, m, set, h, byteIndex, address) != pmTrue ||
        callOrdinal(t, m, query, h, byteIndex) != address ||
        m.winQueryWindowULong(params{h, byteIndex}) != address {
        t.Fatal("application pointer was truncated or misaligned")
    }

    if callOrdinal(t, m, set, h, qwpProc, address) != pmTrue ||
        callOrdinal(t, m, query, h, qwpProc) != address ||
        m.winSubclassWindow(params{h, nullPointer}) != address {
        t.Fatal("QWP_PFNWP and WinSubclassWindow disagree")
    }

    if callOrdinal(t, m, set, h, qwlStyle, address) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrParameterRange ||
        callOrdinal(t, m, set, nullHandle, qwpProc, address) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("invalid pointer index or window accepted")
    }
}

// TestPMDialogNumbers checks signed and unsigned SHORT conversions against
// the same child title, including the two bytes past the destination.
func TestPMDialogNumbers(t *testing.T) {
    const (
        set    = "PMWIN.858" // WinSetDlgItemShort.
        query  = "PMWIN.814" // WinQueryDlgItemShort.
        item   = 72          // Test entry field.
        output = rasterPage
        guard  = 0xa55a0123 // The high word must survive a successful conversion.
    )

    m := newAPIMachine(t)
    parent, child := m.frameHWND, m.clientHWND
    m.children[pair{parent, item}] = child

    type testCase struct {
        value  int
        signed int
        text   string
    }

    cases := []testCase{{
        value:  0x1234ffff,
        signed: pmFalse,
        text:   "65535",
    }, {
        value:  0xffff,
        signed: pmTrue,
        text:   "-1",
    }, {
        value:  0x8000,
        signed: pmTrue,
        text:   "-32768",
    }, {
        value:  0x7fff,
        signed: pmTrue,
        text:   "32767",
    }}

    for _, tc := range cases {
        m.words(output, guard)

        if callOrdinal(t, m, set, parent, item, tc.value, tc.signed) != pmTrue ||
            m.titles[child] != tc.text {
            t.Fatalf("formatted %#x as %q, want %q", tc.value, m.titles[child], tc.text)
        }

        want := guard &^ wordMask | tc.value & wordMask

        if callOrdinal(t, m, query, parent, item, output, tc.signed) != pmTrue ||
            m.word(output) != want {
            t.Fatalf("converted %q to packed output %#x, want %#x", tc.text, m.word(output), want)
        }
    }

    m.words(output, guard)

    for _, text := range []string{"", "1x", "-32769", "65536"} {
        m.titles[child] = text

        if callOrdinal(t, m, query, parent, item, output, pmTrue) != pmFalse ||
            callOrdinal(t, m, query, parent, item, output, pmFalse) != pmFalse ||
            m.word(output) != guard {
            t.Fatalf("invalid number %q changed the result", text)
        }
    }

    m.titles[child] = "-1"

    if callOrdinal(t, m, query, parent, item, output, pmFalse) != pmFalse ||
        callOrdinal(t, m, query, parent, item, nullPointer, pmTrue) != pmFalse ||
        callOrdinal(t, m, set, parent, item + 1, wordMask, pmFalse) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND || m.word(output) != guard {
        t.Fatal("invalid unsigned value, destination or child accepted")
    }
}

// TestPMDialogTextLength checks the full ULONG ID and CP850 character count
// against WinQueryDlgItemText, including a child being destroyed.
func TestPMDialogTextLength(t *testing.T) {
    const (
        length   = "PMWIN.816"  // WinQueryDlgItemTextLength.
        query    = "PMWIN.815"  // WinQueryDlgItemText.
        item     = wordMask + 1 // Distinct from a zero dialog ID.
        title    = "Grün"
        count    = 4 // CP850 encodes the u-umlaut in one byte.
        buffer   = rasterPage
        capacity = count + 1 // Include the trailing NUL.
    )

    m := newAPIMachine(t)
    parent, child := m.frameHWND, m.clientHWND
    m.children[pair{parent, item}] = child
    m.titles[child] = title

    if callOrdinal(t, m, length, parent, item) != count ||
        callOrdinal(t, m, query, parent, item, capacity, buffer) != count ||
        decode(m.read(buffer, count)) != title {
        t.Fatal("dialog text and length disagree")
    }

    m.destroying[child] = true

    if callOrdinal(t, m, length, parent, item) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("a destroyed dialog child still has text")
    }
}
