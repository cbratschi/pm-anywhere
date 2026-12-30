package pm

import (
    "bytes"
    "testing"
)

// These LX imports and offsets form an independent OS/2 MMIOINFO fixture.
// The four storage parameters begin after the eleventh 32-bit field.
const (
    mediaOpen  = "MMIO.27" // mmioOpen
    mediaRead  = "MMIO.28" // mmioRead
    mediaWrite = "MMIO.29" // mmioWrite
    mediaClose = "MMIO.32" // mmioClose
    mediaQuery = "MMIO.76" // mmioQueryHeaderLength
    mediaGet   = "MMIO.77" // mmioGetHeader

    mediaInfo        = rasterPage
    mediaFormat      = mediaInfo + dwordBytes      // fccIOProc
    mediaCallback    = mediaInfo + 2 * dwordBytes    // pIOProc
    mediaCapacity    = mediaInfo + 4 * dwordBytes    // cchBuffer
    mediaBuffer      = mediaInfo + 5 * dwordBytes    // pchBuffer
    mediaGrowth      = mediaInfo + 11 * dwordBytes   // adwInfo[0]
    mediaEOF         = mediaGrowth + dwordBytes    // adwInfo[1]
    mediaTranslate   = mediaInfo + 16 * dwordBytes   // ulTranslate followed by fccChildIOProc.
    mediaChild       = mediaTranslate + dwordBytes // fccChildIOProc
    mediaData        = mediaInfo + 20 * dwordBytes   // After the complete MMIOINFO.
    mediaOutput      = mediaData + 64              // Room for the quarter-note SMF and its guards.
    mediaCount       = mediaOutput + 64            // Room for the larger translated header.
    mediaEmpty       = 0                           // Clear unused MMIOINFO fields.
    mediaNoBytes     = 0                           // No progress for a zero-length call or at EOF.
    mediaInvalidSize = dwordMask                   // LONG -1 as received on the guest stack.
    mediaMarker      = 0xa55ac33c                  // Verify failure leaves a guest LONG untouched.
)

// TestMMIOMemoryFile uses one cursor for reads and writes, including a
// short write into the last byte before an explicit caller-defined EOF.
func TestMMIOMemoryFile(t *testing.T) {
    const (
        content = "abcdef"
        trailer = "!!" // Valid buffer space outside the logical file.
        source  = "XYZ"
        prefix  = "ab"
        guard   = "#" // After the actual MEM allocation.
    )

    m := newAPIMachine(t)

    m.write(mediaData, []byte(content + trailer + guard))
    m.write(mediaOutput, []byte(source))
    m.words(mediaInfo, mediaEmpty, mmioMEM, nullPointer, mediaEmpty, len(content + trailer), mediaData)
    m.words(mediaEOF, len(content))
    m.words(mediaCount, mediaMarker)

    h := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadWrite)

    if h == nullHandle || callOrdinal(t, m, mediaQuery, h, mediaCount) != mmioError ||
        callOrdinal(t, m, mediaGet, h, mediaOutput, len(source), mediaCount) != mmioError ||
        m.word(mediaCount) != mediaMarker {
        t.Fatal("a bare storage system must have no format header")
    }

    if callOrdinal(t, m, mediaWrite, h, mediaOutput, mediaNoBytes) != mediaNoBytes ||
        callOrdinal(t, m, mediaRead, h, mediaCount, len(prefix)) != len(prefix) ||
        string(m.read(mediaCount, len(prefix))) != prefix ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(source)) != len(source) ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(source)) != len("X") ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(source)) != mediaNoBytes ||
        callOrdinal(t, m, mediaRead, h, mediaOutput, len(source)) != mediaNoBytes {
        t.Fatal("MEM did not stop at the caller's logical EOF")
    }

    const want = "abXYZX!!#"

    if callOrdinal(t, m, mediaClose, h) != rcOK ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(source)) != mmioError ||
        string(m.read(mediaData, len(want))) != want {
        t.Fatal("close lost the caller's bytes or the write crossed EOF")
    }
}

