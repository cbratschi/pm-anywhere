package pm

import "unicode/utf8"

// gpiQueryNumberSetIds counts active font and pattern identifiers without writing any
// output arrays.
func (m *Machine) gpiQueryNumberSetIds(p params) int {
    return m.logicalSets(p, false)
}

// gpiQuerySetIds writes at most the requested number of set types, names and
// identifiers.
func (m *Machine) gpiQuerySetIds(p params) int {
    m.logicalSets(p, true)

    return pmTrue
}

// logicalSets enumerates set identifiers in ascending order, optionally copying a
// prefix to guest arrays.
func (m *Machine) logicalSets(p params, write bool) int {
    const (
        logicalFont   = 6 // LCIDT_FONT
        patternBitmap = 7 // LCIDT_BITMAP
        nameBytes     = 8 // Fixed length of an empty STR8 set name.
    )

    count := 0

    for id := defaultSetID + 1; id <= maxSetID; id++ {
        kind := logicalFont

        if _, ok := m.fonts[pair{p[0], id}]; !ok {
            if s := m.spaces[p[0]]; s == nil || s.bitmapIDs[id] == nullHandle {
                continue
            }

            kind = patternBitmap
        }

        if write && count < p[1] {
            m.words(p[2] + count * dwordBytes, kind)
            m.words(p[3] + count * nameBytes, 0, 0)
            m.words(p[4] + count * dwordBytes, id)
        }

        count++
    }

    return count
}

// gpiCreateLogFont registers a logical font unless the identifier is reserved or
// bound to a bitmap.
func (m *Machine) gpiCreateLogFont(p params) int {
    const fontMatch = 2 // FONT_MATCH

    if p[2] == defaultSetID || p[2] > maxSetID || p[3] == nullPointer {
        return pmFalse
    }

    if s := m.spaces[p[0]]; s != nil && s.bitmapIDs[p[2]] != nullHandle {
        return pmFalse
    }

    m.fonts[pair{p[0], p[2]}] = m.fontAttributes(p[3], m.face(p[0]).Size())

    return fontMatch
}

// gpiDeleteSetId releases a logical font or bitmap identifier and resets a selected
// area pattern.
func (m *Machine) gpiDeleteSetId(p params) int {
    if p[1] != defaultSetID {
        delete(m.fonts, pair{p[0], p[1]})

        if s := m.spaces[p[0]]; s != nil {
            if s.attrs[areaPrimitive - 1].fields[areaSetField][0] == p[1] {
                m.setPrimitive(p[0], areaPrimitive, areaSetField, pair{}, true)
            }

            delete(s.bitmapIDs, p[1])
        }
    }

    return pmTrue
}

// gpiSetCharSet selects a logical font or restores the default.
func (m *Machine) gpiSetCharSet(p params) int {
    m.setPrimitive(p[0], charPrimitive, charSetField, pair{p[1]}, p[1] == defaultSetID)

    return pmTrue
}

// gpiQueryCharSet returns the active character set identifier.
func (m *Machine) gpiQueryCharSet(p params) int {
    return m.values[pair{p[0], psCharSet}]
}

// gpiSetCharDirection changes writing direction for subsequent text.
func (m *Machine) gpiSetCharDirection(p params) int {
    m.setPrimitive(p[0], charPrimitive, charDirectionField, pair{p[1]}, false)

    return pmTrue
}

// gpiSetCharMode changes character rendering mode.
func (m *Machine) gpiSetCharMode(p params) int {
    m.setPrimitive(p[0], charPrimitive, charModeField, pair{p[1]}, false)

    return pmTrue
}

// gpiQueryDefCharBox returns the unscaled logical font cell in whole page units.
func (m *Machine) gpiQueryDefCharBox(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    face := m.face(p[0])

    m.words(p[1], face.Width(), face.Size())

    return pmTrue
}

// gpiQueryCharBox writes width and height as signed 16.16 values.
func (m *Machine) gpiQueryCharBox(p params) int {
    f := m.face(p[0])

    m.words(p[1], f.Width() << wordBits, f.Size() << wordBits)

    return pmTrue
}

// gpiSetTextAlignment combines horizontal and vertical alignment flags in the
// character bundle.
func (m *Machine) gpiSetTextAlignment(p params) int {
    m.setPrimitive(p[0], charPrimitive, charAlignmentField, pair{p[1] | p[2]}, false)

    return pmTrue
}

