package pm

import "strings"

// Configuration drivers use independent HFILEs above the bounded file
// table and below the PM, pipe and block device handle ranges.
const (
    firstConfigHandle = firstFileHandle + maxOpenFiles
    configHandleLimit = firstConfigHandle + maxOpenFiles

    oemHelper       = "OEMHLP$"
    testConfig      = "TESTCFG$"
    resourceManager = "RESMGR$"

    configCategory = 0x80 // IOCTL_OEMHLP, IOCTL_TESTCFG_SYS and CAT_RM.
    oemSVGAInfo    = 0x08 // OEMHLP_GETSVGAINFO
    oemPCI         = 0x0b // OEMHLP_PCI
    testBIOS       = 0x40 // TESTCFG_SYS_GETBIOSADAPTER
    testBus        = 0x60 // TESTCFG_SYS_GETBUSARCH
    resourceNodes  = 0x02 // FUNC_RM_ENUM_NODES
)

// configHandle associates an open driver with its DosOpen mode. No
// device in this table has host I/O, firmware or guest memory access.
type configHandle struct {
    name string
    mode int
}

// configHandleNumber also recognizes closed handles so an old request
// cannot fall through to another driver using the same category.
func configHandleNumber(h int) bool {
    return h >= firstConfigHandle && h < configHandleLimit
}

// configDeviceName matches only a bare device or its OS/2 device path.
// A name under a drive directory continues to refer to a guest file.
func configDeviceName(name string) string {
    device := strings.TrimPrefix(strings.ToUpper(name), "\\DEV\\")

    switch device {
        case oemHelper, testConfig, resourceManager:
            return device
    }

    return ""
}