// TestMMIOMemoryAccess checks mode enforcement and stages overlapping
// transfers so the result does not depend on the CPU adapter's copy order.
func TestMMIOMemoryAccess(t *testing.T) {
    const (
        content = "ABCDE"
        overlap = "ABCD" // Overwrite bytes B through E after reading A.
        first   = "A"
    )

    m := newAPIMachine(t)

    m.words(mediaInfo, mediaEmpty, mmioMEM, nullPointer, mediaEmpty, len(content), mediaData)

    for _, flags := range []int{mmioDefaultAccess, mmioReadOnly, mmioWriteOnly, mmioReadWrite} {
        m.write(mediaData, []byte(content))

        h := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, flags)

        if h == nullHandle {
            t.Fatalf("cannot open fixed buffer with flags %x", flags)
        }

        switch flags {
            case mmioDefaultAccess, mmioReadOnly:
                if callOrdinal(t, m, mediaWrite, h, mediaOutput, len(first)) != mmioError ||
                    callOrdinal(t, m, mediaRead, h, mediaData + len(first), len(overlap)) != len(overlap) {
                    t.Fatal("read-only buffer accepted a write or failed an overlapping read")
                }

            case mmioWriteOnly:
                m.write(mediaOutput, []byte("AABCD"))

                if callOrdinal(t, m, mediaRead, h, mediaOutput, len(first)) != mmioError ||
                    callOrdinal(t, m, mediaWrite, h, mediaOutput, len(content)) != len(content) {
                    t.Fatal("write-only buffer accepted a read or rejected a full write")
                }

            case mmioReadWrite:
                if callOrdinal(t, m, mediaRead, h, mediaOutput, len(first)) != len(first) ||
                    callOrdinal(t, m, mediaWrite, h, mediaData, len(overlap)) != len(overlap) {
                    t.Fatal("overlapping write failed")
                }
        }

        if string(m.read(mediaData, len(content))) != "AABCD" || callOrdinal(t, m, mediaClose, h) != rcOK {
            t.Fatalf("wrong MEM contents or lifetime in mode %x", flags)
        }
    }
}

// TestMMIOMemoryProtection changes guest permissions after open. Rejected
// reads and writes must preserve the current byte and every destination.
func TestMMIOMemoryProtection(t *testing.T) {
    const (
        allocation  = 2 * page // Straddle a protection boundary.
        content     = "ABCD"
        replacement = "WXYZ"
        lastWord    = rasterPage + page - wordBytes // Following bytes are unmapped.
    )

    m := newAPIMachine(t)

    if m.dosAllocMem(params{mediaCount, allocation, pagCommit | dataPermissions}) != rcOK {
        t.Fatal("could not allocate the guest memory file")
    }

    base := m.word(mediaCount)
    buffer := base + page - wordBytes

    m.write(buffer, []byte(content))
    m.write(mediaOutput, []byte(replacement))
    m.words(mediaInfo, mediaEmpty, mmioMEM, nullPointer, mediaEmpty, len(content), buffer)

    h := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadWrite)

    if h == nullHandle || m.dosSetMem(params{base + page, page, readAccess}) != rcOK ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(content)) != mmioError ||
        string(m.read(buffer, len(content))) != content {
        t.Fatal("partial write to a protected file")
    }

    if m.dosSetMem(params{base + page, page, dataPermissions}) != rcOK ||
        callOrdinal(t, m, mediaWrite, h, lastWord, len(content)) != mmioError ||
        callOrdinal(t, m, mediaRead, h, lastWord, len(content)) != mmioError ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, mediaInvalidSize) != mmioError ||
        callOrdinal(t, m, mediaRead, h, mediaOutput, mediaInvalidSize) != mmioError ||
        callOrdinal(t, m, mediaWrite, h, mediaOutput, len(content)) != len(content) ||
        string(m.read(buffer, len(content))) != replacement {
        t.Fatal("an invalid caller buffer or signed length changed the cursor")
    }
}