// gpiQueryTextAlignment writes horizontal and vertical alignment to separate output
// words.
func (m *Machine) gpiQueryTextAlignment(p params) int {
    m.words(p[1], m.values[pair{p[0], psTextAlignX}])
    m.words(p[2], m.values[pair{p[0], psTextAlignY}])

    return pmTrue
}

// gpiQueryFonts returns the number of matching fonts left after filling
// the guest's FONTMETRICS array, or GPI_ALTERROR on failure.
func (m *Machine) gpiQueryFonts(p params) int {
    return m.queryFonts(p)
}

// gpiQueryFontMetrics writes the requested prefix of the selected font metrics.
func (m *Machine) gpiQueryFontMetrics(p params) int {
    return m.fontMetrics(p[0], p[1], p[2])
}

// gpiQueryWidthTable returns pixel advances for a bounded sequence of byte values.
func (m *Machine) gpiQueryWidthTable(p params) int {
    const byteValues = 1 << byteBits // One width per possible single-byte character.

    if p[1] < 0 || p[1] > byteMask || p[2] < 0 || p[2] > byteValues - p[1] {
        return pmFalse
    }

    if m.graphicsUTF8(p[0]) && p[1] + p[2] > utf8.RuneSelf {
        //a high byte alone cannot identify a UTF-8 glyph
        return m.pmFailure(pmerrInvCodepage)
    }

    widths := make([]int, p[2])
    metrics := m.face(p[0]).Metrics()
    table := m.graphicsPage(p[0])

    for i := range widths {
        widths[i] = metrics.Width(string(table.decode[byte(p[1] + i)]))
    }

    m.words(p[3], widths...)

    return pmTrue
}

// gpiQueryCharStringPos writes character origins from the current position
// without advancing the presentation space.
func (m *Machine) gpiQueryCharStringPos(p params) int {
    return m.stringPositions(p[0], m.positions[p[0]], p[1], p[2], p[3], p[4], p[5])
}

