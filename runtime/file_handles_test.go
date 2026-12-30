package pm

import "testing"

// TestFileHandleModes checks that a duplicated stream starts with the
// current flags but subsequent changes belong to the individual handle.
func TestFileHandleModes(t *testing.T) {
    const (
        duplicate = 0xffffffff // DosDupHandle chooses the next free slot.
        original  = rasterPage
        copySlot  = original + dwordBytes
        state     = copySlot + dwordBytes
        selected  = pipeNoInherit | openNoCache
        changed   = openFailOnError
    )

    m := newAPIMachine(t)

    m.words(original, duplicate, duplicate)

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
