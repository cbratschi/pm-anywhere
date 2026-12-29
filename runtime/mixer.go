package pm

import "time"

// The DART virtual amplifier-mixer supports interleaved unsigned 8-bit
// and signed little-endian 16-bit PCM for one or two channels.
const (
    audioPCM              = 1 // DATATYPE_WAVEFORM
    audioMono             = 1
    audioStereo           = 2
    minAudioRate          = 8000                    // Narrowband speech, in Hz.
    maxAudioRate          = 96000                   // Upper playback rate in Hz for this virtual device.
    mixRecommendedBuffers = 3                       // Two queued writes plus one refill.
    mixRecommendedFrames  = 512                     // Under 50 ms per buffer at 11.025 kHz.
    maxMixBuffers         = 32                      // Bound queued callbacks per process.
    maxMixBytes           = 64 << 10                // Bound each individual guest-to-host transfer.
    mixDescriptorBytes    = 8 * dwordBytes          // MCI_MIX_BUFFER contains eight ULONGs.
    mixAddress            = dwordBytes              // pBuffer follows ulStructLength.
    mixLength             = mixAddress + dwordBytes // ulBufferLength in bytes.
    mixFlags              = mixLength + dwordBytes  // MCI_MIX_BUFFER.ulFlags
    mixBufferEOS          = 0x00000001              // MIX_BUFFER_EOS, the final buffer of a DART stream.
)

// mixWriteProcedure is the virtual driver callback handed out by
// MCI_MIXSETUP. Like an import, it is callable only inside the x86 guest.
var mixWriteProcedure = &flatExport{
    key:  "MDM.MIXERPROC",
    name: "mixWrite",
    call: (*Machine).mixWrite,
}

// AudioPacket contains immutable, interleaved signed PCM with no guest
// pointers. The host takes ownership of Samples when it calls TakeAudio.
type AudioPacket struct {
    Rate     int // Sample frames per second.
    Channels int
    Samples  []int16
    Reset    bool // Discard queued samples for this device before the next write.
    Music    bool // Independent sequencer output may overlap the waveform mixer.
}

// mixCompletion associates one DART playback deadline with its original
// descriptor. It contains no pointers into the host device queue.
type mixCompletion struct {
    due        time.Time
    descriptor int
}

// AudioReady reports when output levels should be sampled just before
// sending new music or waveform data to the host.
func (m *Machine) AudioReady() bool {
    return len(m.sequence.ready) != 0 || len(m.element.ready) != 0 ||
        len(m.audio.ready) != 0 && !time.Now().Before(m.audio.wake)
}

// TakeAudio drains newly queued PCM in submission order. No native audio
// device is needed when running headless or validating guest audio.
func (m *Machine) TakeAudio() []AudioPacket {
    var packets []AudioPacket

    if m.audio.reset {
        packets = append(packets, AudioPacket{Reset: true})
        m.audio.reset = false
    }

    if m.sequence.reset {
        packets = append(packets, AudioPacket{Reset: true, Music: true})
        m.sequence.reset = false
    }

    packets = m.drainWave(time.Now(), packets)

    for _, packet := range m.element.ready {
        packets = append(packets, m.mixPacket(packet))
    }

    m.element.ready = nil

    for _, packet := range m.sequence.ready {
        packets = append(packets, m.mixPacket(packet))
    }

    m.sequence.ready = nil

    return packets
}

