package pm

import (
    "bytes"
    "testing"
)

// configPath and the following addresses are disjoint fields in the mapped
// guest scratch page. The BIOS test separately maps a full 64 KiB output.
const (
    configPath           = rasterPage
    configFileOut        = configPath + guestPathBytes
    configActionOut      = configFileOut + dwordBytes
    configParamSize      = configActionOut + dwordBytes
    configDataSize       = configParamSize + dwordBytes
    configParams         = configDataSize + dwordBytes
    configData           = configParams + 3 * dwordBytes // Aligned TESTCFG parameter buffer.
    configReadMode       = openAccessReadOnly | openShareDenyNone
    configGuard          = 0x7b              // Sentinel outside the returned packet.
    configMissing        = rasterPage + page // Unmapped page following the scratch area.
    configCategoryNumber = 0x80              // BSEDEV.H, shared by these three distinct drivers.
    configNoSize         = 0                 // Character devices have no regular file size.
    configNormal         = 0                 // FILE_NORMAL.
)

// openTestDevice opens a query handle through the public DosOpen ordinal.
func openTestDevice(t *testing.T, m *Machine, name string) int {
    t.Helper()

    m.putText(configPath, name, guestPathBytes)

    rc := callOrdinal(
        t, m, "DOSCALLS.273", configPath, configFileOut, configActionOut,
        configNoSize, configNormal, openActionOpenIfExists, configReadMode, nullPointer,
    )

    if rc != rcOK || m.word(configActionOut) != fileExisted {
        t.Fatalf("opening %q returned %d, action %d", name, rc, m.word(configActionOut))
    }

    return m.word(configFileOut)
}

// TestConfigDeviceHandles checks independent opens, device type, mode and
// close behavior. A normal file with the same leaf name stays on the drive.
func TestConfigDeviceHandles(t *testing.T) {
    const (
        character   = 1      // HANDTYPE_DEVICE.
        deviceBit   = 0x8000 // Character-device attribute.
        literalPath = "C:\\OEMHLP$"
        payload     = "guest file"
    )

    m := newAPIMachine(t)
    a := openTestDevice(t, m, "\\dev\\oemhlp$")
    b := openTestDevice(t, m, "OEMHLP$")

    if a == b || callOrdinal(t, m, "DOSCALLS.224", a, configFileOut, configActionOut) != rcOK ||
        m.word(configFileOut) != character || m.word(configActionOut) != deviceBit ||
        callOrdinal(t, m, "DOSCALLS.276", a, configFileOut) != rcOK || m.word(configFileOut) != configReadMode {
        t.Fatal("independent configuration handles lost their device type or mode")
    }

    if callOrdinal(t, m, "DOSCALLS.257", a) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.257", a) != rcInvalidHandle ||
        callOrdinal(t, m, "DOSCALLS.224", a, configFileOut, configActionOut) != rcInvalidHandle ||
        callOrdinal(t, m, "DOSCALLS.276", a, configFileOut) != rcInvalidHandle ||
        callOrdinal(t, m, "DOSCALLS.284", a, configCategoryNumber, oemSVGAInfo) != rcInvalidHandle ||
        callOrdinal(t, m, "DOSCALLS.276", b, configFileOut) != rcOK {
        t.Fatal("closed configuration handle survived or affected another open")
    }

    if _, err := m.Drive.Put(literalPath, []byte(payload)); err != nil {
        t.Fatal(err)
    }

    regular := openTestDevice(t, m, literalPath)

    if callOrdinal(t, m, "DOSCALLS.281", regular, configData, len(payload), configDataSize) != rcOK ||
        string(m.read(configData, len(payload))) != payload ||
        callOrdinal(t, m, "DOSCALLS.257", regular) != rcOK || callOrdinal(t, m, "DOSCALLS.257", b) != rcOK {
        t.Fatal("a file under a drive root was mistaken for a device")
    }
}

