package pm

import (
    "image"
    "os"
    "runtime"
)

// diveIndexedBatch owns no guest pointers. All coordinates, scanline bounds
// and the framebuffer region were validated by DiveBlitImage.
type diveIndexedBatch struct {
    address, destStride, sourceStride, repeat int
    rows, columns                             []int32
    pixels, line, rgba                        []byte
    source, opaque                            *divePalette
}

// nativeDiveBatch writes scanlines through Unicorn in the same bottom-up
// order as the Go renderer, making a single host call for the batch.
var nativeDiveBatch func(*Machine, diveIndexedBatch) int32

// nativeDiveBatchEnabled gates the opt-in Apple silicon experiment before
// allocating or escaping any native buffers.
func nativeDiveBatchEnabled() bool {
    return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" &&
        nativeDiveBatch != nil && os.Getenv("PMANYWHERE_DIVE_BATCH") == "1"
}

// batchDiveIndexed maps validated source rows and columns to the guest
// destination and host image. A failed native write raises a guest fault.
func (m *Machine) batchDiveIndexed(
    b diveBlitter,
    bounds image.Rectangle,
    src, dst *diveImage,
    pixels, line []byte,
    frame *image.RGBA,
    opaque *divePalette,
    contiguous, doubled bool,
) {
    const (
        scaled   = 0 // The explicit source column map supplies arbitrary scaling and reflection.
        ordinary = 1
        double   = 2
    )

    first, repeat := 0, scaled
    scratch := &m.display.scratch

    var columns []int32

    switch {
        case contiguous:
            first, repeat = b.source.Min.X + bounds.Min.X - b.target.Min.X, ordinary

        case doubled:
            first, repeat = b.source.Min.X, double

        default:
            scratch.nativeColumns = scratchSpace(scratch.nativeColumns, bounds.Dx())
            columns = scratch.nativeColumns
            scratch.columns = b.sourceColumns(bounds, scratch.columns)

            for i, x := range scratch.columns {
                columns[i] = int32(x)
            }
    }

    scratch.nativeRows = scratchSpace(scratch.nativeRows, bounds.Dy())
    rows := scratch.nativeRows

    for i := range rows {
        rows[i] = int32(b.sourceRow(bounds.Min.Y + i))
    }

    address := dst.address + (dst.size.Y - b.screen.Y - bounds.Min.Y - 1) * dst.stride +
        (b.screen.X + bounds.Min.X) * divePixelBytes

    uc(nativeDiveBatch(m, diveIndexedBatch{
        address:      address,
        destStride:   dst.stride,
        sourceStride: src.stride,
        repeat:       repeat,
        rows:         rows,
        columns:      columns,
        pixels:       pixels[first:],
        line:         line,
        rgba:         frame.Pix,
        source:       &m.display.source,
        opaque:       opaque,
    }))

    m.display.indexedBatches++
}
