package pm

// attributeBundle stores individual values by attribute bit number. The mask
// distinguishes an explicit zero from an attribute using the device default.
type attributeBundle struct {
    mask   int
    fields [13]pair
}

// Primitive numbers and attribute offsets match the 32-bit OS/2 GPI bundles.
// The final offset in each row is the byte size of the structure.
const (
    linePrimitive  = 1
    charPrimitive  = 2
    areaPrimitive  = 4
    imagePrimitive = 5
)

// bundleOffsets includes the trailing USHORT reserved by LINEBUNDLE separately.
var bundleOffsets = [...][]int{
    linePrimitive:  {0, 4, 8, 10, 12, 16, 20, 22, 24, 26},
    charPrimitive:  {0, 4, 8, 10, 12, 14, 16, 24, 32, 40, 42, 44, 48, 52},
    3:              {0, 4, 8, 10, 12, 14, 16, 24},
    areaPrimitive:  {0, 4, 8, 10, 12, 14, 16, 24},
    imagePrimitive: {0, 4, 8, 10, 12},
}

// bundleValue decodes a USHORT, LONG, POINTL or SIZEF from the caller's buffer.
func bundleValue(field []byte) pair {
    switch len(field) {
        case wordBytes:
            return pair{int(le.Uint16(field))}

        case dwordBytes:
            return pair{int(int32(le.Uint32(field)))}

        default:
            return pointPair(field)
    }
}

// putBundleValue leaves neighboring fields and reserved bytes unchanged.
func putBundleValue(field []byte, value pair) {
    if len(field) == wordBytes {
        le.PutUint16(field, uint16(value[0]))

        return
    }

    le.PutUint32(field, uint32(value[0]))

    if len(field) == pointBytes {
        le.PutUint32(field[dwordBytes:], uint32(value[1]))
    }
}

// setPrimitive updates one primitive or all primitives for a common attribute.
// The legacy scalar values are also used by the fast path for worker drawing.
func (p *Presentation) setPrimitive(h, kind, field int, value pair, reset bool) {
    if kind == allPrimitives {
        for k := linePrimitive; k <= imagePrimitive; k++ {
            p.setPrimitive(h, k, field, value, reset)
        }

        return
    }

    s := p.space(h)
    bundle := &s.attrs[kind - 1]

    if reset {
        bundle.mask &^= 1 << field
        value = pair{}
    } else {
        bundle.mask |= 1 << field
    }

    bundle.fields[field] = value

    if field <= backMixField {
        if kind == linePrimitive {
            switch field {
                case colorField:
                    if reset {
                        delete(p.inks, h)
                    } else {
                        p.inks[h] = value[0]
                    }

                case backColorField:
                    p.values[pair{h, psBackColor}] = value[0]

                case mixField:
                    p.values[pair{h, psMix}] = value[0]

                case backMixField:
                    p.values[pair{h, psBackMix}] = value[0]
            }
        }

        return
    }

    switch kind {
        case linePrimitive:
            const noScalar = 0 // Cosmetic width is stored only in the line bundle.

            keys := [...]int{noScalar, psLineWidthGeom, psLineType, psLineEnd, psLineJoin}

            if key := keys[field - lineWidthField]; key != noScalar {
                p.values[pair{h, key}] = value[0]
            }

        case charPrimitive:
            switch field {
                case charSetField:
                    p.values[pair{h, psCharSet}] = value[0]

                case charBoxField:
                    const (
                        fractionBits = wordBits                // OS/2 FIXED has a 16-bit fraction.
                        rounding     = 1 << (fractionBits - 1) // Round to the nearest pixel.
                        minEm        = 6                       // Smallest legible logical cell height.
                        maxEm        = 48                      // Bound glyph rasterization at large guest sizes.
                    )

                    f := p.face(h)
                    em := (value[1] + rounding) >> fractionBits

                    if em > 0 || reset {
                        f.Em = min(maxEm, max(minEm, em))
                        f.BoxWidth = (value[0] + rounding) >> fractionBits

                        if reset {
                            f.Em, f.BoxWidth = 0, 0
                        }

                        p.fonts[pair{h, p.values[pair{h, psCharSet}]}] = f
                    }

                case charAngleField:
                    vertical := value[0] == 0 && value[1] > 0
                    p.values[pair{h, psVerticalText}] = guestBool(vertical)

                case charAlignmentField:
                    const verticalMask = byteMask << byteBits // TA_* vertical alignment byte.

                    p.values[pair{h, psTextAlignX}] = value[0] & byteMask
                    p.values[pair{h, psTextAlignY}] = value[0] & verticalMask
            }

        case areaPrimitive:
            switch field {
                case areaPatternField:
                    p.values[pair{h, psPattern}] = value[0]

                case areaReferenceField:
                    p.values[pair{h, psPatternX}] = value[0]
                    p.values[pair{h, psPatternY}] = value[1]
            }
    }
}