// TestConfigDevicePackets uses the packed capacities in IBM CP2.INF and
// the short and padded requests observed during hardware discovery.
func TestConfigDevicePackets(t *testing.T) {
    const (
        getBus     = 0x60 // TESTCFG_SYS_GETBUSARCH
        getDisplay = 0x08 // OEMHLP_GETSVGAINFO
        getPCI     = 0x0b // OEMHLP_PCI
        enumNodes  = 0x02 // FUNC_RM_ENUM_NODES
        noInput    = 0    // A non-null parameter area with an initially empty length.
        padded     = 12   // Aligned storage for the ten-byte TESTCFG request.
        packed     = 10
        pciParams  = 6 // PCI find request, one byte longer than a register read.
        pciData    = 5 // Status followed by a DWORD.
        svgaData   = 8 // Two USHORTs and the virtual display memory ULONG.
    )

    m := newAPIMachine(t)
    test := openTestDevice(t, m, "testcfg$")
    oem := openTestDevice(t, m, "OEMHLP$")
    rm := openTestDevice(t, m, "\\DEV\\RESMGR$")
    displayBytes := systemValue(svCxScreen) * systemValue(svCyScreen) * dwordBytes
    display := le.AppendUint32(make([]byte, 2 * wordBytes), uint32(displayBytes))

    //PCI BIOS 2.0, mechanism 1, empty bus zero. An unsuccessful lookup
    //returns status 86h inside the packet while the API itself succeeds
    for _, tc := range []struct {
        name               string
        handle, function   int
        packet             []byte
        supplied, capacity int
        want               []byte
    }{
        {"ISA", test, getBus, make([]byte, padded), packed, dwordBytes, []byte{0, 0, 0, 0}},
        {"SVGA", oem, getDisplay, make([]byte, padded), packed, svgaData, display},
        {"PCI BIOS", oem, getPCI, make([]byte, pciParams), noInput, pciData, []byte{0, 1, 2, 0, 0}},
        {"find vendor", oem, getPCI, []byte{1, 0x34, 0x12, 0xcd, 0xab, 0}, pciParams, pciData, []byte{0x86, 0, 0}},
        {"find class", oem, getPCI, []byte{2, 0, 0, 6, 0, 0}, pciParams, pciData, []byte{0x86, 0, 0}},
        {"read register", oem, getPCI, []byte{3, 0, 0, 0, 4}, pciParams, pciData, []byte{0x86, 255, 255, 255, 255}},
        {"no nodes", rm, enumNodes, make([]byte, packed), packed, wordMask, []byte{0, 0, 0, 0}},
    } {
        m.write(configParams, tc.packet)
        m.words(configParamSize, tc.supplied, noInput)
        m.write(configData, bytes.Repeat([]byte{configGuard}, len(tc.want) + 1))

        rc := callOrdinal(
            t, m, "DOSCALLS.284", tc.handle, configCategoryNumber, tc.function,
            configParams, len(tc.packet), configParamSize, configData, tc.capacity, configDataSize,
        )
        got := m.read(configData, len(tc.want) + 1)

        if rc != rcOK || m.word(configDataSize) != len(tc.want) || m.word(configParamSize) != noInput ||
            !bytes.Equal(got[:len(tc.want)], tc.want) || got[len(tc.want)] != configGuard {
            t.Fatalf("%s returned %d, length %d, bytes %x", tc.name, rc, m.word(configDataSize), got)
        }
    }
}

