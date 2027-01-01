package pm

import "image"

// diveWorkspace belongs to one DIVE display. Buffers are overwritten in
// full before use. No guest read aliases emulated memory or an exported
// frame. Close releases the scratch storage along with the display.
type diveWorkspace struct {
    pixels        []byte
    line          []byte
    columns       []int
    nativeRows    []int32
    nativeColumns []int32
    palette       divePalette // Opaque client colors in native RGBA byte order.
}

// scratchSpace returns exactly length elements. The contents are
// unspecified until the caller has written all elements.
func scratchSpace[T any](buffer []T, length int) []T {
    if cap(buffer) < length {
        return make([]T, length)
    }

    return buffer[:length]
}

// videoFrames keeps at most one spare pixel buffer. Each new presentation
// still has distinct Drawing and image identities for host change detection.
type videoFrames struct {
    current  *Drawing
    released bool
    spare    []byte
}

// ReleaseVideoFrame lets a synchronous host recycle a DIVE image after
// copying its pixels. The host may compare its identity but must stop
// reading pixels once it resumes this guest. Retaining hosts omit this
// call. Ordinary GPI images, suspended clients and stale frames are ignored.
func (m *Machine) ReleaseVideoFrame(frame *Drawing) {
    frames := &m.display.frames

    if frame != nil && frame == m.Drawing && frame == frames.current {
        frames.released = true
    }
}

// next prepares a distinct destination before touching the live frame.
// A partial transfer retains the previous same-size client or starts clear.
func (frames *videoFrames) next(size image.Point, previous *Drawing, complete bool) *image.RGBA {
    bounds := image.Rectangle{Max: size}
    stride := size.X * divePixelBytes
    length := stride * size.Y

    var frame *image.RGBA

    if cap(frames.spare) >= length {
        frame = &image.RGBA{Pix: frames.spare[:length], Stride: stride, Rect: bounds}
        frames.spare = nil
    } else {
        frame = image.NewRGBA(bounds)
    }

    if !complete {
        if previous != nil {
            if src, ok := previous.Image.(*image.RGBA); ok && src.Bounds() == bounds {
                for y := range size.Y {
                    copy(frame.Pix[y * stride:(y + 1) * stride], src.Pix[y * src.Stride:])
                }

                return frame
            }
        }

        clear(frame.Pix)
    }

    return frame
}

// publishVideoFrame replaces the active picture only after conversion
// succeeds. A host opt-in applies to one specific frame and client only.
func (m *Machine) publishVideoFrame(next *Drawing) {
    frames := &m.display.frames

    if frames.released && frames.current == m.Drawing {
        frames.spare = frames.current.Image.(*image.RGBA).Pix
    }

    frames.current = next
    frames.released = false

    m.setClientDrawing(next)
}
