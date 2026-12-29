package pm

import (
    "math"
    "time"
)

// CT1745 stereo register pairs in the Sound Blaster hardware programming
// guide, chapter 4. The most significant bits select the level. The
// adjacent register always addresses the right channel.
const (
    sbMaster        = 0x30
    sbVoice         = 0x32
    sbMIDI          = 0x34
    sbOutputGain    = 0x41
    sbTreble        = 0x44
    sbBass          = 0x46
    sbVolumeShift   = 3  // Five volume bits.
    sbGainShift     = 6  // Two output gain bits.
    sbToneShift     = 4  // Four tone bits.
    sbUnityLevel    = 31 // Highest five-bit CT1745 setting, with no attenuation.
    sbDefaultVolume = sbUnityLevel << sbVolumeShift
    sbToneCenter    = 8 << sbToneShift
)

// playbackRegisters defines the only register pairs exchanged by desktop
// guests. DSP state, inputs, IRQ and DMA settings remain process-private.
var playbackRegisters = [...]byte{sbMaster, sbVoice, sbMIDI, sbOutputGain, sbTreble, sbBass}

// MixerLevels holds six raw stereo output pairs followed by the OS/2
// master percentage. The host may forward this snapshot to other guests.
type MixerLevels [len(playbackRegisters) * audioStereo + 1]byte

// MixerLevels returns the current playback controls without consuming a change.
func (m *Machine) MixerLevels() MixerLevels {
    var levels MixerLevels

    for i, reg := range playbackRegisters {
        copy(levels[i * audioStereo:], m.sound.mixer[reg:reg + audioStereo])
    }

    levels[len(levels) - 1] = byte(m.services.masterPercent())

    return levels
}

// Guest master settings reserve zero for a new session. The encoded range
// starts at one so an explicitly muted device remains distinguishable.
const (
    volumeUnset = 0
    volumeBias  = 1
)

// masterPercent returns the active MCI master percentage. The zero value
// of guestServices means no adjustment has been made yet.
func (s *guestServices) masterPercent() int {
    if s.volume == volumeUnset {
        return fullVolumePercent
    }

    return s.volume - volumeBias
}

// SetMixerLevels applies host-supplied controls between guest turns. A local
// write waiting to be published takes precedence over an older snapshot.
func (m *Machine) SetMixerLevels(levels MixerLevels) {
    volume := int(levels[len(levels) - 1])

    if volume > fullVolumePercent || m.sound.changed {
        return
    }

    for i, reg := range playbackRegisters {
        copy(m.sound.mixer[reg:reg + audioStereo], levels[i * audioStereo:])
    }

    m.services.volume = volume + volumeBias
}

// TakeMixerChange publishes a batch of guest writes just once. The host
// can share the controls without feeding them back as new mixer commands.
func (m *Machine) TakeMixerChange() (MixerLevels, bool) {
    if !m.sound.changed {
        return MixerLevels{}, false
    }

    m.sound.changed = false

    return m.MixerLevels(), true
}

// UsesMixer indicates whether this session can adjust or consume audio.
func (m *Machine) UsesMixer() bool {
    return m.releasePorts != nil || m.audio.open || m.sequence.player != nil ||
        m.element.alias != "" || m.sound.changed
}

// toneFilter keeps the low-pass histories for the two shelf controls.
// Each device has independent state so their different sample rates never mix.
type toneFilter struct {
    bass, treble float64
}

// amplitude converts decibels relative to full-scale PCM to a sample factor.
func amplitude(decibels int) float64 {
    const amplitudeDB = 20 // dB = 20 log10(amplitude)

    return math.Pow(10, float64(decibels) / amplitudeDB)
}

// toneLevel decodes the CT1745 cut and boost ranges. Both center settings
// are flat. The software shelves approximate the analog frequency response.
func toneLevel(reg byte) float64 {
    const (
        neutral = sbToneCenter >> sbToneShift
        stepDB  = 2
    )

    step := int(reg >> sbToneShift) - neutral

    if step < 0 {
        step++
    }

    return amplitude(step * stepDB) - 1
}