// TestConfigDeviceROM verifies a maximum-size packed BIOS read into guest
// memory. The dispatcher grants at most one bounded burst after the read,
// including when the caller closes the supplying handle before scanning.
func TestConfigDeviceROM(t *testing.T) {
    const (
        bios       = 0x40 // TESTCFG_SYS_GETBIOSADAPTER.
        query      = 0
        adapter    = 0xf0000
        request    = 2 * dwordBytes + wordBytes
        capacity   = 3 * dwordBytes
        rom        = configMissing + page
        mapped     = wordMask + 1 // USHORT maximum followed by a guard byte.
        firstSlice = 1            // A nonzero amount of CPU work.
    )

    m := newAPIMachine(t)
    h := openTestDevice(t, m, "TESTCFG$")

    uc(memMap(m.handle, rom, mapped, dataPermissions))
    m.words(configParams, query, adapter, wordMask)
    m.words(configParamSize, request, dwordBytes)
    m.write(rom, bytes.Repeat([]byte{configGuard}, mapped))

    rc := callOrdinal(
        t, m, "DOSCALLS.284", h, configCategoryNumber, bios,
        configParams, capacity, configParamSize, rom, wordMask, configDataSize,
    )

    if rc != rcOK || m.word(configDataSize) != wordMask ||
        !bytes.Equal(m.read(rom, wordMask), make([]byte, wordMask)) || m.read(rom + wordMask, 1)[0] != configGuard {
        t.Fatal("adapter request did not return an isolated, bounded blank ROM")
    }

    //callOrdinal invokes a handler directly and does not increment the dispatch count
    m.Calls++

    if callOrdinal(t, m, "DOSCALLS.257", h) != rcOK || !m.extendAdapterScan(firstSlice) ||
        m.services.adapterScan.remaining >= batchInstructions || m.extendAdapterScan(batchInstructions) {
        t.Fatal("adapter processing escaped its CPU budget")
    }

    m.Calls++

    if m.extendAdapterScan(firstSlice) {
        t.Fatal("unrelated API inherited the adapter scan allowance")
    }
}

// TestConfigDeviceInvalid checks rejected open modes, unsupported physical
// operations and short packets. A failed operation must not publish data.
func TestConfigDeviceInvalid(t *testing.T) {
    const (
        wrongCategory = 0x82 // The CD-ROM category is not a configuration request.
        portRead      = 0x41 // TESTCFG_SYS_ISSUEINIOINSTR
        portWrite     = 0x42 // TESTCFG_SYS_ISSUEOUTIOINSTR
        biosBytes     = 2 * dwordBytes + wordBytes
        tooLow        = 0xbffff
        last          = 0xfffff
        readBytes     = 2 // Cross the upper BIOS boundary at the last byte.
        query         = 0
        badCommand    = 1
        badSelector   = 5 // Beyond RM_COMMAND_CURRENT_DETECT.
        tooShort      = dwordBytes - 1
        marker        = 0x13579bdf
        missingShare  = 0
    )

    m := newAPIMachine(t)

    m.putText(configPath, "TESTCFG$", guestPathBytes)

    for _, tc := range []struct{ flags, mode, code int }{
        {openActionOpenIfExists, missingShare, rcInvalidAccess},
        {openActionOpenIfExists, openShareDenyNone | openAccessWriteOnly, rcAccessDenied},
        {openActionOpenIfExists, configReadMode | openDASD, rcAccessDenied},
        {openActionReplaceIfExists, configReadMode, rcAccessDenied},
        {openActionCreateIfNew, configReadMode, rcAccessDenied},
    } {
        rc := callOrdinal(
            t, m, "DOSCALLS.273", configPath, configFileOut, configActionOut,
            configNoSize, configNormal, tc.flags, tc.mode, nullPointer,
        )

        if rc != tc.code || len(m.services.configFiles) != 0 {
            t.Fatalf("open with flags %#x and mode %#x returned %d", tc.flags, tc.mode, rc)
        }
    }

    h := openTestDevice(t, m, "TESTCFG$")
    rm := openTestDevice(t, m, "RESMGR$")
    oem := openTestDevice(t, m, "OEMHLP$")

    for _, tc := range []struct {
        handle, category, function int
        command, address, supplied int
        code                       int
    }{
        {h, wrongCategory, testBus, query, last, biosBytes, rcInvalidCategory},
        {h, configCategoryNumber, portRead, query, last, biosBytes, rcInvalidFunction},
        {h, configCategoryNumber, portWrite, query, last, biosBytes, rcInvalidFunction},
        {h, configCategoryNumber, testBIOS, query, tooLow, biosBytes, rcInvalidParameter},
        {h, configCategoryNumber, testBIOS, query, last, biosBytes, rcInvalidParameter},
        {h, configCategoryNumber, testBIOS, query, last, biosBytes - 1, rcInvalidParameter},
        {h, configCategoryNumber, testBus, badCommand, last, dwordBytes, rcInvalidParameter},
        {h, configCategoryNumber, testBus, query, last, tooShort, rcInvalidParameter},
        {rm, configCategoryNumber, resourceNodes, badSelector, last, biosBytes, rcInvalidParameter},
        {oem, configCategoryNumber, testBus, query, last, biosBytes, rcInvalidFunction},
        {oem, configCategoryNumber, oemPCI, badCommand, last, tooShort, rcInvalidParameter},
    } {
        m.words(configParams, tc.command, tc.address, readBytes)
        m.words(configParamSize, tc.supplied, marker)
        m.words(configData, marker)

        rc := callOrdinal(
            t, m, "DOSCALLS.284", tc.handle, tc.category, tc.function,
            configParams, biosBytes, configParamSize, configData, dwordBytes, configDataSize,
        )

        if rc != tc.code || m.word(configData) != marker || m.word(configDataSize) != marker {
            t.Fatalf("query %+v returned %d or changed output", tc, rc)
        }
    }

    m.words(configParams, query)
    m.words(configParamSize, dwordBytes)

    rc := callOrdinal(
        t, m, "DOSCALLS.284", h, configCategoryNumber, testBus,
        configParams, dwordBytes, configParamSize, configData, tooShort, configDataSize,
    )

    if rc != rcBufferOverflow || m.word(configDataSize) != dwordBytes || m.word(configData) != marker {
        t.Fatal("short output did not report the required size without a partial write")
    }
}

