package pm

import (
    "bytes"
    "slices"
    "testing"
)

// testWave constructs a mono, unsigned PCM WAVE with a padded unknown
// subchunk. Even a one-sample fixture tests RIFF alignment twice.
func testWave(pcm []byte) []byte {
    const (
        formatLength = 16 // Bytes in a PCM format chunk.
        stride       = 1  // One unsigned byte per mono frame.
        pad          = 0  // Alignment byte excluded from the chunk size.
        alignment    = 2  // Each chunk starts on a word boundary.
    )

    body := []byte("WAVEJUNK\x01\x00\x00\x00X\x00fmt ")
    body = le.AppendUint32(body, formatLength)
    body = le.AppendUint16(body, audioPCM)
    body = le.AppendUint16(body, audioMono)
    body = le.AppendUint32(body, minAudioRate)
    body = le.AppendUint32(body, minAudioRate * stride)
    body = le.AppendUint16(body, stride)
    body = le.AppendUint16(body, byteBits)
    body = append(body, "data"...)
    body = le.AppendUint32(body, uint32(len(pcm)))
    body = append(body, pcm...)

    if len(pcm) % alignment != 0 {
        body = append(body, pad)
    }

    header := le.AppendUint32([]byte("RIFF"), uint32(len(body)))

    return append(header, body...)
}

// TestReadWave checks the unsigned chunk bounds and snapshot ownership.
func TestReadWave(t *testing.T) {
    const (
        riffSize    = 4          // RIFF.ckSize follows the container FourCC.
        headerBytes = 8          // FourCC and DWORD length.
        junkSize    = 16         // After the RIFF header, WAVE and JUNK tags.
        unbounded   = 0xffffffff // Largest unsigned RIFF size, larger than the file.
        trailingPad = 1          // The odd sample count requires a pad byte.
    )

    samples := []byte{0, 128, 255}
    raw := testWave(samples)
    wave, ok := readWave(raw)

    if !ok || wave.channels != audioMono || wave.rate != minAudioRate || wave.bits != byteBits {
        t.Fatal("rejected PCM with aligned unknown chunk")
    }

    for end := range raw {
        if _, valid := readWave(raw[:end]); valid {
            t.Fatalf("accepted truncation at %d", end)
        }
    }

    short := bytes.Clone(raw[:len(raw) - trailingPad])

    le.PutUint32(short[riffSize:], uint32(len(short) - headerBytes))

    if _, valid := readWave(short); valid {
        t.Fatal("accepted a data chunk missing its alignment byte")
    }

    le.PutUint32(raw[junkSize:], unbounded)

    if _, valid := readWave(raw); valid {
        t.Fatal("accepted overflowing chunk length")
    }

    clear(raw)

    if !bytes.Equal(wave.data, samples) {
        t.Fatal("the decoded data still points into a mutable guest file")
    }
}

// TestMCIStrings verifies quoted paths, device isolation and the ordering
// of play, supersede, stop and close notifications through the MDM ordinal.
func TestMCIStrings(t *testing.T) {
    const (
        entry       = "MDM.2" // mciSendString
        input       = rasterPage
        capacity    = 128 // Scratch room for commands and the response.
        response    = input + capacity
        tag         = 0xbeef     // A USHORT user parameter with the high bit set.
        marker      = 0xabababab // Detect excess writes after the terminating NUL.
        nulByte     = 0          // Expected empty response.
        packetCount = 1          // All three input samples fit in the first mixer packet.
        open        = "OPEN \"C:\\My sound.wav\" ALIAS Tone shareable wait"
    )

    m := newAPIMachine(t)

    m.sound.resetMixer()

    if _, err := m.Drive.Put("MY SOUND.WAV", testWave([]byte{0, 128, 255})); err != nil {
        t.Fatal(err)
    }

    send := func(line string, expected int) {
        t.Helper()

        m.putText(input, line, capacity)
        m.words(response, marker)

        if got := callOrdinal(t, m, entry, input, response, capacity, m.clientHWND, tag); got != expected {
            t.Fatalf("command %q returned %#x, expected %#x", line, got, expected)
        }

        if expected == rcOK && (m.read(response, 1)[0] != nulByte ||
            m.word(response) >> byteBits != marker >> byteBits) {
            t.Fatalf("bad response for %q", line)
        }
    }

    send("open \"bad name", mciMissingParameter)
    send("open missing.wav alias Tone", mciInvalidDevice)
    send(open, rcOK)
    send(open, mciAlreadyOpen)
    send("cue wrong output", mciInvalidDevice)
    send("cue TONE output wait", rcOK)
    send("play tone repeat", mciInvalidFlag)
    send("play tone wait notify", mciInvalidFlag)
    send("play Tone notify", rcOK)

    packets := m.TakeAudio()

    //unsigned 8-bit PCM values 0, 128 and 255 become signed samples scaled by 256 in both channels
    expected := []int16{-32768, -32768, 0, 0, 32512, 32512}

    if len(m.queue) != 0 || len(packets) != packetCount || !slices.Equal(packets[0].Samples, expected) {
        t.Fatal("incorrect stereo expansion or early notification")
    }

    send("play tone notify", rcOK)
    send("stop tone", rcOK)
    send("close tone", rcOK)
    send("play tone", mciInvalidDevice)

    want := []event{
        {m.clientHWND, mmMCINotify, tag << wordBits | mciNotifySuperseded, waveDevice | mciPlay << wordBits},
        {m.clientHWND, mmMCINotify, tag << wordBits | mciNotifyAborted, waveDevice | mciPlay << wordBits},
    }

    if !slices.Equal(queuedEvents(m.queue), want) || m.AudioReady() || m.element.alias != "" {
        t.Fatalf("unexpected completion or leaked device: %v", m.queue)
    }
}
