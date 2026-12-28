package pm

import (
    "bytes"
    "math"
    "strconv"
    "strings"

    "pmanywhere/internal/pmfont"
)

// verticalScrollWidth is SV_CXVSCROLL in logical pixels, shared with system dialogs.
const verticalScrollWidth = 14

// pmDefaults catalogs the virtual desktop in PM pels and milliseconds.
// The dimensions match the frame and scroll controls. The alarm pitches
// (Hz) and lengths (ms) follow the PM SYSVALS sample. Input bindings have
// a WM_* or VK_* in the low word and KC_* modifiers in the high word.
// Reserved slots and unsupported gestures and devices stay disabled.
var pmDefaults = [svCSysValues]int{
    svDblClkTime:      500,
    svCxDblClk:        4,
    svCyDblClk:        4,
    svCxSizeBorder:    4,
    svCySizeBorder:    4,
    svAlarm:           pmTrue,
    svCursorRate:      500, // Matches the host caret blink timer.
    svFirstScrollRate: scrollInitialDelay,
    svScrollRate:      scrollRepeatDelay,
    svWarningFreq:     880,
    svNoteFreq:        1760,
    svErrorFreq:       440,
    svWarningDuration: 50,
    svNoteDuration:    100,
    svErrorDuration:   100,

    svCxScreen:       1280,
    svCyScreen:       800,
    svCxVScroll:      verticalScrollWidth,
    svCyHScroll:      16,
    svCyVScrollArrow: 17,
    svCxHScrollArrow: 16,
    svCxBorder:       1,
    svCyBorder:       1,
    svCxDlgFrame:     4,
    svCyDlgFrame:     4,
    svCyTitleBar:     18,
    svCyVSlider:      16,
    svCxHSlider:      16,
    svCxMinMaxButton: 18,
    svCyMinMaxButton: 18,
    svCyMenu:         21,
    svCxFullScreen:   1280,
    svCyFullScreen:   800,
    svCxIcon:         32,
    svCyIcon:         32,
    svCxPointer:      32,
    svCyPointer:      32,

    svCMouseButtons:     mouseButtons,
    svCTimers:           maxQueuedMessages,
    svMousePresent:      pmTrue,
    svCxByteAlign:       1,
    svCyByteAlign:       1,
    svInsertMode:        pmFalse, // Preserve the virtual desktop's initial overtype mode.
    svMenuRollDownDelay: 160,     // Same hover delay as the PM submenu host.
    svAltMnemonic:       pmTrue,
    svCxIconTextWidth:   80,
    svCIconTextLines:    1, // Minimized frames display one title line.
    svCxMotion:          1, // Captured motion starts on the first displaced pel.
    svCyMotion:          1,

    svBeginDrag:     wmButton2MotionStart,
    svEndDrag:       wmButton2MotionEnd,
    svSingleSelect:  wmButton1Click,
    svOpen:          wmButton1DblClk,
    svContextMenu:   wmButton2Click,
    svTextEdit:      wmButton1Click | kcAlt << wordBits,
    svBeginSelect:   wmButton1MotionStart,
    svEndSelect:     wmButton1MotionEnd,
    svSelectKB:      vkSpace,
    svOpenKB:        vkEnter,
    svContextMenuKB: vkF10 | kcShift << wordBits,
    svContextHelpKB: vkF1,
    svTextEditKB:    vkF9 | kcShift << wordBits,
}

// systemValue reports a virtual PM default in logical, unscaled units.
// An unknown signed LONG index cannot address other desktop state.
func systemValue(index int) int {
    if index < 0 || index >= len(pmDefaults) {
        return pmFalse
    }

    return pmDefaults[index]
}

// bitmapInfo writes a 12-byte legacy or extended header and returns zero
// for unknown handles or unsupported sizes. The monochrome mask contains
// a pair of vertically stacked images.
func (m *Machine) bitmapInfo(handle, out int, legacy bool) int {
    const monochromeDepth = 1 // One bit per pel in a two-color mask.

    if out == 0 {
        return 0
    }

    var width, height, depth int

    switch {
        case handle == treePlus || handle == treeMinus:
            width, height, depth = treeBitmapSize, treeBitmapSize, monochromeDepth

        case handle == checkBoxes:
            //four states across and three button styles down
            width, height, depth = 52, 39, 4

        case handle == comboDown:
            width, height, depth = comboCell, comboCell, monochromeDepth

        case m.bitmaps[handle] != nil:
            bounds := m.bitmaps[handle].Bounds()
            width, height, depth = bounds.Dx(), bounds.Dy(), m.bitmapDepth(handle)

        case legacy:
            return 0

        case handle >> wordBits == fileMaskTag && m.services.fileIcons[handle - maskPlaneOffset] != nil:
            width, height, depth = 32, 64, 1

        case handle >> wordBits == fileColorTag && m.services.fileIcons[handle - colorPlaneOffset] != nil:
            width, height, depth = 32, 32, 24

        case handle >> wordBits == resourceMaskTag || handle >> wordBits == resourceColorTag:
            raw := m.Image.Resource(rtPointer, handle & wordMask)

            if len(raw) < 26 {
                return 0
            }

            width, height, depth = int(le.Uint16(raw[18:])), int(le.Uint16(raw[20:])), 1

            if handle >> wordBits == resourceColorTag {
                height /= 2
                depth = 4
            }

        default:
            return 0
    }

    size := 12

    if !legacy {
        size = m.word(out)
    }

    switch size {
        case 12:
            m.words(out, 12, width | height << 16, 1 | depth << 16)

        case 16, 40, 64:
            m.write(out + 16, make([]byte, size - 16))
            m.words(out + 4, width, height, 1 | depth << 16)

        default:
            return 0
    }

    return 1
}

