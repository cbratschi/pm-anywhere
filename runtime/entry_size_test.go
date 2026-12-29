package pm

import (
    "testing"

    "pmanywhere/internal/pmfont"
)

// The PM4 creation example supplies one ASCII name, an edit limit of 12
// characters and -1 on both axes. The lengths below are in PM pels unless
// the fixture explicitly converts a dimension to signed DLGTITEM units.
const (
    autoFieldID     = 133
    autoFieldStyle  = 0x0200 // ES_AUTOSIZE from PMWIN.H.
    autoFieldAxis   = -1
    autoFieldText   = "projects.xls"
    autoFieldLimit  = 12
    autoFieldWidth  = 72
    autoFieldHeight = 20
    autoFieldTitle  = rasterPage + entryDataBytes
)

// autoFieldDialog builds one signed DLGTITEM. A requested -1 stays a
// sentinel in the template, independently of the dialog-unit scale.
func autoFieldDialog(text string, width, height, style int) []byte {
    const (
        itemBytes   = 15 * wordBytes // PMWIN.H, including flStyle and both offsets.
        textLength  = 4 * wordBytes
        textOffset  = 5 * wordBytes
        widthOffset = 10 * wordBytes
    )

    items := []dialogItem{{Class: wcEntryField, ID: autoFieldID, Style: style}}
    b := registryDialog(items, wsVisible)
    item := b[templateHeader + itemBytes:]

    le.PutUint16(item[textLength:], uint16(len(text)))
    le.PutUint16(item[textOffset:], uint16(len(b)))

    for i, n := range []int{width, height} {
        if n != autoFieldAxis {
            n /= pixelsPerDialogUnit
        }

        le.PutUint16(item[widthOffset + i * wordBytes:], uint16(n))
    }

    b = append(b, text...)
    b = append(b, stringTerminator)

    le.PutUint16(b, uint16(len(b)))

    return b
}

// createAutoField exercises the two independent PM creation paths.
func createAutoField(t *testing.T, m *Machine, template bool, text string, width, height, style int) int {
    t.Helper()

    const origin = 0 // Parent-relative PM coordinates.

    if template {
        raw := autoFieldDialog(text, width, height, style)

        if !validDialogTemplate(raw) {
            t.Fatal("invalid entry template")
        }

        m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}
        root := m.loadDialog(params{hwndDesktop, hwndDesktop, nullPointer, nullHandle, registryDialogID})

        return m.winWindowFromID(params{root, autoFieldID})
    }

    m.write(autoFieldTitle, []byte(text + "\x00"))
    m.words(rasterPage, entryDataBytes | autoFieldLimit << wordBits, unusedParam)

    return m.winCreateWindow(params{
        m.clientHWND,
        systemClassPrefix | wcEntryField,
        autoFieldTitle,
        style,
        origin,
        origin,
        int(uint32(width)),
        int(uint32(height)),
        m.clientHWND,
        hwndTop,
        autoFieldID,
        rasterPage,
    })
}

// TestEntryAutoSize checks text width and system line height separately.
// Both the underlying HWND and the displayed control use the resulting size.
func TestEntryAutoSize(t *testing.T) {
    const style = wsVisible | autoFieldStyle

    metrics := pmfont.Default.Metrics()
    line := metrics.Height()
    advance := metrics.Width(autoFieldText)

    type trial struct {
        width, height int
        want          pair
    }

    cases := []trial{
        {autoFieldAxis, autoFieldAxis, pair{advance, line}},
        {autoFieldAxis, autoFieldHeight, pair{advance, autoFieldHeight}},
        {autoFieldWidth, autoFieldAxis, pair{autoFieldWidth, line}},
        {autoFieldWidth, autoFieldHeight, pair{autoFieldWidth, autoFieldHeight}},
    }

    for _, template := range []bool{false, true} {
        for _, c := range cases {
            m := newAPIMachine(t)
            h := createAutoField(t, m, template, autoFieldText, c.width, c.height, style)
            control := m.controls[h]

            if h == nullHandle || control == nil || m.titles[h] != autoFieldText {
                t.Fatal("failed to create the text field")
            }

            if m.sizes[h] != c.want || (pair{control.W, control.H}) != c.want {
                t.Errorf(
                    "template %t request %d by %d got %v, control %d by %d, want %v",
                    template,
                    c.width,
                    c.height,
                    m.sizes[h],
                    control.W,
                    control.H,
                    c.want,
                )
            }
        }
    }
}

// TestEntryAutoSizeOnce distinguishes proportional advances from a fixed
// character limit. Neither a new title nor a later font change resizes
// an existing field, and an explicit resize remains authoritative.
func TestEntryAutoSizeOnce(t *testing.T) {
    const (
        skip   = 0x0040 // SWP_NOADJUST isolates the requested size from any margin.
        narrow = "iiii"
        wide   = "WWWW"
        style  = wsVisible | autoFieldStyle | entryAutoScroll | entryMargin
    )

    for _, template := range []bool{false, true} {
        m := newAPIMachine(t)
        h := createAutoField(t, m, template, narrow, autoFieldAxis, autoFieldAxis, style)
        before := m.sizes[h]
        other := newAPIMachine(t)
        second := createAutoField(t, other, template, wide, autoFieldAxis, autoFieldAxis, style)

        if before[0] <= 0 || before[0] >= other.sizes[second][0] || before[1] <= 0 || before[1] != other.sizes[second][1] {
            t.Fatalf("proportional fields got %v and %v", before, other.sizes[second])
        }

        m.write(autoFieldTitle, []byte(wide + "\x00"))
        m.winSetWindowText(params{h, autoFieldTitle})
        m.setWindowFont(h, "16.Helv")

        if m.titles[h] != wide || m.sizes[h] != before {
            t.Fatal("title or font change resized the field")
        }

        m.winSetWindowPos(params{h, hwndTop, unusedParam, unusedParam, autoFieldWidth, autoFieldHeight, swpSize | skip})

        if m.sizes[h] != (pair{autoFieldWidth, autoFieldHeight}) {
            t.Fatal("explicit positioning did not supersede the initial text size")
        }
    }
}
