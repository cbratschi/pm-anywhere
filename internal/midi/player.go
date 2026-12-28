package midi

import (
    "bytes"
    "math"
    "time"
)

// Rate is the output rate in stereo sample frames per second. The virtual
// device mixes independently of the waveform driver's chosen sample rate.
const Rate = 44100

// The sequencer models all 16 MIDI channels with bounded voice stealing.
const (
    channelCount = channelMask + 1
    drumChannel  = 9 // MIDI channel 10 in one-based notation.
    maxVoices    = 32
    stereo       = 2
    centerPan    = 64
    defaultLevel = 100                   // MIDI channel volume at reset.
    wheelCenter  = 1 << (2 * dataBits - 1) // Neutral 14-bit pitch wheel.
    wheelRange   = 2                     // Default pitch bend range in semitones.
)

// MIDI continuous controller identifiers used by the software synthesizer.
const (
    channelLevel   = 7
    channelPan     = 10
    expression     = 11
    sustain        = 64
    pedalThreshold = 64
    allSoundOff    = 120
    resetControls  = 121
    allNotesOff    = 123
)

// Player renders an in-memory playlist on a virtual General MIDI device.
// End-of-track timing, controller state and oscillators persist across reads.
type Player struct {
    events          []sequenceEvent
    index           int
    frame, duration int64
    loop            bool
    channels        [channelCount]channel
    voices          [maxVoices]voice
    voiceLimit      int    // One past the last slot that may still produce audio.
    random          uint32 // Local noise state makes percussion repeatable.
}

// channel stores independent MIDI controls. Pitch is a frequency multiplier.
type channel struct {
    program, level, pan, expression byte
    sustain                         bool
    pitch                           float64
    left, right                     float64
}

// New decodes channel messages and OS/2 timing clocks from a playlist.
// It rejects invalid or unbounded streams before any playback starts.
func New(data []byte, loop bool) (*Player, bool) {
    stream := cursor(data)
    player := &Player{loop: loop}

    var running byte
    var clocks int64

    for len(stream) > 0 {
        switch stream[0] {
            case timingClock:
                stream.take(1)

                clocks++

            case exclusive:
                stream.take(1)

                end := bytes.IndexByte(stream, endExclusive)

                if end < 0 {
                    return nil, false
                }

                clocks += delay(stream.take(end))

                stream.take(1)

            default:
                event := sequenceEvent{at: clocks * Rate / clocksPerSecond}

                if len(player.events) >= maxEvents || !stream.channel(&running, &event) {
                    return nil, false
                }

                player.events = append(player.events, event)
        }

        if clocks > int64(maxDuration / time.Second) * clocksPerSecond {
            return nil, false
        }
    }

    player.duration = clocks * Rate / clocksPerSecond

    if player.duration == 0 || len(player.events) == 0 {
        return nil, false
    }

    player.Rewind()

    return player, true
}

// Rewind restarts the score and restores all controllers and oscillators.
func (p *Player) Rewind() {
    const seed = 0x71ad // Nonzero initial state for the percussion oscillator.

    p.index, p.frame = 0, 0
    p.random = seed
    p.voiceLimit = 0

    clear(p.voices[:])

    for i := range p.channels {
        p.channels[i] = channel{level: defaultLevel, pan: centerPan}

        p.channels[i].reset()
    }
}

// reset clears the performance controls without changing the instrument,
// volume or pan selected for this channel.
func (c *channel) reset() {
    const naturalPitch = 1 // No frequency adjustment at the center of the bend wheel.

    c.sustain = false
    c.expression = dataMask
    c.pitch = naturalPitch

    c.gains()
}

// gains recomputes linear stereo gains after a controller update.
func (c *channel) gains() {
    gain := float64(c.level) * float64(c.expression) / (dataMask * dataMask)
    fraction := float64(c.pan) / dataMask
    c.left = gain * math.Sqrt(1 - fraction)
    c.right = gain * math.Sqrt(fraction)
}