// setupMixer validates MCI_MIXSETUP_PARMS and installs the write procedure
// and suggested sizes. There is no capture path to the host microphone.
func (m *Machine) setupMixer(flags, at int) int {
    const (
        initialize     = 0x10000        // MCI_MIXSETUP_INIT
        deinitialize   = 0x20000        // MCI_MIXSETUP_DEINIT
        query          = 0x40000        // MCI_MIXSETUP_QUERYMODE
        mixHandle      = 7 * dwordBytes // ulMixHandle follows the format fields.
        writeCallback  = mixHandle + dwordBytes
        readCallback   = writeCallback + dwordBytes
        eventCallback  = readCallback + dwordBytes
        recommendation = 12 * dwordBytes // ulBufferSize and ulNumBuffers.
    )

    operation := flags & (initialize | deinitialize | query)

    if operation == deinitialize {
        m.releaseAudioBuffers()

        m.audio = audioMixer{open: true, reset: m.audio.reset}

        return rcOK
    }

    if operation != initialize && operation != query {
        return mciInvalidFlag
    }

    if at == nullPointer {
        return mciMissingParameter
    }

    fields := reader{data: m.read(at + dwordBytes, mixHandle - dwordBytes)}
    bits, format, rate := fields.u32(), fields.u32(), fields.u32()
    channels, mode, device := fields.u32(), fields.u32(), fields.u32()

    if format != audioPCM || mode != mciPlay || device != mciWaveAudio ||
        bits != byteBits && bits != wordBits || rate < minAudioRate || rate > maxAudioRate ||
        channels != audioMono && channels != audioStereo {
        return mciUnsupported
    }

    if operation == initialize {
        if m.audio.base != nullPointer {
            return mciAlreadyOpen
        }

        if m.writeProcedure(mixWriteProcedure, at + writeCallback) != rcOK {
            return mciNoMemory
        }

        m.audio.rate, m.audio.bits, m.audio.channels = rate, bits, channels
        m.audio.event = m.word(at + eventCallback)

        m.words(at + mixHandle, mixerDevice)
        m.words(at + readCallback, nullPointer)
    }

    m.words(
        at + recommendation,
        mixRecommendedFrames * channels * bits / byteBits,
        mixRecommendedBuffers,
    )

    return rcOK
}

// mixerBuffers maps a contiguous heap block and fills the caller's DART
// descriptors. Memory is allocated only after checking the entire request.
func (m *Machine) mixerBuffers(flags, at int) int {
    const (
        allocate      = 0x40000                  // MCI_ALLOCATE_MEMORY
        deallocate    = 0x80000                  // MCI_DEALLOCATE_MEMORY
        countOffset   = 2 * dwordBytes           // MCI_BUFFER_PARMS.ulNumBuffers
        sizeOffset    = countOffset + dwordBytes // ulBufferSize
        buffersOffset = 7 * dwordBytes           // pBufList
    )

    a := &m.audio

    if flags & (allocate | deallocate) == deallocate {
        m.releaseAudioBuffers()

        return rcOK
    }

    if flags & (allocate | deallocate) != allocate {
        return mciInvalidFlag
    }

    if at == nullPointer {
        return mciMissingParameter
    }

    if a.rate == 0 || a.base != nullPointer {
        return mciNotReady
    }

    count := m.word(at + countOffset)
    size := m.word(at + sizeOffset)
    list := m.word(at + buffersOffset)

    if count <= 0 || count > maxMixBuffers || size <= 0 || size > maxMixBytes ||
        list == nullPointer || list > virtualAddressLimit - count * mixDescriptorBytes {
        return mciInvalidBuffer
    }

    if m.allocatePages(list + mixAddress, count * size, false) != rcOK {
        return mciNoMemory
    }

    a.base, a.list = m.word(list + mixAddress), list
    a.count, a.length = count, size

    for index := range count {
        m.words(
            list + index * mixDescriptorBytes,
            mixDescriptorBytes,
            a.base + index * size,
            size,
        )
    }

    return rcOK
}

// stop cancels pending completions and any samples not taken by a host.
func (a *audioMixer) stop() {
    a.reset = a.reset || !a.next.IsZero()
    a.waiting = nil
    a.ready = nil
    a.next, a.delivered, a.wake = time.Time{}, time.Time{}, time.Time{}

    clear(a.filters[:])
}

// clearBuffers revokes all DART addresses before the allocation can be reused.
func (a *audioMixer) clearBuffers() {
    a.stop()

    a.base, a.list = nullPointer, nullPointer
    a.count, a.length = 0, 0
}

