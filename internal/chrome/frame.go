package chrome

// Frame dimensions are in logical PM pixels. Warp 4 uses two outside
// rules and two face-colored pels on fixed and resizable frames alike.
// Floating palettes use half of the document inset.
const (
    FrameInset   = 4
    PaletteInset = 2
    CaptionCell  = 18
    ECSCell      = 24 // eComStation uses a larger caption control.
)

// ClientWidth and ClientHeight are the startup drawing area in logical PM
// pels. MinimumWidth and MinimumHeight retain the Seamless document defaults
// when the guest has not requested fixed bounds. These are host policy.
const (
    ClientWidth   = 640
    ClientHeight  = 420
    MinimumWidth  = 285
    MinimumHeight = 165
)

// FrameStyle describes the colors and control size used by a Seamless frame.
// The browser desktop also needs these values before the first guest starts.
type FrameStyle struct {
    Theme    string
    Face     string
    Active   string
    Inactive string
    Cell     int
}

// FrameStyles returns the ordered PM themes shared by Tk and the web package.
// Native mode delegates the title to its host. CandyBarZ paints a gradient.
func FrameStyles() []FrameStyle {
    const (
        warpFace = "#cccccc"
        inactive = "#777799"
    )

    return []FrameStyle{
        {"warp4", warpFace, "#210890", inactive, CaptionCell},
        {"warp3", warpFace, "#400080", warpFace, CaptionCell},
        {"ecs", "#d7d7d7", "#353692", "#838385", ECSCell},
        {"candybarz", warpFace, "#583995", inactive, CaptionCell},
        {"native", warpFace, "#195380", warpFace, CaptionCell},
    }
}
