package pm

import "golang.org/x/text/encoding/charmap"

// mciSuccessMessage is the IBM Multimedia Programming Reference catalog
// entry for success. The command result itself is zero. MCIERR_OUTOFRANGE
// identifies an unknown error code. mciGetErrorString permits 128 bytes.
const (
    mciSuccessMessage = 5000
    mciOutOfRange     = 5026
    mciMaxErrorBytes  = 128
)

// mciErrorText describes the command results supported by the virtual
// devices. PM Anywhere supplies these messages in its two system languages.
// A driver-specific code without a matching message has no fallback text.
func (m *Machine) mciErrorText(code int) string {
    switch code {
        case rcOK, mciSuccessMessage:
            return m.label("mci.success")

        case mciInvalidDevice:
            return m.label("mci.invalidID")

        case mciNoMemory:
            return m.label("mci.memory")

        case mciAlreadyOpen:
            return m.label("mci.open")

        case mciMissingParameter:
            return m.label("mci.missingParameter")

        case mciUnsupported:
            return m.label("mci.unsupported")

        case mciNotReady:
            return m.label("mci.unavailable")

        case mciOutOfRange:
            return m.label("mci.range")

        case mciBadType:
            return m.label("mci.invalidType")

        case mciInvalidBuffer:
            return m.label("mci.invalidBuffer")

        case mciInvalidFlag:
            return m.label("mci.flags")
    }

    return ""
}

// mciErrorDevice checks the device ID in the high word of an MCI result.
// A zero ID selects the common messages without consulting a device.
func (m *Machine) mciErrorDevice(id int) bool {
    const commonMessages = 0

    switch id {
        case commonMessages:
            return true

        case mixerDevice:
            return m.audio.open

        case sequenceDevice:
            return m.sequence.player != nil

        case waveDevice:
            return m.element.device == waveDevice && m.element.alias != ""
    }

    return false
}

// mciGetErrorString copies a device manager message into the guest's PSZ.
// The low word of ulError is the code. The high word identifies the device.
// A short USHORT buffer receives exactly its capacity in bytes, so it can
// end before the terminating NUL. An error leaves the destination untouched.
func (m *Machine) mciGetErrorString(p params) int {
    code := p[0] & wordMask
    device := p[0] >> wordBits & wordMask
    buffer, capacity := p[1], p[2] & wordMask

    if !m.mciErrorDevice(device) {
        return mciInvalidDevice
    }

    text := m.mciErrorText(code)

    if text == "" {
        return mciOutOfRange
    }

    data, err := charmap.CodePage850.NewEncoder().Bytes([]byte(text))

    if err != nil || len(data) >= mciMaxErrorBytes {
        return mciOutOfRange
    }

    data = append(data, stringTerminator)
    size := min(capacity, len(data))

    if !m.guestBuffer(buffer, size, writeAccess) {
        return mciInvalidBuffer
    }

    m.write(buffer, data[:size])

    return rcOK
}
