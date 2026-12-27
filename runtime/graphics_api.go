package pm

import "fmt"

// graphicsAPI translates GPI presentation space, font and bitmap calls.
// Measurements use logical coordinates even on a high-density host display.
func (m *Machine) graphicsAPI(api string, p params) int {
    switch api {
        case "GpiCharString":
            if p[1] < 0 || p[1] > 4096 || p[1] != 0 && p[2] == 0 {
                return -1
            }

            //a nil point selects the current position on both rendering paths
            p[1], p[2], p[3] = 0, p[1], p[2]
            api = "GpiCharStringAt"

        case "GpiLoadMetaFile", "GpiCopyMetaFile", "GpiSaveMetaFile", "GpiDeleteMetaFile":
            return m.metafileAPI(api, p)
    }

    if m.workerFrame && m.simpleRaster(p[0]) && m.rasterOp(api, p) {
        if api == "GpiCharStringAt" {
            return p[2]
        }

        return 1
    }

    switch api {
        case "GpiCreatePS", "GpiDestroyPS", "GpiAssociate", "GpiQueryDevice",
            "GpiSetPS", "GpiQueryPS", "GpiSavePS", "GpiRestorePS",
            "GpiSetPageViewport", "GpiQueryPageViewport",
            "GpiSetPickAperturePosition", "GpiQueryPickAperturePosition",
            "GpiSetPickApertureSize", "GpiQueryPickApertureSize",
            "GpiSetDrawControl", "GpiQueryDrawControl",
            "GpiResetBoundaryData", "GpiQueryBoundaryData":
            return m.spaceAPI(api, p)

        case "GpiConvert":
            return m.convertPoints(p)

        case "GpiSetModelTransformMatrix", "GpiQueryModelTransformMatrix":
            return m.modelTransform(api == "GpiSetModelTransformMatrix", p)

        case "GpiTranslate", "GpiScale", "GpiRotate":
            return m.buildTransform(api, p)

        case "GpiSelectPalette", "GpiQueryPalette", "GpiDeletePalette",
            "GpiCreatePalette", "GpiAnimatePalette", "GpiSetPaletteEntries":
            return m.paletteAPI(api, p)

        case "GpiSetAttrs", "GpiQueryAttrs":
            return m.primitiveAttributes(api == "GpiSetAttrs", p)

        case "GpiSetBitmapId":
            return m.setBitmapID(p[0], p[1], p[2])

        case "GpiQueryColorData":
            return m.colorData(p)

        case "GpiQueryRealColors", "GpiQueryLogColorTable":
            return m.queryColors(api == "GpiQueryRealColors", p)

        case "GpiSetCurrentPosition":
            m.vector(p[0], p[1], 1, false)

        case "GpiBox":
            return m.drawBox(p)

        case "GpiQueryPel":
            point := m.gpiPoint(p[1])

            if src := m.bitmaps[m.values[pair{p[0], psBitmap}]]; src != nil {
                b := src.Bounds()

                return packedRGB(src.At(b.Min.X + point[0], b.Max.Y - 1 - point[1]))
            }

            return m.markColor(p[0], point[0], point[1])

        case "GpiQueryRGBColor":
            return m.resolveColor(p[0], int(int32(p[2])))

        case "GpiQueryWidthTable":
            if p[1] > 255 || p[2] > 256 - p[1] {
                return 0
            }

            widths := make([]int, p[2])
            metrics := m.face(p[0]).Metrics()

            for i := range widths {
                widths[i] = metrics.Width(decode([]byte{byte(p[1] + i)}))
            }

            m.words(p[3], widths...)

        case "GpiQueryNumberSetIds", "GpiQuerySetIds":
            count := 0

            for id := 1; id <= 254; id++ {
                kind := 6

                if _, ok := m.fonts[pair{p[0], id}]; !ok {
                    if s := m.spaces[p[0]]; s == nil || s.bitmapIDs[id] == 0 {
                        continue
                    }

                    kind = 7
                }

                if api == "GpiQuerySetIds" && count < p[1] {
                    m.words(p[2] + count * 4, kind)
                    m.words(p[3] + count * 8, 0, 0)
                    m.words(p[4] + count * 4, id)
                }

                count++
            }

            if api == "GpiQueryNumberSetIds" {
                return count
            }

        case "GpiQueryPattern":
            return m.values[pair{p[0], psPattern}]

        case "GpiSetPattern":
            m.setPrimitive(p[0], areaPrimitive, 5, pair{p[1]}, false)

        case "GpiQueryBackMix":
            return m.values[pair{p[0], psBackMix}]

        case "GpiQueryMix":
            return m.values[pair{p[0], psMix}]

        case "GpiQueryLineType":
            return m.values[pair{p[0], psLineType}]

        case "GpiQueryLineEnd":
            return m.values[pair{p[0], psLineEnd}]

        case "GpiSetLineEnd":
            m.setPrimitive(p[0], linePrimitive, 7, pair{p[1]}, false)

        case "GpiQueryLineJoin":
            return m.values[pair{p[0], psLineJoin}]

        case "GpiSetLineJoin":
            m.setPrimitive(p[0], linePrimitive, 8, pair{p[1]}, false)

        case "GpiQueryLineWidthGeom":
            return m.values[pair{p[0], psLineWidthGeom}]

        case "GpiSetLineWidthGeom":
            m.setPrimitive(p[0], linePrimitive, 5, pair{p[1]}, false)

        case "GpiQueryCurrentPosition":
            pos := m.positions[p[0]]

            m.words(p[1], pos[0], pos[1])

        case "GpiSetPatternRefPoint":
            if p[1] == 0 {
                return 0
            }

            m.setPrimitive(p[0], areaPrimitive, 6, m.gpiPoint(p[1]), false)

        case "GpiQueryPatternRefPoint":
            m.words(p[1], m.values[pair{p[0], psPatternX}], m.values[pair{p[0], psPatternY}])

        case "GpiSetCharDirection":
            m.setPrimitive(p[0], charPrimitive, 9, pair{p[1]}, false)

        case "GpiSetCharMode":
            m.setPrimitive(p[0], charPrimitive, 5, pair{p[1]}, false)

        case "GpiSetPatternSet":
            if p[1] != 0 && m.space(p[0]).bitmapIDs[p[1]] == 0 {
                return 0
            }

            m.setPrimitive(p[0], areaPrimitive, 4, pair{p[1]}, p[1] == 0)

        case "GpiQueryColor":
            if color, ok := m.inks[p[0]]; ok {
                return color
            }

            return -1 // CLR_DEFAULT

        case "GpiSetAttrMode":
            if p[1] > 1 {
                return 0
            }

            m.values[pair{p[0], psAttrMode}] = p[1]

        case "GpiQueryAttrMode":
            return m.values[pair{p[0], psAttrMode}]

        case "GpiQueryBitmapInfoHeader", "GpiQueryBitmapParameters":
            return m.bitmapInfo(p[0], p[1], api == "GpiQueryBitmapParameters")

        case "GpiCreateLogColorTable":
            return m.loadColors(p)

        case "GpiSetTextAlignment":
            m.setPrimitive(p[0], charPrimitive, 10, pair{p[1] | p[2]}, false)

        case "GpiSetLineType":
            m.setPrimitive(p[0], linePrimitive, 6, pair{p[1]}, false)

        case "GpiMove", "GpiLine":
            m.vector(p[0], p[1], 1, api == "GpiLine")

        case "GpiPolyLine":
            m.vector(p[0], p[2], p[1], true)

        case "GpiCreateLogFont":
            if p[2] == 0 || p[2] > 254 || p[3] == 0 {
                return 0
            }

            if s := m.spaces[p[0]]; s != nil && s.bitmapIDs[p[2]] != 0 {
                return 0
            }

            m.fonts[pair{p[0], p[2]}] = m.fontAttributes(p[3], m.face(p[0]).Size())

            return 2 // FONT_MATCH

        case "GpiDeleteSetId":
            if p[1] != 0 {
                delete(m.fonts, pair{p[0], p[1]})

                if s := m.spaces[p[0]]; s != nil {
                    if s.attrs[areaPrimitive - 1].fields[4][0] == p[1] {
                        m.setPrimitive(p[0], areaPrimitive, 4, pair{}, true)
                    }

                    delete(s.bitmapIDs, p[1])
                }
            }

        case "GpiSetCharSet":
            m.setPrimitive(p[0], charPrimitive, 4, pair{p[1]}, p[1] == 0)

        case "GpiSetCharBox", "GpiSetCharAngle", "GpiSetCharShear":
            if p[1] == 0 {
                return 0
            }

            field := 6

            if api == "GpiSetCharAngle" {
                field = 7
            } else if api == "GpiSetCharShear" {
                field = 8
            }

            value := m.gpiPoint(p[1])

            m.setPrimitive(p[0], charPrimitive, field, value, value == (pair{}))

        case "GpiQueryCharSet":
            return m.values[pair{p[0], psCharSet}]

        case "GpiQueryCharBox":
            f := m.face(p[0])

            m.words(p[1], f.Width() << 16, f.Size() << 16)

        case "GpiQueryTextAlignment":
            m.words(p[1], m.values[pair{p[0], psTextAlignX}])
            m.words(p[2], m.values[pair{p[0], psTextAlignY}])

        case "GpiQueryFonts":
            return m.queryFonts(p)

        case "GpiQueryFontMetrics":
            return m.fontMetrics(p[0], p[1], p[2])

        case "GpiQueryClipBox", "GpiSetClipRegion", "GpiQueryClipRegion",
            "GpiQueryRegionRects", "GpiCreateRegion", "GpiSetRegion",
            "GpiDestroyRegion", "GpiCombineRegion", "GpiOffsetRegion", "GpiPaintRegion":
            return m.regionAPI(api, p)

        case "GpiSetMix", "GpiSetBackMix":
            field := 2

            if api == "GpiSetBackMix" {
                field = 3
            }

            m.setPrimitive(p[0], 0, field, pair{p[1]}, p[1] == 0)

        case "GpiQueryCharStringPos":
            if p[2] > 65535 || p[5] == 0 {
                return 0
            }

            var position pair

            metrics := m.face(p[0]).Metrics()
            text := m.read(p[3], p[2])
            points := make([]byte, 8 * (len(text) + 1))

            for i := 0; i <= len(text); i++ {
                le.PutUint32(points[8 * i:], uint32(position[0]))
                le.PutUint32(points[8 * i + 4:], uint32(position[1]))

                if i < len(text) {
                    position[0] += metrics.Measure(text[i : i + 1])
                }
            }

            m.write(p[5], points)

        case "GpiQueryTextBox":
            if p[1] > 65535 || p[3] == 0 {
                return 0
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
                for i := 0; i < len(box); i += 2 {
                    box[i], box[i + 1] = -box[i + 1], box[i]
                }
            }

            m.words(p[4], box[:min(5, p[3]) * 2]...)

        case "GpiQueryColorIndex":
            table, format, _ := m.colorEntries(p[0])

            if format == 3 {
                return p[2] & rgbMask
            }

            return closestIndex(table, p[2])

        case "DevQueryCaps":
            for i := range min(128, p[2]) {
                value := deviceCaps[p[1] + i]

                m.words(p[3] + 4 * i, value)
            }

        case "DevOpenDC", "DevCloseDC", "DevQueryHardcopyCaps", "DevPostDeviceModes", "DevEscape":
            return m.deviceAPI(api, p)

        case "GpiQueryDeviceBitmapFormats":
            return m.deviceBitmapFormats(p[1], p[2])

        case "GpiQueryBitmapBits":
            return m.queryBitmapBits(p)

        case "GpiBitBlt":
            if m.buttonPaint != nil && p[0] == m.buttonPaint.handle && p[2] == 3 {
                return m.buttonBitBlt(p)
            }

            return m.bitmapBlit(p, false)

        case "GpiWCBitBlt":
            if _, icon := m.planes[p[1]]; icon ||
                p[1] >> wordBits == resourceMaskTag || p[1] >> wordBits == resourceColorTag ||
                p[1] >> wordBits == fileMaskTag || p[1] >> wordBits == fileColorTag {
                m.copyIcon(p)

                return 1
            }

            return m.bitmapBlit(p, true)

        case "GpiSetBitmap":
            if p[1] != 0 && m.bitmapTagged(p[1]) {
                return -1
            }

            old := m.values[pair{p[0], psBitmap}]
            m.values[pair{p[0], psBitmap}] = p[1]

            return old

        case "GpiCharStringPosAt":
            m.drawText(p[0], p[1], p[4], p[5], p[3] & 0x200 != 0)

            return p[4]

        case "GpiCharStringAt":
            m.drawText(p[0], p[1], p[2], p[3], false)

            return p[2]

        case "GpiBeginPath", "GpiEndPath", "GpiFillPath", "GpiStrokePath", "GpiPathToRegion":
            return m.pathAPI(api, p)

        case "GpiSetArcParams", "GpiSetDefArcParams", "GpiFullArc", "GpiPointArc", "GpiPartialArc":
            return m.arcAPI(api, p)

        case "GpiSetColor":
            m.setPrimitive(p[0], 0, 0, pair{int(int32(p[1]))}, false)

        case "GpiLoadBitmap":
            return m.storeImage(m.Image.Resource(rtBitmap, p[2]))

        case "GpiCreateBitmap":
            if p[2] & 4 == 0 {
                return m.bitmap(p[1], 0, 0)
            }

            return m.bitmap(p[1], p[3], p[4])

        case "GpiDeleteBitmap":
            if m.bitmapTagged(p[0]) {
                return 0
            }

            delete(m.bitmaps, p[0])
            delete(m.bitmapDepths, p[0])
            delete(m.planes, p[0])

        case "GpiSetBackColor":
            m.setPrimitive(p[0], 0, 1, pair{int(int32(p[1]))}, false)

        case "GpiQueryBackColor":
            return m.values[pair{p[0], psBackColor}]

        default:
            panic(fmt.Errorf("unsupported OS/2 API: %s", api))
    }

    return 1
}