// releaseAudioBuffers releases the guest mapping and its queued callbacks.
func (m *Machine) releaseAudioBuffers() {
    if m.audio.base != nullPointer {
        m.freePages(m.audio.base)
    }

    m.audio.clearBuffers()
}

// mixWrite copies complete PCM frames and schedules MIX_WRITE_COMPLETE
// according to the negotiated sample rate. All descriptors are validated
// before any part of a group becomes visible to the host. An empty
// MIX_BUFFER_EOS still owns a completion but contributes no PCM frames.
func (m *Machine) mixWrite(p params) int {
    a := &m.audio
    first, count := p[1] - a.list, p[2]

    if !a.open || p[0] != mixerDevice || a.base == nullPointer {
        return mciInvalidDevice
    }

    if first < 0 || first % mixDescriptorBytes != 0 || count <= 0 ||
        count > a.count - first / mixDescriptorBytes || count > a.count - len(a.waiting) {
        return mciInvalidBuffer
    }

    bytesPerFrame := a.channels * a.bits / byteBits
    packets := make([]AudioPacket, count)

    for i := range count {
        entry := p[1] + i * mixDescriptorBytes
        start := m.word(entry + mixAddress)
        length := m.word(entry + mixLength)

        if length < 0 || length > a.length || length % bytesPerFrame != 0 ||
            length == 0 && m.word(entry + mixFlags) & mixBufferEOS == 0 ||
            start < a.base || start >= a.base + a.count * a.length ||
            start > a.base + a.count * a.length - length {
            return mciInvalidBuffer
        }

        for _, request := range a.waiting {
            if request.descriptor == entry {
                return mciInvalidBuffer
            }
        }

        if length != 0 {
            packets[i] = a.decode(m.read(start, length))
        }
    }

    if now := time.Now(); now.After(a.next) {
        a.next = now
    }

    for i, packet := range packets {
        frames := len(packet.Samples) / a.channels
        a.next = a.next.Add(time.Duration(frames) * time.Second / time.Duration(a.rate))
        a.waiting = append(a.waiting, mixCompletion{
            due:        a.next,
            descriptor: p[1] + i * mixDescriptorBytes,
        })

        if frames == 0 {
            continue
        }

        if len(a.ready) >= maxMixBuffers {
            //bound retained data when a headless caller does not drain audio
            a.ready = a.ready[1:]
        }

        a.ready = append(a.ready, packet)
    }

    return rcOK
}

// decode normalizes one guest buffer to signed PCM. The current output
// controls apply later when a slice of this buffer reaches the host.
func (a *audioMixer) decode(raw []byte) AudioPacket {
    return decodePCM(raw, a.bits, a.rate, a.channels)
}

// decodePCM normalizes one whole-frame slice from DART or a WAVE file.
// Eight-bit samples use unsigned silence and sixteen-bit samples are signed.
func decodePCM(raw []byte, bits, rate, channels int) AudioPacket {
    const center = 1 << (byteBits - 1) // Unsigned PCM silence.

    samples := make([]int16, len(raw) / (bits / byteBits))

    for i := range samples {
        var value int

        if bits == byteBits {
            value = (int(raw[i]) - center) << byteBits
        } else {
            value = int(int16(le.Uint16(raw[i * wordBytes:])))
        }

        samples[i] = int16(value)
    }

    return AudioPacket{Rate: rate, Channels: channels, Samples: samples}
}

// completeAudio calls guest code on the process CPU only. Callbacks may
// enqueue new buffers, close the device or release the descriptor array.
func (m *Machine) completeAudio(now time.Time) {
    const writeComplete = 0x0002 // MIX_WRITE_COMPLETE

    a := &m.audio

    for left := len(a.waiting); left > 0 && len(a.waiting) != 0; left-- {
        head := a.waiting[0]

        if head.due.After(now) {
            break
        }

        a.waiting = a.waiting[1:]

        if a.event != nullPointer {
            m.invoke(a.event, rcOK, head.descriptor, writeComplete)
        }
    }
}
