package desktop

import (
    "fmt"
    "image"
    "image/draw"
    "math"
    "os"
    "runtime"
    "strconv"
    "syscall"
    "unsafe"
)

// createWindow and the other Win32 calls manage the native bitmap child.
// The child HWND owns only the bitmap area. Tk still owns the PM frame and
// receives every mouse event, including the context menu over the bitmap.
var (
    createWindow  = user32.NewProc("CreateWindowExW")
    moveWindow    = user32.NewProc("SetWindowPos")
    destroyWindow = user32.NewProc("DestroyWindow")
    setProc       = user32.NewProc("SetWindowLongPtrW")
    callProc      = user32.NewProc("CallWindowProcW")
    beginPaint    = user32.NewProc("BeginPaint")
    endPaint      = user32.NewProc("EndPaint")
    invalidate    = user32.NewProc("InvalidateRect")
    updateWindow  = user32.NewProc("UpdateWindow")
    stretchDIB    = syscall.NewLazyDLL("gdi32.dll").NewProc("StretchDIBits")
    createFactory = syscall.NewLazyDLL("d2d1.dll").NewProc("D2D1CreateFactory")
    paintProc     = syscall.NewCallback(bitmapWindowProc)
    // Only the pinned Tk thread accesses this table.
    layers = make(map[uintptr]*bitmapLayer)
)

// positionWindow applies SetWindowPos to physical pixel bounds without
// reordering or activating the window. Keeping the signed coordinates and
// window flags separate fixes the argument count at the Win32 boundary.
func positionWindow(hwnd uintptr, x, y, width, height int, flags uintptr) {
    const preserveOrder = 0x14 // SWP_NOZORDER | SWP_NOACTIVATE

    moveWindow.Call(
        hwnd,
        0,
        uintptr(x),
        uintptr(y),
        uintptr(width),
        uintptr(height),
        flags | preserveOrder,
    )
}

// d2dObject is a Windows COM interface. Slots below follow d2d1.h.
type d2dObject struct{ vtable *[64]uintptr }

// call keeps the pointed-to structs alive until the native method returns.
//
//go:uintptrescapes
func (o *d2dObject) call(slot int, args ...uintptr) bool {
    status, _, _ := syscall.SyscallN(o.vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)

    return int32(status) >= 0
}

// release balances one COM reference and clears it to prevent double release.
func release(o **d2dObject) {
    if *o != nil {
        (*o).call(2)

        *o = nil
    }
}

// bitmapLayer keeps the immutable guest image, a reusable Windows bitmap
// and a matching GPU texture. A host resize only changes the render target.
type bitmapLayer struct {
    hwnd, previous           uintptr
    factory, target, texture *d2dObject
    source                   image.Image
    section                  uintptr // Owns the storage used by bgra until DeleteObject.
    bgra                     []byte
    x, y, width, height      int
    worker                   bool // Direct video frames use a white background.
    disabled                 bool
}

// init creates an input-transparent child and requests an explicit hardware
// render target. If no GPU is available, StretchDIBits still avoids PNG copies.
func (b *bitmapLayer) init() bool {
    parent, err := strconv.ParseUint(call("winfo", "id", ".paper.view"), 0, 64)

    if err != nil {
        return false
    }

    class, _ := syscall.UTF16PtrFromString("STATIC")
    b.hwnd, _, _ = createWindow.Call(
        0,
        uintptr(unsafe.Pointer(class)),
        0,
        0x44000000,
        0,
        0,
        1,
        1,
        uintptr(parent),
        0,
        0,
        0,
    )

    if b.hwnd == 0 {
        return false
    }

    b.previous, _, _ = setProc.Call(b.hwnd, ^uintptr(3), paintProc) // GWLP_WNDPROC

    if b.previous == 0 {
        destroyWindow.Call(b.hwnd)

        b.hwnd = 0

        return false
    }

    layers[b.hwnd] = b

    if createFactory.Find() == nil {
        iid := syscall.GUID{
            Data1: 0x06152247,
            Data2: 0x6f50,
            Data3: 0x465a,
            Data4: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07},
        }

        createFactory.Call(0, uintptr(unsafe.Pointer(&iid)), 0, uintptr(unsafe.Pointer(&b.factory)))
    }

    return true
}

