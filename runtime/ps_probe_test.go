package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// psProbePage holds PMPS readings as shown to the user, with whitespace
// normalized and no direct access to the runtime's presentation spaces.
type psProbePage []string

// readPSProbe clicks a real PM button and reads the resulting static controls.
func readPSProbe(t *testing.T, m *Machine, action string) psProbePage {
    t.Helper()
    clickTrace(t, m, action)

    const (
        firstRow = 310 // IdRows and RowCount in PMPS.PAS.
        rowCount = 15
    )

    v := m.Canvas()

    if v == nil || m.Busy() {
        t.Fatalf("PMPS did not return to its client after %s", action)
    }

    var page psProbePage

    for _, run := range v.Runs {
        id := m.windowID(run.Window)

        if id < firstRow || id >= firstRow + rowCount || run.Text == "" {
            continue
        }

        left, right := run.Font.Overhang()
        ink := left + run.Font.Metrics().Width(run.Text) + right

        if run.Width() < ink || run.Left() < 0 || run.Left() + ink > v.Width ||
            run.Y < 0 || run.Y + run.Font.Metrics().Height() > v.Height {
            t.Fatalf("clipped PMPS reading %q after %s", run.Text, action)
        }

        page = append(page, strings.Join(strings.Fields(run.Text), " "))
    }

    return page
}

// line finds a measurement by its visible label, independent of callback order.
func (p psProbePage) line(t *testing.T, label string) string {
    t.Helper()

    for _, line := range p {
        if strings.HasPrefix(line, label) {
            return line
        }
    }

    t.Fatalf("missing %q in PMPS readings %v", label, p)

    return ""
}

// state returns color, table, font and point without the transient PS handle.
func (p psProbePage) state(t *testing.T, label string) string {
    t.Helper()

    line := p.line(t, label)
    _, reading, _ := strings.Cut(line, " PS ")
    _, state, found := strings.Cut(reading, " C ")

    if !found || strings.Contains(state, "?") {
        t.Fatalf("incomplete PMPS attributes in %q", line)
    }

    return state
}

// checkPSProbeState compares a modified cached PS to simultaneous and later
// acquisitions, then exercises the private save stack around WinBeginPaint.
func checkPSProbeState(t *testing.T, m *Machine) {
    t.Helper()

    const (
        testRGB   = 0x345678 // TestRGB, FontID and FirstPoint in PMPS.PAS.
        selected  = " F 7 P 11,17"
        firstSave = "A set=1/1 save="
    )

    cache := readPSProbe(t, m, "Cache")
    initial := cache.state(t, "Get A ")
    modified := cache.state(t, "A set=1/1 ")
    rgb := fmt.Sprintf("%d T %d,", testRGB, directRGB)

    if !strings.Contains(initial, fmt.Sprintf(" T %d,", defaultColorTable)) ||
        !strings.HasPrefix(modified, rgb) || !strings.HasSuffix(modified, selected) ||
        cache.state(t, "A with B ") != modified || cache.state(t, "A again ") != modified {
        t.Fatalf("PMPS lost the selected RGB table, font or position in %v", cache)
    }

    for _, label := range []string{"Get B ", "Paint null ", "Get C "} {
        if cache.state(t, label) != initial {
            t.Fatalf("%s inherited a cached PS attribute in %v", label, cache)
        }
    }

    private := readPSProbe(t, m, "Private")
    first := private.state(t, firstSave)
    second := private.state(t, "B set=1/1 save=")
    before := private.state(t, "C set=1/1 ")
    inside := private.state(t, "Inside set=1/1 ")
    level, _, _ := strings.Cut(strings.TrimPrefix(private.line(t, firstSave), firstSave), " ")

    if first == second || inside == before || private.state(t, "After paint ") != before ||
        private.state(t, "Restore -1=1 ") != second || private.state(t, "Restore " + level + "=1 ") != first {
        t.Fatalf("private PS did not restore its saved states in %v", private)
    }
}

// box parses one successful WinGetClipPS request in target coordinates.
func (p psProbePage) box(t *testing.T, label string) image.Rectangle {
    t.Helper()

    line := p.line(t, label)
    _, corners, _ := strings.Cut(line, " box ")

    var (
        code int
        r    image.Rectangle
    )

    _, err := fmt.Sscanf(corners, "%d %d,%d to %d,%d", &code, &r.Min.X, &r.Min.Y, &r.Max.X, &r.Max.Y)

    if err != nil || (code != regionRectangle && code != regionComplex) ||
        r.Empty() || !strings.HasSuffix(line, " fill 1 rel 1") {
        t.Fatalf("invalid PMPS clipping result %q", line)
    }

    return r
}

// TestPSProbe drives the private PMANYWHERE_TEST_PMPS executable through
// UI28 and UI29. Compare the raw levels, palette sizes and exact band
// coverage separately on eCS.
func TestPSProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMPS")

    if m.Title() != "PM PS Probe 1.0" {
        t.Fatalf("unexpected PMPS title %q", m.Title())
    }

    checkPSProbeState(t, m)

    clip := readPSProbe(t, m, "Clip")
    plain, parent := clip.box(t, "1 Plain "), clip.box(t, "8 Parent ")
    up, down := clip.box(t, "5 Up "), clip.box(t, "6 Down ")

    for _, label := range []string{"2 All ", "3 Top ", "4 Bottom ", "7 Child "} {
        if !clip.box(t, label).In(plain) {
            t.Fatalf("band %s crossed the target in %v", label, clip)
        }
    }

    if plain == parent || !plain.In(parent) || up == down {
        t.Fatalf("missing parent or sibling clipping in %v", clip)
    }

    var left, target, marker, right int

    legend := clip.line(t, "Left ")
    _, err := fmt.Sscanf(legend, "Left %d target %d marker %d right %d", &left, &target, &marker, &right)

    if err != nil {
        t.Fatalf("invalid PMPS sibling legend %q", legend)
    }

    initial := fmt.Sprintf("Top to bottom %d %d %d %d", right, marker, target, left)
    swapped := fmt.Sprintf("Top to bottom %d %d %d %d", left, marker, target, right)
    reversed := readPSProbe(t, m, "Reverse")
    retry := readPSProbe(t, m, "Reverse")

    const moved = " Bottom=1 Top=1" // Both PMApp Z-order calls succeeded.

    if clip.line(t, "Top to bottom ") != initial ||
        reversed.line(t, "Top to bottom ") != swapped + moved ||
        retry.line(t, "Top to bottom ") != initial + moved ||
        reversed.box(t, "5 Up ") != down || reversed.box(t, "6 Down ") != up ||
        retry.box(t, "5 Up ") != up || retry.box(t, "6 Down ") != down {
        t.Fatalf("PMPS sibling order and clip bands diverged in %v and %v", reversed, retry)
    }

    if stale := readPSProbe(t, m, "Clear"); len(stale) != 0 {
        t.Fatalf("PMPS kept readings after Clear: %v", stale)
    }

    checkPSProbeState(t, m)
    clickTrace(t, m, "Close")
}
