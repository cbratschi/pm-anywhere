package midi

import (
    "bytes"
    "encoding/binary"
    "math"
    "slices"
    "testing"
)

// unity leaves the rendered amplitude unchanged.
const unity = 1

// quarterFrames is the number of sample frames per quarter note at 120 BPM.
const quarterFrames = Rate / 2

// testFile joins small synthetic, independent SMF tracks at 96 PPQN.
// A format-one timing track may change the tempo of the other tracks.
func testFile(tracks ...[]byte) []byte {
    format := uint16(formatParallel)

    if len(tracks) == singleTrack {
        format = formatSingle
    }

    out := binary.BigEndian.AppendUint32([]byte("MThd"), headerBody)
    out = binary.BigEndian.AppendUint16(out, format)
    out = binary.BigEndian.AppendUint16(out, uint16(len(tracks)))
    out = binary.BigEndian.AppendUint16(out, defaultClocks)

    for _, track := range tracks {
        out = append(out, "MTrk"...)
        out = binary.BigEndian.AppendUint32(out, uint32(len(track)))
        out = append(out, track...)
    }

    return out
}

// TestTranslateTempo verifies simultaneous tracks, running status, timing
// compression and a tempo change from 120 to 60 BPM after one quarter note.
func TestTranslateTempo(t *testing.T) {
    raw := testFile(
        []byte{
            96, 0xff, 0x51, 3, 0x0f, 0x42, 0x40,
            96, 0xff, 0x2f, 0,
        },
        []byte{
            0, 0x90, 69, 100,
            96, 69, 0,
            0, 72, 110,
            96, 72, 0,
            0, 0xff, 0x2f, 0,
        },
    )
    expected := []byte{
        0x90, 69, 100,
        0xf0, 0, 0, 0x3a, 96, 0xf7,
        0x90, 69, 0,
        0x90, 72, 110,
        0xf0, 0, 0, 0x3a, 1, 64, 1, 0xf7,
        0x90, 72, 0,
    }

    stream, ok := Translate(raw)

    if !ok || !bytes.Equal(stream, expected) {
        t.Fatalf("translated timing: %x", stream)
    }

    player, ok := New(stream, false)

    if !ok || player.duration != quarterFrames + Rate {
        t.Fatal("the second quarter did not last one second")
    }

    if got := player.Render(2 * Rate, unity); len(got) != (quarterFrames + Rate) * stereo {
        t.Fatal("playback continued past the end of the score")
    }
}

// TestPlayerStereoAndLoop checks a silent pickup, left-only note, pan
// change and a hard stop. Chunked playback and a loop must be repeatable.
func TestPlayerStereoAndLoop(t *testing.T) {
    const (
        cycle = 4 * quarterFrames // Four quarter notes make up one loop.
        mute  = 0
    )

    stream, ok := Translate(testFile([]byte{
        0, 0xb0, 10, 0,
        96, 0x90, 69, 110,
        96, 0xb0, 10, 127,
        96, 0xb0, 120, 0,
        96, 0xff, 0x2f, 0,
    }))

    if !ok {
        t.Fatal("invalid synthetic score")
    }

    player, ok := New(stream, true)

    if !ok {
        t.Fatal("translated score did not open")
    }

    first := player.Render(cycle, unity)
    second := append(player.Render(quarterFrames, unity), player.Render(cycle - quarterFrames, unity)...)

    if !slices.Equal(first, second) {
        t.Fatal("loop or chunk boundary changed the audio")
    }

    var left, right bool

    for i := range cycle {
        l, r := first[i * stereo], first[i * stereo + 1]

        switch {
            case i < quarterFrames || i >= cycle - quarterFrames:
                if l != 0 || r != 0 {
                    t.Fatal("unexpected sound before the note or after All Sound Off")
                }

            case i < 2 * quarterFrames:
                if r != 0 {
                    t.Fatal("hard-left note reached the right output")
                }

                left = left || l != 0

            default:
                if l != 0 {
                    t.Fatal("hard-right note reached the left output")
                }

                right = right || r != 0
        }
    }

    if !left || !right || !silent(player.Render(cycle, mute)) {
        t.Fatal("missing left or right samples or failed mute")
    }
}

// silent identifies a PCM buffer with no signal on either channel.
func silent(samples []int16) bool {
    return !slices.ContainsFunc(samples, func(value int16) bool { return value != 0 })
}

// TestRejectInvalidScores prevents truncated, invalid and excessive event
// sequences from opening a player or growing an unbounded output queue.
func TestRejectInvalidScores(t *testing.T) {
    tracks := [][]byte{
        {0, 60, 64},
        {0, 0x90, 128, 1},
        {0, 0xff, 0x51, 3, 0, 0, 0},
        {0, 0x90, 60, 100},
        {0, 0xf0, 127},
        {0x80, 0x80, 0x80, 0x80, 0, 0xff, 0x2f, 0},
        {0xff, 0xff, 0xff, 0x7f, 0xff, 0x2f, 0},
    }

    for _, track := range tracks {
        if _, ok := Translate(testFile(track)); ok {
            t.Fatalf("accepted malformed track %x", track)
        }
    }

    for _, stream := range [][]byte{nil, {0x90, 60}, {0xf0, 0}, {0x90, 60, 100}, {0xf8}} {
        if _, ok := New(stream, true); ok {
            t.Fatalf("accepted empty or malformed playlist %x", stream)
        }
    }
}

// TestVoiceReuse verifies that idle channels drop out of the mix and a
// later note can restart in the first free slot, even after a rewind.
func TestVoiceReuse(t *testing.T) {
    const (
        sections  = 3 // Two notes together, silence and a final solo.
        solo      = 1
        overdrive = 2 // Exercise saturation beyond both ends of the PCM range.
    )

    stream, ok := Translate(testFile([]byte{
        0, 0x90, 60, 127,
        0, 0x91, 64, 127,
        96, 0xb0, 120, 0,
        0, 0xb1, 120, 0,
        96, 0x92, 67, 120,
        96, 0xff, 0x2f, 0,
    }))

    if !ok {
        t.Fatal("invalid synthetic score")
    }

    player, ok := New(stream, false)

    if !ok {
        t.Fatal("could not open three-channel playlist")
    }

    chord := player.Render(quarterFrames, unity)
    gap := player.Render(quarterFrames, unity)
    last := player.Render(quarterFrames, unity)

    if silent(chord) || !silent(gap) || silent(last) || player.voiceLimit != solo {
        t.Fatal("idle voices changed the chord, rest or final note")
    }

    player.Rewind()

    expected := slices.Concat(chord, gap, last)
    actual := player.Render(sections * quarterFrames, unity)

    if !slices.Equal(actual, expected) {
        t.Fatal("the playback buffer size changed the mix")
    }

    if pcmSample(overdrive * math.MinInt16) != math.MinInt16 ||
        pcmSample(overdrive * math.MaxInt16) != math.MaxInt16 {
        t.Fatal("overdriven samples wrapped around")
    }
}