// upload converts only a changed source. Both Direct2D and the GDI fallback
// consume the same top-down, opaque 32-bit BGR pixel layout. Return false
// to use the Tk photo path if Windows cannot allocate the bitmap.
// A worker draws on a white PM client. Blend transparent pixels before
// passing the bitmap to a backend that ignores alpha.
func (b *bitmapLayer) upload(im image.Image, worker bool) bool {
    release(&b.texture)

    bounds := im.Bounds()

    if b.section == 0 || b.source.Bounds().Size() != bounds.Size() {
        //StretchDIBits can return zero rows for a Go buffer spanning allocations
        b.releasePixels()

        b.section, b.bgra = newFrameBitmap(0, bounds.Dx(), bounds.Dy())

        if b.section == 0 {
            return false
        }
    }

    data := &image.RGBA{
        Pix:    b.bgra,
        Stride: 4 * bounds.Dx(),
        Rect:   image.Rect(0, 0, bounds.Dx(), bounds.Dy()),
    }

    if worker {
        draw.Draw(data, data.Bounds(), image.White, image.Point{}, draw.Src)
        draw.Draw(data, data.Bounds(), im, bounds.Min, draw.Over)
    } else {
        draw.Draw(data, data.Bounds(), im, bounds.Min, draw.Src)
    }

    for i := 0; i < len(data.Pix); i += 4 {
        data.Pix[i], data.Pix[i + 2] = data.Pix[i + 2], data.Pix[i]
    }

    b.source = im

    return true
}

// releasePixels detaches the pixel slice before releasing its Windows bitmap.
func (b *bitmapLayer) releasePixels() {
    if b.section != 0 {
        b.bgra = nil

        deleteFrameBitmap.Call(b.section)

        b.section = 0
    }
}

// present repositions the child using physical pixels. The client clips any
// part outside its viewport, including negative guest destination origins.
func (b *bitmapLayer) present(im image.Image, x, y, w, h int, worker, _ bool) bool {
    if b.hwnd == 0 && !b.init() {
        return false
    }

    moved := x != b.x || y != b.y || w != b.width || h != b.height

    if im != b.source || worker != b.worker {
        if !b.upload(im, worker) {
            b.close()

            return false
        }

        b.worker = worker
    } else if !moved {
        return true
    }

    if b.target != nil && (w != b.width || h != b.height) {
        size := [2]uint32{uint32(w), uint32(h)}

        if !b.target.call(58, uintptr(unsafe.Pointer(&size))) {
            b.discard()
        }
    }

    if moved {
        const showLayer = 0x40 // SWP_SHOWWINDOW

        b.x, b.y, b.width, b.height = x, y, w, h

        //show the bitmap without activating or reordering its siblings
        positionWindow(b.hwnd, x, y, w, h, showLayer)
    }

    invalidate.Call(b.hwnd, 0, 0)
    updateWindow.Call(b.hwnd)

    return true
}

