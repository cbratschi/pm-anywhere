package pm

import "fmt"

// farImport pairs the exported name with its Pascal argument size.
// Include handles and pointers, excluding the four-byte far return address.
type farImport struct {
    name  string
    bytes int
    call  func(*Machine, farArgs) int
}

// segmented lists APIs entered through 16-bit selectors. Keep these keys
// distinct from the flat handlers selected by the LX import traps.
var segmented = map[string]farImport{
    "DOSCALLS.8":   {"DosGetInfoSeg", 2 * dwordBytes, (*Machine).dosGetInfoSeg},
    "DOSCALLS.14":  {"DosSetSigHandler", 16, (*Machine).dosSetSigHandler},
    "DOSCALLS.15":  {"DosFlagProcess", 8, (*Machine).dosFlagProcess},
    "DOSCALLS.75":  {"DosQFileMode", 3 * dwordBytes, (*Machine).dosQFileMode},
    "DOSCALLS.790": {"VioGetMode", 6, (*Machine).vioGetMode},
    "DOSCALLS.791": {"VioSetMode", 6, (*Machine).vioSetMode},
    "DOSCALLS.814": {"VioGetConfig", 8, (*Machine).vioGetConfig},
    "KBDCALLS.4":   {"KbdCharIn", 8, (*Machine).kbdCharIn},
    "KBDCALLS.9":   {"KbdStringIn", 12, (*Machine).kbdStringIn},
    "KBDCALLS.10":  {"KbdGetStatus", 6, (*Machine).kbdGetStatus},
    "KBDCALLS.11":  {"KbdSetStatus", 6, (*Machine).kbdSetStatus},
    "KBDCALLS.13":  {"KbdFlushBuffer", 2, (*Machine).kbdFlushBuffer},
    "KBDCALLS.22":  {"KbdPeek", 6, (*Machine).kbdPeek},
    "MONCALLS.2":   {"DosMonRead", 14, (*Machine).dosMonRead},
    "MONCALLS.3":   {"DosMonClose", 2, (*Machine).dosMonClose},
    "MONCALLS.4":   {"DosMonOpen", 8, (*Machine).dosMonOpen},
    "MONCALLS.5":   {"DosMonReg", 14, (*Machine).dosMonReg},
    "MOUCALLS.8":   {"MouGetNumButtons", 6, (*Machine).mouGetNumButtons},
    "MOUCALLS.9":   {"MouClose", 2, (*Machine).mouClose},
    "MOUCALLS.13":  {"MouGetNumQueEl", 6, (*Machine).mouGetNumQueEl},
    "MOUCALLS.15":  {"MouGetEventMask", 6, (*Machine).mouGetEventMask},
    "MOUCALLS.16":  {"MouSetEventMask", 6, (*Machine).mouSetEventMask},
    "MOUCALLS.17":  {"MouOpen", 8, (*Machine).mouOpen},
    "MOUCALLS.18":  {"MouRemovePtr", 6, (*Machine).mouRemovePtr},
    "MOUCALLS.19":  {"MouGetPtrPos", 6, (*Machine).mouGetPtrPos},
    "MOUCALLS.20":  {"MouReadEventQue", 10, (*Machine).mouReadEventQue},
    "MOUCALLS.26":  {"MouDrawPtr", 2, (*Machine).mouDrawPtr},
    "PMSHAPI.93":   {"WinSetTitle", dwordBytes, (*Machine).winSetTitle},
    "PMSHAPI.97":   {"WinSetTitleAndIcon", 2 * dwordBytes, (*Machine).winSetTitleAndIcon},
    "VIOCALLS.1":   {"VioEndPopUp", 2, (*Machine).vioEndPopUp},
    "VIOCALLS.3":   {"VioGetAnsi", 6, (*Machine).vioGetAnsi},
    "VIOCALLS.5":   {"VioSetAnsi", 4, (*Machine).vioSetAnsi},
    "VIOCALLS.7":   {"VioScrollUp", 16, (*Machine).vioScrollUp},
    "VIOCALLS.9":   {"VioGetCurPos", 10, (*Machine).vioGetCurPos},
    "VIOCALLS.11":  {"VioPopUp", 6, (*Machine).vioPopUp},
    "VIOCALLS.15":  {"VioSetCurPos", 6, (*Machine).vioSetCurPos},
    "VIOCALLS.19":  {"VioWrtTTY", 8, (*Machine).vioWrtTTY},
    "VIOCALLS.21":  {"VioGetMode", 6, (*Machine).vioGetMode},
    "VIOCALLS.22":  {"VioSetMode", 6, (*Machine).vioSetMode},
    "VIOCALLS.24":  {"VioReadCellStr", 14, (*Machine).vioReadCellStr},
    "VIOCALLS.26":  {"VioWrtNAttr", 12, (*Machine).vioWrtNAttr},
    "VIOCALLS.27":  {"VioGetCurType", 6, (*Machine).vioGetCurType},
    "VIOCALLS.29":  {"VioGetFont", 6, (*Machine).vioGetFont},
    "VIOCALLS.31":  {"VioGetBuf", 10, (*Machine).vioGetBuf},
    "VIOCALLS.32":  {"VioSetCurType", 6, (*Machine).vioSetCurType},
    "VIOCALLS.43":  {"VioShowBuf", 6, (*Machine).vioShowBuf},
    "VIOCALLS.46":  {"VioGetConfig", 8, (*Machine).vioGetConfig},
    "VIOCALLS.48":  {"VioWrtCharStrAtt", 16, (*Machine).vioWrtCharStrAtt},
    "VIOCALLS.49":  {"VioGetState", 6, (*Machine).vioGetState},
    "VIOCALLS.51":  {"VioSetState", 6, (*Machine).vioSetState},
}

