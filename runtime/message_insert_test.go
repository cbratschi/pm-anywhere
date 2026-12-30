package pm

import (
    "bytes"
    "testing"
)

// TestDosInsertMessage drives the 32-bit MSG export with raw guest pointers.
// Check byte counts, overlapping input, nonrecursive substitution and both
// kinds of truncation without relying on host string encodings.
func TestDosInsertMessage(t *testing.T) {
    const (
        insert   = "MSG.4" // DosInsertMessage.
        table    = rasterPage
        source   = table + maxMessageInserts * dwordBytes
        slot     = 64 // Bytes reserved per test input or output.
        target   = source + slot
        actual   = target + slot
        first    = actual + dwordBytes
        second   = first + slot
        empty    = second + slot
        guard    = 0xcc // Detect a spurious terminator or overwrite.
        ignored  = dwordMask
        noValues = 0
        noRoom   = 0
    )

    m := newAPIMachine(t)
    values := []int{first, second, empty}

    m.words(table, values...)
    m.write(first, []byte{'%', '2', stringTerminator})
    m.write(second, []byte{'O', 'S', '/', '2', stringTerminator})
    m.write(empty, []byte{stringTerminator})

    for _, tc := range []struct {
        name, text, want string
        capacity, status int
    }{
        {"literal", "%% %0 %4 %9 %X %", "%% %0 %4 %9 %X %", slot, rcOK},
        {"repeated", "%2%1%3%2", "OS/2%2OS/2", slot, rcOK},
        {"binary", "a\x00%2\r\n", "a\x00OS/2\r\n", slot, rcOK},
        {"empty", "%3%3", "", noRoom, rcOK},
        {"exact", "%2%3", "OS/2", len("OS/2"), rcOK},
        {"no room", "%2", "", noRoom, rcMessageTooLong},
        {"short value", "A%2", "AOS/", len("AOS/"), rcMessageTooLong},
        {"short literal", "%2XYZ", "OS/2X", len("OS/2X"), rcMessageTooLong},
    } {
        m.write(source, []byte(tc.text))
        m.write(target, bytes.Repeat([]byte{guard}, slot))
        m.words(actual, ignored)

        rc := callOrdinal(t, m, insert, table, len(values), source, len(tc.text), target, tc.capacity, actual)
        got := m.read(target, len(tc.want) + singleUnit)

        if rc != tc.status || m.word(actual) != len(tc.want) || !bytes.Equal(got, append([]byte(tc.want), guard)) {
            t.Fatalf("%s returned %d, count %d, bytes %x", tc.name, rc, m.word(actual), got)
        }
    }

    const literal = "%1 stays"

    m.write(source, []byte(literal))

    if callOrdinal(t, m, insert, ignored, noValues, source, len(literal), target, slot, actual) != rcOK ||
        string(m.read(target, len(literal))) != literal || m.word(actual) != len(literal) {
        t.Fatal("a zero count must ignore the insertion table")
    }

    const (
        format   = "%2-%2"
        expected = "OS/2-OS/2"
    )

    m.write(source, []byte(format))

    if callOrdinal(t, m, insert, table, len(values), source, len(format), source, slot, actual) != rcOK ||
        string(m.read(source, len(expected))) != expected || m.word(actual) != len(expected) {
        t.Fatal("overlap changed an unexpanded field")
    }
}

// TestDosInsertMessageBounds covers the ninth field, the default SYS0320
// error text, and invalid ranges at the last mapped byte of a guest page.
func TestDosInsertMessageBounds(t *testing.T) {
    const (
        insert   = "MSG.4" // DosInsertMessage.
        ninth    = 9       // Single digit permitted by the OS/2 message format.
        invalid  = ninth + 1
        table    = rasterPage
        actual   = table + ninth * dwordBytes
        text     = actual + dwordBytes
        field    = "%9"
        value    = text + len(field)
        expected = "END"
        empty    = value + len(expected) // The terminator doubles as the empty string.
        target   = empty + singleUnit
        capacity = 128 // Room for the English error message.
        last     = rasterPage + page - singleUnit
        sentinel = 0xed // Contents before any failed transfer.
        prefix   = "SYS0320"
    )

    m := newAPIMachine(t)

    for i := 0; i < ninth - 1; i++ {
        m.words(table + i * dwordBytes, empty)
    }

    m.words(table + (ninth - 1) * dwordBytes, value)
    m.write(text, []byte(field))
    m.write(value, append([]byte(expected), stringTerminator))

    if callOrdinal(t, m, insert, table, ninth, text, len(field), target, capacity, actual) != rcOK ||
        string(m.read(target, len(expected))) != expected || m.word(actual) != len(expected) {
        t.Fatal("the ninth field failed")
    }

    if callOrdinal(t, m, insert, nullPointer, invalid, text, len(field), target, capacity, actual) != rcInvalidInsertCount ||
        string(m.read(target, len(prefix))) != prefix || m.word(actual) <= len(prefix) {
        t.Fatal("the invalid insertion count did not return SYS0320")
    }

    m.words(actual, sentinel)
    m.write(target, []byte{sentinel})
    m.write(last, []byte{sentinel})

    for _, bad := range [][]int{
        {last, ninth, text, len(field), target, capacity, actual},
        {table, ninth, last, len(field), target, capacity, actual},
        {table, ninth, text, len(field), last, capacity, actual},
        {table, ninth, text, len(field), target, capacity, last},
        {table, ninth, text, dwordMask, target, capacity, actual},
    } {
        if callOrdinal(t, m, insert, bad...) != rcInvalidParameter {
            t.Fatalf("accepted invalid range %x", bad)
        }
    }

    m.words(table + (ninth - 1) * dwordBytes, last)

    if callOrdinal(t, m, insert, table, ninth, text, len(field), target, capacity, actual) != rcInvalidParameter ||
        m.word(actual) != sentinel || m.read(target, singleUnit)[0] != sentinel || m.read(last, singleUnit)[0] != sentinel {
        t.Fatal("an invalid packet modified the output")
    }
}
