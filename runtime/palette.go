package pm

import (
    "math"
    "slices"
)

// logicalColors records a PS color table. A negative entry denotes an
// unpopulated index. A nil slice selects the standard PM color table.
type logicalColors struct {
    format  int
    options int
    entries []int
}

// maxLogicalColors caps sparse guest color tables on the virtual display.
const maxLogicalColors = 1 << wordBits

// defaultColorTable and the other LCOLF_* values identify a logical color
// table's encoding. The PALETTE format is returned only for a selected palette.
const (
    defaultColorTable = 0 // LCOLF_DEFAULT
    indexedRGB        = 1 // LCOLF_INDRGB
    paletteRGB        = 2 // LCOLF_CONSECRGB
    directRGB         = 3 // LCOLF_RGB
    selectedPalette   = 4 // LCOLF_PALETTE
)

// resetColors and the other LCOL_* flags control table creation. GPI drops
// the reset request when reporting the options of an installed table.
const (
    resetColors      = 0x0001 // LCOL_RESET
    realizableColors = 0x0002 // LCOL_REALIZABLE
    pureColors       = 0x0004 // LCOL_PURECOLOR
    overrideColors   = 0x0008 // LCOL_OVERRIDE_DEFAULT_COLORS
    realizedColors   = 0x0010 // LCOL_REALIZED
    colorLoadOptions = resetColors | realizableColors | pureColors | overrideColors | realizedColors
)

// queryRealized and queryIndexes select the LCOLOPT_* query results. Indexed
// results store two LONGs per entry and never return half a pair.
const (
    queryRealized  = 0x0001 // LCOLOPT_REALIZED
    queryIndexes   = 0x0002 // LCOLOPT_INDEX
    colorPairWords = 2      // Color index followed by its packed RGB value.
    noColorIndex   = -254   // CLR_NOINDEX
    unloadedColor  = -1     // QLCT_NOTLOADED
    colorTableRGB  = -2     // QLCT_RGB
    noColorOptions = 0      // The default table has no creation flags.
)

// colorEntries resolves a selected palette by handle so updates affect all
// presentation spaces that refer to the same guest palette.
func (p *Presentation) colorEntries(h int) ([]int, int, int) {
    if s := p.spaces[h]; s != nil {
        if pal := p.palettes[s.palette]; pal != nil {
            return pal, selectedPalette, noColorOptions
        }

        if s.colors.entries != nil || s.colors.format == directRGB {
            return s.colors.entries, s.colors.format, s.colors.options
        }
    }

    return pmPalette[:], p.values[pair{h, psColorFormat}], noColorOptions
}

// resolveColor converts a PM index to RGB, preserving literal colors in RGB mode.
func (p *Presentation) resolveColor(h, index int) int {
    if index < 0 {
        return p.systemColor(index)
    }

    entries, format, _ := p.colorEntries(h)

    if format == directRGB {
        return index & rgbMask
    }

    if index < len(entries) && entries[index] >= 0 {
        return entries[index] & rgbMask
    }

    return p.systemColor(index)
}

// closestIndex finds the nearest defined RGB color. Exact matches keep the
// first matching index, including duplicate entries in a logical palette.
func closestIndex(entries []int, rgb int) int {
    //start beyond the largest squared distance of any two RGB colors
    const (
        rgbChannels  = 3
        channelRange = 1 << byteBits
        greenOffset  = byteBits
        redOffset    = 2 * byteBits
    )

    best, distance := noColorIndex, rgbChannels * channelRange * channelRange

    for i, value := range entries {
        if value < 0 {
            continue
        }

        r := (value >> redOffset & byteMask) - (rgb >> redOffset & byteMask)
        g := (value >> greenOffset & byteMask) - (rgb >> greenOffset & byteMask)
        b := (value & byteMask) - (rgb & byteMask)
        delta := r * r + g * g + b * b

        if delta < distance {
            best, distance = i, delta

            if delta == 0 {
                break
            }
        }
    }

    return best
}