// primitiveInk returns the foreground of one GPI primitive. The default
// matches GpiQueryColor. Explicit palette index zero selects CLR_BACKGROUND.
func (p *Presentation) primitiveInk(h, kind int) int {
    if s := p.spaces[h]; s != nil {
        b := &s.attrs[kind - 1]

        if b.mask & (1 << colorField) != 0 {
            return b.fields[colorField][0]
        }

        if s.attrs[linePrimitive - 1].mask & (1 << colorField) != 0 {
            return clrBlack
        }
    }

    if ink, set := p.inks[h]; set {
        return ink
    }

    return clrBlack
}

// primitiveAttributes reads or writes exactly the selected bundle fields.
// GpiQueryAttrs returns the mask of defaults, including the valid result zero.
func (m *Machine) primitiveAttributes(set bool, p params) int {
    kind, mask, addr := p[1], p[2], p[3]
    failure := -1

    if set {
        addr, failure = p[4], 0
    }

    if kind < linePrimitive || kind > imagePrimitive {
        return failure
    }

    offsets := bundleOffsets[kind]
    allowed := (1 << (len(offsets) - 1)) - 1
    mask &= allowed
    bundle := &m.space(p[0]).attrs[kind - 1]
    required := mask & bundle.mask

    if set {
        required = mask &^ p[3]
    }

    if required != 0 && addr == 0 {
        return failure
    }

    var data []byte

    if required != 0 {
        data = m.read(addr, offsets[len(offsets) - 1])
    }

    for i := 0; i + 1 < len(offsets); i++ {
        if mask & (1 << i) == 0 {
            continue
        }

        if required & (1 << i) == 0 {
            if set {
                m.setPrimitive(p[0], kind, i, pair{}, true)
            }

            continue
        }

        field := data[offsets[i]:offsets[i + 1]]

        if set {
            m.setPrimitive(p[0], kind, i, bundleValue(field), false)
        } else {
            putBundleValue(field, bundle.fields[i])
        }
    }

    if set {
        return 1
    }

    m.write(addr, data)

    return mask &^ bundle.mask
}

// setBitmapID associates an unselected bitmap with a free local pattern ID.
// IDs are local to the PS, while selection and tagging reserve the bitmap
// throughout the process.
func (m *Machine) setBitmapID(h, bitmap, id int) int {
    if id <= defaultSetID || id > maxSetID {
        return m.pmFailure(pmerrInvSetID)
    }

    if m.bitmaps[bitmap] == nil {
        return m.pmFailure(pmerrInvHBitmap)
    }

    if m.bitmapUseOf(bitmap) != bitmapAvailable {
        return m.pmFailure(pmerrBitmapInUse)
    }

    s := m.space(h)

    if _, used := m.fonts[pair{h, id}]; used || s.bitmapIDs[id] != nullHandle {
        return m.pmFailure(pmerrSetIDInUse)
    }

    if s.bitmapIDs == nil {
        s.bitmapIDs = make(map[int]int)
    }

    s.bitmapIDs[id] = bitmap

    return pmTrue
}
