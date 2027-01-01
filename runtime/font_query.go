package pm

import (
    "bytes"
    "slices"
    "strings"

    "pmanywhere/internal/os2text"
    "pmanywhere/internal/pmfont"
)

// PMGPI.H defines the GpiQueryFonts catalog selectors and exclusions.
// Only generic public faces are present until private loads or device
// fonts are available. QF_NO_DEVICE leaves this inventory unchanged.
const (
    qfPublic    = 0x0001 // QF_PUBLIC
    qfPrivate   = 0x0002 // QF_PRIVATE
    qfNoGeneric = 0x0004 // QF_NO_GENERIC
    qfNoDevice  = 0x0008 // QF_NO_DEVICE
)

// The metric fields and flags use the packed 32-bit OS/2 FONTMETRICS ABI.
const (
    maxMetricsBytes = 512    // Preserve the existing bounded extension area after FONTMETRICS.
    fmNominalOffset = 138    // sNominalPointSize in tenths of a point.
    fmMinimumOffset = 140    // sMinimumPointSize.
    fmMaximumOffset = 142    // sMaximumPointSize.
    fmTypeOffset    = 144    // fsType.
    fmDefnOffset    = 146    // fsDefn.
    fmTypeFixed     = 0x0001 // FM_TYPE_FIXED.
    fmTypeFaceTrunc = 0x1000 // FM_TYPE_FACETRUNC.
    fmTypeFamTrunc  = 0x2000 // FM_TYPE_FAMTRUNC.
    fmDefnOutline   = 0x0001 // FM_DEFN_OUTLINE.
    fmDefnGeneric   = 0x8000 // FM_DEFN_GENERIC.
)

// writeFaceIdentity reports the family and full face separately in CP850.
// Retain strike flags from FOCA and distinguish bitmap cells from outlines.
func writeFaceIdentity(buf []byte, face pmfont.Face) {
    kind := le.Uint16(buf[fmTypeOffset:])
    definition := le.Uint16(buf[fmDefnOffset:]) | fmDefnGeneric
    encoder := os2text.Page850.NewEncoder()
    family, _ := encoder.String(face.Family())
    name, _ := encoder.String(face.Name)

    if copy(buf[:fontNameBytes - 1], family) < len(family) {
        kind |= fmTypeFamTrunc
    }

    if copy(buf[fontNameBytes:2 * fontNameBytes - 1], name) < len(name) {
        kind |= fmTypeFaceTrunc
    }

    if face.IsOutline() {
        definition |= fmDefnOutline
    }

    le.PutUint16(buf[fmTypeOffset:], kind)
    le.PutUint16(buf[fmDefnOffset:], definition)
}

// matchesShortFace accepts the exact truncated FONTMETRICS name returned
// with a valid lMatch when a guest copies it back into FATTRS.
func matchesShortFace(name, full string) bool {
    if len(full) < fontNameBytes {
        return false
    }

    encoded, err := os2text.Page850.NewEncoder().String(full)

    return err == nil && len(encoded) >= fontNameBytes &&
        strings.EqualFold(name, decode([]byte(encoded[:fontNameBytes - 1])))
}

// imageFont creates a logical screen strike. Keep the catalog size separately
// because rounding to whole pels and back can change a requested 10 pt to 9.8.
func imageFont(name string, points int) pmfont.Face {
    em := (points * logicalDPI + pointsPerInch / 2) / pointsPerInch
    face := logicalFace(name, em)
    face.NominalPoints = points

    return face
}

// screenFonts retains the established screen aliases first. An installed
// face of the same name and size replaces that alias in place. Distinct
// sizes of a physical font retain separate match numbers.
func (c *fontCatalog) screenFonts() []pmfont.Face {
    if c.screen != nil {
        return c.screen
    }

    em := pmfont.Default.Size()
    //image font sizes in points from Microsoft Systems Journal, March 1989,
    //"Exploring Vector Fonts with the OS/2 Graphics Programming Interface",
    //Figure 1. Keep one entry per alias before the remaining strikes.
    c.screen = []pmfont.Face{
        pmfont.Default,
        logicalFace("Helvetica", em),
        imageFont("Courier", 8),
        logicalFace("System VIO", em),
        imageFont("Helv", 8),
        imageFont("Courier", 10),
        imageFont("Courier", 12),
        imageFont("Helv", 10),
        imageFont("Helv", 12),
        imageFont("Helv", 14),
        imageFont("Helv", 18),
        imageFont("Helv", 24),
    }

    type identity struct {
        name string
        size int
    }

    seen := make(map[identity]bool)

    for _, face := range pmfont.ScreenFaces() {
        key := identity{strings.ToLower(face.Name), face.Size()}

        if seen[key] {
            continue
        }

        seen[key] = true
        index := slices.IndexFunc(c.screen, func(prior pmfont.Face) bool {
            return strings.EqualFold(prior.Name, face.Name) && prior.Size() == face.Size()
        })

        if index < 0 {
            c.screen = append(c.screen, face)
        } else {
            c.screen[index] = face
        }
    }

    return c.screen
}

// queryFaceName reads a bounded CP850 name across mapped page boundaries.
// The terminator can be the final byte of the caller's allocation.
func (m *Machine) queryFaceName(address int) (string, bool) {
    var data []byte

    for len(data) < maxGuestText {
        n := min(page - address % page, maxGuestText - len(data))

        if !m.guestBuffer(address, n, readAccess) {
            return "", false
        }

        block := m.read(address, n)

        if end := bytes.IndexByte(block, stringTerminator); end >= 0 {
            return decode(append(data, block[:end]...)), true
        }

        data = append(data, block...)
        address += n
    }

    return "", false
}

// queryFonts implements the count and read phases of GpiQueryFonts.
// A null name requests all faces. Unknown names return an empty result.
// Both the input count and each record length are signed OS/2 LONGs.
func (m *Machine) queryFonts(p params) int {
    h, options, filter := p[0], p[1], p[2]
    count, size, out := p[3], int(int32(p[4])), p[5]

    if m.checkedSpace(h) == nil {
        return m.gpiAltFailure(pmerrInvHPS)
    }

    if !m.guestBuffer(count, dwordBytes, readAccess | writeAccess) {
        return m.gpiAltFailure(pmerrInvLengthOrCount)
    }

    limit := int(int32(m.word(count)))

    if limit < 0 || size < 0 || size > maxMetricsBytes || limit > 0 && size == 0 {
        return m.gpiAltFailure(pmerrInvLengthOrCount)
    }

    var name string

    if filter != nullPointer {
        var ok bool

        name, ok = m.queryFaceName(filter)

        if !ok {
            return m.gpiAltFailure(pmerrParameterRange)
        }
    }

    var matches []pmfont.Face

    if options & qfPublic != 0 && options & qfNoGeneric == 0 {
        for _, face := range m.matchedFonts.screenFonts() {
            if filter == nullPointer || strings.EqualFold(name, face.Name) {
                matches = append(matches, face)
            }
        }
    }

    returned := min(limit, len(matches))

    if returned > 0 && !m.guestBuffer(out, returned * size, writeAccess) {
        return m.gpiAltFailure(pmerrInvLengthOrCount)
    }

    for i, face := range matches[:returned] {
        m.writeFontMetrics(face, size, out + i * size)
    }

    m.words(count, returned)

    return len(matches) - returned
}
