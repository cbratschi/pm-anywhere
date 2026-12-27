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
        case 2:
            return pair{int(le.Uint16(field))}

        case 4:
            return pair{int(int32(le.Uint32(field)))}

        default:
            return pointPair(field)
    }
}

// putBundleValue leaves neighboring fields and reserved bytes unchanged.
func putBundleValue(field []byte, value pair) {
    if len(field) == 2 {
        le.PutUint16(field, uint16(value[0]))

        return
    }

    le.PutUint32(field, uint32(value[0]))

    if len(field) == 8 {
        le.PutUint32(field[4:], uint32(value[1]))
    }
}

// setPrimitive updates one primitive or all primitives for a common attribute.
// The legacy scalar values are also used by the fast path for worker drawing.
func (p *Presentation) setPrimitive(h, kind, field int, value pair, reset bool) {
    s := p.space(h)

    if kind == 0 {
        for k := linePrimitive; k <= imagePrimitive; k++ {
            p.setPrimitive(h, k, field, value, reset)
        }

        return
    }

    bundle := &s.attrs[kind - 1]

    if reset {
        bundle.mask &^= 1 << field
        value = pair{}
    } else {
        bundle.mask |= 1 << field
    }

    bundle.fields[field] = value

    if field < 4 {
        if kind == linePrimitive {
            switch field {
                case 0:
                    if reset {
                        delete(p.inks, h)
                    } else {
                        p.inks[h] = value[0]
                    }

                case 1:
                    p.values[pair{h, psBackColor}] = value[0]

                case 2:
                    p.values[pair{h, psMix}] = value[0]

                case 3:
                    p.values[pair{h, psBackMix}] = value[0]
            }
        }

        return
    }

    switch kind {
        case linePrimitive:
            keys := [...]int{0, psLineWidthGeom, psLineType, psLineEnd, psLineJoin}

            if key := keys[field - 4]; key != 0 {
                p.values[pair{h, key}] = value[0]
            }

        case charPrimitive:
            switch field {
                case 4:
                    p.values[pair{h, psCharSet}] = value[0]

                case 6:
                    f := p.face(h)
                    em := (value[1] + 0x8000) >> 16

                    if em > 0 || reset {
                        f.Em = min(48, max(6, em))
                        f.BoxWidth = (value[0] + 0x8000) >> 16

                        if reset {
                            f.Em, f.BoxWidth = 0, 0
                        }

                        p.fonts[pair{h, p.values[pair{h, psCharSet}]}] = f
                    }

                case 7:
                    p.values[pair{h, psVerticalText}] = 0

                    if value[0] == 0 && value[1] > 0 {
                        p.values[pair{h, psVerticalText}] = 1
                    }

                case 10:
                    p.values[pair{h, psTextAlignX}] = value[0] & 255
                    p.values[pair{h, psTextAlignY}] = value[0] & 0xff00
            }

        case areaPrimitive:
            switch field {
                case 5:
                    p.values[pair{h, psPattern}] = value[0]

                case 6:
                    p.values[pair{h, psPatternX}] = value[0]
                    p.values[pair{h, psPatternY}] = value[1]
            }
    }
}

// primitiveInk chooses the current foreground index for an individual primitive.
func (p *Presentation) primitiveInk(h, kind int) int {
    if s := p.spaces[h]; s != nil {
        b := &s.attrs[kind - 1]

        if b.mask & 1 != 0 {
            return b.fields[0][0]
        }

        if s.attrs[0].mask & 1 != 0 {
            return -1
        }
    }

    return p.inks[h]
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
func (p *Presentation) setBitmapID(h, bitmap, id int) int {
    if id < 1 || id > 254 || p.bitmaps[bitmap] == nil || p.bitmapTagged(bitmap) {
        return 0
    }

    s := p.space(h)

    if _, used := p.fonts[pair{h, id}]; used || s.bitmapIDs[id] != 0 {
        return 0
    }

    for key, value := range p.values {
        if key[1] == psBitmap && value == bitmap {
            return 0
        }
    }

    if s.bitmapIDs == nil {
        s.bitmapIDs = make(map[int]int)
    }

    s.bitmapIDs[id] = bitmap

    return 1
}
