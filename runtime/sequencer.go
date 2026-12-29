package pm

import (
    "runtime"
    "time"

    "pmanywhere/internal/midi"
)

// sequencer renders one virtual MCI sequencer playlist. Its output clock
// runs independently from the waveform mixer's buffer completion events.
type sequencer struct {
    player       *midi.Player
    volume       int // Percentage of the virtual master volume.
    playing      bool
    reset        bool // Discard samples scheduled before a stop, seek or close.
    ending       bool
    notify, user int       // Guest callback window and USHORT notification tag.
    command      int       // MCI command whose completion the owner requested.
    next         time.Time // End of audio already sent to the host.
    wake         time.Time // Next refill deadline, or zero while stopped.
    ready        []AudioPacket
    filters      [audioStereo]toneFilter
}

// fullVolumePercent is MCI's full-scale percentage.
const fullVolumePercent = 100

// openSequence reads consecutive DATA operations from a guest playlist
// terminated by EXIT or BRANCH to the first instruction. No callback or
// branch can cause the parser to visit guest code or loop unboundedly.
func (m *Machine) openSequence(flags, at int) int {
    const (
        openPlaylist     = 0x0800         // MCI_OPEN_PLAYLIST
        element          = 3 * dwordBytes // MCI_OPEN_PARMS.pszElementName
        lengthOffset     = 2 * dwordBytes // DATA_OPERATION length follows the buffer pointer.
        instructionBytes = 4 * dwordBytes // Opcode and three operands.
        maxInstructions  = 256            // Bound lists of very short or empty segments.
        data             = 0              // DATA_OPERATION
        branch           = 1              // BRANCH_OPERATION
        exit             = 5              // EXIT_OPERATION
        beginning        = 0              // First instruction, in playlist operation units.
    )

    if m.sequence.player != nil {
        return mciAlreadyOpen
    }

    if flags & openPlaylist == 0 {
        return mciUnsupported
    }

    list := m.word(at + element)

    if list == nullPointer {
        return mciMissingParameter
    }

    var stream []byte

    for index := range maxInstructions {
        instruction := list + index * instructionBytes

        if instruction > virtualAddressLimit - instructionBytes {
            return mciInvalidBuffer
        }

        opcode := m.word(instruction)
        operand := m.word(instruction + dwordBytes)

        switch opcode {
            case data:
                length := m.word(instruction + lengthOffset)

                if operand == nullPointer || length > maxFile - len(stream) ||
                    operand > virtualAddressLimit - length {
                    return mciInvalidBuffer
                }

                stream = append(stream, m.read(operand, length)...)

            case branch, exit:
                if opcode == branch && operand != beginning {
                    return mciUnsupported
                }

                player, ok := midi.New(stream, opcode == branch)

                if !ok {
                    return mciInvalidBuffer
                }

                m.sequence = sequencer{
                    player: player,
                    volume: fullVolumePercent,
                    reset:  m.sequence.reset,
                }

                return rcOK

            default:
                return mciUnsupported
        }
    }

    return mciInvalidBuffer
}

// MM_MCINOTIFY reports a completion reason, USHORT user tag, device and
// original command. A paused play retains its request until it finishes.
const (
    mmMCINotify         = 0x0500
    mciNotifySuccessful = 0
    mciNotifySuperseded = 1
    mciNotifyAborted    = 2
)

// postMCINotify publishes a completed operation to a live PM window.
// OS/2 packs the reason and device into the low words of mp1 and mp2.
func (m *Machine) postMCINotify(hwnd, user, device, command, reason int) {
    if hwnd == nullHandle {
        return
    }

    owner := m.messageFrame(hwnd)
    mp1 := reason | user << wordBits
    mp2 := device | command << wordBits

    if owner.liveWindow(hwnd) {
        owner.post(event{hwnd, mmMCINotify, mp1, mp2})
    }
}

// notifySequence completes the active MIDI request at most once.
func (m *Machine) notifySequence(reason int) {
    s := &m.sequence

    m.postMCINotify(s.notify, s.user, sequenceDevice, s.command, reason)

    s.notify = nullHandle
}

