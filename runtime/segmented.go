package pm

import "fmt"

// farImport pairs the exported name with its Pascal argument size.
// Include handles and pointers, excluding the four-byte far return address.
type farImport struct {
    name  string
    bytes int
    call  func(*Machine, string, farArgs) int
}

// segmented lists APIs entered through 16-bit selectors. Keep these keys
// distinct from the flat handlers selected by the LX import traps.
var segmented = map[string]farImport{
    "KBDCALLS.4":  {"KbdCharIn", 8, (*Machine).keyboardCall},
    "KBDCALLS.10": {"KbdGetStatus", 6, (*Machine).keyboardCall},
    "KBDCALLS.11": {"KbdSetStatus", 6, (*Machine).keyboardCall},
    "KBDCALLS.22": {"KbdPeek", 6, (*Machine).keyboardCall},
    "MONCALLS.2":  {"DosMonRead", 14, (*Machine).monitorCall},
    "MONCALLS.3":  {"DosMonClose", 2, (*Machine).monitorCall},
    "MONCALLS.4":  {"DosMonOpen", 8, (*Machine).monitorCall},
    "MONCALLS.5":  {"DosMonReg", 14, (*Machine).monitorCall},
    "MOUCALLS.8":  {"MouGetNumButtons", 6, (*Machine).mouseCall},
    "MOUCALLS.9":  {"MouClose", 2, (*Machine).mouseCall},
    "MOUCALLS.13": {"MouGetNumQueEl", 6, (*Machine).mouseCall},
    "MOUCALLS.15": {"MouGetEventMask", 6, (*Machine).mouseCall},
    "MOUCALLS.16": {"MouSetEventMask", 6, (*Machine).mouseCall},
    "MOUCALLS.17": {"MouOpen", 8, (*Machine).mouseCall},
    "MOUCALLS.18": {"MouRemovePtr", 6, (*Machine).mouseCall},
    "MOUCALLS.19": {"MouGetPtrPos", 6, (*Machine).mouseCall},
    "MOUCALLS.20": {"MouReadEventQue", 10, (*Machine).mouseCall},
    "MOUCALLS.26": {"MouDrawPtr", 2, (*Machine).mouseCall},
    "VIOCALLS.1":  {"VioEndPopUp", 2, (*Machine).videoCall},
    "VIOCALLS.7":  {"VioScrollUp", 16, (*Machine).videoCall},
    "VIOCALLS.9":  {"VioGetCurPos", 10, (*Machine).videoCall},
    "VIOCALLS.11": {"VioPopUp", 6, (*Machine).videoCall},
    "VIOCALLS.15": {"VioSetCurPos", 6, (*Machine).videoCall},
    "VIOCALLS.19": {"VioWrtTTY", 8, (*Machine).videoCall},
    "VIOCALLS.21": {"VioGetMode", 6, (*Machine).videoCall},
    "VIOCALLS.22": {"VioSetMode", 6, (*Machine).videoCall},
    "VIOCALLS.24": {"VioReadCellStr", 14, (*Machine).videoCall},
    "VIOCALLS.26": {"VioWrtNAttr", 12, (*Machine).videoCall},
    "VIOCALLS.27": {"VioGetCurType", 6, (*Machine).videoCall},
    "VIOCALLS.29": {"VioGetFont", 6, (*Machine).videoCall},
    "VIOCALLS.31": {"VioGetBuf", 10, (*Machine).videoCall},
    "VIOCALLS.32": {"VioSetCurType", 6, (*Machine).videoCall},
    "VIOCALLS.43": {"VioShowBuf", 6, (*Machine).videoCall},
    "VIOCALLS.46": {"VioGetConfig", 8, (*Machine).videoCall},
    "VIOCALLS.48": {"VioWrtCharStrAtt", 16, (*Machine).videoCall},
}

// consoleDevice creates one private 80 by 25 text display on demand.
func (m *Machine) consoleDevice() *terminal {
    if m.console == nil {
        uc(memMap(m.handle, video, 65536, 3))

        m.console = &terminal{
            cursor:     -1,
            keyStatus:  [10]byte{10, 0, 9, 0, 13},
            cursorType: [8]byte{14, 0, 15, 0, 1},
        }

        m.resetVideo()
    }

    return m.console
}

// termStub installs one far return per imported ordinal. The interrupt
// transfers control before RETF discards the packed Pascal arguments.
func (m *Machine) termStub(key string) int {
    spec := segmented[key]

    check(spec.bytes > 0, "unknown terminal import %s", key)

    device := m.consoleDevice()

    for index, installed := range device.calls {
        if installed == key {
            return traps + 0xfc00 + index * 8
        }
    }

    check(len(device.calls) < 64, "too many terminal imports")

    addr := traps + 0xfc00 + len(device.calls) * 8
    device.calls = append(device.calls, key)

    m.write(addr, []byte{0xcd, 0xfd, 0x31, 0xd2, 0xca, byte(spec.bytes), 0})

    return addr
}

// termCall decodes a far Pascal call at SS:SP and records actual use
// independently of the flat DosFlatToSel call that obtained the address.
func (m *Machine) termCall(index int) int {
    check(index >= 0 && index < len(m.console.calls), "invalid far call index %d", index)

    key := m.console.calls[index]
    spec := segmented[key]
    ptr := m.segment(m.reg(ss)) + (m.reg(sp) & 65535)
    args := farArgs(m.read(ptr + 4, spec.bytes))

    m.Calls++

    m.LastAPI = spec.name

    if counter := m.farCounters[key]; counter != nil {
        counter.Calls++
    }

    if m.Trace != nil {
        fmt.Fprintf(m.Trace, "%s %s %x\n", key, spec.name, args)
    }

    return m.dispatchFar(key, args)
}

// farArgs holds packed little-endian arguments in reverse declaration order.
type farArgs []byte

// word reads one unsigned 16-bit value at a byte offset.
func (a farArgs) word(offset int) int {
    return int(le.Uint16(a[offset:]))
}

// farPointer resolves a selector and offset, preserving a null far pointer.
func (m *Machine) farPointer(a farArgs, offset int) int {
    selector, delta := a.word(offset + 2), a.word(offset)

    if selector == 0 && delta == 0 {
        return 0
    }

    return m.segment(selector) + delta
}

// putShort updates a packed 16-bit field without overwriting adjacent data.
func (m *Machine) putShort(addr, value int) {
    m.write(addr, []byte{byte(value), byte(value >> 8)})
}

// dispatchFar routes the same Pascal calls for interactive and redirected
// programs. Only the terminal selected by the host accepts live input.
func (m *Machine) dispatchFar(key string, args farArgs) int {
    spec := segmented[key]

    if spec.bytes == 0 || len(args) != spec.bytes {
        return rcInvalidParameter
    }

    return spec.call(m, spec.name, args)
}