// TestMMIOMIDIHeaderLength compares both representations with mmioGetHeader.
// The fixture uses exactly one SMF track at 96 ticks per quarter note.
func TestMMIOMIDIHeaderLength(t *testing.T) {
    const (
        rawSize  = 14                            // SMF MThd, length, format, track count and division.
        nonzero  = 1                             // Reserved query arguments must be zero.
        lastWord = rasterPage + page - wordBytes // A LONG would cross the page.
    )

    raw := quarterNoteSMF()
    translated := []byte{
        30, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0, // Packed MMMIDIHEADER prefix.
        'M', 'T', 'h', 'd', 6, 0, 0, 0, 0, 0, 1, 0, 96, 0, // Native field order.
        0, 0, 0, 0, // No additional data.
    }

    m := newAPIMachine(t)

    m.write(mediaData, raw)
    m.words(mediaInfo, mediaEmpty, mmioMIDI, nullPointer, mediaEmpty, len(raw), mediaData)

    for _, translate := range []int{
        mmioNoTranslation,
        mmioTranslateHeader,
        mmioTranslateData,
        mmioTranslateData | mmioTranslateHeader,
    } {
        want := raw[:rawSize]
        data := raw

        if translate & mmioTranslateHeader != 0 {
            want = translated
        }

        if translate & mmioTranslateData != 0 {
            data = []byte{0x90, 69, 100} // The first translated event plays A4.
        }

        m.words(mediaTranslate, translate, mmioMEM)
        m.words(mediaCount, mediaMarker)

        h := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadOnly)

        if h == nullHandle || callOrdinal(t, m, mediaWrite, h, mediaOutput, len(want)) != mmioError ||
            callOrdinal(t, m, mediaQuery, h, mediaCount, nonzero, mmioReserved) != mmioBadParameter ||
            callOrdinal(t, m, mediaQuery, h, mediaCount, mmioReserved, nonzero) != mmioBadParameter ||
            callOrdinal(t, m, mediaQuery, h, nullPointer) != mmioBadParameter ||
            callOrdinal(t, m, mediaQuery, h, lastWord) != mmioBadParameter ||
            m.word(mediaCount) != mediaMarker {
            t.Fatal("invalid header query changed the caller's byte count")
        }

        if callOrdinal(t, m, mediaGet, h, mediaOutput, mediaInvalidSize, mediaCount) != mmioBadLength ||
            callOrdinal(t, m, mediaGet, h, mediaOutput, len(want), mediaCount, nonzero) != mmioBadParameter ||
            callOrdinal(t, m, mediaGet, h, lastWord, len(want), mediaCount) != mmioBadParameter ||
            m.word(mediaCount) != mediaMarker {
            t.Fatal("invalid header request changed the caller's byte count")
        }

        if callOrdinal(t, m, mediaQuery, h, mediaCount, mmioReserved, mmioReserved) != rcOK ||
            m.word(mediaCount) != len(want) {
            t.Fatalf("wrong header length %d for translation %x", m.word(mediaCount), translate)
        }

        m.words(mediaCount, mediaMarker)

        if callOrdinal(t, m, mediaGet, h, mediaOutput, len(want), mediaCount) != rcOK ||
            m.word(mediaCount) != len(want) || !bytes.Equal(m.read(mediaOutput, len(want)), want) ||
            callOrdinal(t, m, mediaRead, h, mediaOutput, len(data)) != len(data) ||
            !bytes.Equal(m.read(mediaOutput, len(data)), data) {
            t.Fatal("header query and read disagree or consumed stream data")
        }

        if callOrdinal(t, m, mediaClose, h) != rcOK ||
            callOrdinal(t, m, mediaQuery, h, mediaCount) != mmioBadHandle {
            t.Fatal("closed MIDI stream still answers header queries")
        }
    }
}