// sequenceCommand controls the guest's MIDI playlist and its independent
// volume. Playback is asynchronous, with optional MM_MCINOTIFY delivery.
func (m *Machine) sequenceCommand(p params) int {
    const (
        notify    = 0x0001         // MCI_NOTIFY
        from      = 0x0004         // MCI_FROM
        start     = 0              // Position of the first playlist operation.
        toStart   = 0x0100         // MCI_TO_START
        setVolume = 0x80000        // MCI_SET_VOLUME
        level     = 4 * dwordBytes // MCI_SEQ_SET_PARMS.ulLevel
    )

    s := &m.sequence

    if s.player == nil {
        return mciInvalidDevice
    }

    switch p[1] {
        case mciClose:
            m.notifySequence(mciNotifyAborted)

            m.sequence = sequencer{reset: s.reset || !s.next.IsZero()}

        case mciStop, mciPause, mciReleaseDevice:
            s.reset = s.reset || !s.next.IsZero()
            s.playing = false
            s.wake, s.next = time.Time{}, time.Time{}
            s.ready = nil

            if p[1] == mciStop {
                m.notifySequence(mciNotifyAborted)
                s.player.Rewind()

                s.ending = false

                clear(s.filters[:])
            }

        case mciSeek:
            if p[2] & toStart == 0 {
                return mciUnsupported
            }

            m.notifySequence(mciNotifyAborted)
            s.player.Rewind()
            clear(s.filters[:])

            s.ending = false
            s.reset = s.reset || !s.next.IsZero()
            s.ready = nil
            s.wake, s.next = time.Time{}, time.Time{}

        case mciPlay, mciResume:
            if p[2] & (notify | from) != 0 && p[3] == nullPointer {
                return mciMissingParameter
            }

            if p[2] & from != 0 && m.word(p[3] + dwordBytes) != start {
                return mciUnsupported
            }

            if p[1] == mciPlay || p[2] & notify != 0 {
                m.notifySequence(mciNotifySuperseded)
            }

            if p[2] & from != 0 {
                s.player.Rewind()
                clear(s.filters[:])

                s.reset = s.reset || !s.next.IsZero()
                s.ready = nil
            }

            if p[2] & notify != 0 {
                s.notify, s.user = m.word(p[3]), p[4] & wordMask
                s.command = p[1]
            }

            s.playing, s.ending = true, false
            s.wake = time.Time{}
            s.next = time.Now()

            m.playMusic(s.next)

        case mciSet:
            if p[2] & setVolume == 0 || p[3] == nullPointer {
                return mciUnsupported
            }

            s.volume = min(fullVolumePercent, m.word(p[3] + level))

        case mciAcquireDevice:
            //the virtual sequencer is private to this process

        default:
            return mciUnsupported
    }

    return rcOK
}

// sequenceLead reserves enough music to span a busy display turn. Browser
// scheduling and software rendering can delay a refill by two additional
// packets. This leaves input-triggered DART effects on their shorter lead.
func sequenceLead() time.Duration {
    const browserMargin = 2 * outputPeriod

    if runtime.GOOS == "js" {
        return outputLead + browserMargin
    }

    return outputLead
}

// playMusic keeps a short, bounded lead over the presentation clock.
// The last buffer finishes before the owner receives an end notification.
func (m *Machine) playMusic(now time.Time) {
    const packetFrames = int(midi.Rate * outputPeriod / time.Second)

    s := &m.sequence

    if !s.playing || now.Before(s.wake) {
        return
    }

    if s.ending {
        s.playing = false
        s.wake = time.Time{}

        m.notifySequence(mciNotifySuccessful)

        return
    }

    if now.After(s.next) {
        s.next = now
    }

    gain := float64(s.volume) / fullVolumePercent
    lead := sequenceLead()

    for s.next.Before(now.Add(lead)) {
        samples := s.player.Render(packetFrames, gain)

        if len(samples) > 0 {
            if len(s.ready) >= maxMixBuffers {
                s.ready = s.ready[1:]
            }

            s.ready = append(s.ready, AudioPacket{
                Rate:     midi.Rate,
                Channels: audioStereo,
                Samples:  samples,
                Music:    true,
            })
            s.next = s.next.Add(time.Duration(len(samples) / audioStereo) * time.Second / midi.Rate)
        }

        if len(samples) < packetFrames * audioStereo {
            s.ending = true
            s.wake = s.next

            return
        }
    }

    s.wake = s.next.Add(outputPeriod - lead)
}
