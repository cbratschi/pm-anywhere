package pm

// allPrimitives addresses the fields common to each OS/2 attribute bundle.
// Each index is the bit position in its GpiSetAttrs mask, not a byte offset.
const (
    defaultMix     = 0 // FM_DEFAULT and BM_DEFAULT
    allPrimitives  = 0
    colorField     = 0
    backColorField = 1
    mixField       = 2
    backMixField   = 3

    lineWidthField    = 4
    lineGeometryField = 5
    lineTypeField     = 6
    lineEndField      = 7
    lineJoinField     = 8

    areaSetField       = 4
    areaPatternField   = 5
    areaReferenceField = 6

    charSetField       = 4
    charModeField      = 5
    charBoxField       = 6
    charAngleField     = 7
    charShearField     = 8
    charDirectionField = 9
    charAlignmentField = 10
)

// gpiConvert converts guest points between supported coordinate spaces.
func (m *Machine) gpiConvert(p params) int {
    return m.convertPoints(p)
}

// gpiSetModelTransformMatrix combines the supplied model transform with the current
// matrix.
func (m *Machine) gpiSetModelTransformMatrix(p params) int {
    return m.spaceMatrix(&m.space(p[0]).model, true, p)
}

// gpiQueryModelTransformMatrix writes the requested prefix of the model matrix.
func (m *Machine) gpiQueryModelTransformMatrix(p params) int {
    return m.spaceMatrix(&m.space(p[0]).model, false, p)
}

// gpiSetDefaultViewMatrix changes the view of all segments without editing them.
func (m *Machine) gpiSetDefaultViewMatrix(p params) int {
    return m.spaceMatrix(&m.space(p[0]).defaultView, true, p)
}

// gpiQueryDefaultViewMatrix copies a prefix of the default viewing MATRIXLF.
func (m *Machine) gpiQueryDefaultViewMatrix(p params) int {
    return m.spaceMatrix(&m.space(p[0]).defaultView, false, p)
}

// gpiSetAttrs updates selected fields of one attribute bundle.
func (m *Machine) gpiSetAttrs(p params) int {
    return m.primitiveAttributes(true, p)
}

// gpiQueryAttrs writes selected fields and reports which use defaults.
func (m *Machine) gpiQueryAttrs(p params) int {
    return m.primitiveAttributes(false, p)
}

// gpiSetAttrMode records the requested preserve mode for graphics state.
func (m *Machine) gpiSetAttrMode(p params) int {
    const noPreserve = 1 // AM_NOPRESERVE follows AM_PRESERVE.

    if p[1] > noPreserve {
        return pmFalse
    }

    m.values[pair{p[0], psAttrMode}] = p[1]

    return pmTrue
}

// gpiQueryAttrMode returns the stored attribute preservation mode.
func (m *Machine) gpiQueryAttrMode(p params) int {
    return m.values[pair{p[0], psAttrMode}]
}

// gpiSetColor sets the foreground ink across drawing primitives.
func (m *Machine) gpiSetColor(p params) int {
    m.setPrimitive(p[0], allPrimitives, colorField, pair{int(int32(p[1]))}, false)

    return pmTrue
}

// gpiQueryColor returns the foreground ink, falling back to black.
func (m *Machine) gpiQueryColor(p params) int {
    if color, ok := m.inks[p[0]]; ok {
        return color
    }

    return clrBlack
}

// gpiSetBackColor sets the background color across drawing primitives.
func (m *Machine) gpiSetBackColor(p params) int {
    m.setPrimitive(p[0], allPrimitives, backColorField, pair{int(int32(p[1]))}, false)

    return pmTrue
}

// gpiQueryBackColor returns the selected background color.
func (m *Machine) gpiQueryBackColor(p params) int {
    return m.values[pair{p[0], psBackColor}]
}

// gpiQueryColorData writes the logical color table description.
func (m *Machine) gpiQueryColorData(p params) int {
    return m.colorData(p)
}

// gpiQueryRealColors returns device colors corresponding to the requested range.
func (m *Machine) gpiQueryRealColors(p params) int {
    return m.queryColors(true, p)
}

// gpiQueryLogColorTable copies entries from the selected logical table.
func (m *Machine) gpiQueryLogColorTable(p params) int {
    return m.queryColors(false, p)
}

// gpiCreateLogColorTable installs or resets the logical color mapping.
func (m *Machine) gpiCreateLogColorTable(p params) int {
    return m.loadColors(p)
}