// TestConfigDeviceMemory checks disjoint invalid pointers, a packet spanning
// a missing page and writes to a read-only guest allocation.
func TestConfigDeviceMemory(t *testing.T) {
    const (
        edge      = configMissing - wordBytes // An ULONG straddling a mapping boundary.
        readOnly  = configMissing + page
        marker    = 0x12345678
        noInput   = 0
        svgaBytes = 2 * wordBytes + dwordBytes
    )

    m := newAPIMachine(t)
    h := openTestDevice(t, m, "TESTCFG$")

    uc(memMap(m.handle, readOnly, page, dataPermissions))

    m.alloc[readOnly] = page

    m.recordAllocation(readOnly, pagCommit | readAccess)
    m.words(configData, marker)
    m.words(configParams, noInput)

    for _, tc := range []struct{ in, inSize, out, outSize int }{
        {configMissing, configParamSize, configData, configDataSize},
        {configParams, edge, configData, configDataSize},
        {configParams, configParamSize, edge, configDataSize},
        {configParams, configParamSize, configData, configMissing},
        {configParams, configParamSize, readOnly, configDataSize},
        {configParams, configParamSize, configData, readOnly},
    } {
        m.words(configParamSize, dwordBytes, marker)

        rc := callOrdinal(
            t, m, "DOSCALLS.284", h, configCategoryNumber, testBus,
            tc.in, dwordBytes, tc.inSize, tc.out, dwordBytes, tc.outSize,
        )

        if rc != rcProtectionViolation || m.word(configData) != marker || m.word(configDataSize) != marker {
            t.Fatalf("invalid packet %+v returned %d or changed output", tc, rc)
        }
    }

    m.words(configFileOut, marker)

    if callOrdinal(t, m, "DOSCALLS.224", h, configFileOut, edge) != rcInvalidAddress ||
        callOrdinal(t, m, "DOSCALLS.276", h, readOnly) != rcInvalidAddress ||
        callOrdinal(t, m, "DOSCALLS.273", configPath, configFileOut, edge) != rcInvalidAddress ||
        m.word(configFileOut) != marker {
        t.Fatal("a bad character-device result address changed the first output")
    }

    oem := openTestDevice(t, m, "OEMHLP$")
    rc := callOrdinal(
        t, m, "DOSCALLS.284", oem, configCategoryNumber, oemSVGAInfo,
        nullPointer, noInput, configMissing, configData, svgaBytes, configDataSize,
    )

    if rc != rcOK || m.word(configDataSize) != svgaBytes {
        t.Fatal("absent parameter packet did not suppress its length pointer")
    }
}
