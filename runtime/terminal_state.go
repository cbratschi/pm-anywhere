package pm

// vioStateBytes covers the USHORT length, type and value at the start of
// VIOPALSTATE, VIOOVERSCAN and VIOINTENSITY. Each palette color adds a USHORT.
const (
    vioStateBytes   = 3 * wordBytes
    vioValueOffset  = 2 * wordBytes
    vioPalette      = 0
    vioOverscan     = 1
    vioIntensity    = 2
    vioBlink        = 0
    vioBright       = 1
    ansiOff         = 0
    ansiOn          = 1
    vgaColors       = 16 // Four-bit attribute nibbles.
    colorMask       = vgaColors - 1
    backgroundShift = 4
    brightBit       = 1 << (backgroundShift - 1)
)

// textDisplay keeps the physical palette separate from the raw VIO cells.
// A palette change also affects cells the application has already written.
type textDisplay struct {
    palette                     [vgaColors]byte
    border                      byte
    intensity                   int
    ansi                        int
    attribute                   byte
    sequence                    []byte // An escape may span several DosWrite calls.
    saved                       int    // Saved ANSI cursor cell.
    wrap, pendingWrap           bool   // The last column wraps only on subsequent output.
    reverse, concealed, graphic bool   // ANSI video attributes and the alternate PC font.
}

// initialize restores the native 16-color text page and default attributes.
func (d *textDisplay) initialize() {
    d.ansi, d.intensity = ansiOn, vioBright
    d.attribute = defaultAttribute
    d.wrap = true

    for i := range d.palette {
        d.palette[i] = byte(i)
    }
}

// applyColors resolves the virtual adapter's color registers for a snapshot.
// Blink mode displays the visible phase with an eight-color background.
func (d *textDisplay) applyColors(cells []byte) {
    for i := cellAttribute; i < len(cells); i += cellBytes {
        value := cells[i]
        foreground, background := value & colorMask, value >> backgroundShift

        if d.intensity == vioBlink {
            background &^= brightBit
        }

        cells[i] = d.palette[foreground] | d.palette[background] << backgroundShift
    }
}

// vioSetAnsi selects escape interpretation on this virtual text device.
func (m *Machine) vioSetAnsi(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    mode := a.popWord()

    if mode != ansiOn && mode != ansiOff {
        return rcVIOInvalidParams
    }

    display := &m.console.display
    display.ansi, display.sequence = mode, nil
    display.pendingWrap = false

    return rcOK
}

// vioGetAnsi writes the current ANSI mode as a USHORT.
func (m *Machine) vioGetAnsi(a farArgs) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    out := m.popPointer(&a)

    if !m.guestBuffer(out, wordBytes, writeAccess) {
        return rcVIOInvalidParams
    }

    m.putShort(out, m.console.display.ansi)

    return rcOK
}

// vioGetState returns the requested packed VIO state.
func (m *Machine) vioGetState(a farArgs) int {
    return m.textState(a, false)
}

// vioSetState updates supported VIO state without changing the host display.
func (m *Machine) vioSetState(a farArgs) int {
    return m.textState(a, true)
}

// textState checks the complete record and all palette values before
// changing the adapter. Unsupported controller modes fail explicitly.
func (m *Machine) textState(a farArgs, set bool) int {
    if a.popWord() != vioHandle {
        return rcVIOInvalidHandle
    }

    addr := m.popPointer(&a)
    access := readAccess

    if !set {
        access = dataPermissions
    }

    if !m.guestBuffer(addr, vioStateBytes, access) {
        return rcVIOInvalidParams
    }

    header := farArgs(m.read(addr, vioStateBytes))
    size, kind, value := header.word(0), header.word(wordBytes), header.word(vioValueOffset)
    display := &m.console.display

    if kind != vioPalette && size != vioStateBytes {
        return rcVIOInvalidLength
    }

    switch kind {
        case vioIntensity:
            if set {
                if value != vioBlink && value != vioBright {
                    return rcVIOInvalidParams
                }

                display.intensity = value
            } else {
                m.putShort(addr + vioValueOffset, display.intensity)
            }

        case vioOverscan:
            if set {
                if value >= vgaColors {
                    return rcVIOInvalidParams
                }

                display.border = byte(value)
            } else {
                m.putShort(addr + vioValueOffset, int(display.border))
            }

        case vioPalette:
            count := (size - vioStateBytes) / wordBytes

            if count <= 0 || size % wordBytes != 0 || value + count > vgaColors ||
                !m.guestBuffer(addr, size, access) {
                return rcVIOInvalidLength
            }

            palette := display.palette

            for i := range count {
                slot := addr + vioStateBytes + i * wordBytes

                if set {
                    color := le.Uint16(m.read(slot, wordBytes))

                    if color >= vgaColors {
                        return rcVIOInvalidParams
                    }

                    palette[value + i] = byte(color)
                } else {
                    m.putShort(slot, int(palette[value + i]))
                }
            }

            display.palette = palette

        default:
            return rcVIOInvalidParams
    }

    return rcOK
}
