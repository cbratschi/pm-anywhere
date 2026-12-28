package chrome

// Frame dimensions are in logical PM pixels. The resize grips cover the
// document border. Fixed dialogs expose it and floating palettes use half of it.
const (
    FrameInset   = 4
    PaletteInset = 2
    CaptionCell  = 18
    ECSCell      = 24 // eComStation uses a larger caption control.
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
