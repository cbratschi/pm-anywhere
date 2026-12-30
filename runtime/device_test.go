package pm

import (
    "bytes"
    "image"
    "image/color"
    "testing"
)

// TestBitmapScanFormats checks BGR order, guest padding, a partial read,
// high-bit-first indices, the core palette and a nonzero native image origin.
func TestBitmapScanFormats(t *testing.T) {
    const (
        bitmap = 60 // Off-screen source handle reused for both formats.
        info   = rasterPage
        data   = rasterPage + 2048
    )

    m := newAPIMachine(t)
    h := 600
    src := image.NewRGBA(image.Rect(4, 7, 7, 9))

    src.SetRGBA(4, 8, rasterColor(0x123456))
    src.SetRGBA(5, 8, rasterColor(0xff0000))
    src.SetRGBA(6, 8, rasterColor(0x0000ff))
    src.SetRGBA(4, 7, rasterColor(0xffffff))

    m.bitmaps[bitmap] = src

    m.gpiSetBitmap(params{h, bitmap})
    m.words(info, 64, 3, 2, 1 | 24 << 16)
    m.words(data + 12, 0xdeadbeef)

    if callOrdinal(t, m, "PMGPI.599", h, 0, 1, data, info) != 1 ||
        !bytes.Equal(m.read(data, 12), []byte{0x56, 0x34, 0x12, 0, 0, 255, 255, 0, 0, 0, 0, 0}) ||
        m.word(data + 12) != 0xdeadbeef {
        t.Fatalf("bottom row or padding changed %x", m.read(data, 16))
    }

    m.words(info + 12, 1 | 32 << 16)

    if callOrdinal(t, m, "PMGPI.599", h, 1, 4, data, info) != 1 || m.word(data) != 0xffffff {
        t.Fatal("partial scan did not stop at the top row")
    }

    m.words(info + 12, 1 | 16 << 16)

    if callOrdinal(t, m, "PMGPI.599", h, 0, 1, data, info) != 1 ||
        m.word(data) >> 16 != 0x7c00 || m.word(data + 4) != 31 {
        t.Fatal("packed RGB555 output lost a color component")
    }

    m.words(info, 12, 3 | 2 << 16, 1 | 1 << 16)

    if callOrdinal(t, m, "PMGPI.599", h, 1, 1, data, info) != 1 ||
        m.word(data) != 0x80 ||
        !bytes.Equal(m.read(info + 12, 6), []byte{0, 0, 0, 255, 255, 255}) {
        t.Fatal("one-bit transfer did not use the core RGB triples")
    }

    pal := color.Palette{rasterColor(0x123456), rasterColor(0x654321)}
    indexed := image.NewPaletted(image.Rect(0, 0, 3, 1), pal)
    indexed.Pix[0], indexed.Pix[2] = 1, 1
    m.bitmaps[bitmap] = indexed

    m.words(info, 64, 3, 1, 1 | 4 << 16, 0)

    if callOrdinal(t, m, "PMGPI.599", h, 0, 1, data, info) != 1 ||
        m.word(data) != 0x1010 || m.word(info + 68) != 0x654321 {
        t.Fatal("four-bit scan indices or RGB2 entries changed")
    }

    m.words(info + 12, 1 | 8 << 16)

    if callOrdinal(t, m, "PMGPI.599", h, 0, 1, data, info) != 1 ||
        m.word(data) != 0x10001 ||
        callOrdinal(t, m, "PMGPI.599", h, -1, 1, data, info) != -1 ||
        callOrdinal(t, m, "PMGPI.599", h, 0, 1, 0, info) != -1 {
        t.Fatal("eight-bit scan or buffer validation failed")
    }
}

// TestDisplayDevice verifies memory-device support discovery and the absence
// of any printer queues, settings or hardcopy forms inside the sandbox.
func TestDisplayDevice(t *testing.T) {
    const (
        anchor = 1 // The same synthetic HAB is used for all driver calls.
        in     = rasterPage
        out    = rasterPage + 64
    )

    m := newAPIMachine(t)

    dc := m.devOpenDC(params{anchor, memoryDevice})

    if dc <= 0 || callOrdinal(t, m, "PMGPI.445", m.clientHWND, 14, out) == 0 ||
        m.word(out) != 1 || m.word(out + 4) != 24 || m.word(out + 48) != 0 ||
        callOrdinal(t, m, "PMGPI.445", m.clientHWND, 3, out) != 0 {
        t.Fatal("device bitmap format count or depth was invalid")
    }

    m.words(in, 1, 8, 8150)
    m.words(out, 99, 99)

    if callOrdinal(t, m, "PMGPI.605", dc, 0, 4, in) != 1 ||
        callOrdinal(t, m, "PMGPI.605", dc, 0, 4, in + 8) != 0 ||
        callOrdinal(t, m, "PMGPI.605", dc, 1, 0, 0, in + 4, out) != 1 ||
        m.gpiPoint(out) != (pair{}) || m.word(in + 4) != 8 {
        t.Fatal("escape support or device scaling is inconsistent")
    }

    m.write(in, []byte("DISPLAY\x00"))
    m.write(in + 16, []byte("PRINTER\x00"))

    if callOrdinal(t, m, "PMGPI.608", dc, 0, 0, 0) != 0 ||
        callOrdinal(t, m, "PMGPI.609", anchor, 0, in, 0, 0, 2) != 0 ||
        callOrdinal(t, m, "PMGPI.609", anchor, 0, in + 16, 0, 0, 2) != -1 {
        t.Fatal("sandbox incorrectly advertised a hardcopy driver")
    }

    m.devCloseDC(params{dc})

    if callOrdinal(t, m, "PMGPI.608", dc, 0, 0, 0) != -1 ||
        callOrdinal(t, m, "PMGPI.605", dc, 0, 4, in) != -1 {
        t.Fatal("closed device handle was accepted")
    }
}

