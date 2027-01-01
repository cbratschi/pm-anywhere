package pm

import (
    "bytes"
    "time"
)

// waveform holds an immutable virtual-drive snapshot and its PCM frame layout.
type waveform struct {
    data                 []byte
    rate, channels, bits int // Frames per second, interleaved channels and bits per sample.
    stride               int // Bytes per complete sample frame.
}

// readWave detaches the validated PCM frames from a mutable guest file.
func readWave(raw []byte) (waveform, bool) {
    wave, valid := waveView(raw)
    wave.data = bytes.Clone(wave.data)

    return wave, valid
}

// waveView checks a RIFF WAVE container and borrows its complete PCM frames.
// Chunk lengths exclude the optional alignment byte following odd data.
func waveView(raw []byte) (waveform, bool) {
    const (
        tagBytes    = 4 // RIFF FourCC length.
        chunkHeader = tagBytes + dwordBytes
        riffHeader  = chunkHeader + tagBytes // RIFF size includes the WAVE form type.
        paddingMask = 1                      // Even-byte alignment of RIFF subchunks.
        channelsAt  = wordBytes              // PCMWAVEFORMAT after wFormatTag.
        rateAt      = channelsAt + wordBytes
        strideAt    = rateAt + 2 * dwordBytes // Sample rate and average byte rate.
        bitsAt      = strideAt + wordBytes
        formatBytes = bitsAt + wordBytes
    )

    if len(raw) < riffHeader || string(raw[:tagBytes]) != "RIFF" ||
        string(raw[chunkHeader:riffHeader]) != "WAVE" {
        return waveform{}, false
    }

    length := le.Uint32(raw[tagBytes:])

    if length < tagBytes || uint64(length) > uint64(len(raw) - chunkHeader) {
        return waveform{}, false
    }

    chunks := raw[riffHeader : chunkHeader + int(length)]

    var wave waveform

    for len(chunks) != 0 {
        if len(chunks) < chunkHeader {
            return waveform{}, false
        }

        size := uint64(le.Uint32(chunks[tagBytes:]))
        padded := size + (size & paddingMask)

        if padded > uint64(len(chunks) - chunkHeader) {
            return waveform{}, false
        }

        body := chunks[chunkHeader : chunkHeader + int(size)]

        switch string(chunks[:tagBytes]) {
            case "fmt ":
                if len(body) < formatBytes || le.Uint16(body) != audioPCM || wave.rate != 0 {
                    return waveform{}, false
                }

                wave.channels = int(le.Uint16(body[channelsAt:]))
                wave.rate = int(le.Uint32(body[rateAt:]))
                wave.stride = int(le.Uint16(body[strideAt:]))
                wave.bits = int(le.Uint16(body[bitsAt:]))

                if wave.channels != audioMono && wave.channels != audioStereo ||
                    wave.rate < minAudioRate || wave.rate > maxAudioRate ||
                    wave.bits != byteBits && wave.bits != wordBits ||
                    wave.stride != wave.channels * wave.bits / byteBits {
                    return waveform{}, false
                }

            case "data":
                if wave.data != nil {
                    return waveform{}, false
                }

                wave.data = body
        }

        chunks = chunks[chunkHeader + int(padded):]
    }

    if len(wave.data) == 0 || wave.stride == 0 || len(wave.data) % wave.stride != 0 {
        return waveform{}, false
    }

    return wave, true
}

// playElement decodes only the next few WAVE buffers. Delayed hosts resume
// from the next sample rather than skipping source data. Post completion
// after the final sample's playback time, even for a short one-packet file.
func (m *Machine) playElement(now time.Time) {
    e := &m.element

    if e.wake.IsZero() || now.Before(e.wake) {
        return
    }

    wave := &e.wave

    if e.cursor == len(wave.data) {
        e.wake = time.Time{}

        m.finishElement(mciNotifySuccessful)

        return
    }

    if now.After(e.next) {
        e.next = now
    }

    chunk := int(outputPeriod * time.Duration(wave.rate) / time.Second) * wave.stride

    for e.next.Before(now.Add(outputLead)) {
        end := min(len(wave.data), e.cursor + chunk)
        packet := decodePCM(wave.data[e.cursor:end], wave.bits, wave.rate, wave.channels)

        if len(e.ready) >= maxMixBuffers {
            //a noninteractive caller may never drain audio
            e.ready = e.ready[1:]
        }

        e.ready = append(e.ready, packet)
        frames := (end - e.cursor) / wave.stride
        e.next = e.next.Add(time.Duration(frames) * time.Second / time.Duration(wave.rate))
        e.cursor = end

        if end == len(wave.data) {
            e.wake = e.next

            return
        }
    }

    e.wake = e.next.Add(outputPeriod - outputLead)
}
