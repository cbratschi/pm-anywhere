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

// winOpenWindowDC exposes the display context for a live window. Use the
// same handle as GpiQueryDevice on the window's borrowed presentation space.
// Only WinOpenWindowDC makes this context visible to WinQueryWindowDC.
func (m *Machine) winOpenWindowDC(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    view.windowDCs[hwnd] = true

    return hwnd
}

// winQueryWindowDC looks up the window's context without opening one.
func (m *Machine) winQueryWindowDC(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if !view.windowDCs[hwnd] {
        return nullHandle
    }

    return hwnd
}

// winWindowFromDC returns the window that explicitly opened this DC.
// Borrowed spaces may expose the same numeric device before WinOpenWindowDC.
// Neither a borrowed device nor a memory DC establishes a window association.
func (m *Machine) winWindowFromDC(p params) int {
    dc := p[0]
    view := m.messageFrame(dc)

    if !view.windowDCs[dc] || !view.liveWindow(dc) {
        return m.pmFailure(pmerrInvHDC)
    }

    return dc
}

// drawingWindow routes a cache or private presentation space to its
// window. Colors, transforms and clip regions still belong to the PS.
func (p *Presentation) drawingWindow(h int) int {
    if paint := p.activePaint(h); paint != nil {
        return paint.window
    }

    if target := p.cachedSpaces[h].target; target != nullHandle {
        return target
    }

    if s := p.spaces[h]; s != nil && p.windowDCs[s.device] {
        return s.device
    }

    return h
}

// closeWindowDC detaches private presentation spaces when PM destroys
// the window. The application may reuse those spaces on a different DC.
func (p *Presentation) closeWindowDC(hwnd int) {
    if !p.windowDCs[hwnd] {
        return
    }

    delete(p.windowDCs, hwnd)

    p.detachDevice(hwnd)
}

// detachDevice releases currently selected clip regions as the DC closes.
// Associated presentation spaces can be reused on another device.
func (p *Presentation) detachDevice(device int) {
    for h, s := range p.spaces {
        if s.device == device {
            p.discardSpaceClips(h, s, noSavedClips)

            s.device = nullHandle
        }
    }
}

// deviceContext reports whether a handle names an open guest DC, including
// the implicit screen contexts returned by window presentation spaces.
func (p *Presentation) deviceContext(h int) bool {
    if _, ok := p.devices[h]; ok {
        return true
    }

    _, window := p.sizes[h]

    return (window || p.windowDCs[h]) && h != nullHandle && !p.destroying[h]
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

// deviceError is the negative OS/2 DEV_ERROR result.
const deviceError = -1

// These PMDEV.H contexts draw into private guest memory or a metafile.
const (
    metafileDevice  = 7 // OD_METAFILE
    memoryDevice    = 8 // OD_MEMORY
    metafileNoQuery = 9 // OD_METAFILE_NOQUERY
)

// devOpenDC opens a virtual display, memory or metafile context without host drivers.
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
        case metafileDevice, metafileNoQuery:
            if len(m.recorders) >= maxMetafileRecorders {
                return deviceError
            }

            if m.recorders == nil {
                m.recorders = make(map[int]*metafilePage)
            }

            handle := m.next()
            m.devices[handle] = p[1]
            m.recorders[handle] = &metafilePage{}

            return handle

        case screenDevice, informationDevice, memoryDevice:
            handle := m.next()
            m.devices[handle] = p[1]

            return handle

        default:
            return deviceError
    }
}

// devCloseDC detaches private spaces and closes their device. Metafile contexts yield
// a new HMF on success or DEV_ERROR if recording exceeded its bounds.
func (m *Machine) devCloseDC(p params) int {
    if _, ok := m.devices[p[0]]; !ok {
        return deviceError
    }

    delete(m.devices, p[0])
    m.detachDevice(p[0])

    if page := m.recorders[p[0]]; page != nil {
        delete(m.recorders, p[0])

        data := page.document()

        if !m.canStoreMetafile(len(data)) {
            return deviceError
        }

        return m.storeMetafile(data)
    }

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
