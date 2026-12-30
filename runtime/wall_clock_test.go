package pm

import (
    "bytes"
    "testing"
    "time"
)

// TestWallClock changes a single guest's calendar and signed time zone.
// A malformed date must leave the current offset and guest zone intact.
func TestWallClock(t *testing.T) {
    const (
        input        = rasterPage
        output       = input + 16 // Separate scratch fields for two packed DATETIME records.
        date         = 4          // Day through weekday follow four clock fields.
        month        = date + 1
        invalidMonth = 13
    )

    m := newAPIMachine(t)
    other := newAPIMachine(t)
    origin := m.timerOrigin

    //Tuesday, February 29, 2000 at 13:17:11.25, UTC+1 (-60 minutes west)
    stamp := []byte{13, 17, 11, 25, 29, 2, 0xd0, 0x07, 0xc4, 0xff, 2}

    m.write(input, stamp)

    if callOrdinal(t, m, "DOSCALLS.292", input) != rcOK || callOrdinal(t, m, "DOSCALLS.230", output) != rcOK {
        t.Fatal("could not set and read the guest clock")
    }

    got := m.read(output, len(stamp))

    if !bytes.Equal(got[date:], stamp[date:]) || got[0] != stamp[0] || got[1] != stamp[1] ||
        !origin.Equal(m.timerOrigin) || other.wallClock != (guestWallClock{}) {
        t.Fatalf("date, zone or clock isolation mismatch %x", got)
    }

    before := m.wallClock
    now := time.Now()

    m.write(input + month, []byte{invalidMonth})

    if m.dosSetDateTime(params{input}) != rcTimerDateTime || m.wallClock != before ||
        !other.wallClock.at(now).Equal(now) {
        t.Fatal("a malformed clock setting escaped its guest or altered the previous value")
    }
}