// pointBytes is the packed size of POINTL. The guest uses signed
// 32-bit coordinates and 16.16 fixed-point values independent of host DPI.
const (
    pointBytes       = 2 * dwordBytes
    rectBytes        = 2 * pointBytes // RECTL stores lower-left and upper-right corners.
    copyPointCount   = 3              // Two destination corners and the source origin.
    ropSourceCopy    = 0xcc           // ROP_SRCCOPY
    gpiAltError      = -1             // GPI_ALTERROR
    maxGPITextBytes  = 4096           // Bound glyph work for one immediate text draw.
    maxMeasuredBytes = wordMask       // Maximum input count for text measurement.
    defaultSetID     = 0              // LCID_DEFAULT
    maxSetID         = 254            // Last assignable logical font or bitmap identifier.
)

// clrBackground and the other OS/2 CLR_* values are signed logical color
// indices. Keep the negative system colors separate from the default palette.
const (
    clrWhite      = -2 // CLR_WHITE.
    clrBlack      = -1 // CLR_BLACK.
    clrBackground = 0  // CLR_BACKGROUND.
    clrBlue       = 1  // CLR_BLUE.
    clrRed        = 2  // CLR_RED.
    clrGreen      = 4  // CLR_GREEN.
    clrYellow     = 6  // CLR_YELLOW.
    clrNeutral    = 7  // CLR_NEUTRAL.
)

