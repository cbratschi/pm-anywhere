package desktop

import (
    "os"
    "path/filepath"
    "slices"
    "testing"
    "time"

    pm "pmanywhere/runtime"
)

// TestNativeMixerExchange uses separate cache readers and writers as two
// processes would. Interrupted writes must never replace a valid setting.
func TestNativeMixerExchange(t *testing.T) {
    const (
        muted       = 0    // CT1745 minimum detent.
        maximum     = 0xf8 // All five master bits set.
        privateFile = 0o600
    )

    directory := t.TempDir()
    path := filepath.Join(directory, mixerFile)
    controller := nativeMixer{directory: directory}
    receiver := nativeMixer{directory: directory}
    levels := pm.MixerLevels{maximum, muted}

    if _, changed := receiver.load(); changed {
        t.Fatal("read levels from an empty cache")
    }

    if !controller.store(levels) {
        t.Fatal("could not publish virtual mixer levels")
    }

    if got, changed := receiver.load(); !changed || got != levels {
        t.Fatalf("unexpected levels %x", got)
    }

    if _, changed := receiver.load(); changed {
        t.Fatal("unchanged controls caused a second update")
    }

    levels[0], levels[1] = muted, maximum

    if !controller.store(levels) {
        t.Fatal("could not update virtual mixer levels")
    }

    if got, changed := receiver.load(); !changed || got != levels {
        t.Fatalf("missed a stereo update %x", got)
    }

    data, err := os.ReadFile(path)

    if err != nil {
        t.Fatal(err)
    }

    if !slices.Equal(data, levels[:]) {
        t.Fatal("mixer file contains data other than the output levels")
    }

    if err := os.WriteFile(path, data[:len(data) - 1], privateFile); err != nil {
        t.Fatal(err)
    }

    if _, changed := receiver.load(); changed {
        t.Fatal("accepted a truncated snapshot")
    }
}

// testTrack records packet boundaries without opening a system device.
type testTrack struct {
    samples []int16
    closed  bool
}

// write takes a private copy of the PCM frames while the test device is available.
func (track *testTrack) write(data []int16) bool {
    if track.closed {
        return false
    }

    track.samples = append(track.samples, data...)

    return true
}

// close records a host-side reset.
func (track *testTrack) close() {
    track.closed = true
}

// The synthetic desktop streams share the sequencer's stereo format.
const (
    testMusicRate      = 44100 // Sample frames per second.
    testStereoChannels = 2
)

// TestNativeAudioTracks checks overlapping streams and independent stops.
// Existing sinks keep this test silent on every desktop platform.
func TestNativeAudioTracks(t *testing.T) {
    const effectsRate = 11025 // DART sample frames per second.

    var effects, music testTrack

    out := audioOutput{
        effects: audioTrack{sink: &effects, rate: effectsRate, channels: testStereoChannels},
        music:   audioTrack{sink: &music, rate: testMusicRate, channels: testStereoChannels},
    }
    wave := []int16{1800, -900}
    notes := []int16{500, 1200}

    out.play([]pm.AudioPacket{{
        Rate:     effectsRate,
        Channels: testStereoChannels,
        Samples:  wave,
    }, {
        Rate:     testMusicRate,
        Channels: testStereoChannels,
        Music:    true,
        Samples:  notes,
    }, {
        Reset: true,
        Music: true,
    }})

    if effects.closed || !music.closed ||
        !slices.Equal(effects.samples, wave) || !slices.Equal(music.samples, notes) {
        t.Fatal("playing or stopping one source affected the other")
    }

    out.close()

    if !effects.closed {
        t.Fatal("session closure left the DART stream active")
    }
}

// TestNativeAudioRecovery checks a missing output at launch, a subsequent
// disconnect and bounded probes without opening an actual playback device.
func TestNativeAudioRecovery(t *testing.T) {
    const restored = time.Second // A later audio packet after the retry interval.

    var track audioTrack
    var initial, replacement testTrack

    attempts := []*testTrack{nil, &initial, &replacement}
    packet := pm.AudioPacket{
        Rate:     testMusicRate,
        Channels: testStereoChannels,
        Samples:  []int16{1200, -1200},
    }
    now := time.Now()
    open := func(hz, channels int) pcmSink {
        if hz != testMusicRate || channels != testStereoChannels || len(attempts) == 0 {
            t.Fatal("invalid format or unexpected probe")
        }

        device := attempts[0]
        attempts = attempts[1:]

        if device == nil {
            return nil
        }

        return device
    }

    track.submit(packet, now, open)
    track.submit(packet, now, open)

    if track.sink != nil {
        t.Fatal("repeated device probe in a single burst")
    }

    track.submit(packet, now.Add(restored), open)

    initial.closed = true

    track.submit(packet, now.Add(restored + restored), open)
    track.close()

    if !slices.Equal(initial.samples, packet.Samples) ||
        !slices.Equal(replacement.samples, packet.Samples) || !replacement.closed {
        t.Fatal("a recovered device lost the first available packet")
    }
}
