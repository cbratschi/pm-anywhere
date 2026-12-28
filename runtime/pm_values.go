package pm

// psBitmap and the other negative keys are internal slots in Presentation.values.
// They cannot collide with a guest window word offset, which arrives as a 32-bit unsigned value.
// SavePS and RestorePS copy the contiguous range between the pattern origin and the clip region.
const (
    psBitmap        = -10 // Bitmap selected into the presentation space.
    psClipRegion    = -11 // Current clipping region handle.
    psColorFormat   = -12 // Logical color table format.
    psLineType      = -13 // Line pattern from the line bundle.
    psTextAlignX    = -14 // Horizontal text alignment.
    psTextAlignY    = -15 // Vertical text alignment.
    psCharSet       = -16 // Selected logical font ID.
    psAttrMode      = -17 // Attribute mode retained across graphics resets.
    psVerticalText  = -18 // Nonzero for a vertical character direction.
    psMix           = -20 // Foreground mix mode.
    psBackMix       = -21 // Background mix mode.
    psPattern       = -23 // Area fill pattern symbol.
    psBackColor     = -24 // Background color index or RGB value.
    psLineEnd       = -25 // Line cap type.
    psLineJoin      = -26 // Line join type.
    psLineWidthGeom = -27 // Geometric line width in world units.
    psPatternX      = -28 // Pattern reference point, horizontal coordinate.
    psPatternY      = -29 // Pattern reference point, vertical coordinate.
)

// framePointer stores a WM_SETICON handle in a frame's private window data.
// A missing slot inherits the application icon. A cleared icon stays empty.
const (
    framePointer    = -42
    clearedIcon     = -1
    buttonDrawState = -43 // USERBUTTON.fsStateOld for the next BN_PAINT notification.
)

// scrollCorrection and the slider slots retain state outside the guest window data.
// The first four slider keys descend in SMA_* selector order.
const (
    scrollCorrection = -41  // A range correction has already been sent to the owner.
    sliderShaft      = -100 // Shaft dimensions and base for the four SMA_* selectors.
    sliderOffset     = -101 // Shaft position relative to the control.
    sliderArmSize    = -102 // Slider arm dimensions.
    sliderArmPos     = -103 // Slider arm position along the shaft.
    sliderScale1     = -104 // First scale from the slider control data.
    sliderScale2     = -105 // Second scale from the slider control data.
)

// helpAssociation and helpHookProc link guest help state to an owner or a message queue.
const (
    helpAssociation = -201 // Associated help instance handle.
    helpHookProc    = -202 // Guest entry point for the local HK_HELP hook.
)
