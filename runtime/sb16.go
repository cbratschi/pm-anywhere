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
    mixer   [256]byte
    index   byte
    reset   bool
    reply   [2]byte
    pending int
}

// resetMixer starts with symmetric master/voice levels, centered tone
// controls and the analog output switches enabled.
func (s *soundBlaster) resetMixer() {
    s.mixer = [256]byte{
        0x30: 0xc0,
        0x31: 0xc0,
        0x32: 0xc0,
        0x33: 0xc0,
        0x34: 0x80,
        0x35: 0x80,
        0x3c: 0x1f,
        0x44: 0x80,
        0x45: 0x80,
        0x46: 0x80,
        0x47: 0x80,
    }
}

// input returns an open bus for unconnected ports. Status polling never
// blocks the CPU waiting for a host device.
func (s *soundBlaster) input(port, size int) uint32 {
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
    if size != 1 {
        return
    }

    switch port - sbBase {
        case 4:
            s.index = v

        case 5:
            if s.index == 0 {
                s.resetMixer()
            } else {
                s.mixer[s.index] = v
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
