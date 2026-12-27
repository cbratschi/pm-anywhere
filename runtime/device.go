package pm

import (
    "math"
    "strings"
)

// bitmapFormats lists the virtual raster device's plane count and bit depth
// pairs in preference order. Each scan line is padded to a four-byte boundary.
var bitmapFormats = [...]int{1, 24, 1, 32, 1, 8, 1, 4, 1, 1, 1, 16}

// deviceBitmapFormats copies complete plane/depth pairs, padding unused slots.
func (m *Machine) deviceBitmapFormats(count, out int) int {
    if count <= 0 || count > 1024 || count % 2 != 0 || out == 0 {
        return 0
    }

    formats := make([]int, count)

    copy(formats, bitmapFormats[:])
    m.words(out, formats...)

    return 1
}

// deviceContext reports whether a handle names an open guest DC, including
// the implicit screen contexts returned by window presentation spaces.
func (p *Presentation) deviceContext(h int) bool {
    if _, ok := p.devices[h]; ok {
        return true
    }

    _, window := p.sizes[h]

    return window && h != 0
}

// deviceEscape implements support discovery and unscaled raster coordinates.
// Scaling factors are powers of two. An exponent of zero denotes a 1:1 device.
func (m *Machine) deviceEscape(p params) int {
    if !m.deviceContext(p[0]) {
        m.pmFailure(pmerrInvHDC)

        return -1
    }

    switch p[1] {
        case 0:
            if p[2] != 4 || p[3] == 0 {
                return -1
            }

            switch m.word(p[3]) {
                case 0, 1:
                    return 1

                default:
                    return 0
            }

        case 1:
            if p[4] == 0 || p[5] == 0 || m.word(p[4]) < 8 {
                return -1
            }

            m.words(p[5], 0, 0)
            m.words(p[4], 8)

            return 1
    }

    return 0
}

// deviceAPI exposes a private display and memory DCs. The sandbox has no
// printer queues, hardcopy forms, device settings dialogs or host drivers.
func (m *Machine) deviceAPI(api string, p params) int {
    switch api {
        case "DevOpenDC":
            if len(m.devices) >= 1024 {
                return -1
            }

            switch p[1] {
                case 0, 6, 8:
                    handle := m.next()
                    m.devices[handle] = p[1]

                    return handle

                default:
                    return -1
            }

        case "DevCloseDC":
            if _, ok := m.devices[p[0]]; !ok {
                return -1
            }

            delete(m.devices, p[0])

            return 0

        case "DevEscape":
            return m.deviceEscape(p)

        case "DevQueryHardcopyCaps":
            if !m.deviceContext(p[0]) {
                m.pmFailure(pmerrInvHDC)

                return -1
            }

            if p[1] < 0 || p[1] > 0x7fffffff || p[2] < 0 ||
                p[2] > 0x7fffffff || p[2] != 0 && p[3] == 0 {
                return -1
            }

            //a display has no hardcopy forms, even for a count-only query
            return 0

        case "DevPostDeviceModes":
            if p[5] < 0 || p[5] > 2 || p[2] == 0 {
                return -1
            }

            driver := strings.ToUpper(m.text(p[2]))

            if driver == "DISPLAY" || driver == "DISPLAY.DRV" {
                return 0
            }

            return -1
    }

    return -1
}

// deviceError is the negative OS/2 DEV_ERROR result. Guest contexts
// expose a private display and memory devices only.
const deviceError = -1

// memoryDevice selects an off-screen device context (OD_MEMORY).
const memoryDevice = 8

// devOpenDC opens an eligible display or memory context without loading host drivers.
func (m *Machine) devOpenDC(p params) int {
    const (
        maxDevices        = 1024 // Bound retained context handles within this process.
        screenDevice      = 0    // OD_SCREEN
        informationDevice = 6    // OD_INFO
    )

    if len(m.devices) >= maxDevices {
        return deviceError
    }

    switch p[1] {
        case screenDevice, informationDevice, memoryDevice:
            handle := m.next()
            m.devices[handle] = p[1]

            return handle

        default:
            return deviceError
    }
}

// devCloseDC validates and releases a private device context.
func (m *Machine) devCloseDC(p params) int {
    if _, ok := m.devices[p[0]]; !ok {
        return deviceError
    }

    delete(m.devices, p[0])

    return rcOK
}

// devEscape passes a supported escape to the virtual display device.
func (m *Machine) devEscape(p params) int {
    return m.deviceEscape(p)
}

// devQueryHardcopyCaps validates the form query and reports no installed hardcopy
// forms.
func (m *Machine) devQueryHardcopyCaps(p params) int {
    if !m.deviceContext(p[0]) {
        m.pmFailure(pmerrInvHDC)

        return deviceError
    }

    if p[1] < 0 || p[1] > math.MaxInt32 || p[2] < 0 ||
        p[2] > math.MaxInt32 || p[2] != 0 && p[3] == nullPointer {
        return deviceError
    }

    const noForms = 0 // A display has no hardcopy forms, even for a count-only query.

    return noForms
}

// devPostDeviceModes acknowledges supported display probes without opening host
// settings.
func (m *Machine) devPostDeviceModes(p params) int {
    const lastMode = 2 // Last supported display mode query.

    if p[5] < 0 || p[5] > lastMode || p[2] == nullPointer {
        return deviceError
    }

    driver := strings.ToUpper(m.text(p[2]))

    if driver == "DISPLAY" || driver == "DISPLAY.DRV" {
        return rcOK
    }

    return deviceError
}

// devQueryCaps writes the requested virtual display capabilities in logical units.
func (m *Machine) devQueryCaps(p params) int {
    const maxCapabilities = 128 // Bound the per-call range of display capability words.

    for i := range min(maxCapabilities, p[2]) {
        value := deviceCaps[p[1] + i]

        m.words(p[3] + dwordBytes * i, value)
    }

    return pmTrue
}