// apply dispatches one time-ordered channel event to the active voices.
func (p *Player) apply(event sequenceEvent) {
    const releaseVelocity = 0 // A Note On at zero velocity acts as a Note Off.

    index := event.status & channelMask
    c := &p.channels[index]
    key, value := event.key, event.value

    switch event.status & statusMask {
        case program:
            c.program = key

        case bend:
            wheel := int(value) << dataBits | int(key)
            c.pitch = math.Exp2(float64(wheel - wheelCenter) * wheelRange / (wheelCenter * semitones))

        case control:
            switch key {
                case channelLevel:
                    c.level = value

                case channelPan:
                    c.pan = value

                case expression:
                    c.expression = value

                case sustain:
                    c.sustain = value >= pedalThreshold

                case resetControls:
                    c.reset()

                case allNotesOff, allSoundOff:
                    for i := range p.voices {
                        v := &p.voices[i]

                        if v.channel == index {
                            v.released = true

                            if key == allSoundOff {
                                v.level = 0
                            }
                        }
                    }
            }

            c.gains()

        case noteOn, noteOff:
            for i := range p.voices {
                v := &p.voices[i]

                if v.channel == index && v.key == key {
                    v.released = true
                }
            }

            if event.status & statusMask == noteOn && value != releaseVelocity {
                p.start(index, key, value)
            }
    }
}

// semitones and concertPitch define twelve-tone equal temperament at A4.
const (
    semitones    = 12
    concertPitch = 440
    concertKey   = 69
)

// voice is one note on the software device. Each program family has its
// own overtone mix, attack and decay. Percussion uses a noise oscillator.
type voice struct {
    channel, key byte
    phase, step  float64
    level, onset float64
    tone         instrument
    released     bool
    noisy        bool
}

// instrument combines harmonics with an exponential envelope. Harmonics
// are relative amplitudes and decay is the multiplier per output frame.
type instrument struct {
    second, third, decay float64
}

// patch defines a timbre whose level falls to 1/e over the given duration.
func patch(second, third float64, decay time.Duration) instrument {
    return instrument{
        second: second,
        third:  third,
        decay:  math.Exp(-1 / (decay.Seconds() * Rate)),
    }
}

// families follows the General MIDI program order in banks of eight.
// These virtual instruments are synthesized locally from sine waves.
var families = [...]instrument{
    patch(0.30, 0.12, 800 * time.Millisecond), // Piano
    patch(0.08, 0.55, 380 * time.Millisecond), // Chromatic percussion
    patch(0.56, 0.32, 12 * time.Second),       // Organ
    patch(0.42, 0.25, 530 * time.Millisecond), // Guitar
    patch(0.33, 0.09, 620 * time.Millisecond), // Bass
    patch(0.40, 0.14, 5 * time.Second),        // Strings
    patch(0.28, 0.10, 8 * time.Second),        // Ensemble
    patch(0.56, 0.35, 3 * time.Second),        // Brass
    patch(0.15, 0.38, 4 * time.Second),        // Reed
    patch(0.10, 0.03, 6 * time.Second),        // Pipe
    patch(0.25, 0.45, 6 * time.Second),        // Synth lead
    patch(0.30, 0.06, 10 * time.Second),       // Synth pad
    patch(0.60, 0.44, 950 * time.Millisecond), // Synth effects
    patch(0.44, 0.31, 420 * time.Millisecond), // Ethnic
    patch(0.35, 0.08, 135 * time.Millisecond), // Percussive
    patch(0.65, 0.25, 300 * time.Millisecond), // Sound effects
}

// percussion provides a short transient independent of note-off timing.
var percussion = patch(0.20, 0.05, 65 * time.Millisecond)

// start reuses the quietest slot. A key's phase is expressed in cycles.
func (p *Player) start(channel, key, velocity byte) {
    const (
        programsPerFamily = 8
        bassDrum          = 36 // Last of the two low drum tones in the GM percussion map.
        kickFrequency     = 76 // Fundamental in Hz for bass drums.
    )

    chosen := 0

    for i := range p.voices {
        if p.voices[i].level < p.voices[chosen].level {
            chosen = i
        }
    }

    frequency := concertPitch * math.Exp2((float64(key) - concertKey) / semitones)
    tone := families[p.channels[channel].program / programsPerFamily]

    if channel == drumChannel {
        tone = percussion

        if key <= bassDrum {
            frequency = kickFrequency
        }
    }

    p.voiceLimit = max(p.voiceLimit, chosen + 1)
    p.voices[chosen] = voice{
        channel: channel,
        key:     key,
        step:    frequency / Rate,
        level:   float64(velocity) / dataMask,
        tone:    tone,
        noisy:   channel == drumChannel && key > bassDrum,
    }
}