// farBinding records a Pascal method and its original LX slot. Use the
// index so growing the flat table never detaches an observation counter.
type farBinding struct {
    index int
    spec  farImport
}

// farStubBase reserves a separate part of the trap tile for Pascal calls.
// INT imm8 advances IP by two bytes. The CPU loop reports the last byte of
// the interrupt, so retrying rewinds one byte to the instruction boundary.
const (
    farStubBase       = 0xfc00
    farStubBytes      = 8  // Seven instruction bytes plus padding.
    maxFarImports     = 64 // Keep the original half-kilobyte stub reservation.
    farStubEnd        = farStubBase + maxFarImports * farStubBytes
    farInterruptDelta = 1
    interruptOpcode   = 0xcd // INT imm8 enters the host dispatcher.
    farVector         = 0xfd // Private vector for the segmented OS/2 entry points.
    xorRegister       = 0x31 // XOR r/m16, r16 in a 16-bit code segment.
    bothDX            = 0xd2 // ModR/M byte selecting DX for both operands.
    farReturnOpcode   = 0xca // RETF imm16 releases the guest's Pascal argument block.
    firstFarInterrupt = farStubBase + farInterruptDelta
    farReturnBytes    = 2 * wordBytes // IP and CS on the guest stack.
)

// farInterruptIndex checks the offset of the INT FDh instruction inside
// a 16-bit tiled stub. Only exact interrupt boundaries select a binding.
func farInterruptIndex(offset int) (int, bool) {
    delta := offset - firstFarInterrupt

    return delta / farStubBytes, offset >= firstFarInterrupt &&
        offset < farStubEnd && delta % farStubBytes == 0
}

// consoleDevice creates one private 80 by 25 text display on demand.
func (m *Machine) consoleDevice() *terminal {
    const (
        cursorRows  = 2             // Default underline covers the last two scan lines.
        cursorWidth = 1             // One text cell.
        endRow      = wordBytes     // VIOCURSORINFO.cEnd.
        width       = 2 * wordBytes // VIOCURSORINFO.cx.
    )

    if m.console == nil {
        uc(memMap(m.handle, video, tileBytes, dataPermissions))

        m.console = &terminal{
            cursor: noCursor,
            keyStatus: [kbdStatusBytes]byte{
                0:           kbdStatusBytes,
                maskOffset:  echoOn | asciiInput,
                enterOffset: '\r',
            },
            cursorType: [cursorInfoBytes]byte{
                0:      fontHeight - cursorRows,
                endRow: fontHeight - 1,
                width:  cursorWidth,
            },
        }

        m.console.display.initialize()
        m.resetVideo()
    }

    return m.console
}

