package pm

import (
    "bytes"
    "slices"
    "testing"
    "time"
)

// quarterNoteSMF returns a format-zero SMF at 96 ticks per quarter with
// A4 sounding for one quarter at the default tempo.
func quarterNoteSMF() []byte {
    return []byte{
        'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 0, 0, 1, 0, 96,
        'M', 'T', 'r', 'k', 0, 0, 0, 12,
        0, 0x90, 69, 100, 96, 0x80, 69, 0, 0, 0xff, 0x2f, 0,
    }
}

// TestMIDIStream opens a read-only MMIO memory element, translates one
// quarter note and feeds it to the same playlist ABI as an OS/2 program.
func TestMIDIStream(t *testing.T) {
    const (
        open          = "MMIO.27"
        read          = "MMIO.28"
        header        = "MMIO.77"
        closeFile     = "MMIO.32"
        command       = "MDM.1"              // mciSendCommand
        info          = rasterPage           // MMIOINFO, through fccChildIOProc.
        translate     = info + 16 * dwordBytes // MMIOINFO.ulTranslate.
        endOfFile     = 0                    // mmioRead returns zero when all bytes have been read.
        raw           = info + 18 * dwordBytes
        out           = raw + 64 // Scratch room for one short test file.
        size          = out + midiTranslatedHeader
        stream        = size + dwordBytes
        playlist      = stream + 64             // Space for translated events.
        block         = playlist + 8 * dwordBytes // Two playlist instructions.
        openPlaylist  = 0x0800                  // MCI_OPEN_PLAYLIST
        requestNotify = 0x0001                  // MCI_NOTIFY
        fromStart     = 0x0004                  // MCI_FROM with ulFrom set to zero.
        tag           = 0xa17e                  // Nonzero USHORT to verify the word order of mp1.
        from          = 0                       // Position in the first DATA operation.
        notice        = 0x0500                  // MM_MCINOTIFY
        eventSize     = 3                       // A channel note message carries two data bytes.
        operationData = 0
        operationExit = 5
        empty         = 0                              // No operand or reserved field.
        outputRate    = 44100                          // Virtual sequencer frames per second.
        duration      = time.Second / 2                // One quarter at the SMF default of 120 BPM.
        maxRefills    = int(duration / outputPeriod) + 1 // Include the completion callback.
    )

    //SMF type zero, 96 ticks per quarter, A4 for exactly one quarter
    file := quarterNoteSMF()
    expected := []byte{0x90, 69, 100, 0xf0, 0, 0, 0x3a, 96, 0xf7, 0x80, 69, 0}

    m := newAPIMachine(t)

    m.sound.resetMixer()
    m.write(raw, file)
    m.words(info, empty, mmioMIDI, nullPointer, empty, len(file), raw)
    m.words(translate, mmioTranslateData | mmioTranslateHeader, mmioMEM)

    handle := callOrdinal(t, m, open, nullPointer, info, mmioReadOnly)

    if handle == nullHandle ||
        callOrdinal(t, m, header, handle, out, midiTranslatedHeader - 1, size) != mmioBadLength ||
        callOrdinal(t, m, header, handle, out, midiTranslatedHeader, size) != rcOK ||
        m.word(size) != midiTranslatedHeader || m.word(out) != midiTranslatedHeader ||
        !bytes.Equal(m.read(out + midiHeaderOffset, len(midiHeaderTag)), []byte(midiHeaderTag)) {
        t.Fatal("missing or malformed MMMIDIHEADER")
    }

    m.write(raw, make([]byte, len(file)))

    remainder := len(expected) - eventSize

    if callOrdinal(t, m, read, handle, stream, eventSize) != eventSize ||
        callOrdinal(t, m, read, handle, stream + eventSize, len(expected)) != remainder ||
        !bytes.Equal(m.read(stream, len(expected)), expected) ||
        callOrdinal(t, m, read, handle, stream, eventSize) != endOfFile ||
        callOrdinal(t, m, closeFile, handle) != rcOK ||
        callOrdinal(t, m, read, handle, stream, eventSize) != mmioError {
        t.Fatal("translated MIDI stream did not preserve note timing, position or lifetime")
    }

    m.words(playlist, operationData, stream, len(expected), empty, operationExit, empty, empty, empty)
    m.words(block, nullHandle, nullHandle, mciSequencer, playlist)

    if callOrdinal(t, m, command, nullHandle, mciOpen, mciOpenTypeID | openPlaylist, block) != rcOK ||
        m.word(block + dwordBytes) != sequenceDevice {
        t.Fatal("could not open a valid MIDI playlist")
    }

    m.words(block, m.clientHWND, from)

    playFlags := requestNotify | fromStart

    if callOrdinal(t, m, command, sequenceDevice, mciPlay, playFlags, block, tag) != rcOK ||
        !m.AudioReady() || len(m.queue) != 0 {
        t.Fatal("play failed or reported completion before the first sample")
    }

    samples := 0
    audible := false

    for range maxRefills {
        for _, packet := range m.TakeAudio() {
            if !packet.Music || packet.Channels != audioStereo || packet.Reset {
                t.Fatal("the sequencer submitted an invalid stereo packet")
            }

            samples += len(packet.Samples)

            for _, value := range packet.Samples {
                audible = audible || value != 0
            }
        }

        if !m.sequence.playing {
            break
        }

        m.playMusic(m.sequence.wake)
    }

    expectedEvent := event{m.clientHWND, notice, tag << wordBits, sequenceDevice | mciPlay << wordBits}

    expectedSamples := int(duration * outputRate / time.Second) * audioStereo

    if m.sequence.playing || !audible || samples != expectedSamples ||
        !slices.Equal(queuedEvents(m.queue), []event{expectedEvent}) {
        t.Fatalf(
            "expected a half-second note and one notification, got %d samples and %v",
            samples,
            m.queue,
        )
    }

    m.queue = nil

    if callOrdinal(t, m, command, sequenceDevice, mciPlay, playFlags, block, tag) != rcOK ||
        callOrdinal(t, m, command, sequenceDevice, mciPause) != rcOK ||
        m.sequence.playing || m.AudioReady() || len(m.queue) != 0 ||
        callOrdinal(t, m, command, sequenceDevice, mciResume) != rcOK ||
        !m.AudioReady() || callOrdinal(t, m, command, sequenceDevice, mciStop) != rcOK {
        t.Fatal("pause, resume or stop lost device state")
    }

    expectedEvent[2] |= mciNotifyAborted

    if !slices.Equal(queuedEvents(m.queue), []event{expectedEvent}) ||
        callOrdinal(t, m, command, sequenceDevice, mciClose) != rcOK ||
        callOrdinal(t, m, command, sequenceDevice, mciPlay) != mciInvalidDevice {
        t.Fatal("an interrupted playlist must signal cancellation once and release the device")
    }
}
