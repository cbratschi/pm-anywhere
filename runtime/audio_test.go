package pm

import (
    "math"
    "slices"
    "testing"
    "time"
)

// TestDARTPlayback negotiates the device through mciSendCommand and calls
// its guest write procedure. Playback and callbacks require no audio device.
func TestDARTPlayback(t *testing.T) {
    const (
        command          = "MDM.1" // mciSendCommand
        parameters       = rasterPage
        callback         = parameters + 10 * dwordBytes // MCI_MIXSETUP_PARMS.pmixEvent
        write            = parameters + 8 * dwordBytes  // pmixWrite
        descriptors      = parameters + 14 * dwordBytes // Past MCI_MIXSETUP_PARMS.
        initialize       = 0x10000                    // MCI_MIXSETUP_INIT
        allocate         = 0x40000                    // MCI_ALLOCATE_MEMORY
        bufferParameters = 8 * dwordBytes             // MCI_BUFFER_PARMS through pBufList.
        reserved         = 0                          // Unused allocation parameters.
        bufferCount      = 2                          // One pair of sequential buffers.
        firstBuffer      = 1                          // A single descriptor submitted twice is invalid.
        samples          = 4                          // One complete input buffer per test pattern.
        rate             = 11025                      // DART mono sample rate, in Hz.
        marker           = 0x5a5a << wordBits         // Reserved high word next to usDeviceID.
        complete         = 0x0002                     // MIX_WRITE_COMPLETE
        endOfStream      = 0x0001                     // MIX_BUFFER_EOS
        markerBytes      = 0                          // No samples after the final data buffer.
    )

    m := newCallbackMachine(t, nil)

    m.sound.resetMixer()
    m.words(parameters, nullHandle, marker, mciAmpMix)

    if callOrdinal(t, m, command, nullHandle, mciOpen, mciOpenTypeID, parameters) != rcOK ||
        m.word(parameters + dwordBytes) != marker | mixerDevice ||
        callOrdinal(t, m, command, nullHandle, mciOpen, mciOpenTypeID, parameters) != mciAlreadyOpen {
        t.Fatal("MCI_OPEN damaged reserved bits or accepted a duplicate open")
    }

    var completed []int

    recordCompletion := func(_ *Machine, args params) int {
        t.Helper()

        if args[0] != rcOK || args[2] != complete {
            t.Fatalf("unexpected MIXEREVENT status or flags %x", args)
        }

        completed = append(completed, args[1])

        return rcOK
    }

    onBuffer := &flatExport{
        name: "testMixEvent",
        call: recordCompletion,
    }

    m.words(parameters, nullHandle, byteBits, audioPCM, rate, audioMono, mciPlay, mciWaveAudio)

    if m.writeProcedure(onBuffer, callback) != rcOK ||
        callOrdinal(t, m, command, mixerDevice, mciMixSetup, initialize, parameters) != rcOK {
        t.Fatal("DART did not install the callbacks")
    }

    submit := m.word(write)
    second := descriptors + mixDescriptorBytes

    m.words(
        parameters,
        nullHandle,
        bufferParameters,
        bufferCount,
        samples,
        reserved,
        reserved,
        reserved,
        descriptors,
    )

    if callOrdinal(t, m, command, mixerDevice, mciBuffer, allocate, parameters) != rcOK {
        t.Fatal("could not allocate DART buffers")
    }

    base := m.word(descriptors + mixAddress)

    if base == nullPointer || m.word(second + mixAddress) != base + samples ||
        m.word(second + mixLength) != samples {
        t.Fatal("invalid buffer layout")
    }

    m.write(base, []byte{0, 128, 255, 128, 255, 128, 0, 128})
    m.words(second + mixLength, samples + 1)

    if m.invoke(submit, mixerDevice, descriptors, bufferCount) != mciInvalidBuffer ||
        m.AudioReady() || len(m.audio.waiting) != 0 {
        t.Fatal("partial submission escaped a rejected second buffer")
    }

    m.words(second + mixLength, samples)

    if m.invoke(submit, mixerDevice, descriptors, bufferCount) != rcOK ||
        m.invoke(submit, mixerDevice, descriptors, firstBuffer) != mciInvalidBuffer ||
        !m.AudioReady() || len(m.audio.waiting) != bufferCount {
        t.Fatal("write procedure lost or duplicated a DART submission")
    }

    m.write(base, make([]byte, bufferCount * samples))

    packets := m.TakeAudio()

    if len(packets) != bufferCount || packets[0].Channels != audioStereo ||
        packets[0].Rate != rate || packets[0].Samples[0] >= 0 || packets[0].Samples[audioStereo] != 0 ||
        packets[1].Samples[0] <= 0 || m.AudioReady() {
        t.Fatal("unsigned mono PCM was not snapshotted and converted to stereo")
    }

    firstDue := m.audio.waiting[0].due
    lastDue := m.audio.waiting[1].due

    m.completeAudio(firstDue.Add(-time.Nanosecond))

    if len(completed) != 0 {
        t.Fatal("early DART completion")
    }

    m.completeAudio(firstDue)
    m.completeAudio(lastDue)
    m.completeAudio(lastDue)

    if !slices.Equal(completed, []int{descriptors, second}) {
        t.Fatalf("out-of-order completions %x", completed)
    }

    completed = nil

    m.words(second + mixLength, markerBytes, reserved)

    if m.invoke(submit, mixerDevice, descriptors, bufferCount) != mciInvalidBuffer {
        t.Fatal("accepted an empty buffer without MIX_BUFFER_EOS")
    }

    m.words(second + mixFlags, endOfStream)

    if m.invoke(submit, mixerDevice, descriptors, bufferCount) != rcOK ||
        len(m.audio.waiting) != bufferCount || len(m.TakeAudio()) != firstBuffer {
        t.Fatal("an empty end marker was rejected or produced a phantom packet")
    }

    m.completeAudio(m.audio.waiting[0].due)

    if !slices.Equal(completed, []int{descriptors, second}) {
        t.Fatal("end marker did not complete at the end of the preceding audio")
    }

    if m.invoke(submit, mixerDevice, descriptors, firstBuffer) != rcOK ||
        callOrdinal(t, m, command, mixerDevice, mciClose) != rcOK ||
        m.invoke(submit, mixerDevice, descriptors, firstBuffer) != mciInvalidDevice {
        t.Fatal("invalid device or descriptor lifetime")
    }

    reset := m.TakeAudio()

    if len(reset) != 1 || !reset[0].Reset || reset[0].Music ||
        m.alloc[base] != 0 || len(m.audio.waiting) != 0 || len(m.TakeAudio()) != 0 {
        t.Fatal("close retained data or pending callbacks")
    }
}

// TestSignedStereoPCM checks both ends of the signed PCM range and
// verifies byte order independently of the OS/2 mixer volume.
func TestSignedStereoPCM(t *testing.T) {
    const rate = 48000 // Stereo PCM frames per second.

    mixer := audioMixer{channels: audioStereo, rate: rate, bits: wordBits}
    raw := []byte{0, 0x80, 0xff, 0x7f, 0xff, 0xff, 0, 0}
    expected := []int16{math.MinInt16, math.MaxInt16, -1, 0}

    packet := mixer.decode(raw)

    if packet.Rate != rate || packet.Channels != audioStereo ||
        !slices.Equal(packet.Samples, expected) {
        t.Fatalf("incorrect signed PCM conversion: %+v", packet)
    }
}