// textCenter and related flags are OS/2 character alignment and draw options.
const (
    textCenter     = 0x03   // TA_CENTER.
    textTop        = 0x0200 // TA_TOP.
    textHalf       = 0x0300 // TA_HALF.
    textBaseline   = 0x0400 // TA_BASE.
    textBottom     = 0x0500 // TA_BOTTOM.
    textUnderscore = 0x0200 // CHS_UNDERSCORE.
)

// onePoint is the POINTL count for move and single-line requests.
const onePoint = 1

// gpiSetCurrentPosition moves the pen without drawing.
func (m *Machine) gpiSetCurrentPosition(p params) int {
    m.vector(p[0], p[1], onePoint, false)

    return pmTrue
}

// gpiMove sets the pen to the supplied world coordinate.
func (m *Machine) gpiMove(p params) int {
    return m.gpiSetCurrentPosition(p)
}

// gpiLine draws a segment and advances the pen, using a direct worker surface when
// possible.
func (m *Machine) gpiLine(p params) int {
    if m.workerFrame && m.rasterStroke(p) {
        return pmTrue
    }

    m.vector(p[0], p[1], onePoint, true)

    return pmTrue
}

// gpiPolyLine draws the requested sequence of connected segments.
func (m *Machine) gpiPolyLine(p params) int {
    m.vector(p[0], p[2], p[1], true)

    return pmTrue
}

