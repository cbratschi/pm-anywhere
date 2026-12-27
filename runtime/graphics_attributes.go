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