// loadColors installs an indexed or consecutive OS/2 logical color table.
// Validate all index/value pairs before replacing the guest's previous table.
func (m *Machine) loadColors(p params) int {
    h, flags, format, start, count, addr := p[0], p[1], p[2], p[3], p[4], p[5]

    if format < defaultColorTable || format > directRGB || flags &^ colorLoadOptions != 0 ||
        count < 0 || count > colorPairWords * maxLogicalColors || count > 0 && addr == nullPointer {
        return pmFalse
    }

    table := logicalColors{format: format, options: flags &^ resetColors}

    if format == indexedRGB || format == paletteRGB {
        if format == indexedRGB && count % colorPairWords != 0 ||
            format == paletteRGB && (start < 0 || start > maxLogicalColors - count) {
            return pmFalse
        }

        data := m.read(addr, count * dwordBytes)
        end := start + count

        if format == indexedRGB {
            end = 0

            for i := 0; i < len(data); i += colorPairWords * dwordBytes {
                id := int(le.Uint32(data[i:]))

                if id >= maxLogicalColors {
                    return pmFalse
                }

                end = max(end, id + 1)
            }
        }

        old, prior, _ := m.colorEntries(h)

        if flags & resetColors != 0 || prior == directRGB || prior == selectedPalette {
            old = pmPalette[:]
        }

        table.entries = slices.Clone(old)

        for len(table.entries) < end {
            table.entries = append(table.entries, unloadedColor)
        }

        for i := 0; i < count; i++ {
            id := start + i

            if format == indexedRGB {
                id = int(le.Uint32(data[i * dwordBytes:]))

                i++
            }

            table.entries[id] = int(le.Uint32(data[i * dwordBytes:])) & rgbMask
        }
    }

    s := m.space(h)
    s.colors = table
    s.palette = nullHandle
    m.values[pair{h, psColorFormat}] = format

    return pmTrue
}

// colorData returns the table format, lowest and highest defined indexes and
// creation flags in QCD order. The count is in LONGs, not bytes.
func (m *Machine) colorData(p params) int {
    const colorDataWords = 4 // QCD_LCT_FORMAT through QCD_LCT_OPTIONS, in LONGs.

    if p[1] <= 0 || p[1] > colorDataWords || p[2] == nullPointer {
        return pmFalse
    }

    entries, format, flags := m.colorEntries(p[0])
    low, high := 0, len(entries) - 1

    for low <= high && entries[low] < 0 {
        low++
    }

    if format == directRGB {
        low, high = 0, rgbMask
    }

    data := [colorDataWords]int{format, low, high, flags}

    m.words(p[2], data[:p[1]]...)

    return pmTrue
}

// queryColors enumerates logical entries or a bounded slice of the virtual
// 24-bit display. LCOLOPT_INDEX returns complete index/color pairs only.
func (m *Machine) queryColors(real bool, p params) int {
    flags, start, count := p[1], p[2], p[3]

    if flags &^ (queryRealized | queryIndexes) != 0 || start < 0 || start > math.MaxInt32 ||
        count < 0 || count > colorPairWords * maxLogicalColors || count > 0 && p[4] == nullPointer {
        return gpiAltError
    }

    table, format, _ := m.colorEntries(p[0])
    limit := len(table)

    if real {
        limit = deviceCaps[capColors]
    } else if format == directRGB {
        return colorTableRGB
    }

    indexed := flags & queryIndexes != 0

    if indexed {
        count -= count % colorPairWords
    }

    result := make([]int, 0, count)

    for id := start; id < limit && len(result) < count; id++ {
        rgb := id

        if !real {
            rgb = table[id]

            if rgb >= 0 {
                rgb &= rgbMask
            }
        }

        if indexed {
            if rgb < 0 {
                continue
            }

            result = append(result, id)
        }

        result = append(result, rgb)
    }

    m.words(p[4], result...)

    return len(result)
}

