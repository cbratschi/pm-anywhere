package pm

import "testing"

// TestFileHandleModes checks that a duplicated stream starts with the
// current flags but subsequent changes belong to the individual handle.
func TestFileHandleModes(t *testing.T) {
    const (
        duplicate     = 0xffffffff // DosDupHandle chooses the next free slot.
        legacyRequest = 0x0000ffff // Zero-extended 16-bit HFILE requests a free slot too.
        original      = rasterPage
        copySlot      = original + dwordBytes
        state         = copySlot + dwordBytes
        selected      = pipeNoInherit | openNoCache
        changed       = openFailOnError
    )

    m := newAPIMachine(t)

    m.words(original, legacyRequest, duplicate)

    if m.dosDupHandle(params{stdoutHandle, original}) != rcOK {
        t.Fatal("could not save standard output")
    }

    handle := m.word(original)

    if callOrdinal(t, m, "DOSCALLS.221", handle, selected) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.260", handle, copySlot) != rcOK ||
        m.dosSetFHState(params{handle, changed}) != rcOK {
        t.Fatal("failed to duplicate handle state")
    }

    copied := m.word(copySlot)

    if handle == copied || callOrdinal(t, m, "DOSCALLS.276", copied, state) != rcOK ||
        m.word(state) & fileStateMask != selected || m.dosQueryFHState(params{handle, state}) != rcOK ||
        m.word(state) & fileStateMask != changed || m.dosClose(params{handle}) != rcOK ||
        m.dosSetFHState(params{handle, selected}) != rcInvalidHandle {
        t.Fatal("setting flags changed another descriptor or resurrected a closed one")
    }

    m.words(original, duplicate)

    if m.dosDupHandle(params{stderrHandle, original}) != rcOK || m.word(original) != handle ||
        m.dosQueryFHState(params{handle, state}) != rcOK || m.word(state) & fileStateMask != 0 {
        t.Fatal("reused handle inherited stale flags")
    }
}

// TestNegativeSeek checks an append stream probing the last byte of an
// empty file. Both pointer APIs must preserve the handle and result buffer.
func TestNegativeSeek(t *testing.T) {
    const (
        seek       = "DOSCALLS.256" // DosSetFilePtr.
        seekLong   = "DOSCALLS.988" // DosSetFilePtrL.
        lastByte   = dwordMask      // Signed displacement of -1 from EOF.
        signExtend = dwordMask      // High word of the signed LONGLONG argument.
        output     = rasterPage
        untouched  = 0xabcdefff // Distinct from a valid file position.
        beginning  = 0
    )

    m := newAPIMachine(t)
    rc, handle, _ := m.Drive.open("EMPTY.LOG", openActionCreateIfNew, openAccessReadWrite)

    if rc != rcOK {
        t.Fatal(rc)
    }

    m.words(output, untouched, untouched)

    if callOrdinal(t, m, seek, handle, lastByte, seekFromEnd, output) != rcNegativeSeek ||
        callOrdinal(t, m, seekLong, handle, lastByte, signExtend, seekFromEnd, output) != rcNegativeSeek ||
        m.word(output) != untouched || m.word(output + dwordBytes) != untouched ||
        m.Drive.handles[handle].pos != beginning {
        t.Fatal("a seek before the first byte changed the offset or returned the wrong error")
    }
}

// TestWriteVerification checks process isolation, invalid switches and the
// readback of a binary write whose returned byte count overlaps its source.
func TestWriteVerification(t *testing.T) {
    const (
        set     = "DOSCALLS.210" // DosSetVerify.
        query   = "DOSCALLS.225" // DosQueryVerify.
        invalid = 2              // Outside the two documented switch values.
        path    = "VERIFY.DAT"
        data    = "A\x00\xffB" // Exactly one ULONG, overwritten by the transfer count.
        input   = rasterPage
        output  = input + dwordBytes
    )

    m := newAPIMachine(t)
    other := newAPIMachine(t)

    if callOrdinal(t, m, set, pmTrue) != rcOK || callOrdinal(t, m, set, invalid) != rcInvalidVerifySwitch ||
        callOrdinal(t, m, query, output) != rcOK || m.word(output) != pmTrue ||
        callOrdinal(t, other, query, output) != rcOK || other.word(output) != pmFalse {
        t.Fatal("invalid switch or another process changed write verification")
    }

    if callOrdinal(t, m, query, nullPointer) != rcInvalidAddress {
        t.Fatal("accepted a null verification output")
    }

    rc, handle, _ := m.Drive.open(path, openActionCreateIfNew, openAccessReadWrite)

    if rc != rcOK {
        t.Fatal(rc)
    }

    m.write(input, []byte(data))

    if m.dosWrite(params{handle, input, len(data), input}) != rcOK || m.word(input) != len(data) {
        t.Fatal("failed to verify a write before returning its count")
    }

    stored, err := m.Drive.CopyFile(path)

    if err != nil || string(stored) != data || m.verifyFileWrite(input, stored) {
        t.Fatalf("readback failed to distinguish the saved data from the count: %x, %v", stored, err)
    }

    if callOrdinal(t, m, set, pmFalse) != rcOK || m.process.verifyWrites {
        t.Fatal("could not disable verification")
    }
}