// relativeWindow resolves QW_PARENT, QW_OWNER and adjacent siblings using
// creation order as the initial stacking order. Host windows are invisible.
func (m *Machine) relativeWindow(hwnd, relation int) int {
    parent := m.parents[hwnd]

    if relation == qwParent {
        return parent
    }

    if relation == qwOwner || relation == qwFrameOwner {
        return 0
    }

    found := 0

    for id, owner := range m.parents {
        if m.destroying[id] {
            continue
        }

        switch relation {
            case qwNext, qwNextTop:
                if owner == parent && id > hwnd && (found == 0 || id < found) {
                    found = id
                }

            case qwPrev, qwPrevTop:
                if owner == parent && id < hwnd && id > found {
                    found = id
                }

            case qwTop:
                if owner == hwnd && (found == 0 || id < found) {
                    found = id
                }

            case qwBottom:
                if owner == hwnd && id > found {
                    found = id
                }
        }
    }

    return found
}

// face resolves a logical set on a presentation space, then the window's
// inherited PP_FONTNAMESIZE. Do not inherit another PS's selected set.
func (p *Presentation) face(h int) pmfont.Face {
    id := p.values[pair{h, psCharSet}]

    if f, ok := p.fonts[pair{h, id}]; ok {
        return f
    }

    for i := 0; i < 64 && h != 0; i++ {
        if f, ok := p.fonts[pair{h, 0}]; ok {
            return f
        }

        h = p.parents[h]
    }

    return pmfont.Default
}

// gpiFace applies the current character attributes to the selected font
// without changing the logical font shared by other presentation spaces.
func (p *Presentation) gpiFace(h int) pmfont.Face {
    face := p.face(h)
    face.Vertical = p.values[pair{h, psVerticalText}] != 0

    if s := p.spaces[h]; s != nil {
        shear := s.attrs[charPrimitive - 1].fields[8]

        if shear[1] != 0 {
            slope := (int64(shear[0]) * 1024) / int64(shear[1])
            face.Shear = int(min(2048, max(-2048, slope)))
        }
    }

    return face
}

// fontCatalog keeps scalable and bitmap face identities stable across guest
// presentation spaces. It never exposes a host font pointer or path.
type fontCatalog struct {
    ids   map[pmfont.Face]int
    faces []pmfont.Face
}

// match returns a positive OS/2 engine-font identifier or zero at capacity.
func (c *fontCatalog) match(f pmfont.Face) int {
    if id := c.ids[f]; id != 0 {
        return id
    }

    if len(c.faces) >= 4096 {
        return 0
    }

    if c.ids == nil {
        c.ids = make(map[pmfont.Face]int)
    }

    c.faces = append(c.faces, f)
    c.ids[f] = len(c.faces)

    return len(c.faces)
}

// lookup resolves an FATTRS match number only inside this guest process.
func (c *fontCatalog) lookup(id int, name string, em int) pmfont.Face {
    if id > 0 && id <= len(c.faces) {
        f := c.faces[id - 1]

        if name == "" || strings.EqualFold(name, f.Name) {
            return f
        }
    }

    return logicalFace(name, em)
}

// fontAttributes decodes the face, match number and style bits shared by
// logical GPI fonts and multi-line entry fields. An explicit match takes
// precedence over cell dimensions. Outline fonts use the character box.
func (m *Machine) fontAttributes(addr, em int) pmfont.Face {
    const (
        recordSize    = 56
        outline       = 0x0004
        transformable = 0x0008
    )

    data := m.read(addr + 8, 32)

    if i := bytes.IndexByte(data, 0); i >= 0 {
        data = data[:i]
    }

    header := m.word(addr)
    match := m.word(addr + 4)
    f := m.matchedFonts.lookup(match, decode(data), em)
    flags := header >> 16
    f.Underscore = flags & 2 != 0
    f.Bold = f.Bold || flags & 32 != 0
    f.Italic = f.Italic || flags & 1 != 0

    if match != 0 || header & wordMask < recordSize {
        return f
    }

    use := m.word(addr + 52) >> 16

    if use & (outline | transformable) != 0 {
        return f
    }

    height := int(int32(m.word(addr + 44)))
    width := int(int32(m.word(addr + 48)))

    return fixedFontCell(f, height, width)
}