// paletteAPI manages guest palette handles and their selection lifetimes.
// GpiAnimatePalette changes reserved entries only and returns the remap count.
func (m *Machine) paletteAPI(api string, p params) int {
    handle := p[0]

    switch api {
        case "GpiCreatePalette":
            if p[2] != 2 || p[3] < 1 || p[3] > 256 || p[4] == 0 || len(m.palettes) >= 256 {
                return 0
            }

            entries := make([]int, p[3])
            data := m.read(p[4], len(entries) * 4)

            for i := range entries {
                entries[i] = int(le.Uint32(data[i * 4:]))
            }

            id := m.next()
            m.palettes[id] = entries

            return id

        case "GpiSelectPalette":
            if p[1] != 0 && m.palettes[p[1]] == nil {
                return -1
            }

            s := m.space(handle)
            old := s.palette
            s.palette = p[1]

            return old

        case "GpiQueryPalette":
            return m.space(handle).palette

        case "GpiDeletePalette":
            if m.palettes[handle] == nil {
                return 0
            }

            for _, s := range m.spaces {
                if s.palette == handle {
                    return 0
                }

                for i := range s.saved {
                    if s.saved[i].palette == handle {
                        return 0
                    }
                }
            }

            delete(m.palettes, handle)

            return 1
    }

    entries := m.palettes[handle]
    animate := api == "GpiAnimatePalette"

    if entries == nil || p[1] != 2 || p[2] < 0 || p[3] < 0 ||
        p[3] > len(entries) - p[2] || p[3] != 0 && p[4] == 0 {
        if animate {
            return -1
        }

        return 0
    }

    data := m.read(p[4], p[3] * 4)
    changed := 0

    for i := range p[3] {
        id := p[2] + i
        value := int(le.Uint32(data[i * 4:]))

        if animate {
            if entries[id] & (1 << 24) == 0 {
                continue
            }

            value = entries[id] & 0xff000000 | value & rgbMask
        }

        entries[id] = value

        changed++
    }

    if animate {
        return changed
    }

    return 1
}

// maxPalettes and maxPaletteEntries bound guest palette storage by
// the number of handles and the range of one indexed pixel respectively.
const (
    maxPalettes       = 256
    maxPaletteEntries = 1 << byteBits
    paletteReserved   = 1 << 24              // PC_RESERVED marks an animatable entry.
    paletteFlags      = dwordMask &^ rgbMask // Preserve entry flags during animation.
    paletteError      = -1                   // PAL_ERROR
)

// gpiCreatePalette copies a bounded array of packed guest colors into a new palette.
func (m *Machine) gpiCreatePalette(p params) int {
    if p[2] != paletteRGB ||
        p[3] <= 0 || p[3] > maxPaletteEntries ||
        p[4] == nullPointer ||
        len(m.palettes) >= maxPalettes {
        return nullHandle
    }

    entries := make([]int, p[3])
    data := m.read(p[4], len(entries) * dwordBytes)

    for i := range entries {
        entries[i] = int(le.Uint32(data[i * dwordBytes:]))
    }

    id := m.next()
    m.palettes[id] = entries

    return id
}

// gpiSelectPalette selects an existing palette or the default and returns the
// previous handle.
func (m *Machine) gpiSelectPalette(p params) int {
    if p[1] != nullHandle && m.palettes[p[1]] == nil {
        return paletteError
    }

    s := m.space(p[0])
    old := s.palette
    s.palette = p[1]

    return old
}

// gpiQueryPalette returns the selected palette handle.
func (m *Machine) gpiQueryPalette(p params) int {
    return m.space(p[0]).palette
}

// gpiDeletePalette releases a palette only if no active or saved space references it.
func (m *Machine) gpiDeletePalette(p params) int {
    if m.palettes[p[0]] == nil {
        return pmFalse
    }

    for _, s := range m.spaces {
        if s.palette == p[0] {
            return pmFalse
        }

        for i := range s.saved {
            if s.saved[i].palette == p[0] {
                return pmFalse
            }
        }
    }

    delete(m.palettes, p[0])

    return pmTrue
}

// gpiAnimatePalette changes reserved entries only and returns the remapped count.
func (m *Machine) gpiAnimatePalette(p params) int {
    return m.changePalette(p, true)
}

// gpiSetPaletteEntries replaces the requested range including its flags.
func (m *Machine) gpiSetPaletteEntries(p params) int {
    return m.changePalette(p, false)
}

// changePalette writes consecutive RGB entries. Animation preserves flags and skips
// nonreserved entries.
func (m *Machine) changePalette(p params, animate bool) int {
    entries := m.palettes[p[0]]

    if entries == nil || p[1] != paletteRGB || p[2] < 0 || p[3] < 0 ||
        p[3] > len(entries) - p[2] || p[3] != 0 && p[4] == nullPointer {
        if animate {
            return paletteError
        }

        return pmFalse
    }

    data := m.read(p[4], p[3] * dwordBytes)
    changed := 0

    for i := range p[3] {
        id := p[2] + i
        value := int(le.Uint32(data[i * dwordBytes:]))

        if animate {
            if entries[id] & paletteReserved == 0 {
                continue
            }

            value = entries[id] & paletteFlags | value & rgbMask
        }

        entries[id] = value

        changed++
    }

    if animate {
        return changed
    }

    return pmTrue
}
