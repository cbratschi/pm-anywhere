package pm

import (
    "bytes"
    "testing"
)

// TestQueryQueueInfo checks the 32-bit MQINFO layout and the live count in guest memory.
// Neither a failed query nor a successful one may consume a queued event.
func TestQueryQueueInfo(t *testing.T) {
    const (
        query = "PMWIN.824"                    // WinQueryQueueInfo.
        size  = 20                             // OS/2 Toolkit MQINFO, in bytes.
        guard = 0x13572468                     // Detect writes past pReserved or into a short buffer.
        qmsg  = rasterPage + size + dwordBytes // Leave the guard behind MQINFO intact.
    )

    m := newAPIMachine(t)

    m.post(event{m.clientHWND, wmButton2Down})
    m.post(event{m.clientHWND, wmButton2Up})
    m.words(rasterPage, guard)
    m.words(rasterPage + size, guard)

    if callOrdinal(t, m, query, nullHandle, rasterPage, size) != pmFalse ||
        callOrdinal(t, m, query, pmQueue, nullPointer, size) != pmFalse ||
        callOrdinal(t, m, query, pmQueue, rasterPage, size - 1) != pmFalse ||
        m.word(rasterPage) != guard {
        t.Fatal("invalid queue query succeeded or wrote to the destination")
    }

    if callOrdinal(t, m, query, pmQueue, rasterPage, size + dwordBytes) != pmTrue {
        t.Fatal("querying a populated message queue failed")
    }

    //independent little-endian fixture with the session PID, TID, and two button messages
    want := []byte{
        20, 0, 0, 0, // cb
        1, 0, 0, 0, // pid
        1, 0, 0, 0, // tid
        2, 0, 0, 0, // cmsgs
        0, 0, 0, 0, // pReserved
    }
    got := m.read(rasterPage, size)

    if !bytes.Equal(got, want) || m.word(rasterPage + size) != guard {
        t.Fatalf("MQINFO or buffer boundary changed, got % x", got)
    }

    if m.nextMessage(params{nullHandle, qmsg}, true) != pmTrue ||
        m.word(qmsg + dwordBytes) != wmButton2Down {
        t.Fatal("querying the queue consumed the first message")
    }

    const countOffset = 12 // MQINFO.cmsgs follows cb, pid, and tid.

    if callOrdinal(t, m, query, pmQueue, rasterPage, size) != pmTrue ||
        m.word(rasterPage + countOffset) != 1 {
        t.Fatal("MQINFO did not reflect removal of the first message")
    }
}
