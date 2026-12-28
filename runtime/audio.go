package pm

import "time"

// MCI command IDs, flags and device types use the packed OS/2 MCIOS2.H ABI.
const (
    mciOpen          = 1
    mciClose         = 2
    mciPlay          = 4
    mciSeek          = 5
    mciStop          = 6
    mciPause         = 7
    mciSet           = 12
    mciResume        = 29
    mciAcquireDevice = 23
    mciReleaseDevice = 24
    mciMasterAudio   = 25
    mciBuffer        = 62
    mciMixSetup      = 63
    mciWaveAudio     = 7 // MCI_DEVTYPE_WAVEFORM_AUDIO
    mciOpenTypeID    = 0x1000
    mciSequencer     = 8 // MCI_DEVTYPE_SEQUENCER
    mciAmpMix        = 9 // MCI_DEVTYPE_AUDIO_AMPMIX
    sequenceDevice   = 2 // Virtual MIDI output.
    mixerDevice      = 1 // One process-private amplifier-mixer ID.
)

// Multimedia command results from MEERROR.H.
const (
    mciInvalidDevice    = 5001
    mciNoMemory         = 5008
    mciAlreadyOpen      = 5009
    mciMissingParameter = 5017
    mciUnsupported      = 5018
    mciNotReady         = 5020
    mciBadType          = 5045
    mciInvalidBuffer    = 5050
    mciInvalidFlag      = 5054
)

// audioMixer owns the process's virtual amplifier-mixer device.
type audioMixer struct {
    open, reset          bool
    rate, bits, channels int // PCM frames per second, bits per sample and channel count.
    event                int // Guest MIXEREVENT procedure, never a host address.
    base, list           int // Owned sample allocation and caller's MCI_MIX_BUFFER array.
    count, length        int // Allocated descriptors and bytes in each buffer.
    waiting              []mixCompletion
    next                 time.Time // Playback position after the last submitted buffer.
    filters              [audioStereo]toneFilter
    delivered            time.Time // End of PCM already sent to the host.
    wake                 time.Time // Next delivery while a large DART buffer is playing.
    ready                []AudioPacket
}

// audioCommand dispatches playback commands to the virtual OS/2 audio device. Only the
// USHORT usDeviceID field is changed in the caller's MCI_OPEN_PARMS.
func (m *Machine) audioCommand(p params) int {
    const (
        deviceOffset = dwordBytes                 // HWND precedes usDeviceID and usReserved0.
        typeOffset   = deviceOffset + 2 * wordBytes // pszDeviceType with MCI_OPEN_TYPE_ID.
    )

    if p[1] == mciOpen {
        if p[3] == nullPointer {
            return mciMissingParameter
        }

        if p[2] & mciOpenTypeID == 0 {
            return mciBadType
        }

        var device [wordBytes]byte

        switch m.word(p[3] + typeOffset) & wordMask {
            case mciAmpMix:
                if m.audio.open {
                    return mciAlreadyOpen
                }

                m.audio.open = true

                le.PutUint16(device[:], mixerDevice)

            case mciSequencer:
                if rc := m.openSequence(p[2], p[3]); rc != rcOK {
                    return rc
                }

                le.PutUint16(device[:], sequenceDevice)

            default:
                return mciBadType
        }

        m.write(p[3] + deviceOffset, device[:])

        return rcOK
    }

    if p[0] == sequenceDevice {
        return m.sequenceCommand(p)
    }

    if !m.audio.open || p[0] != mixerDevice {
        return mciInvalidDevice
    }

    switch p[1] {
        case mciClose:
            m.releaseAudioBuffers()

            m.audio = audioMixer{reset: m.audio.reset}

        case mciMixSetup:
            return m.setupMixer(p[2], p[3])

        case mciBuffer:
            return m.mixerBuffers(p[2], p[3])

        case mciStop, mciReleaseDevice:
            m.audio.stop()

        case mciAcquireDevice:
            //the virtual mixer cannot be claimed by another process

        default:
            return mciUnsupported
    }

    return rcOK
}
