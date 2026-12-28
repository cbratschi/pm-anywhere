package pm

import (
    "math"
    "slices"
    "testing"
    "time"
)

// TestMixerPlayback moves actual linked and independent controls in the
// unmodified mixer. A different guest receives only the playback settings.
func TestMixerPlayback(t *testing.T) {
    const (
        acceptPort   = 1   // DID_OK on the initial Settings notebook.
        masterLeft   = 100 // Original slider IDs in MIXOMAT.EXE.
        voiceLeft    = 102
        midiLeft     = 104
        linkChannels = 401
        halfVolume   = 100   // Midpoint of the 200-pel level controls.
        muted        = 1     // First slider detent.
        toggle       = 8     // Center of the link checkbox.
        signal       = 16000 // Non-clipping synthetic PCM for both sources.
        sampleRate   = 11025
    )

    controller := loadTest(t, "mixom200.zip", "MIXOMAT.EXE", "")

    if err := controller.Run(); err != nil {
        t.Fatal(err)
    }

    if err := controller.Command(acceptPort); err != nil {
        t.Fatal(err)
    }

    player := newAPIMachine(t)

    player.sound.resetMixer()

    adjust := func(id, x int) {
        t.Helper()

        for _, item := range controller.dialogItems {
            if item.ID != id {
                continue
            }

            y := controller.Canvas().Height - 1 - item.Y - item.H / 2

            if err := controller.Click(item.X + x, y); err != nil {
                t.Fatal(err)
            }

            if levels, changed := controller.TakeMixerChange(); changed {
                player.SetMixerLevels(levels)
            }

            return
        }

        t.Fatalf("missing mixer control %d", id)
    }

    sample := func(music bool) []int16 {
        return player.mixPacket(AudioPacket{
            Rate:     sampleRate,
            Channels: audioMono,
            Music:    music,
            Samples:  []int16{signal},
        }).Samples
    }

    original := sample(false)

    adjust(masterLeft, halfVolume)

    quieter := sample(false)

    if quieter[0] <= 0 || quieter[0] >= original[0] || quieter[0] != quieter[1] ||
        !slices.Equal(quieter, sample(true)) {
        t.Fatalf("master did not lower both channels and sources: %v to %v", original, quieter)
    }

    adjust(voiceLeft, muted)

    if !slices.Equal(sample(false), []int16{0, 0}) || !slices.Equal(sample(true), quieter) {
        t.Fatal("Voice mute also affected music or left effects playing")
    }

    adjust(linkChannels, toggle)
    adjust(midiLeft, muted)

    music := sample(true)

    if music[0] != 0 || music[1] != quieter[1] {
        t.Fatalf("independent MIDI mute changed the wrong channels: %v", music)
    }

    if _, changed := player.TakeMixerChange(); changed {
        t.Fatal("applying controls wrote them back to the controller")
    }
}

// TestQueuedVolumeChange checks that a long DART buffer responds to a
// controller update before the descriptor completion event is due.
func TestQueuedVolumeChange(t *testing.T) {
    const (
        rate     = 16000 // Sufficient for the virtual two-band tone controls.
        duration = time.Second
        signal   = 12000
        silent   = 0 // CT1745 minimum level is used for software mute.
    )

    m := &Machine{Presentation: newPresentation()}

    m.sound.resetMixer()

    raw := make([]int16, rate * duration / time.Second)

    for i := range raw {
        raw[i] = signal
    }

    m.audio.ready = []AudioPacket{{
        Rate:     rate,
        Channels: audioMono,
        Samples:  raw,
    }}
    now := time.Now()

    first := m.drainWave(now, nil)

    if len(first) == 0 || first[0].Samples[0] <= 0 ||
        m.audio.wake.IsZero() || m.WakeDelay() == noWake {
        t.Fatal("no audible initial buffer or refill deadline")
    }

    m.sound.mixer[sbMaster] = silent

    next := m.drainWave(m.audio.wake, nil)

    if len(next) == 0 || next[0].Samples[0] != 0 || next[0].Samples[1] <= 0 {
        t.Fatal("queued mono samples ignored the updated left output level")
    }
}

// TestDefaultPlaybackLevel checks both sources at full dynamic range. The
// initial virtual mixer must leave the host's output level unchanged.
func TestDefaultPlaybackLevel(t *testing.T) {
    const (
        rate  = 44100 // Stereo frames per second.
        quiet = 1     // Smallest positive signed PCM sample.
    )

    m := &Machine{Presentation: newPresentation()}
    samples := []int16{math.MaxInt16, math.MinInt16, quiet, -quiet}

    m.sound.resetMixer()

    for _, music := range []bool{false, true} {
        packet := m.mixPacket(AudioPacket{
            Rate:     rate,
            Channels: audioStereo,
            Samples:  samples,
            Music:    music,
        })

        if !slices.Equal(packet.Samples, samples) {
            t.Fatalf("default mixer changed PCM with music=%t: %v", music, packet.Samples)
        }
    }
}

// TestModalPlayback keeps audio deadlines active while the dialog owns
// the UI. An expired DART completion still belongs to the suspended guest.
func TestModalPlayback(t *testing.T) {
    const rate = 11025 // Frames per second for a mono waveform.

    m := &Machine{Presentation: newPresentation()}
    due := time.Now().Add(-outputPeriod)

    m.sound.resetMixer()

    m.modal = &modalDialog{}
    m.audio.waiting = []mixCompletion{{due: due}}

    if m.WakeDelay() != noWake {
        t.Fatal("a guest callback woke the suspended application")
    }

    m.audio.ready = []AudioPacket{{Rate: rate, Channels: audioMono, Samples: []int16{4200}}}
    m.audio.wake = due
    m.sequence.playing, m.sequence.ending = true, true
    m.sequence.wake = due

    if m.WakeDelay() == noWake {
        t.Fatal("missing modal playback timer")
    }

    changed, err := m.WakeWorker()

    if err != nil {
        t.Fatal(err)
    }

    if changed || m.sequence.playing || m.WakeDelay() == noWake {
        t.Fatal("a sequencer wake changed the dialog or lost the waveform timer")
    }

    packets := m.TakeAudio()

    if len(packets) != 1 || len(m.audio.waiting) != 1 || m.WakeDelay() != noWake {
        t.Fatal("a modal audio tick lost samples or dispatched a guest callback")
    }

    m.modal = nil

    if m.WakeDelay() == noWake {
        t.Fatal("dialog dismissal lost the deferred DART completion")
    }
}