// gpiBox draws a box, falling back to the transformed path for unsupported worker
// modes.
func (m *Machine) gpiBox(p params) int {
    if m.workerFrame && m.rasterBox(p) {
        return pmTrue
    }

    return m.drawBox(p)
}

// gpiQueryCurrentPosition writes the current presentation-space position.
func (m *Machine) gpiQueryCurrentPosition(p params) int {
    pos := m.positions[p[0]]

    m.words(p[1], pos[0], pos[1])

    return pmTrue
}

// gpiQueryPel samples a selected bitmap or the retained drawing at a device point.
func (m *Machine) gpiQueryPel(p params) int {
    point := m.gpiPoint(p[1])

    if src := m.bitmaps[m.values[pair{p[0], psBitmap}]]; src != nil {
        b := src.Bounds()

        return packedRGB(src.At(b.Min.X + point[0], b.Max.Y - 1 - point[1]))
    }

    return m.markColor(p[0], point[0], point[1])
}

// gpiCharString validates the byte count and draws from the current position.
func (m *Machine) gpiCharString(p params) int {
    if p[1] < 0 || p[1] > maxGPITextBytes || p[1] != 0 && p[2] == nullPointer {
        return gpiAltError
    }

    //a nil point selects the current position on both rendering paths
    p[1], p[2], p[3] = nullPointer, p[1], p[2]

    return m.gpiCharStringAt(p)
}