// hardware draws a single textured quad with bilinear filtering. Coordinates
// are physical pixels because this target is explicitly set to 96 DPI.
func (b *bitmapLayer) hardware() bool {
    if b.factory == nil || b.disabled {
        return false
    }

    if b.target == nil {
        // HARDWARE, BGRA8, IGNORE alpha, 96 DPI, no special feature level.
        props := [7]uint32{2, 87, 3, math.Float32bits(96), math.Float32bits(96)}
        window := struct {
            HWND                   uintptr
            Width, Height, Options uint32
        }{b.hwnd, uint32(b.width), uint32(b.height), 2}

        if !b.factory.call(
            14,
            uintptr(unsafe.Pointer(&props)),
            uintptr(unsafe.Pointer(&window)),
            uintptr(unsafe.Pointer(&b.target)),
        ) {
            b.disabled = true

            return false
        }
    }

    if b.texture == nil {
        size := b.source.Bounds().Size()
        dims := uint64(size.X) | uint64(size.Y) << 32
        props := [4]uint32{87, 3, math.Float32bits(96), math.Float32bits(96)}

        if !b.target.call(
            4,
            uintptr(dims),
            uintptr(unsafe.Pointer(&b.bgra[0])),
            uintptr(size.X * 4),
            uintptr(unsafe.Pointer(&props)),
            uintptr(unsafe.Pointer(&b.texture)),
        ) {
            b.disabled = true

            return false
        }
    }

    rect := [4]float32{0, 0, float32(b.width), float32(b.height)}

    b.target.call(48) // BeginDraw
    b.target.call(
        26,
        uintptr(unsafe.Pointer(b.texture)),
        uintptr(unsafe.Pointer(&rect)),
        uintptr(math.Float32bits(1)),
        1,
        0,
    )

    if !b.target.call(49, 0, 0) { // EndDraw can report device loss.
        b.discard()

        return false
    }

    //an occluded swap chain may report success without publishing pixels
    //keep the window's backing store current until Direct2D presents again
    state, _, _ := syscall.SyscallN(b.target.vtable[57], uintptr(unsafe.Pointer(b.target)))

    return state & 1 == 0
}

// drawDIB copies the current top-down source to a device context. Windows
// can request a print of an occluded child without a Direct2D swap chain.
func (b *bitmapLayer) drawDIB(dc uintptr) {
    if dc == 0 || b.source == nil || len(b.bgra) == 0 {
        return
    }

    size := b.source.Bounds().Size()
    info := [11]int32{40, int32(size.X), -int32(size.Y), 1 | 32 << 16}

    stretchDIB.Call(
        dc,
        0,
        0,
        uintptr(b.width),
        uintptr(b.height),
        0,
        0,
        uintptr(size.X),
        uintptr(size.Y),
        uintptr(unsafe.Pointer(&b.bgra[0])),
        uintptr(unsafe.Pointer(&info)),
        0,
        0xcc0020,
    )

    runtime.KeepAlive(b)
}

// bitmapWindowProc handles invalidated regions as well as explicit resize draws.
func bitmapWindowProc(hwnd, msg, wp, lp uintptr) uintptr {
    layer := layers[hwnd]

    switch msg {
        case 0x84:
            return ^uintptr(0) // HTTRANSPARENT

        case 0x14:
            return 1 // WM_ERASEBKGND

        case 0x317, 0x318: // WM_PRINT and WM_PRINTCLIENT
            if msg == 0x318 || lp & 4 != 0 {
                layer.drawDIB(wp)
            }

            return 0

        case 0xf: // WM_PAINT
            var paint [12]uintptr

            dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))

            if layer.source != nil {
                gpu := layer.hardware()

                if !gpu {
                    layer.drawDIB(dc)
                }

                if os.Getenv("PMANYWHERE_RENDER_TRACE") != "" {
                    fmt.Fprintf(os.Stderr, "Direct2D hardware=%v %dx%d\n", gpu, layer.width, layer.height)
                }
            }

            endPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
            runtime.KeepAlive(layer)

            return 0
    }

    result, _, _ := callProc.Call(layer.previous, hwnd, msg, wp, lp)

    return result
}

// discard releases device-dependent objects so a lost target can be rebuilt.
func (b *bitmapLayer) discard() {
    release(&b.texture)
    release(&b.target)
}

// close detaches the native procedure before releasing its Go state.
func (b *bitmapLayer) close() {
    b.discard()
    release(&b.factory)

    if b.hwnd != 0 {
        setProc.Call(b.hwnd, ^uintptr(3), b.previous)
        delete(layers, b.hwnd)
        destroyWindow.Call(b.hwnd)
    }

    b.releasePixels()

    *b = bitmapLayer{}
}
