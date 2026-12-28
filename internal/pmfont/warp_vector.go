package pmfont

// warpEm and the related field indices identify FOCA metrics in PMAFONT1.
// Logical metrics and contours share the same resolution, weight and baseline.
const (
    warpEm           = 2
    warpAscent       = 4
    warpDescent      = 5
    warpAverage      = 10
    warpMaximum      = 11
    warpHeight       = 13
    warpWeight       = 17
    warpUnderline    = 41
    warpBold         = 7
    warpSmallEm      = 12 // Nine points at 96 dpi.
    warpLargeEm      = 15 // Nine points at 120 dpi.
    warpStrikes      = 2  // Screen sizes per weight.
    warpFamily       = "WarpSans"
    warpDisplay      = "PM WarpSans" // Private family names avoid collisions with installed fonts.
    warpDisplayLarge = warpDisplay + " Large"
)