// gpiCharStringAt draws at a specified or current point and returns the byte count.
func (m *Machine) gpiCharStringAt(p params) int {
    if m.workerFrame && m.rasterText(p) {
        return p[2]
    }

    m.drawText(p[0], p[1], p[2], p[3], false)

    return p[2]
}

// gpiCharStringPosAt draws positioned text with the requested underscore and returns
// its byte count.
func (m *Machine) gpiCharStringPosAt(p params) int {
    m.drawText(p[0], p[1], p[4], p[5], p[3] & textUnderscore != 0)

    return p[4]
}

// gpiBitBlt copies pixels between device-coordinate presentation spaces.
func (m *Machine) gpiBitBlt(p params) int {
    if m.workerFrame && m.rasterCopy(p) {
        return pmTrue
    }

    if m.buttonPaint != nil && p[0] == m.buttonPaint.handle && p[2] == copyPointCount {
        return m.buttonBitBlt(p)
    }

    return m.bitmapBlit(p, false)
}

// gpiWCBitBlt handles icon planes or a world-coordinate bitmap transfer.
func (m *Machine) gpiWCBitBlt(p params) int {
    if _, icon := m.planes[p[1]]; icon ||
        p[1] >> wordBits == resourceMaskTag || p[1] >> wordBits == resourceColorTag ||
        p[1] >> wordBits == fileMaskTag || p[1] >> wordBits == fileColorTag {
        m.copyIcon(p)

        return pmTrue
    }

    return m.bitmapBlit(p, true)
}

// gpiSetBitmap selects a writable bitmap and returns the previous handle.
func (m *Machine) gpiSetBitmap(p params) int {
    if p[1] != nullHandle && m.bitmapTagged(p[1]) {
        return gpiAltError
    }

    old := m.values[pair{p[0], psBitmap}]
    m.values[pair{p[0], psBitmap}] = p[1]

    return old
}

// gpiLoadBitmap loads an LX bitmap resource into the current guest.
func (m *Machine) gpiLoadBitmap(p params) int {
    return m.storeImage(m.Image.Resource(rtBitmap, p[2]))
}

// gpiCreateBitmap allocates a guest bitmap with optional initial scan lines.
func (m *Machine) gpiCreateBitmap(p params) int {
    const initialize = 0x0004 // CBM_INIT copies initial scan lines from guest memory.

    if p[2] & initialize == 0 {
        return m.bitmap(p[1], nullPointer, nullPointer)
    }

    return m.bitmap(p[1], p[3], p[4])
}

// gpiDeleteBitmap releases an untagged bitmap and its associated planes.
func (m *Machine) gpiDeleteBitmap(p params) int {
    if m.bitmapTagged(p[0]) {
        return pmFalse
    }

    delete(m.bitmaps, p[0])
    delete(m.bitmapDepths, p[0])
    delete(m.planes, p[0])

    return pmTrue
}

// gpiQueryDeviceBitmapFormats lists supported plane and bit-depth combinations.
func (m *Machine) gpiQueryDeviceBitmapFormats(p params) int {
    return m.deviceBitmapFormats(p[1], p[2])
}

// gpiQueryBitmapBits transfers selected bitmap rows into a caller-supplied buffer.
func (m *Machine) gpiQueryBitmapBits(p params) int {
    return m.queryBitmapBits(p)
}

// gpiSetBitmapId attaches a logical pattern identifier to a bitmap.
func (m *Machine) gpiSetBitmapId(p params) int {
    return m.setBitmapID(p[0], p[1], p[2])
}

// gpiQueryBitmapInfoHeader writes the full packed header of a guest bitmap.
func (m *Machine) gpiQueryBitmapInfoHeader(p params) int {
    return m.bitmapInfo(p[0], p[1], false)
}

// gpiQueryBitmapParameters writes the compatible short header of a guest bitmap.
func (m *Machine) gpiQueryBitmapParameters(p params) int {
    return m.bitmapInfo(p[0], p[1], true)
}
