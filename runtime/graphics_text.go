package pm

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
    const byteValues = 1 << byteBits // CP850 has one width per possible byte.

    if p[1] > byteMask || p[2] > byteValues - p[1] {
        return pmFalse
    }

    widths := make([]int, p[2])
    metrics := m.face(p[0]).Metrics()

    for i := range widths {
        widths[i] = metrics.Width(decode([]byte{byte(p[1] + i)}))
    }

    m.words(p[3], widths...)

    return pmTrue
}

// gpiQueryCharStringPos writes one origin per byte and the final advance as POINTL
// coordinates.
func (m *Machine) gpiQueryCharStringPos(p params) int {
    if p[2] > maxMeasuredBytes || p[5] == nullPointer {
        return pmFalse
    }

    var position pair

    metrics := m.face(p[0]).Metrics()
    text := m.read(p[3], p[2])
    points := make([]byte, pointBytes * (len(text) + 1))

    for i := 0; i <= len(text); i++ {
        le.PutUint32(points[pointBytes * i:], uint32(position[0]))
        le.PutUint32(points[pointBytes * i + dwordBytes:], uint32(position[1]))

        if i < len(text) {
            position[0] += metrics.Measure(text[i : i + 1])
        }
    }

    m.write(p[5], points)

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
        width = f.Measure(m.read(p[2], p[1]))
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
