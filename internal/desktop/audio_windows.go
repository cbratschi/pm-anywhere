package desktop

import (
    "runtime"
    "unsafe"

    "golang.org/x/sys/windows"
)

// WinMM waveform output is part of Windows. Load it only for guests with audio.
var (
    winmm         = windows.NewLazySystemDLL("winmm.dll")
    waveOpen      = winmm.NewProc("waveOutOpen")
    wavePrepare   = winmm.NewProc("waveOutPrepareHeader")
    waveWrite     = winmm.NewProc("waveOutWrite")
    waveUnprepare = winmm.NewProc("waveOutUnprepareHeader")
    waveReset     = winmm.NewProc("waveOutReset")
    waveClose     = winmm.NewProc("waveOutClose")
)

// waveOK is MMSYSERR_NOERROR returned directly by waveOut calls.
const waveOK = 0

// waveFormat matches the host WAVEFORMATEX for interleaved signed PCM.
type waveFormat struct {
    tag, channels                      uint16
    rate, bytesPerSecond               uint32
    frameBytes, sampleBits, extraBytes uint16
}

// waveHeader mirrors WinMM's WAVEHDR, including the driver-owned tail.
type waveHeader struct {
    data             *int16
    length, recorded uint32
    user             uintptr
    flags, loops     uint32
    next, reserved   uintptr
}

// waveBuffer keeps both memory regions fixed until WinMM returns ownership.
type waveBuffer struct {
    header waveHeader
    pinned runtime.Pinner
}

// windowsOutput owns the device handle and all still playing buffers.
type windowsOutput struct {
    handle uintptr
    queued []*waveBuffer
}

// openPCM asks the Windows sound mapper for the user's default playback device.
func openPCM(rate, channels int) pcmSink {
    const (
        mapper          = ^uint32(0) // WAVE_MAPPER
        signedPCM       = 1          // WAVE_FORMAT_PCM
        sampleBits      = 16
        bitsPerByte     = 8
        sampleBytes     = sampleBits / bitsPerByte
        callbackAddress = 0 // No function, thread, event or window receives callbacks.
        instanceData    = 0 // No application context is passed to WinMM.
        noCallback      = 0 // CALLBACK_NULL
    )

    if waveOpen.Find() != nil {
        return nil
    }

    width := channels * sampleBytes
    format := waveFormat{
        tag:            signedPCM,
        channels:       uint16(channels),
        rate:           uint32(rate),
        bytesPerSecond: uint32(width * rate),
        frameBytes:     uint16(width),
        sampleBits:     sampleBits,
    }
    out := &windowsOutput{}

    code, _, _ := waveOpen.Call(
        uintptr(unsafe.Pointer(&out.handle)),
        uintptr(mapper),
        uintptr(unsafe.Pointer(&format)),
        callbackAddress,
        instanceData,
        noCallback,
    )

    if code != waveOK {
        return nil
    }

    return out
}

// release drops only headers whose samples WinMM no longer needs.
// Unprepare returns WAVERR_STILLPLAYING for in-flight writes.
func (out *windowsOutput) release() {
    pending := out.queued[:0]

    for _, buffer := range out.queued {
        code, _, _ := waveUnprepare.Call(
            out.handle,
            uintptr(unsafe.Pointer(&buffer.header)),
            unsafe.Sizeof(buffer.header),
        )

        if code == waveOK {
            buffer.pinned.Unpin()
        } else {
            pending = append(pending, buffer)
        }
    }

    clear(out.queued[len(pending):])

    out.queued = pending
}

// write queues an immutable sample slice. A failed driver or a full
// backlog requests a fresh device without blocking the Tk event loop.
func (out *windowsOutput) write(samples []int16) bool {
    out.release()

    if len(out.queued) >= audioQueueLimit {
        return false
    }

    buffer := &waveBuffer{}
    header := &buffer.header
    header.data = &samples[0]
    header.length = uint32(uintptr(len(samples)) * unsafe.Sizeof(samples[0]))

    buffer.pinned.Pin(header.data)
    buffer.pinned.Pin(header)

    code, _, _ := wavePrepare.Call(
        out.handle,
        uintptr(unsafe.Pointer(header)),
        unsafe.Sizeof(*header),
    )

    if code != waveOK {
        buffer.pinned.Unpin()

        return false
    }

    out.queued = append(out.queued, buffer)
    code, _, _ = waveWrite.Call(
        out.handle,
        uintptr(unsafe.Pointer(header)),
        unsafe.Sizeof(*header),
    )

    if code != waveOK {
        out.release()
    }

    return code == waveOK
}

// close resets the output before releasing pinned memory and the device.
func (out *windowsOutput) close() {
    waveReset.Call(out.handle)
    out.release()
    waveClose.Call(out.handle)
}