// liveFarImports copies the flat import indexes in the order of their
// process-wide Pascal stubs. DosFlatToSel can issue new stubs between
// two module loads, including during an unsuccessful DLL initialization.
func (m *Machine) liveFarImports() []int {
    if m.console == nil {
        return nil
    }

    indexes := make([]int, len(m.console.calls))

    for slot, call := range m.console.calls {
        indexes[slot] = call.index
    }

    return indexes
}

// installFarImports publishes the shared selector and creates only the
// new return stubs before any DLL initializer can make a far call.
func (m *Machine) installFarImports(indexes []int) {
    if len(indexes) == 0 {
        return
    }

    m.segments[traps] = m.Image.aliases[traps]
    first := len(m.consoleDevice().calls)

    for _, index := range indexes[first:] {
        m.termStub(index)
    }
}

// termStub binds one far return per imported ordinal. The interrupt
// transfers control before RETF discards the packed Pascal arguments.
func (m *Machine) termStub(index int) int {
    key := m.imports[index].key
    spec := segmented[key]

    //an unused static import may be absent from the host ABI
    device := m.consoleDevice()

    for pos, installed := range device.calls {
        if installed.index == index {
            return traps + farStubBase + pos * farStubBytes
        }
    }

    check(len(device.calls) < maxFarImports, "too many terminal imports")

    addr := traps + farStubBase + len(device.calls) * farStubBytes
    device.calls = append(device.calls, farBinding{index: index, spec: spec})

    //INT FDh enters the host, XOR DX,DX clears the high word, RETF pops the Pascal arguments
    stub := []byte{
        interruptOpcode, farVector,
        xorRegister, bothDX,
        farReturnOpcode, byte(spec.bytes), byte(spec.bytes >> byteBits),
    }

    m.write(addr, stub)

    return addr
}

// termCall decodes a far Pascal call at SS:SP and records actual use
// independently of the flat DosFlatToSel call that obtained the address.
func (m *Machine) termCall(index int) int {
    check(m.console != nil && uint(index) < uint(len(m.console.calls)), "invalid far call index %d", index)

    binding := m.console.calls[index]
    slot := &m.imports[binding.index]
    spec := binding.spec

    check(spec.call != nil, "unsupported 16-bit import %s", slot.key)

    ptr := m.segment(m.reg(ss)) + (m.reg(sp) & wordMask)
    args := farArgs(m.read(ptr + farReturnBytes, spec.bytes))

    m.Calls++

    m.LastAPI = spec.name

    if slot.counter != nil {
        slot.counter.Calls++
    }

    if m.Trace != nil {
        fmt.Fprintf(m.Trace, "%s %s %x\n", slot.key, spec.name, args)
    }

    return spec.call(m, args)
}

// farArgs holds packed little-endian arguments in reverse declaration order.
// Each adapter consumes a private slice header, leaving the stack untouched.
type farArgs []byte

// word reads an unsigned 16-bit structure field at a byte offset.
func (a farArgs) word(offset int) int {
    return int(le.Uint16(a[offset:]))
}

// popWord consumes the next USHORT or handle from a Pascal call.
func (a *farArgs) popWord() int {
    value := int(le.Uint16(*a))
    *a = (*a)[wordBytes:]

    return value
}

// popPointer consumes one offset and selector without changing the guest SP.
func (m *Machine) popPointer(a *farArgs) int {
    addr := m.farPointer(*a, 0)
    *a = (*a)[dwordBytes:]

    return addr
}

// farPointer resolves a selector and offset, preserving a null far pointer.
func (m *Machine) farPointer(a farArgs, offset int) int {
    selector, delta := a.word(offset + wordBytes), a.word(offset)

    if selector == 0 && delta == 0 {
        return nullPointer
    }

    return m.segment(selector) + delta
}

// putShort updates a packed 16-bit field without overwriting adjacent data.
func (m *Machine) putShort(addr, value int) {
    m.write(addr, []byte{byte(value), byte(value >> byteBits)})
}
