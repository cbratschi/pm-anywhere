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

    const (
        enterKey     = 0x1c0d // Scan code 1Ch and carriage return.
        backspaceKey = 0x0e08 // Scan code 0Eh and backspace.
        escapeKey    = 0x011b // Scan code 01h and escape.
    )

    key, ok := singleBytePages[guestCodePage].EncodeRune(ch)

    if !ok || key == 0 {
        return fmt.Errorf("invalid console character %U", ch)
    }

    m.console.key = int(key)

    switch key {
        case '\n', '\r':
            m.console.key = enterKey

        case '\b':
            m.console.key = backspaceKey

        case '\x1b':
            m.console.key = escapeKey
    }

    return m.Run()
}

// flatToSel converts a guest address or imported function into a far pointer.
// Segmented calls keep their Pascal calling convention in both console modes.
func (m *Machine) flatToSel(addr int) int {
    if addr == nullPointer {
        return nullPointer
    }

    if index, ok := m.importIndex(m.fallbackAPIAddress(addr)); ok {
        addr = m.termStub(index)
    }

    return m.tilePointer(addr)
}

// tilePointer aliases a 64 KiB guest tile and preserves its linear offset.
func (m *Machine) tilePointer(addr int) int {
    if addr < nullPointer || addr >= tileAddressLimit {
        return nullPointer
    }

    base := addr & -tileBytes

    //preserve the loader's executable selector for a tiled code object
    if selector := m.Image.aliases[base]; selector != nullHandle {
        return selector << wordBits | addr & wordMask
    }

    if m.segments[base] == 0 {
        slot := aliasSelector(len(m.Image.aliases) + len(m.segments))

        m.segments[base] = slot
        bits := writableData

        if base == traps {
            bits = readableCode
        }

        m.descriptor(slot, base, bits, tileMode)
    }

    return m.segments[base] << wordBits | addr & wordMask
}

// segment resolves a system selector or a static or dynamic guest alias.
func (m *Machine) segment(s int) int {
    if s == gis >> tileSelectorShift {
        return gis
    }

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

    if s & localTableBit != 0 && s > descriptorBytes && s < ldtBytes {
        return s / descriptorBytes * tileBytes
    }

    panic(fmt.Errorf("unknown selector %#x", s))
}