// TestFileHandleAliases checks the position shared by two file handles,
// separate descriptor flags and the final close of a writable file.
func TestFileHandleAliases(t *testing.T) {
    const (
        path      = "ALIAS.DAT"
        text      = "abc"
        first     = "a"
        rewind    = 0 // Byte offset of the first character.
        slot      = rasterPage
        count     = slot + dwordBytes
        data      = count + dwordBytes
        duplicate = 0xffffffff // Ask DosDupHandle to allocate a new slot.
    )

    m := newAPIMachine(t)
    closed := []string{}

    m.Drive.OutputClosed = func(name string) {
        closed = append(closed, name)
    }

    rc, original, _ := m.Drive.open(path, openActionCreateIfNew, openAccessReadWrite)

    if rc != rcOK {
        t.Fatal(rc)
    }

    m.write(data, []byte(text))
    m.words(slot, duplicate)

    if m.dosSetFHState(params{original, pipeNoInherit}) != rcOK ||
        m.dosDupHandle(params{original, slot}) != rcOK {
        t.Fatal("duplicate writable file")
    }

    alias := m.word(slot)

    if alias == original || alias == duplicate ||
        m.dosQueryFHState(params{alias, slot}) != rcOK || m.word(slot) & pipeNoInherit == 0 ||
        m.dosSetFHState(params{alias, openNoCache}) != rcOK ||
        m.dosQueryFHState(params{original, slot}) != rcOK || m.word(slot) & pipeNoInherit == 0 {
        t.Fatal("file aliases lost independent handle flags")
    }

    if m.dosWrite(params{original, data, len(first), count}) != rcOK ||
        m.dosClose(params{original}) != rcOK || len(closed) != 0 {
        t.Fatal("closing the first alias reported a completed file")
    }

    if m.dosWrite(params{alias, data + len(first), len(text) - len(first), count}) != rcOK ||
        m.dosSetFilePtr(params{alias, rewind, seekFromStart, count}) != rcOK ||
        m.dosRead(params{alias, data, len(text), count}) != rcOK ||
        m.word(count) != len(text) || string(m.read(data, len(text))) != text {
        t.Fatal("file aliases lost their shared position or data")
    }

    if m.dosClose(params{alias}) != rcOK || len(closed) != 1 || closed[0] != "C:\\" + path {
        t.Fatal("final close notifications", closed)
    }
}

// TestFileHandleRedirect verifies EMX-style explicit destinations, including
// redirecting standard output while retaining an independent console handle.
func TestFileHandleRedirect(t *testing.T) {
    const (
        path    = "OUT.TXT"
        saved   = initialFileLimit - 1 // Highest valid descriptor before DosSetRelMaxFH.
        slot    = rasterPage
        actual  = slot + dwordBytes
        data    = actual + dwordBytes
        screen  = "console"
        content = "file"
    )

    m := newAPIMachine(t)
    rc, file, _ := m.Drive.open(path, openActionCreateIfNew, openAccessReadWrite)

    if rc != rcOK {
        t.Fatal(rc)
    }

    m.words(slot, saved)

    if m.dosDupHandle(params{stdoutHandle, slot}) != rcOK || m.word(slot) != saved {
        t.Fatal("save standard output")
    }

    m.words(slot, stdoutHandle)

    if m.dosDupHandle(params{file, slot}) != rcOK || m.dosClose(params{file}) != rcOK {
        t.Fatal("redirect standard output")
    }

    m.write(data, []byte(content + screen))

    if m.dosWrite(params{stdoutHandle, data, len(content), actual}) != rcOK ||
        m.dosWrite(params{saved, data + len(content), len(screen), actual}) != rcOK ||
        m.Console() != screen {
        t.Fatal("saved output did not reach the console")
    }

    m.words(slot, initialFileLimit)

    if m.dosDupHandle(params{saved, slot}) != rcInvalidHandle ||
        m.dosDupHandle(params{saved, nullPointer}) != rcInvalidAddress {
        t.Fatal("accepted invalid destination or pointer")
    }

    m.words(slot, stdoutHandle)

    if m.dosDupHandle(params{saved, slot}) != rcOK || m.dosClose(params{saved}) != rcOK ||
        m.dosWrite(params{stdoutHandle, data, len(content), actual}) != rcOK ||
        m.Console() != screen + content {
        t.Fatal("could not restore standard output")
    }

    got, err := m.Drive.CopyFile(path)

    if err != nil || string(got) != content {
        t.Fatalf("redirected bytes %q, error %v", got, err)
    }
}
