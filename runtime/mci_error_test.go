package pm

import (
    "bytes"
    "strings"
    "testing"
)

// TestMCIErrorString checks the OS/2 error catalog, the low USHORT of
// the buffer length, prefix truncation, CP850 conversion and guard bytes.
func TestMCIErrorString(t *testing.T) {
    const (
        getError     = "MDM.3"
        output       = rasterPage
        capacity     = 128 // Documented mciGetErrorString maximum.
        guard        = 0xa5
        wideArgument = 0xbeef << wordBits // Only the low word is a length.
        firstByte    = 1
        english      = "The device ID is invalid."
        german       = "Die Gerätekennung ist ungültig."
        aUmlautCP850 = 0x84
    )

    m := newAPIMachine(t)
    protected := bytes.Repeat([]byte{guard}, capacity + 1)
    message := append([]byte(english), stringTerminator)

    for _, length := range []int{firstByte, len(english), len(message), capacity, wordMask} {
        m.write(output, protected)

        result := callOrdinal(t, m, getError, mciInvalidDevice, output, wideArgument | length)
        expected := bytes.Clone(protected)

        copy(expected, message[:min(length, len(message))])

        if result != rcOK || !bytes.Equal(m.read(output, len(expected)), expected) {
            t.Fatalf("length %d returned %d or wrote past the message", length, result)
        }
    }

    m.SystemLanguage = "de"

    if callOrdinal(t, m, getError, mciInvalidDevice, output, capacity) != rcOK ||
        m.text(output) != german || bytes.IndexByte(m.read(output, len([]rune(german))), aUmlautCP850) < 0 {
        t.Fatal("German MCI text was missing or used a host encoding")
    }

    for _, code := range []int{
        rcOK, mciSuccessMessage, mciInvalidDevice, mciNoMemory, mciAlreadyOpen, mciMissingParameter, mciUnsupported,
        mciNotReady, mciOutOfRange, mciBadType, mciInvalidBuffer, mciInvalidFlag,
    } {
        m.SystemLanguage = "en"

        if callOrdinal(t, m, getError, code, output, capacity) != rcOK {
            t.Fatalf("missing English MCI result %d", code)
        }

        en := m.textLimit(output, capacity)
        m.SystemLanguage = "de"

        if callOrdinal(t, m, getError, code, output, capacity) != rcOK ||
            en == "" || m.textLimit(output, capacity) == "" || en == m.textLimit(output, capacity) {
            t.Fatalf("missing localized MCI result %d", code)
        }
    }
}

// TestMCIErrorDevice obtains a real error from the mixer and checks the
// optional packed device ID before opening and after closing each device.
func TestMCIErrorDevice(t *testing.T) {
    const (
        parameters = rasterPage
        output     = parameters + mciMaxErrorBytes
        generic    = 0 // MCI_OPEN has no existing device ID.
        openWave   = "open C:\\tone.wav alias beep wait"
        closeWave  = "close beep wait"
    )

    m := newAPIMachine(t)

    for _, device := range []int{mixerDevice, sequenceDevice, waveDevice} {
        packed := device << wordBits | mciAlreadyOpen

        if callOrdinal(t, m, "MDM.3", packed, output, mciMaxErrorBytes) != mciInvalidDevice {
            t.Fatalf("MCI accepted closed device %d", device)
        }
    }

    m.words(parameters, nullHandle, nullHandle, mciAmpMix)

    if callOrdinal(t, m, "MDM.1", generic, mciOpen, mciOpenTypeID, parameters) != rcOK {
        t.Fatal("could not open test mixer")
    }

    code := callOrdinal(t, m, "MDM.1", generic, mciOpen, mciOpenTypeID, parameters)
    packed := mixerDevice << wordBits | code

    if code != mciAlreadyOpen || callOrdinal(t, m, "MDM.3", packed, output, mciMaxErrorBytes) != rcOK ||
        !strings.Contains(m.text(output), "already open") {
        t.Fatal("a valid live mixer did not return the common error description")
    }

    if callOrdinal(t, m, "MDM.1", mixerDevice, mciClose) != rcOK ||
        callOrdinal(t, m, "MDM.3", packed, output, mciMaxErrorBytes) != mciInvalidDevice {
        t.Fatal("MCI retained a closed mixer")
    }

    if _, err := m.Drive.Put("TONE.WAV", testWave([]byte{0, 128, 255})); err != nil {
        t.Fatal(err)
    }

    m.putText(parameters, openWave, mciMaxErrorBytes)

    wave := waveDevice << wordBits | mciNotReady

    if callOrdinal(t, m, "MDM.2", parameters) != rcOK ||
        callOrdinal(t, m, "MDM.3", wave, output, mciMaxErrorBytes) != rcOK {
        t.Fatal("MCI failed to recognize a live audio file alias")
    }

    m.putText(parameters, closeWave, mciMaxErrorBytes)

    if callOrdinal(t, m, "MDM.2", parameters) != rcOK ||
        callOrdinal(t, m, "MDM.3", wave, output, mciMaxErrorBytes) != mciInvalidDevice {
        t.Fatal("MCI retained a closed audio file alias")
    }
}

// TestMCIErrorBounds checks unmapped and read-only destinations, unknown
// codes and invalid devices without leaving partial messages in the guest.
func TestMCIErrorBounds(t *testing.T) {
    const (
        output        = rasterPage
        unmapped      = rasterPage + page
        readOnly      = unmapped + page
        edge          = unmapped - dwordBytes
        guard         = 0x5a5a5a5a
        noCapacity    = 0
        unknownCode   = wordMask
        unknownDevice = wordMask
        outOfRange    = 5026 // MEERROR.H MCIERR_OUTOFRANGE.
    )

    m := newAPIMachine(t)

    uc(memMap(m.handle, readOnly, page, dataPermissions))

    m.alloc[readOnly] = page

    m.recordAllocation(readOnly, pagCommit | readAccess)
    m.words(output, guard)
    m.words(edge, guard)
    m.words(readOnly, guard)

    for _, buffer := range []int{nullPointer, unmapped, readOnly, edge} {
        if callOrdinal(t, m, "MDM.3", mciNotReady, buffer, mciMaxErrorBytes) != mciInvalidBuffer {
            t.Fatalf("MCI accepted invalid address %#x", buffer)
        }
    }

    packed := unknownDevice << wordBits | mciInvalidDevice

    if callOrdinal(t, m, "MDM.3", unknownCode, output, mciMaxErrorBytes) != outOfRange ||
        callOrdinal(t, m, "MDM.3", packed, output, mciMaxErrorBytes) != mciInvalidDevice ||
        callOrdinal(t, m, "MDM.3", mciNotReady, output, noCapacity) != mciInvalidBuffer ||
        m.word(edge) != guard || m.word(readOnly) != guard || m.word(output) != guard {
        t.Fatal("invalid MCI request succeeded or modified the result buffer")
    }
}