// gpiQueryCharStringPosAt uses the supplied start point instead of the pen.
func (m *Machine) gpiQueryCharStringPosAt(p params) int {
    if !m.guestBuffer(p[1], pointBytes, readAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    return m.stringPositions(p[0], m.gpiPoint(p[1]), p[2], p[3], p[4], p[5], p[6])
}

// stringPositions writes one POINTL per decoded character plus the final
// concatenation point. The input arrays may overlap the caller's result.
func (m *Machine) stringPositions(h int, at pair, options, count, data, increments, result int) int {
    const (
        vector       = 0x0002 // CHS_VECTOR supplies a signed LONG per character.
        maxPositions = 512    // OS/2 GPI character limit per positioning query.
    )

    if m.checkedSpace(h) == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if count < 0 || count > maxPositions {
        return m.pmFailure(pmerrInvLengthOrCount)
    }

    if count > 0 && !m.guestBuffer(data, count, readAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    supplied := options & vector != 0
    table := m.graphicsPage(h)

    var text, advances []byte
    var characters []rune

    if count > 0 && (m.graphicsUTF8(h) || !supplied) {
        text = m.read(data, count)

        if m.graphicsUTF8(h) {
            characters = []rune(m.graphicsString(h, text))
            count = len(characters)
        }
    }

    size := (count + 1) * pointBytes

    if !m.guestBuffer(result, size, writeAccess) ||
        supplied && count > 0 && !m.guestBuffer(increments, count * dwordBytes, readAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    if supplied && count > 0 {
        advances = m.read(increments, count * dwordBytes)
    }

    face := m.gpiFace(h)
    metrics := face.Metrics()
    points := make([]byte, size)

    for i := range count + 1 {
        le.PutUint32(points[pointBytes * i:], uint32(at[0]))
        le.PutUint32(points[pointBytes * i + dwordBytes:], uint32(at[1]))

        if i == count {
            break
        }

        var advance int

        if supplied {
            advance = max(0, int(int32(le.Uint32(advances[dwordBytes * i:]))))
        } else if characters != nil {
            advance = metrics.Width(string(characters[i]))
        } else {
            advance = metrics.Width(string(table.decode[text[i]]))
        }

        if face.Vertical {
            at[1] += advance
        } else {
            at[0] += advance
        }
    }

    m.write(result, points)

    return pmTrue
}

// boxPoints is TXTBOX_COUNT, the four corners plus the concatenation point.
const boxPoints = 5

// gpiQueryTextBox writes slant-adjusted text corners and the ending position in
// drawing order.
func (m *Machine) gpiQueryTextBox(p params) int {
    const coordinates = 2 // X and Y per POINTL.

    if p[1] > maxMeasuredBytes || p[3] == 0 {
        return pmFalse
    }

    face := m.gpiFace(p[0])
    f := face.Metrics()
    width := 0

    if p[1] > 0 {
        width = f.Width(m.graphicsString(p[0], m.read(p[2], p[1])))
    }

    top, bottom := face.Slant(f.Ascent), face.Slant(-f.Descent)
    box := [...]int{
        top, f.Ascent,
        bottom, -f.Descent,
        width + top, f.Ascent,
        width + bottom, -f.Descent,
        width, 0,
    }

    if m.values[pair{p[0], psVerticalText}] != 0 {
        for i := 0; i < len(box); i += coordinates {
            box[i], box[i + 1] = -box[i + 1], box[i]
        }
    }

    m.words(p[4], box[:min(boxPoints, p[3]) * coordinates]...)

    return pmTrue
}

// gpiSetCharBox sets the fixed-point character cell size.
func (m *Machine) gpiSetCharBox(p params) int {
    return m.setCharacterVector(p[0], charBoxField, p[1])
}

// gpiSetCharAngle sets the direction vector for the character baseline.
func (m *Machine) gpiSetCharAngle(p params) int {
    return m.setCharacterVector(p[0], charAngleField, p[1])
}

// gpiSetCharShear sets the character shear vector.
func (m *Machine) gpiSetCharShear(p params) int {
    return m.setCharacterVector(p[0], charShearField, p[1])
}

// setCharacterVector sets one character bundle vector. A zero pair restores the
// default and a null pointer is invalid.
func (m *Machine) setCharacterVector(h, field, addr int) int {
    if addr == nullPointer {
        return pmFalse
    }

    value := m.gpiPoint(addr)

    m.setPrimitive(h, charPrimitive, field, value, value == (pair{}))

    return pmTrue
}

// gpiSetCp selects the code page of the default character
// set. Logical fonts and the calling message queue retain their encodings.
func (m *Machine) gpiSetCp(p params) int {
    space := m.checkedSpace(p[0])

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if _, installed := pathPages[p[1]]; !installed && p[1] != utf8CodePage {
        return m.pmFailure(pmerrInvCodepage)
    }

    space.codePage = p[1]

    return pmTrue
}

// gpiQueryCp returns the default character set's code page for this PS.
func (m *Machine) gpiQueryCp(p params) int {
    space := m.checkedSpace(p[0])

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if space.codePage == defaultCodePage {
        return m.processCodePage()
    }

    return space.codePage
}

// graphicsUTF8 reports whether the default GPI character set on this PS
// accepts IBM-1208 text. The PM message queue remains independent.
func (m *Machine) graphicsUTF8(h int) bool {
    space := m.spaces[h]

    return space != nil && space.codePage == utf8CodePage && m.values[pair{h, psCharSet}] == defaultSetID
}

// graphicsPage resolves the single-byte translation table once per GPI
// operation. Logical fonts retain the existing CP850 character mapping.
func (m *Machine) graphicsPage(h int) *pmBytePage {
    if m.values[pair{h, psCharSet}] != defaultSetID {
        return pmTextPages[guestCodePage]
    }

    if s := m.spaces[h]; s != nil && s.codePage != defaultCodePage && s.codePage != utf8CodePage {
        return pmTextPages[s.codePage]
    }

    return pmTextPages[m.processCodePage()]
}

// graphicsString decodes counted bytes using the selected character set.
func (m *Machine) graphicsString(h int, raw []byte) string {
    if m.graphicsUTF8(h) {
        if utf8.Valid(raw) {
            return string(raw)
        }

        //preserve one replacement glyph for each invalid input byte
        return string([]rune(string(raw)))
    }

    table := m.graphicsPage(h)

    if table == pmTextPages[guestCodePage] {
        return decode(raw)
    }

    letters := make([]rune, len(raw))

    for i, value := range raw {
        letters[i] = table.decode[value]
    }

    return string(letters)
}
