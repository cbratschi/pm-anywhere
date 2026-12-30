package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "testing"
)

// TestPatternTransfer checks an independent source and the destination's
// area colors on an ordinary memory PS and a BN_PAINT surface. The mixed
// ROP yields either the source or the existing background in this fixture.
func TestPatternTransfer(t *testing.T) {
    const (
        width     = 7 // Odd dimensions expose a shift in either checkerboard phase.
        height    = 5
        source    = 601 // Synthetic HBITMAPs and HPS values.
        target    = 602
        h         = 603
        originX   = 1 // Deliberately move the pattern off the device origin.
        originY   = 0
        sourceInk = 0x000080 // Subset of the background bits.
        paper     = 0xcccccc // Neutral gray in the test palette.
        mixedROP  = 0xde     // P selects S OR NOT D, clear P selects S OR D.
    )

    m := newAPIMachine(t)
    bounds := image.Rect(0, 0, width, height)
    src := image.NewRGBA(bounds)
    dst := image.NewRGBA(bounds)
    m.bitmaps[source] = src
    m.bitmaps[target] = dst
    m.sizes[h] = pair{width, height}

    draw.Draw(src, bounds, image.NewUniform(rasterColor(sourceInk)), image.Point{}, draw.Src)
    m.gpiSetBitmap(params{h, target})
    m.gpiSetBackColor(params{h, sysClrButtonMiddle})
    m.gpiSetPattern(params{h, patSymHalftone})
    m.words(rasterPage, originX, originY)
    m.gpiSetPatternRefPoint(params{h, rasterPage})

    if ink := m.primitiveInk(h, areaPrimitive); ink != m.gpiQueryColor(params{h}) || ink != clrBlack {
        t.Fatalf("default foreground is %d", ink)
    }

    m.words(rasterPage, 0, 0, width - 1, height - 1, 0, 0, width, height)

    for _, owner := range []bool{false, true} {
        face := dst

        if owner {
            face = image.NewRGBA(bounds)
            m.buttonPaint = &buttonPaint{handle: h, face: face}

            m.gpiSetBitmap(params{h, nullHandle})
        }

        draw.Draw(face, bounds, image.NewUniform(rasterColor(paper)), image.Point{}, draw.Src)

        if m.gpiWCBitBlt(params{h, source, bitmapPointCount, rasterPage, mixedROP, bboIgnore}) != pmTrue {
            t.Fatal("patterned world transfer failed")
        }

        for y := range height {
            for x := range width {
                want := paper

                if (x + y) % 2 == 0 {
                    want = sourceInk
                }

                if got := packedRGB(face.At(x, height - 1 - y)); got != want {
                    t.Fatalf("owner %t, pixel (%d,%d) = %#06x, want %#06x", owner, x, y, got, want)
                }
            }
        }

        if !bytes.Equal(face.Pix, dst.Pix) {
            t.Fatal("memory PS and button differ")
        }
    }

    m.gpiSetColor(params{h, clrBackground})

    if m.primitiveInk(h, areaPrimitive) != clrBackground {
        t.Fatal("an explicit palette index zero was mistaken for the default color")
    }
}

// TestImageTransferPalette checks a monochrome mask using colors distinct
// from the source table. An independent target must see the same pixels.
func TestImageTransferPalette(t *testing.T) {
    const (
        source  = 610 // Synthetic bitmap, source PS, target PS and target bitmap.
        input   = 611
        output  = 612
        target  = 613
        columns = 2 // The two possible values in a monochrome scan.
        rows    = 1
    )

    m := newAPIMachine(t)
    sourceColors := color.Palette{color.Black, color.White}
    plane := image.NewPaletted(image.Rect(0, 0, columns, rows), sourceColors)
    dst := image.NewRGBA(plane.Rect)
    m.bitmaps[source] = plane
    m.bitmapDepths[source] = bitmapMono
    m.bitmaps[target] = dst
    m.sizes[output] = pair{columns, rows}

    plane.SetColorIndex(1, 0, 1)
    m.gpiSetBitmap(params{input, source})
    m.gpiSetBitmap(params{output, target})
    m.gpiSetColor(params{output, clrRed})
    m.gpiSetBackColor(params{output, clrBlue})
    m.words(rasterPage, 0, 0, columns, rows, 0, 0)

    for _, owner := range []bool{false, true} {
        face := dst

        if owner {
            face = image.NewRGBA(dst.Rect)
            m.buttonPaint = &buttonPaint{handle: output, face: face}

            m.gpiSetBitmap(params{output, nullHandle})
        }

        if m.gpiBitBlt(params{output, input, copyPointCount, rasterPage, ropSourceCopy, bboIgnore}) != pmTrue ||
            packedRGB(face.At(0, 0)) != pmColor(clrBlue) || packedRGB(face.At(1, 0)) != pmColor(clrRed) {
            t.Fatalf("wrong image colors for owner %t, pixels %v", owner, face.Pix)
        }
    }

    if plane.Palette[0] != color.Black || plane.Palette[1] != color.White {
        t.Fatal("a destination recolored the source palette")
    }
}