// oscillatorSize is the power-of-two sample count per cycle. It bounds
// table lookups for each harmonic even on the WebAssembly host.
const oscillatorSize = 1 << 11

// waveform stores one shared, immutable sine period.
var waveform = sineTable()

// sineTable constructs the periodic oscillator without loading samples.
func sineTable() [oscillatorSize]float64 {
    var table [oscillatorSize]float64

    for i := range table {
        table[i] = math.Sin(2 * math.Pi * float64(i) / oscillatorSize)
    }

    return table
}

// sample advances an active oscillator with a short attack and release.
func (p *Player) sample(v *voice, c *channel) float64 {
    const (
        fullAttack   = 1.0 // Unit envelope gain at the end of the attack.
        periodMask   = oscillatorSize - 1
        attackFrames = Rate / 500           // Approximately two milliseconds.
        release      = 0.998                // About 11 ms per e-fold at the output rate.
        quiet        = 1.0 / -math.MinInt16 // Below a signed PCM sample.
        noiseFactor  = 1664525              // Full-period linear congruential noise generator.
        noiseStep    = 1013904223
        noiseWeight  = 0.72
    )

    phase := int(v.phase * oscillatorSize)
    wave := waveform[phase & periodMask] +
        v.tone.second * waveform[(2 * phase) & periodMask] +
        v.tone.third * waveform[(3 * phase) & periodMask]

    if v.noisy {
        p.random = p.random * noiseFactor + noiseStep
        wave = wave * (1 - noiseWeight) + noiseWeight * float64(int32(p.random)) / math.MaxInt32
    }

    v.phase += v.step * c.pitch

    if v.phase >= 1 {
        v.phase--
    }

    if v.onset < fullAttack {
        v.onset = min(fullAttack, v.onset + fullAttack / attackFrames)
    }

    v.level *= v.tone.decay

    if v.released && !c.sustain {
        v.level *= release
    }

    if v.level < quiet {
        v.level = 0
    }

    return v.level * v.onset * wave
}

// pcmSample saturates a mixed sample before conversion to signed 16-bit
// PCM. Range checks avoid two floating-point helper calls per Wasm sample.
func pcmSample(value float64) int16 {
    if value > math.MaxInt16 {
        return math.MaxInt16
    }

    if value < math.MinInt16 {
        return math.MinInt16
    }

    return int16(value)
}

// Render returns up to frames stereo frames at the requested gain. A short
// result indicates the end of a non-looping score. Both channels saturate
// at the signed PCM limits when several loud voices coincide.
func (p *Player) Render(frames int, gain float64) []int16 {
    const headroom = 8 // Reserve amplitude for overlapping full-velocity notes.

    samples := make([]int16, frames * stereo)
    gain *= math.MaxInt16 / float64(headroom)

    //avoid scanning inactive oscillators on every sample, keeping slot order
    for p.voiceLimit > 0 && p.voices[p.voiceLimit - 1].level == 0 {
        p.voiceLimit--
    }

    for i := range frames {
        if p.frame >= p.duration {
            if !p.loop {
                return samples[:i * stereo]
            }

            p.Rewind()
        }

        for p.index < len(p.events) && p.events[p.index].at <= p.frame {
            p.apply(p.events[p.index])

            p.index++
        }

        var left, right float64

        for j := range p.voiceLimit {
            v := &p.voices[j]

            if v.level == 0 {
                continue
            }

            c := &p.channels[v.channel]
            value := p.sample(v, c)
            left += value * c.left
            right += value * c.right
        }

        samples[i * stereo] = pcmSample(left * gain)
        samples[i * stereo + 1] = pcmSample(right * gain)

        p.frame++
    }

    return samples
}