// outputLevel combines two 2 dB attenuators and the 6 dB output boost.
// A zero slider is silent so software mutes remove the signal entirely.
func (s *soundBlaster) outputLevel(source, channel int) float64 {
    const (
        muted   = 0 // Lowest slider setting.
        silence = 0 // Linear amplitude for either muted control.
        stepDB  = 2
        gainDB  = 6
    )

    master := int(s.mixer[sbMaster + channel] >> sbVolumeShift)
    voice := int(s.mixer[source + channel] >> sbVolumeShift)
    gain := int(s.mixer[sbOutputGain + channel] >> sbGainShift)

    if master == muted || voice == muted {
        return silence
    }

    return amplitude((master - sbUnityLevel + voice - sbUnityLevel) * stepDB + gain * gainDB)
}

// mixPacket applies the current controls at delivery time, including to
// samples queued before a slider moved. Output is always interleaved stereo
// because even mono sources have independent left and right output controls.
func (m *Machine) mixPacket(packet AudioPacket) AudioPacket {
    const (
        bassCorner   = 200  // Hz, low shelf for the virtual tone control.
        trebleCorner = 3000 // Hz, below Nyquist even at the lowest accepted rate.
    )

    source := sbVoice
    filters := &m.audio.filters

    if packet.Music {
        source, filters = sbMIDI, &m.sequence.filters
    }

    samples := make([]int16, len(packet.Samples) / packet.Channels * audioStereo)
    volume := float64(m.services.masterPercent()) / fullVolumePercent
    low := 1 - math.Exp(-2 * math.Pi * bassCorner / float64(packet.Rate))
    high := 1 - math.Exp(-2 * math.Pi * trebleCorner / float64(packet.Rate))

    for channel := range audioStereo {
        gain := m.sound.outputLevel(source, channel) * volume
        bass := toneLevel(m.sound.mixer[sbBass + channel])
        treble := toneLevel(m.sound.mixer[sbTreble + channel])
        filter := &filters[channel]
        input := channel % packet.Channels

        for i := channel; i < len(samples); i += audioStereo {
            value := float64(packet.Samples[input])

            filter.bass += low * (value - filter.bass)
            filter.treble += high * (value - filter.treble)
            value += bass * filter.bass + treble * (value - filter.treble)
            samples[i] = int16(max(math.MinInt16, min(math.MaxInt16, value * gain)))
            input += packet.Channels
        }
    }

    packet.Channels, packet.Samples = audioStereo, samples

    return packet
}

// outputPeriod bounds the time between slider updates. Keeping three
// periods in front of the host tolerates display and event-loop jitter.
const (
    outputPeriod = 20 * time.Millisecond
    outputLead   = 3 * outputPeriod
)

// drainWave splits long DART buffers into short playback chunks without
// changing the original descriptor or its guest completion deadline.
func (m *Machine) drainWave(now time.Time, packets []AudioPacket) []AudioPacket {
    a := &m.audio

    if len(a.ready) == 0 || now.Before(a.wake) {
        return packets
    }

    if a.delivered.Before(now) {
        a.delivered = now
    }

    for len(a.ready) != 0 && a.delivered.Before(now.Add(outputLead)) {
        packet := a.ready[0]
        frames := min(
            len(packet.Samples) / packet.Channels,
            int(outputPeriod * time.Duration(packet.Rate) / time.Second),
        )
        count := frames * packet.Channels

        if count == len(packet.Samples) {
            a.ready[0] = AudioPacket{}
            a.ready = a.ready[1:]
        } else {
            a.ready[0].Samples = packet.Samples[count:]
            packet.Samples = packet.Samples[:count]
        }

        packets = append(packets, m.mixPacket(packet))
        a.delivered = a.delivered.Add(time.Duration(frames) * time.Second / time.Duration(packet.Rate))
    }

    a.wake = time.Time{}

    if len(a.ready) != 0 {
        a.wake = a.delivered.Add(outputPeriod - outputLead)
    }

    return packets
}
