package pm

import "fmt"

// ConsoleWaiting reports a suspended blocking keyboard read on a redirected
// console. Interactive VIO sessions use TerminalKey instead.
func (m *Machine) ConsoleWaiting() bool {
    return !m.stopped && m.term == nil && m.console != nil && m.console.reading
}

// ConsoleKey supplies one character to a suspended OS/2 keyboard read.
// A line feed represents Enter. Unsupported characters leave the read pending.
func (m *Machine) ConsoleKey(ch rune) error {
    if !m.ConsoleWaiting() {
        return fmt.Errorf("no pending console read")
    }

    key, ok := singleBytePages[850].EncodeRune(ch)

    if !ok || key == 0 {
        return fmt.Errorf("invalid console character %U", ch)
    }

    m.console.key = int(key)

    switch key {
        case '\n', '\r':
            m.console.key = 0x1c0d

        case '\b':
            m.console.key = 0x0e08

        case 27:
            m.console.key = 0x011b
    }

    return m.Run()
}

// flatToSel converts a guest address or imported function into a far pointer.
// Segmented calls keep their Pascal calling convention in both console modes.
func (m *Machine) flatToSel(addr int) int {
    if addr == 0 {
        return 0
    }

    if api := m.api(addr); api != "" {
        check(segmented[api].bytes != 0, "unsupported 16-bit import %s", api)

        addr = m.termStub(api)
    }

    return m.tilePointer(addr)
}

// tilePointer aliases a 64 KiB guest tile and preserves its linear offset.
func (m *Machine) tilePointer(addr int) int {
    base := addr & -65536

    if m.segments[base] == 0 {
        slot := 32 + 8 * (len(m.Image.aliases) + len(m.segments))

        check(slot < 4096, "out of selectors")

        m.segments[base] = slot
        bits := 0x93

        if base == traps {
            bits = 0x9b
        }

        m.descriptor(slot, base, bits, 0)
    }

    return m.segments[base] << 16 | addr & 65535
}

// segment resolves a selector allocated by DosFlatToSel to its 64 KiB tile.
func (m *Machine) segment(s int) int {
    for base, slot := range m.segments {
        if slot == s {
            return base
        }
    }

    for base, slot := range m.Image.aliases {
        if slot == s {
            return base
        }
    }

    panic(fmt.Errorf("unknown selector %#x", s))
}
