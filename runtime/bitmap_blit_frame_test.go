package pm

import (
    "bytes"
    "image"
    "slices"
    "testing"
)

// copyFramePixels copies the prepared device rectangle using a source HPS.
func copyFramePixels(t *testing.T, m *Machine, to, from, count int) int {
    t.Helper()

    return callOrdinal(t, m, "PMGPI.355", to, from, count, bitmapTestPoints, ropSourceCopy, bboIgnore)
}

// TestBitmapTransferFrames copies actual memory PSs in both directions
// between a nested dialog and its suspended owner. Exercise the worker's
// three-point path and the general four-point transfer independently.
func TestBitmapTransferFrames(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.Presentation
    document, source := bitmapTestSpace(t, m, bitmapBGR)
    original := m.writableBitmap(document)
    bounds := original.Bounds()

    original.SetRGBA(bounds.Min.X, bounds.Min.Y, rasterColor(bitmapTestRed))
    original.SetRGBA(bounds.Max.X - 1, bounds.Max.Y - 1, rasterColor(bitmapTestBlue))

    want := bytes.Clone(original.Pix)

    m.pushFrame()
    m.pushFrame()

    dialog := m.Presentation
    destination, target := bitmapTestSpace(t, m, bitmapBGR)
    copyOf := m.writableBitmap(destination)

    m.words(bitmapTestPoints, 0, 0, bitmapTestWidth, bitmapTestHeight, 0, 0, bitmapTestWidth, bitmapTestHeight)

    for _, points := range []int{copyPointCount, bitmapPointCount} {
        clear(copyOf.Pix)

        if copyFramePixels(t, m, destination, document, points) != pmTrue ||
            !bytes.Equal(copyOf.Pix, want) || !bytes.Equal(original.Pix, want) {
            t.Fatalf("dialog lost the owner's source with %d points", points)
        }

        clear(original.Pix)

        if copyFramePixels(t, m, document, destination, points) != pmTrue ||
            !bytes.Equal(original.Pix, want) || !bytes.Equal(copyOf.Pix, want) {
            t.Fatalf("owner lost the dialog's source with %d points", points)
        }

        if m.Presentation != dialog || owner.values[pair{document, psBitmap}] != source ||
            dialog.values[pair{destination, psBitmap}] != target ||
            owner.values[pair{destination, psBitmap}] != nullHandle ||
            dialog.values[pair{document, psBitmap}] != nullHandle {
            t.Fatal("a blit activated the owner or changed a bitmap selection")
        }
    }

    clear(copyOf.Pix)

    if callOrdinal(t, m, "PMGPI.506", document, nullHandle) != source ||
        copyFramePixels(t, m, destination, document, copyPointCount) != pmFalse {
        t.Fatal("a detached source was still readable through its former HPS")
    }

    //GpiWCBitBlt accepts the detached HBITMAP and includes the upper-right pel
    m.words(bitmapTestPoints, 0, 0, bitmapTestWidth - 1, bitmapTestHeight - 1)

    if callOrdinal(t, m, "PMGPI.557", destination, source, bitmapPointCount, bitmapTestPoints, ropSourceCopy, bboIgnore) != pmTrue ||
        !bytes.Equal(copyOf.Pix, want) {
        t.Fatal("the world-coordinate operation mistook a bitmap for an HPS")
    }
}

// TestWindowTransferFrames copies a small device rectangle from a live
// borrowed screen PS. The backing image has a different height from the
// destination. Releasing the HPS removes permission to read that window.
func TestWindowTransferFrames(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.Presentation
    window := owner.clientHWND
    screen := owner.surface.image
    top := screen.Bounds().Max.Y - bitmapTestHeight
    source := image.Rect(0, top, bitmapTestWidth, screen.Bounds().Max.Y)

    screen.SetRGBA(source.Min.X, source.Min.Y, rasterColor(bitmapTestGreen))
    screen.SetRGBA(source.Max.X - 1, source.Max.Y - 1, rasterColor(bitmapTestBlue))

    m.pushFrame()

    dialog := m.Presentation
    target, _ := bitmapTestSpace(t, m, bitmapBGR)
    bitmap := m.writableBitmap(target)
    ps := m.winGetPS(params{window})

    m.words(bitmapTestPoints, 0, 0, bitmapTestWidth, bitmapTestHeight, 0, 0)

    if copyFramePixels(t, m, target, ps, copyPointCount) != pmTrue ||
        m.Presentation != dialog || m.winReleasePS(params{ps}) != pmTrue {
        t.Fatal("borrowed source PS failed or changed the active dialog")
    }

    for y := range bitmapTestHeight {
        for x := range bitmapTestWidth {
            if bitmap.RGBAAt(x, y) != screen.RGBAAt(x, top + y) {
                t.Fatalf("screen transfer misplaced pixel (%d, %d)", x, y)
            }
        }
    }

    if copyFramePixels(t, m, target, ps, copyPointCount) != pmFalse {
        t.Fatal("released source PS remained usable")
    }
}

// TestBitmapTransferPalette retains the source indices and palette while
// applying the receiving PS colors and clip to each transferred pel.
func TestBitmapTransferPalette(t *testing.T) {
    const (
        foreground = 1 // Source bit selecting the destination's image color.
        margin     = 1 // Preserve one untouched column on both sides of the clip.
    )

    m := newAPIMachine(t)
    source, bitmap := bitmapTestSpace(t, m, bitmapMono)
    mask := m.bitmaps[bitmap].(*image.Paletted)
    colors := slices.Clone(mask.Palette)

    mask.SetColorIndex(margin, firstScan, foreground)

    bits := bytes.Clone(mask.Pix)

    m.pushFrame()

    target, _ := bitmapTestSpace(t, m, bitmapBGR)
    pixels := m.writableBitmap(target)
    region := m.next()
    m.regions[region] = image.Rect(margin, 0, bitmapTestWidth - margin, bitmapTestHeight)

    callOrdinal(t, m, "PMGPI.517", target, clrBlue)
    callOrdinal(t, m, "PMGPI.504", target, clrRed)
    callOrdinal(t, m, "PMGPI.516", target, region, nullPointer)
    m.words(bitmapTestPoints, 0, 0, bitmapTestWidth, bitmapTestHeight, 0, 0)

    if copyFramePixels(t, m, target, source, copyPointCount) != pmTrue ||
        !slices.Equal(mask.Palette, colors) || !bytes.Equal(mask.Pix, bits) {
        t.Fatal("a clipped transfer failed or changed the source")
    }

    for y := range bitmapTestHeight {
        for x := range bitmapTestWidth {
            want := bitmapTestBlack

            if x >= margin && x < bitmapTestWidth - margin {
                want = bitmapTestRed

                if mask.ColorIndexAt(x, y) == foreground {
                    want = bitmapTestBlue
                }
            }

            if got := packedRGB(pixels.At(x, y)); got != want {
                t.Fatalf("pixel (%d, %d) = %#x, want %#x", x, y, got, want)
            }
        }
    }
}
