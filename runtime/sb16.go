package pm

// The guest sees one private mixer at 220h. No operation opens an audio
// device, accesses host ports or changes a system volume.
const (
    sbBase   = 0x220
    hookInsn = 2   // UC_HOOK_INSN
    insnIn   = 218 // UC_X86_INS_IN
    insnOut  = 500 // UC_X86_INS_OUT
)

// soundBlaster models the indexed CT1745 mixer and the DSP identification
// handshake. DMA, interrupts, recording and audio synthesis are absent.
type soundBlaster struct {
    mixer    [256]byte
    index    byte
    reset    bool
    reply    [2]byte
    pending  int
    changed  bool // A guest wrote a playback control since the last host update.
    accessed bool // A speculative turn must replay any port I/O on the owning CPU.
}

// resetMixer starts Master, Voice and MIDI at unity gain with centered
// tone controls and the analog output switches enabled.
func (s *soundBlaster) resetMixer() {
    const (
        outputSwitches = 0x3c // CT1745 Output Mixer Switches
        enableAnalog   = 0x1f // Microphone, CD and line inputs.
    )

    clear(s.mixer[:])

    s.mixer[outputSwitches] = enableAnalog

    for channel := range audioStereo {
        s.mixer[sbMaster + channel] = sbDefaultVolume
        s.mixer[sbVoice + channel] = sbDefaultVolume
        s.mixer[sbMIDI + channel] = sbDefaultVolume
        s.mixer[sbTreble + channel] = sbToneCenter
        s.mixer[sbBass + channel] = sbToneCenter
    }
}

// input returns an open bus for unconnected ports. Status polling never
// blocks the CPU waiting for a host device.
func (s *soundBlaster) input(port, size int) uint32 {
    s.accessed = true

    if size != 1 {
        return 0xffffffff
    }

    switch port - sbBase {
        case 4:
            return uint32(s.index)

        case 5:
            return uint32(s.mixer[s.index])

        case 10:
            if s.pending > 0 {
                v := s.reply[0]
                s.reply[0] = s.reply[1]

                s.pending--

                return uint32(v)
            }

        case 12:
            return 0

        case 14:
            if s.pending != 0 {
                return 0x80
            }

            return 0
    }

    return 0xff
}

// output consumes a byte OUT in this guest's mixer and DSP. Single-byte
// input returns digital silence without opening or sampling any host device.
func (s *soundBlaster) output(port, size int, v byte) {
    s.accessed = true

    if size != 1 {
        return
    }

    switch port - sbBase {
        case 4:
            s.index = v

        case 5:
            const resetRegisters = 0 // CT1745 Reset Mixer

            if s.index == resetRegisters {
                s.resetMixer()

                s.changed = true
            } else if s.mixer[s.index] != v {
                s.mixer[s.index] = v

                for _, first := range playbackRegisters {
                    if s.index >= first && s.index < first + audioStereo {
                        s.changed = true

                        break
                    }
                }
            }

        case 6:
            if s.reset && v == 0 {
                s.reply[0], s.pending = 0xaa, 1
            }

            s.reset = v & 1 != 0

        case 12:
            switch v {
                case 0x20:
                    s.reply[0], s.pending = 0x80, 1

                case 0xe1:
                    s.reply, s.pending = [2]byte{4, 5}, 2
            }
    }
}