// fixedFontCell selects the closest fixed-pitch substitute for the FATTRS
// baseline extent and average advance in pixels. A zero leaves that axis
// unspecified. Invalid dimensions and physical strikes retain the original face.
func fixedFontCell(f pmfont.Face, height, width int) pmfont.Face {
    //the largest built-in face uses a 48-pixel em and two pixels of leading
    if height < 0 || height > 50 ||
        width < 0 || width > 48 ||
        height + width == 0 {
        return f
    }

    metrics := f.Metrics()

    if _, physical := metrics.Physical(); physical || !metrics.Fixed {
        return f
    }

    f = fitCellAxis(f, height, false)

    return fitCellAxis(f, width, true)
}

// fitCellAxis searches the supported em sizes for the closest measured cell.
// The horizontal axis uses the average advance. Matching the height first
// preserves the aspect ratio when the natural advance already fits.
func fitCellAxis(f pmfont.Face, pixels int, horizontal bool) pmfont.Face {
    if pixels == 0 {
        return f
    }

    closest := f
    distance := math.MaxInt

    for low, high := 6, 48; low <= high; {
        metrics := f.Metrics()
        size, measured := f.Size(), metrics.Height()

        if horizontal {
            size, measured = f.Width(), metrics.Average
        }

        if measured == pixels {
            return f
        }

        delta := measured - pixels

        if delta < 0 {
            low = size + 1
            delta = -delta
        } else {
            high = size - 1
        }

        if delta < distance {
            closest, distance = f, delta
        }

        next := (low + high) / 2

        if horizontal {
            f.BoxWidth = next
        } else {
            f.Em = next
        }
    }

    return closest
}

// logicalFace keeps OS/2 family names while mapping fixed-pitch faces to
// monospaced glyphs. The size is in logical pixels, independent of host DPI.
func logicalFace(name string, em int) pmfont.Face {
    lower := strings.ToLower(name)

    if lower == "system vio" {
        //the smallest fixed screen face needs a legible cell for status text
        em = max(10, em)
    }

    return pmfont.Face{
        Name:   name,
        Em:     min(48, max(6, em)),
        Bold:   strings.Contains(lower, " bold"),
        Italic: strings.Contains(lower, " italic") || strings.Contains(lower, " oblique"),
        Mono: strings.Contains(lower, "courier") ||
            strings.Contains(lower, "mono") ||
            strings.Contains(lower, "system vio"),
    }
}

// setWindowFont parses PM's point-size.face presentation parameter. The
// PMView Selection Info palette uses a 15-pel cell for the 8-point Helv
// screen strike. Ordinary dialog and container metrics use the point size.
func (p *Presentation) setWindowFont(hwnd int, value string) {
    points, name, ok := strings.Cut(value, ".")
    n, err := strconv.Atoi(points)

    if ok && err == nil && n > 0 && n <= maximumPoints && name != "" {
        const (
            helvScreenPoints = 8
            helvScreenEm     = 13 // Em plus the two-pel line gap gives the Helv cell.
        )

        face := logicalFace(name, (n * logicalDPI + pointsPerInch / 2) / pointsPerInch)

        if n == helvScreenPoints && strings.EqualFold(name, "Helv") && p.paletteControl(hwnd) {
            face.Em = helvScreenEm
            face.BoxWidth = helvScreenEm
        }

        p.fonts[pair{hwnd, defaultSetID}] = face
    }
}

// queryWindowFont answers PP_FONTNAMESIZE without inheriting a selected
// GPI logical font. QPF_NOINHERIT limits the search to the requested HWND.
func (m *Machine) queryWindowFont(p params) int {
    font := pmfont.Default

    for hwnd, i := p[0], 0; hwnd != 0 && i < 64; hwnd, i = m.parents[hwnd], i + 1 {
        if face, ok := m.fonts[pair{hwnd, 0}]; ok {
            font = face

            break
        }

        if p[6] & 1 != 0 {
            return 0
        }
    }

    value := strconv.Itoa((font.Size() * 72 + 48) / 96) + "." + font.Name

    if p[3] != 0 {
        m.words(p[3], 15)
    }

    if p[4] == 0 || p[5] == 0 {
        return len(value) + 1
    }

    return m.putText(p[5], value, p[4]) + 1
}

