package pm

import (
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestPageAndAperture checks the guest page dimensions, viewport and pick
// aperture. Every point and rectangle is read back through its public ordinal.
func TestPageAndAperture(t *testing.T) {
    const (
        in  = rasterPage
        out = rasterPage + 64
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(in, 80, 40)

    if callOrdinal(t, m, "PMGPI.539", h, in, 0x208) == 0 ||
        callOrdinal(t, m, "PMGPI.471", h, out) != 0x208 ||
        m.gpiPoint(out) != (pair{80, 40}) {
        t.Fatal("page dimensions or coordinate format lost")
    }

    m.words(in, 10, 20, 170, 140)

    if callOrdinal(t, m, "PMGPI.540", h, in) == 0 ||
        callOrdinal(t, m, "PMGPI.472", h, out) == 0 ||
        m.gpiRect(out) != image.Rect(10, 20, 170, 140) {
        t.Fatal("viewport did not preserve its device origin")
    }

    m.words(in, -5, 8)

    if callOrdinal(t, m, "PMGPI.545", h, in) == 0 ||
        callOrdinal(t, m, "PMGPI.477", h, out) == 0 ||
        m.gpiPoint(out) != (pair{-5, 8}) {
        t.Fatal("signed pick position did not round-trip")
    }

    m.words(in, 7, 4)

    if callOrdinal(t, m, "PMGPI.589", h, 2, in) == 0 ||
        callOrdinal(t, m, "PMGPI.478", h, out) == 0 ||
        m.gpiPoint(out) != (pair{7, 4}) ||
        callOrdinal(t, m, "PMGPI.589", h, 1, in) != 0 {
        t.Fatal("invalid aperture type or rectangle dimensions")
    }
}

// TestWorldTransform composes scale, rotation, translation and viewport
// mapping. Reverse conversion must recover both original signed points.
func TestWorldTransform(t *testing.T) {
    const (
        matrix = rasterPage
        arg    = rasterPage + 64
        center = rasterPage + 96
        out    = rasterPage + 128
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(center, 2, 2)
    m.words(arg, 2 << 16, 1 << 16)

    if callOrdinal(t, m, "PMGPI.565", h, matrix, 0, arg, center) == 0 {
        t.Fatal("scale around a fixed center failed")
    }

    m.words(arg, 10, 5)

    if callOrdinal(t, m, "PMGPI.566", h, matrix, 1, 90 << 16, center) == 0 ||
        callOrdinal(t, m, "PMGPI.564", h, matrix, 1, arg) == 0 ||
        callOrdinal(t, m, "PMGPI.538", h, 9, matrix, 0) == 0 ||
        callOrdinal(t, m, "PMGPI.468", h, 9, out) == 0 ||
        m.word(out + 4) != 2 << 16 || int32(m.word(out + 12)) != -65536 {
        t.Fatal("incorrect signed matrix composition")
    }

    m.words(arg, 3, 4, 131, 132)
    m.words(out, 2, 2, -1, 4)

    if callOrdinal(t, m, "PMGPI.540", h, arg) == 0 ||
        callOrdinal(t, m, "PMGPI.364", h, 1, 5, 2, out) == 0 ||
        m.gpiPoint(out) != (pair{27, 18}) || m.gpiPoint(out + 8) != (pair{23, 6}) {
        t.Fatalf("world to device returned %v and %v", m.gpiPoint(out), m.gpiPoint(out + 8))
    }

    if callOrdinal(t, m, "PMGPI.364", h, 5, 1, 2, out) == 0 ||
        m.gpiPoint(out) != (pair{2, 2}) || m.gpiPoint(out + 8) != (pair{-1, 4}) {
        t.Fatal("inverse lost signed coordinates")
    }

    m.words(arg, 0)

    if callOrdinal(t, m, "PMGPI.538", h, 1, arg, 0) == 0 ||
        callOrdinal(t, m, "PMGPI.364", h, 5, 1, 2, out) != 0 ||
        m.gpiPoint(out + 8) != (pair{-1, 4}) ||
        callOrdinal(t, m, "PMGPI.364", h, 5, 4, 2, out) == 0 {
        t.Fatal("singular matrix corrupted points or blocked an unrelated conversion")
    }
}

// TestGraphicsSaveStack checks relative and absolute restores, including the
// documented distinction between current attributes and draw controls.
func TestGraphicsSaveStack(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND

    m.gpiSetColor(params{h, clrRed})

    if callOrdinal(t, m, "PMGPI.501", h) != 1 {
        t.Fatal("initial save depth")
    }

    m.gpiSetColor(params{h, clrGreen})

    if callOrdinal(t, m, "PMGPI.501", h) != 2 ||
        callOrdinal(t, m, "PMGPI.521", h, 3, 1) == 0 ||
        callOrdinal(t, m, "PMGPI.499", h, 3) != 0 {
        t.Fatal("invalid restore should leave the stack unchanged")
    }

    m.gpiSetColor(params{h, clrNeutral})

    if callOrdinal(t, m, "PMGPI.499", h, 0xffffffff) == 0 || m.inks[h] != 4 ||
        callOrdinal(t, m, "PMGPI.499", h, 1) == 0 || m.inks[h] != 2 ||
        callOrdinal(t, m, "PMGPI.446", h, 3) != 1 ||
        callOrdinal(t, m, "PMGPI.499", h, -1) != 0 {
        t.Fatal("saved color, stack depth or persistent draw control did not match")
    }
}

// TestAttributeBundles checks packed USHORTs, separate primitive colors,
// requested fields, default bits and protection of an unrequested field.
func TestAttributeBundles(t *testing.T) {
    const (
        in  = rasterPage
        out = rasterPage + 64
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.gpiSetColor(params{h, clrRed})
    m.words(in, 4, 0, 0, 0, 3, 7 | 2 << 16)
    m.words(out, 0, 0xabcde)

    if callOrdinal(t, m, "PMGPI.588", h, 1, 0xe1, 0, in) == 0 ||
        callOrdinal(t, m, "PMGPI.583", h, 1, 0xe1, out) != 0 ||
        m.word(out) != 4 || m.word(out + 4) != 0xabcde || m.word(out + 16) != 3 ||
        m.word(out + 20) != 7 | 2 << 16 || m.primitiveInk(h, charPrimitive) != 2 {
        t.Fatal("line bundle overwrote another field or primitive")
    }

    m.words(in, -3, 10)

    if callOrdinal(t, m, "PMGPI.514", h, in) == 0 ||
        callOrdinal(t, m, "PMGPI.583", h, 2, 0x100, out) != 0 ||
        m.gpiPoint(out + 32) != (pair{-3, 10}) ||
        callOrdinal(t, m, "PMGPI.588", h, 2, 0x100, 0x100, 0) == 0 ||
        callOrdinal(t, m, "PMGPI.583", h, 2, 0x100, out) != 0x100 {
        t.Fatal("character shear or reset mask was lost")
    }

    m.bitmaps[50] = image.NewRGBA(image.Rect(0, 0, 2, 2))

    if callOrdinal(t, m, "PMGPI.508", h, 50, 8) == 0 ||
        callOrdinal(t, m, "PMGPI.508", h, 50, 8) != 0 ||
        m.gpiQueryNumberSetIds(params{h}) != 1 {
        t.Fatal("local bitmap identifier was lost or allowed a collision")
    }
}

// TestPaletteAndColorTables checks reserved entries, sparse RGB indexes,
// selection ownership and complete pairs in a short output buffer.
func TestPaletteAndColorTables(t *testing.T) {
    const (
        in  = rasterPage
        out = rasterPage + 64
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(in, 0x01112233, 0x445566)

    pal := callOrdinal(t, m, "PMGPI.594", 1, 0, 2, 2, in)

    if pal == 0 || callOrdinal(t, m, "PMGPI.578", h, pal) != 0 ||
        callOrdinal(t, m, "PMGPI.579", h) != pal ||
        callOrdinal(t, m, "PMGPI.577", pal) != 0 {
        t.Fatal("selected palette did not stay live")
    }

    m.words(in, 0x118822, 0x992233)

    if callOrdinal(t, m, "PMGPI.595", pal, 2, 0, 2, in) != 1 ||
        m.resolveColor(h, 0) != 0x118822 || m.resolveColor(h, 1) != 0x445566 ||
        callOrdinal(t, m, "PMGPI.596", pal, 2, 1, 1, in + 4) == 0 ||
        m.resolveColor(h, 1) != 0x992233 {
        t.Fatal("animation changed an unreserved color or lost a palette update")
    }

    if callOrdinal(t, m, "PMGPI.438", h, 4, out) == 0 ||
        m.word(out) != 4 || m.word(out + 8) != 1 ||
        callOrdinal(t, m, "PMGPI.578", h, 0) != pal ||
        callOrdinal(t, m, "PMGPI.577", pal) == 0 {
        t.Fatal("palette metadata or release failed")
    }

    //two sparse index and color pairs leave a gap between the entries
    const (
        tableStart = 0 // Ignored for LCOLF_INDRGB.
        tableWords = 2 * colorPairWords
    )

    m.words(in, 17, 0x112233, 20, 0xabcdef)
    m.words(out + 16, 0x123456)

    if m.gpiCreateLogColorTable(params{h, resetColors, indexedRGB, tableStart, tableWords, in}) == pmFalse ||
        callOrdinal(t, m, "PMGPI.593", h, queryIndexes, 16, tableWords + 1, out) != tableWords ||
        m.word(out) != 17 || m.word(out + 4) != 0x112233 ||
        m.word(out + 8) != 20 || m.word(out + 12) != 0xabcdef || m.word(out + 16) != 0x123456 {
        t.Fatal("incorrect sparse logical table")
    }

    if callOrdinal(t, m, "PMGPI.480", h, 0, 0xfffffe, 4, out) != 2 ||
        m.word(out) != 0xfffffe || m.word(out + 4) != 0xffffff {
        t.Fatal("real colors crossed the 24-bit display limit")
    }
}

// TestCharacterShear checks both the GPI text box and the shared host
// rasterizer. Tilting a glyph must preserve its advance and its baseline.
func TestCharacterShear(t *testing.T) {
    const (
        ptr  = rasterPage
        text = rasterPage + 16
        box  = rasterPage + 32
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := m.clientHWND

    m.words(ptr, 1, 2)
    m.write(text, []byte("Hi"))

    if callOrdinal(t, m, "PMGPI.514", h, ptr) != 1 ||
        callOrdinal(t, m, "PMGPI.489", h, 2, text, 5, box) != 1 ||
        callOrdinal(t, m, "PMGPI.359", h, ptr, 2, text) != 2 ||
        len(m.Labels) != 1 {
        t.Fatal("failed to measure or draw sheared GPI text")
    }

    run := m.Labels[0]
    face := run.Font
    metrics := face.Metrics()
    advance := metrics.Width(run.Text)

    if face.Shear != 512 ||
        m.gpiPoint(box) != (pair{(metrics.Ascent + 1) / 2, metrics.Ascent}) ||
        m.gpiPoint(box + 32) != (pair{advance, 0}) ||
        run.Left() != 1 - (metrics.Descent + 1) / 2 ||
        run.Width() <= advance {
        t.Fatal("shear changed the text advance or clipped a margin")
    }

    var painter pmfont.Painter

    tilted := painter.Draw(face, run.Text, 0, 192, run.Width())
    face.Shear = 0
    normal := painter.Draw(face, run.Text, 0, 192, advance)
    count := 0

    for y := range normal.Bounds().Dy() {
        for x := range normal.Bounds().Dx() {
            if pixel := normal.RGBAAt(x, y); pixel.A != 0 {
                offset := 2 * (1 - run.Left()) + run.Font.Slant(2 * metrics.Ascent - y)

                if tilted.RGBAAt(x + offset, y) != pixel {
                    t.Fatalf("ink at (%d,%d) did not follow the shear", x, y)
                }

                count++
            }
        }
    }

    if count == 0 {
        t.Fatal("empty glyph reference")
    }
}
