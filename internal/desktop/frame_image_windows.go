package desktop

import (
    "image"
    "strconv"
    "syscall"
    "unsafe"

    "golang.org/x/sys/windows"
)

// Windows draws this process's Tk client and child widgets into a private
// bitmap. No desktop pixels or handles supplied by the guest are used.
var (
    frameGDI          = syscall.NewLazyDLL("gdi32.dll")
    frameDC           = user32.NewProc("GetDC")
    releaseFrameDC    = user32.NewProc("ReleaseDC")
    printFrame        = user32.NewProc("PrintWindow")
    flushDesktop      = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")
    memoryDC          = frameGDI.NewProc("CreateCompatibleDC")
    deleteMemoryDC    = frameGDI.NewProc("DeleteDC")
    frameBitmap       = frameGDI.NewProc("CreateDIBSection")
    selectFrameBitmap = frameGDI.NewProc("SelectObject")
    deleteFrameBitmap = frameGDI.NewProc("DeleteObject")
    flushFrame        = frameGDI.NewProc("GdiFlush")
)

// newFrameBitmap allocates one top-down BGRA section for a Windows client.
// A zero handle indicates failure. The caller must release the bitmap with
// DeleteObject after the final access to its pixels.
func newFrameBitmap(dc uintptr, width, height int) (uintptr, []byte) {
    if width < 1 || height < 1 || width > 8192 || height > 8192 {
        return 0, nil
    }

    var bits *byte

    header := [10]uint32{40, uint32(width), uint32(-height), 1 | 32 << 16}
    bitmap, _, _ := frameBitmap.Call(
        dc,
        uintptr(unsafe.Pointer(&header[0])),
        0,
        uintptr(unsafe.Pointer(&bits)),
        0,
        0,
    )

    if bitmap == 0 {
        return 0, nil
    }

    if bits == nil {
        deleteFrameBitmap.Call(bitmap)

        return 0, nil
    }

    return bitmap, unsafe.Slice(bits, width * height * 4)
}

// frameImage retains the inactive PM chrome, menus, fields and status bar at
// the original monitor density. It waits for pending desktop composition
// when available. It returns nil to select the portable renderer if capture
// fails, the custom frame is hidden or the window exceeds the pixel budget.
func frameImage(remaining int) *image.RGBA {
    if call("winfo", "ismapped", ".") != "1" || call("wm", "overrideredirect", ".") != "1" {
        return nil
    }

    width := number(call("winfo", "width", "."))
    height := number(call("winfo", "height", "."))

    if width < 1 || height < 1 || width > 8192 || height > 8192 || width * height > remaining {
        return nil
    }

    id, err := strconv.ParseUint(call("winfo", "id", "."), 0, 64)

    if err != nil || id == 0 {
        return nil
    }

    handle := uintptr(id)
    dc, _, _ := frameDC.Call(handle)

    if dc == 0 {
        return nil
    }

    defer releaseFrameDC.Call(handle, dc)

    buffer, _, _ := memoryDC.Call(dc)

    if buffer == 0 {
        return nil
    }

    defer deleteMemoryDC.Call(buffer)

    bitmap, data := newFrameBitmap(dc, width, height)

    if bitmap == 0 {
        return nil
    }

    defer deleteFrameBitmap.Call(bitmap)

    call("update", "idletasks")

    previous, _, _ := selectFrameBitmap.Call(buffer, bitmap)

    if previous == 0 {
        return nil
    }

    //the compositor may still have the previous client size after a resize
    if flushDesktop.Find() == nil {
        flushDesktop.Call()
    }

    ok, _, _ := printFrame.Call(handle, buffer, 3)

    selectFrameBitmap.Call(buffer, previous)

    if ok == 0 {
        return nil
    }

    flushFrame.Call()

    //the top-down DIB is valid until DeleteObject releases the bitmap
    frame := image.NewRGBA(image.Rect(0, 0, width, height))

    for i := 0; i < len(data); i += 4 {
        frame.Pix[i] = data[i + 2]
        frame.Pix[i + 1] = data[i + 1]
        frame.Pix[i + 2] = data[i]
        frame.Pix[i + 3] = 255
    }

    return frame
}