// TestWindowDeviceContext follows PMTree's window DC through a private
// presentation space, a change of target and destruction of the window.
func TestWindowDeviceContext(t *testing.T) {
    const (
        openDC      = "PMWIN.794" // WinOpenWindowDC.
        queryDC     = "PMWIN.835" // WinQueryWindowDC.
        closeDC     = "PMGPI.604" // DevCloseDC.
        createPS    = "PMGPI.369" // GpiCreatePS.
        queryDevice = "PMGPI.444" // GpiQueryDevice.
        associate   = "PMGPI.351" // GpiAssociate.
        text        = "PMGPI.358" // GpiCharString.
        rect        = "PMWIN.743" // WinFillRect.
        buffer      = rasterPage
        title       = "Tree"
        oneRun      = 1 // One retained string or rectangle.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    hwnd := m.clientHWND
    borrowed := m.winGetPS(params{hwnd})

    if callOrdinal(t, m, queryDC, hwnd) != nullHandle {
        t.Fatal("borrowing a space opened a window DC")
    }

    dc := callOrdinal(t, m, openDC, hwnd)

    if dc == nullHandle || callOrdinal(t, m, queryDC, hwnd) != dc ||
        callOrdinal(t, m, openDC, hwnd) != dc || callOrdinal(t, m, queryDevice, borrowed) != dc ||
        callOrdinal(t, m, closeDC, dc) != deviceError || !m.deviceContext(dc) {
        t.Fatal("window context must be stable and owned by PM")
    }

    h := callOrdinal(t, m, createPS, pmAnchor, dc, nullPointer, associateDevice | pagePixels)

    if h == nullHandle || h == borrowed || callOrdinal(t, m, queryDevice, h) != dc ||
        m.space(h).size != m.sizes[hwnd] {
        t.Fatal("private presentation space did not inherit the window device size")
    }

    //the fill extends past both edges and must respect the current window
    bounds := m.sizes[hwnd]

    m.words(buffer, 0, 0, bounds[0] + 1, bounds[1] + 1)
    callOrdinal(t, m, rect, h, buffer, clrRed)
    m.write(buffer, []byte(title))
    callOrdinal(t, m, text, h, len(title), buffer)

    if len(m.marks[hwnd]) != oneRun || len(m.marks[h]) != 0 ||
        m.marks[hwnd][0].W != bounds[0] || m.marks[hwnd][0].H != bounds[1] ||
        len(m.Labels) != oneRun || m.Labels[0].Window != hwnd || m.Labels[0].Text != title {
        t.Fatal("private space output missed the associated window")
    }

    if callOrdinal(t, m, associate, h, nullHandle) != pmTrue ||
        callOrdinal(t, m, queryDevice, h) != nullHandle || m.drawingWindow(h) == hwnd ||
        callOrdinal(t, m, associate, h, dc) != pmTrue || m.drawingWindow(h) != hwnd {
        t.Fatal("association changes did not redirect drawing")
    }

    m.destroyWindow(hwnd)

    if callOrdinal(t, m, queryDevice, h) != nullHandle || m.deviceContext(dc) ||
        callOrdinal(t, m, queryDC, hwnd) != nullHandle ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, openDC, hwnd) != nullHandle ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("window context survived destruction")
    }
}

// TestWindowFromDC distinguishes device handles borrowed through WinGetPS
// from an explicit window DC, including while another frame is active.
func TestWindowFromDC(t *testing.T) {
    const (
        fromDC  = "PMWIN.898" // WinWindowFromDC
        openDC  = "PMWIN.794" // WinOpenWindowDC
        queryDC = "PMWIN.835" // WinQueryWindowDC
        device  = "PMGPI.444" // GpiQueryDevice
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    owner := m.clientHWND
    ps := m.winGetPS(params{owner})
    borrowed := callOrdinal(t, m, device, ps)
    memory := m.devOpenDC(params{pmAnchor, memoryDevice})

    if ps == nullHandle || memory == nullHandle || borrowed == nullHandle {
        t.Fatal("missing test presentation space or device")
    }

    for _, handle := range []int{nullHandle, memory, borrowed} {
        checkGPIError(t, m, callOrdinal(t, m, fromDC, handle), nullHandle, pmerrInvHDC)
    }

    if callOrdinal(t, m, queryDC, owner) != nullHandle {
        t.Fatal("looking up an implicit DC opened it")
    }

    dc := callOrdinal(t, m, openDC, owner)

    if dc != borrowed || callOrdinal(t, m, fromDC, dc) != owner {
        t.Fatal("explicit DC did not identify its window")
    }

    m.pushFrame()

    if callOrdinal(t, m, fromDC, dc) != owner || callOrdinal(t, m, queryDC, m.clientHWND) != nullHandle {
        t.Fatal("an independent window changed the DC lookup")
    }

    m.Presentation = m.previous

    m.destroyWindow(owner)
    checkGPIError(t, m, callOrdinal(t, m, fromDC, dc), nullHandle, pmerrInvHDC)
}
