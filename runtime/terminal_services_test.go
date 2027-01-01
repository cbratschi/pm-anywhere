package pm

import (
    "bytes"
    "strings"
    "testing"
)

// TestTerminalEnvironment checks that byte offsets survive non-ASCII
// variables and that a change of VIO mode preserves user overrides.
func TestTerminalEnvironment(t *testing.T) {
    const (
        name   = rasterPage
        result = name + maxGuestText
    )

    m := newAPIMachine(t)
    entries := []string{"HOME=C:\\Zürich", "TERM=dumb", "term=ansi", "Grösse=klein", "LAST=end"}

    if err := m.SetEnvironment(entries); err != nil {
        t.Fatal(err)
    }

    if err := m.EnableTerminal(); err != nil {
        t.Fatal(err)
    }

    previous := m.read(env, page)

    for _, bad := range []string{"bad", "=unknown", "A=bad\x00key", "B=☕", "C=" + strings.Repeat("x", page)} {
        if err := m.SetEnvironment([]string{bad}); err == nil || !bytes.Equal(m.read(env, page), previous) {
            t.Fatal("accepted an invalid environment or partially replaced the previous one")
        }
    }

    for key, want := range map[string]string{
        "HOME":    "C:\\Zürich",
        "term":    "ansi",
        "grösse":  "klein",
        "LAST":    "end",
        "TERMCAP": "C:\\TERMCAP.DAT",
        "TMP":     "C:\\TEMP",
        "TEMP":    "C:\\TEMP",
    } {
        m.putText(name, key, maxGuestText)

        if m.dosScanEnv(params{name, result}) != rcOK || m.text(m.word(result)) != want {
            t.Fatal("unexpected environment lookup for", key)
        }
    }
}

// TestTerminalLine submits a partial ASCII edit and a burst with two
// lines. The first call ends at CR and leaves the next line queued.
func TestTerminalLine(t *testing.T) {
    const (
        info     = 0                  // Start of the data selector.
        out      = info + 2 * wordBytes // After STRINGINBUF.
        capacity = 12                 // Enough for both lines and both turnaround bytes.
        expected = "ab\r"
    )

    f := newFarFixture(t)
    m := f.m
    device := m.consoleDevice()
    read := []int{nullHandle, kbdWait, info, farDataSelector, out, farDataSelector}

    m.putShort(rasterPage + info, capacity)

    device.key = 'a'

    if f.call(t, "KBDCALLS.9", read...) != wait || !m.ConsoleWaiting() {
        t.Fatal("a partial line did not request keyboard input")
    }

    device.key = 'x'
    device.keys = []int{'\b', 'b', '\r', 'z', '\r'}

    f.success(t, "KBDCALLS.9", read...)

    if m.ConsoleWaiting() || string(m.read(rasterPage + out, len(expected))) != expected ||
        int(le.Uint16(m.read(rasterPage + info + wordBytes, wordBytes))) != len("ab") || device.key != 'z' {
        t.Fatal("a buffered line lost editing state, the terminator or the next key")
    }

    f.success(t, "KBDCALLS.13", nullHandle)

    if device.key != noQueuedKey || len(device.keys) != 0 {
        t.Fatal("KbdFlushBuffer left unread input")
    }
}

// TestTerminalColors checks a split CSI write, the VIO palette and the
// difference between display colors and the raw attribute in video RAM.
func TestTerminalColors(t *testing.T) {
    const (
        record       = 0  // Start of the synthetic data segment.
        brightRed    = 12 // VGA entry selected by SGR 1 and 31.
        blueOnScreen = 1
        redOnBlue    = 0x1c
        mapped       = 0x11
        paletteSize  = vioStateBytes + wordBytes
        output       = (textColumns + 2) * cellBytes // CUP row 2, column 3.
    )

    f := newFarFixture(t)
    m := f.m

    f.success(t, "VIOCALLS.5", vioHandle, ansiOn)
    f.success(t, "VIOCALLS.3", vioHandle, record, farDataSelector)

    if le.Uint16(m.read(rasterPage, wordBytes)) != ansiOn {
        t.Fatal("VioSetAnsi did not enable control sequences")
    }

    m.videoTTY([]byte("\x1b[2;3H\x1b[1;3"))
    m.videoTTY([]byte("1;44mA"))

    if !bytes.Equal(m.read(video + output, cellBytes), []byte{'A', redOnBlue}) {
        t.Fatal("split SGR changed the cursor or character colors")
    }

    m.putShort(rasterPage, paletteSize)
    m.putShort(rasterPage + wordBytes, vioPalette)
    m.putShort(rasterPage + vioValueOffset, brightRed)
    m.putShort(rasterPage + vioStateBytes, blueOnScreen)
    f.success(t, "VIOCALLS.51", vioHandle, record, farDataSelector)
    m.putShort(rasterPage + vioStateBytes, brightRed)
    f.success(t, "VIOCALLS.49", vioHandle, record, farDataSelector)

    m.term = m.console
    screen, _, err := m.TerminalScreen()

    if err != nil || screen[output + cellAttribute] != mapped ||
        m.read(video + output, cellBytes)[cellAttribute] != redOnBlue ||
        le.Uint16(m.read(rasterPage + vioStateBytes, wordBytes)) != blueOnScreen {
        t.Fatal("palette update changed video memory or missed the display", err)
    }
}