// openConfigDevice opens an existing query endpoint. Requests to replace a
// driver or use direct disk access cannot create a fallback on the drive.
func (m *Machine) openConfigDevice(name string, p params) int {
    out, action, flags, mode := p[1], p[2], p[5], p[6]
    share := mode & openShareMask

    if out == nullPointer || action == nullPointer {
        return rcInvalidParameter
    }

    if !m.guestBuffer(out, dwordBytes, writeAccess) || !m.guestBuffer(action, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if mode & openAccessMask > openAccessReadWrite ||
        share < openShareDenyReadWrite || share > openShareDenyNone {
        return rcInvalidAccess
    }

    if flags & openActionOpenIfExists == 0 || flags & openActionReplaceIfExists != 0 ||
        mode & openDASD != 0 || mode & openAccessMask == openAccessWriteOnly {
        return rcAccessDenied
    }

    files := m.services.configFiles

    if files == nil {
        files = make(map[int]configHandle)
        m.services.configFiles = files
    }

    for h := firstConfigHandle; h < configHandleLimit; h++ {
        if _, inUse := files[h]; inUse {
            continue
        }

        files[h] = configHandle{name: name, mode: mode}

        m.words(out, h)
        m.words(action, fileExisted)

        return rcOK
    }

    return rcTooManyOpenFiles
}

// configControl checks the caller's parameter and data packet capacities.
// A null packet suppresses its length arguments. A short output buffer
// receives the required byte count without a partial data write.
// Some callers initialize the input length to zero and pass a full packet
// in cbParmList. A shorter nonzero input length still bounds the read.
func (m *Machine) configControl(p params) int {
    file, ok := m.services.configFiles[p[0]]

    if !ok {
        return rcInvalidHandle
    }

    if p[1] != configCategory {
        return rcInvalidCategory
    }

    const maxPacket = 2 * dwordBytes + wordBytes // Packed TESTCFG BIOS request.

    var packet []byte

    if p[3] != nullPointer {
        size := min(p[4], maxPacket)

        if size <= 0 {
            return rcInvalidParameter
        }

        if p[5] != nullPointer {
            if !m.guestBuffer(p[5], dwordBytes, dataPermissions) {
                return rcProtectionViolation
            }

            if supplied := m.word(p[5]); supplied > 0 {
                size = min(size, supplied)
            }
        }

        if !m.guestBuffer(p[3], size, readAccess) {
            return rcProtectionViolation
        }

        packet = m.read(p[3], size)
    }

    data, rc := file.query(p[2], packet)

    if rc != rcOK {
        return rc
    }

    if p[6] == nullPointer {
        if len(data) != 0 {
            return rcInvalidParameter
        }

        return rcOK
    }

    if p[7] <= 0 {
        return rcInvalidParameter
    }

    if p[8] != nullPointer && !m.guestBuffer(p[8], dwordBytes, writeAccess) {
        return rcProtectionViolation
    }

    if len(data) > p[7] {
        if p[8] != nullPointer {
            m.words(p[8], len(data))
        }

        return rcBufferOverflow
    }

    if len(data) != 0 && !m.guestBuffer(p[6], len(data), writeAccess) {
        return rcProtectionViolation
    }

    m.write(p[6], data)

    if p[3] != nullPointer && p[5] != nullPointer {
        const noReturnedParameters = 0 // These queries return only a data packet.

        m.words(p[5], noReturnedParameters)
    }

    if p[8] != nullPointer {
        m.words(p[8], len(data))
    }

    if file.name == testConfig && p[2] == testBIOS && len(data) > 0 && m.atMainRoot() {
        //allow a handful of vendor signature comparisons at each byte
        const unitsPerByte = 512 // CPU counter units, capped at one batch per scan.

        m.services.adapterScan = adapterScan{
            handle:    p[0],
            call:      m.Calls,
            remaining: min(uintptr(len(data)) * unitsPerByte, batchInstructions),
        }
    }

    return rcOK
}

// adapterScan allows one bounded burst of guest CPU work after a ROM read.
// Detection tools compare several byte signatures at every possible address.
type adapterScan struct {
    handle    int     // Only the supplying handle may close before the scan.
    call      int     // Import that supplied the adapter bytes.
    remaining uintptr // Instructions on native hosts, translation blocks on the web.
}

// extendAdapterScan covers the scan immediately after the read or after
// closing the device. It never extends the wall clock or the API call budget.
func (m *Machine) extendAdapterScan(used uintptr) bool {
    scan := &m.services.adapterScan

    if used == 0 || scan.remaining <= used || m.Calls != scan.call || !m.atMainRoot() {
        return false
    }

    scan.remaining -= used

    return true
}

// query describes the virtual display, buses and resource list. No guest
// driver registers a resource node. A successful enumeration therefore
// contains just RM_ENUMNODES_DATA.NumEntries and no NODEENTRY records.
func (file configHandle) query(function int, packet []byte) ([]byte, int) {
    const (
        unknownChip = 0 // OEMSVGAINFO reports an indeterminate adapter and chip.
        lastList    = 4 // RM_COMMAND_CURRENT_DETECT, last RM_ENUMNODES_PARM selector.
        emptyList   = 0 // Number of registered resource nodes.
    )

    switch file.name {
        case testConfig:
            return queryTestConfig(function, packet)

        case oemHelper:
            switch function {
                case oemSVGAInfo:
                    _, _, bytes := diveGeometry()
                    info := le.AppendUint16(nil, unknownChip)
                    info = le.AppendUint16(info, unknownChip)

                    return le.AppendUint32(info, uint32(bytes)), rcOK

                case oemPCI:
                    return queryPCI(packet)
            }

        case resourceManager:
            if function == resourceNodes {
                if len(packet) < wordBytes || le.Uint16(packet) > lastList {
                    return nil, rcInvalidParameter
                }

                return le.AppendUint32(nil, emptyList), rcOK
            }
    }

    return nil, rcInvalidFunction
}

// queryTestConfig provides ISA bus identification and a blank virtual ROM
// window. The address is a range selector only. It is never dereferenced.
func queryTestConfig(function int, packet []byte) ([]byte, int) {
    const (
        query        = 0 // TESTCFG command for bus identification and BIOS reads.
        isa          = 0 // Industry Standard Architecture.
        adapterStart = 0xc0000
        adapterEnd   = 0x100000 // Exclusive end of the OS/2 adapter address range.
        addressAt    = dwordBytes
        countAt      = addressAt + dwordBytes
    )

    if function != testBus && function != testBIOS {
        return nil, rcInvalidFunction
    }

    if len(packet) < dwordBytes || le.Uint32(packet) != query {
        return nil, rcInvalidParameter
    }

    if function == testBus {
        return le.AppendUint32(nil, isa), rcOK
    }

    if len(packet) < countAt + wordBytes {
        return nil, rcInvalidParameter
    }

    address := le.Uint32(packet[addressAt:])
    count := le.Uint16(packet[countAt:])

    if address < adapterStart || address >= adapterEnd || uint32(count) > adapterEnd - address {
        return nil, rcInvalidParameter
    }

    return emptyExtent[:count], rcOK
}

// queryPCI models PCI BIOS 2.0 with one empty root bus. The BIOS status
// belongs to the output packet and is independent of the DosDevIOCtl code.
// No physical device or host configuration space is exposed.
func queryPCI(packet []byte) ([]byte, int) {
    const (
        biosInfo      = 0 // OEMHLP_PCI subfunctions.
        findDevice    = 1
        findClass     = 2
        readConfig    = 3
        pciSuccess    = 0
        deviceMissing = 0x86 // PCI BIOS "device not found".
        mechanismOne  = 1    // Configuration mechanism 1.
        major         = 2
        minor         = 0
        rootBus       = 0
        findBytes     = 6 // Function, vendor/device pair or class DWORD, index.
        readBytes     = 5 // Function, bus, device/function, register, width.
        missingSlot   = 0 // No bus or function number on an unsuccessful lookup.
    )

    if len(packet) == 0 {
        return nil, rcInvalidParameter
    }

    switch packet[0] {
        case biosInfo:
            return []byte{pciSuccess, mechanismOne, major, minor, rootBus}, rcOK

        case findDevice, findClass:
            if len(packet) < findBytes {
                return nil, rcInvalidParameter
            }

            return []byte{deviceMissing, missingSlot, missingSlot}, rcOK

        case readConfig:
            if len(packet) < readBytes {
                return nil, rcInvalidParameter
            }

            return le.AppendUint32([]byte{deviceMissing}, dwordMask), rcOK
    }

    return nil, rcInvalidFunction
}