// TestMMIOMemoryRelease proves a stale handle cannot write through a reused
// allocation while a separately opened MIDI snapshot retains its own bytes.
func TestMMIOMemoryRelease(t *testing.T) {
    const (
        prefix = wordBytes // The memory file need not start at the allocation base.
        flags  = pagCommit | dataPermissions
    )

    raw := quarterNoteSMF()
    m := newAPIMachine(t)

    if m.dosAllocMem(params{mediaCount, page, flags}) != rcOK {
        t.Fatal("could not allocate the shared guest buffer")
    }

    base := m.word(mediaCount)
    at := base + prefix

    m.write(at, raw)
    m.words(mediaInfo, mediaEmpty, mmioMEM, nullPointer, mediaEmpty, len(raw), at)

    writer := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadWrite)

    m.words(mediaInfo, mediaEmpty, mmioMIDI)
    m.words(mediaTranslate, mmioNoTranslation, mmioMEM)

    reader := callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadOnly)

    if writer == nullHandle || reader == nullHandle || m.dosFreeMem(params{base}) != rcOK ||
        m.dosAllocMem(params{mediaCount, page, flags}) != rcOK || m.word(mediaCount) != base {
        t.Fatal("could not reproduce guest address reuse")
    }

    m.words(at, mediaMarker)

    if callOrdinal(t, m, mediaWrite, writer, mediaOutput, len(raw)) != mmioError ||
        m.word(at) != mediaMarker || callOrdinal(t, m, mediaRead, reader, mediaOutput, len(raw)) != len(raw) ||
        !bytes.Equal(m.read(mediaOutput, len(raw)), raw) {
        t.Fatal("guest address reuse kept a stale writer or invalidated a private copy")
    }
}

// TestMMIOUnsupportedOpen rejects unsupported procedures and ambiguous
// access modes before allocating a handle or accessing a guest filename.
func TestMMIOUnsupportedOpen(t *testing.T) {
    const (
        wave        = 0x45564157 // FOURCC WAVE, currently outside this MMIO subset.
        lastWord    = rasterPage + page - wordBytes
        unsupported = 0x80000000 // Undefined translation flag.
    )

    m := newAPIMachine(t)
    raw := quarterNoteSMF()

    m.write(mediaData, raw)
    m.words(mediaInfo, mediaEmpty, mmioMEM, nullPointer, mediaEmpty, len(raw), mediaData)

    if callOrdinal(t, m, mediaOpen, nullPointer, lastWord, mmioReadWrite) != nullHandle ||
        callOrdinal(t, m, mediaOpen, mediaData, mediaInfo, mmioReadWrite) != nullHandle {
        t.Fatal("accepted a truncated MMIOINFO or a named MEM file")
    }

    for _, flags := range []int{
        mmioReadOnly | mmioWriteOnly,
        mmioReadOnly | mmioReadWrite,
        mmioWriteOnly | mmioReadWrite,
        mmioCreate | mmioReadWrite,
        mmioAppend | mmioWriteOnly,
        mmioDelete,
    } {
        if callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, flags) != nullHandle {
            t.Fatalf("accepted unsupported access flags %x", flags)
        }
    }

    for _, field := range []struct{ address, value int }{
        {mediaFormat, wave},
        {mediaCallback, mediaData},
        {mediaCapacity, maxFile + 1},
        {mediaBuffer, lastWord},
        {mediaGrowth, page},
        {mediaEOF, len(raw) + 1},
        {mediaTranslate, mmioTranslateHeader},
        {mediaChild, mmioMEM},
    } {
        previous := m.word(field.address)

        m.words(field.address, field.value)

        if callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadWrite) != nullHandle {
            t.Fatalf("accepted invalid MEM field at offset %d", field.address - mediaInfo)
        }

        m.words(field.address, previous)
    }

    m.words(mediaInfo, mediaEmpty, mmioMIDI)
    m.words(mediaTranslate, unsupported, mmioMEM)

    if callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadOnly) != nullHandle {
        t.Fatal("accepted an unknown MIDI translation")
    }

    m.words(mediaTranslate, mmioNoTranslation, mmioMEM)

    if callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadWrite) != nullHandle ||
        callOrdinal(t, m, mediaOpen, nullPointer, mediaInfo, mmioReadOnly | mmioDelete) != nullHandle ||
        len(m.streams) != 0 || !bytes.Equal(m.read(mediaData, len(raw)), raw) {
        t.Fatal("unsupported open changed caller data or retained an association")
    }
}