// screenFonts returns the stable PM aliases exposed through GpiQueryFonts.
// The standard chooser alone can browse additional local system families.
func screenFonts() []pmfont.Face {
    return []pmfont.Face{
        pmfont.Default,
        logicalFace("Helvetica", 12),
        logicalFace("Courier", 12),
        logicalFace("System VIO", 12),
    }
}

// queryFonts enumerates the runtime's screen and logical font families.
// The guest first requests a count and then supplies a FONTMETRICS array.
func (m *Machine) queryFonts(p params) int {
    if p[3] == 0 {
        return -1
    }

    faces := screenFonts()

    if p[2] != 0 {
        name := m.text(p[2])

        if name != "" {
            faces = []pmfont.Face{logicalFace(name, m.face(p[0]).Size())}
        }
    }

    capacity := min(len(faces), max(0, int(int32(m.word(p[3])))))
    count := 0

    if p[5] != 0 && p[4] >= 68 && p[4] <= 512 {
        for _, face := range faces[:capacity] {
            count += m.writeFontMetrics(face, p[4], p[5] + p[4] * count)
        }
    }

    m.words(p[3], count)

    return len(faces) - count
}

// fontMetrics writes the packed FONTMETRICS fields in guest byte order.
// Fields after lMaxBaselineExt include 16-bit values. Respect short buffers.
func (m *Machine) fontMetrics(h, size, out int) int {
    return m.writeFontMetrics(m.face(h), size, out)
}

// writeFontMetrics stores the measured fields of a single face in guest memory.
func (m *Machine) writeFontMetrics(f pmfont.Face, size, out int) int {
    if size < 68 || size > 512 {
        return 0
    }

    metrics := f.Metrics()
    buf := make([]byte, 512)

    copy(buf[:31], f.Name)
    copy(buf[32:63], f.Name)

    short := func(offset, v int) { le.PutUint16(buf[offset:], uint16(v)) }
    long := func(offset, v int) { le.PutUint32(buf[offset:], uint32(v)) }

    short(66, 850)

    for i, v := range [...]int{
        f.Size(),
        f.Size() / 2,
        metrics.Ascent,
        metrics.Descent,
        metrics.Ascent - 2,
        metrics.Descent,
        metrics.Height() - f.Size(),
        0,
        metrics.Average,
        metrics.MaxWidth,
        f.Width(),
        metrics.Height(),
    } {
        long(68 + 4 * i, v)
    }

    short(122, 5)
    short(124, 5)
    short(126, 96)
    short(128, 96)
    short(132, 255)
    short(134, '?')
    short(136, ' ')
    short(138, (f.Size() * 720 + 48) / 96)
    short(140, 45)
    short(142, 360)

    if metrics.Fixed {
        short(144, 1)
    }

    if metrics.XHeight > 0 {
        long(72, metrics.XHeight)
    }

    if metrics.CapHeight > 0 {
        long(84, metrics.CapHeight)
    }

    long(184, metrics.UnderlineSize())
    long(188, metrics.Underline())
    long(192, 1)
    long(196, f.Size() / 3)

    // FOCA stores the same sizes as 16-bit values. Widen them for
    // FONTMETRICS while retaining our CP850 character range and default.
    selection := 0

    if a, ok := metrics.Physical(); ok {
        short(64, int(a[0]))

        for j := 2; j < 14; j++ {
            long(68 + 4 * (j - 2), int(a[j]))
        }

        for j := 14; j <= 31; j++ {
            if j != 22 && j != 23 {
                short(116 + 2 * (j - 14), int(a[j]))
            }
        }

        selection = int(a[30])

        for j := 32; j <= 43; j++ {
            long(152 + 4 * (j - 32), int(int16(a[j])))
        }
    }

    if f.Italic || metrics.Italic {
        selection |= 1
    }

    if f.Bold || metrics.Bold {
        short(122, 7)

        selection = selection &^ 64 | 32
    }

    if f.Underscore {
        selection |= 2
    }

    short(148, selection)
    long(204, m.matchedFonts.match(f))

    m.write(out, buf[:size])

    return 1
}

// deviceCaps describes the PM memory display in unscaled logical pixels.
var deviceCaps = map[int]int{
    2:  2,
    4:  1280,
    5:  800,
    6:  160,
    7:  50,
    8:  3780,
    9:  3780,
    10: 8,
    11: 16,
    12: 7,
    13: 13,
    14: 1 << 24,
    15: 1,
    16: 24,
    23: len(bitmapFormats) / 2,
    33: 1 << 24,
    34: maxLogicalColors - 1,
    35: 8,
    36: 16,
    37: 96,
    38: 96,
}
