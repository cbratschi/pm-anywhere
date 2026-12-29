package pm

import "pmanywhere/internal/pmfont"

// entryAutoSize applies to initial WC_ENTRYFIELD dimensions only. PMWIN.H
// defines the style. PM4 topics 1486 and 1495 reserve -1 for each axis.
const (
    entryAutoSize   = 0x0200 // ES_AUTOSIZE.
    entryMeasure    = -1
    entryDeviceUnit = 1 // WinCreateWindow already specifies PM pels.
)

// entryTextSize measures the initial editable area in logical pels. The
// system font supplies the text advance and one full line of height. Only
// explicit axes use the caller's scale. The edit limit is not a width.
func entryTextSize(text string, width, height, scale int) (int, int) {
    metrics := pmfont.Default.Metrics()

    if width == entryMeasure {
        width = metrics.Width(text)
    } else {
        width *= scale
    }

    if height == entryMeasure {
        height = metrics.Height()
    } else {
        height *= scale
    }

    return width, height
}