// gpiQueryRGBColor resolves a signed color index to a packed RGB value.
func (m *Machine) gpiQueryRGBColor(p params) int {
    return m.resolveColor(p[0], int(int32(p[2])))
}

// gpiQueryColorIndex returns the direct color or nearest logical color index.
func (m *Machine) gpiQueryColorIndex(p params) int {
    table, format, _ := m.colorEntries(p[0])

    if format == directRGB {
        return p[2] & rgbMask
    }

    return closestIndex(table, p[2])
}

// gpiQueryPattern returns the selected fill pattern symbol.
func (m *Machine) gpiQueryPattern(p params) int {
    return m.values[pair{p[0], psPattern}]
}

// gpiSetPattern selects the fill pattern for area output.
func (m *Machine) gpiSetPattern(p params) int {
    m.setPrimitive(p[0], areaPrimitive, areaPatternField, pair{p[1]}, false)

    return pmTrue
}

// gpiSetPatternSet selects a registered pattern bitmap or restores the default.
func (m *Machine) gpiSetPatternSet(p params) int {
    if p[1] != defaultSetID && m.space(p[0]).bitmapIDs[p[1]] == nullHandle {
        return pmFalse
    }

    m.setPrimitive(p[0], areaPrimitive, areaSetField, pair{p[1]}, p[1] == defaultSetID)

    return pmTrue
}

// gpiSetPatternRefPoint sets the world origin used to align area patterns.
func (m *Machine) gpiSetPatternRefPoint(p params) int {
    if p[1] == nullPointer {
        return pmFalse
    }

    m.setPrimitive(p[0], areaPrimitive, areaReferenceField, m.gpiPoint(p[1]), false)

    return pmTrue
}

// gpiQueryPatternRefPoint writes the current pattern origin.
func (m *Machine) gpiQueryPatternRefPoint(p params) int {
    m.words(p[1], m.values[pair{p[0], psPatternX}], m.values[pair{p[0], psPatternY}])

    return pmTrue
}

// gpiQueryBackMix returns the background mixing mode.
func (m *Machine) gpiQueryBackMix(p params) int {
    return m.values[pair{p[0], psBackMix}]
}

// gpiQueryMix returns the foreground mixing mode.
func (m *Machine) gpiQueryMix(p params) int {
    return m.values[pair{p[0], psMix}]
}

// gpiSetLineType stores the line pattern.
func (m *Machine) gpiSetLineType(p params) int {
    m.setPrimitive(p[0], linePrimitive, lineTypeField, pair{p[1]}, false)

    return pmTrue
}

// gpiQueryLineType returns the selected line pattern.
func (m *Machine) gpiQueryLineType(p params) int {
    return m.values[pair{p[0], psLineType}]
}

// gpiSetLineEnd sets the cap for open line segments.
func (m *Machine) gpiSetLineEnd(p params) int {
    m.setPrimitive(p[0], linePrimitive, lineEndField, pair{p[1]}, false)

    return pmTrue
}

// gpiQueryLineEnd returns the line cap.
func (m *Machine) gpiQueryLineEnd(p params) int {
    return m.values[pair{p[0], psLineEnd}]
}

// gpiSetLineJoin selects the joining style for line segments.
func (m *Machine) gpiSetLineJoin(p params) int {
    m.setPrimitive(p[0], linePrimitive, lineJoinField, pair{p[1]}, false)

    return pmTrue
}

// gpiQueryLineJoin returns the line join style.
func (m *Machine) gpiQueryLineJoin(p params) int {
    return m.values[pair{p[0], psLineJoin}]
}

// gpiSetLineWidthGeom sets the geometric line width.
func (m *Machine) gpiSetLineWidthGeom(p params) int {
    m.setPrimitive(p[0], linePrimitive, lineGeometryField, pair{p[1]}, false)

    return pmTrue
}

// gpiQueryLineWidthGeom returns the geometric width in world units.
func (m *Machine) gpiQueryLineWidthGeom(p params) int {
    return m.values[pair{p[0], psLineWidthGeom}]
}

// gpiSetMix sets or resets foreground mixing for all primitives.
func (m *Machine) gpiSetMix(p params) int {
    m.setPrimitive(p[0], allPrimitives, mixField, pair{p[1]}, p[1] == defaultMix)

    return pmTrue
}

// gpiSetBackMix sets or resets background mixing for all primitives.
func (m *Machine) gpiSetBackMix(p params) int {
    m.setPrimitive(p[0], allPrimitives, backMixField, pair{p[1]}, p[1] == defaultMix)

    return pmTrue
}
