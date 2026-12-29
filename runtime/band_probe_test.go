package pm

import (
    "fmt"
    "image"
    "slices"
    "strings"
    "testing"
)

// PMBAND.PAS builds the same nine controls under two independent owners.
// The upper strip ends immediately above the top of the PM client.
const (
    bandUpperBase  = 1000
    bandClientBase = 2000
    bandCheck      = 1
    bandRadioA     = 2
    bandRadioB     = 3
    bandRead       = 4
    bandCombo      = 5
    bandSpin       = 6
    bandEntry      = 7
    bandSlider     = 8
    bandList       = 9
    bandTopReport  = 401
    bandBodyReport = 403
    bandHeight     = 144
    bandWidth      = 610
    bandBodyHeight = 266
    bandFirstRead  = 1
    bandInitial    = 5  // Center of both numeric ranges.
    bandLast       = 10 // Rightmost slider increment.
    bandSuccess    = 0  // Normal guest exit.
)

// bandRow identifies one set of stock controls by parent window and ID base.
type bandRow struct {
    m              *Machine
    owner, base    int
    title, initial string
    report         int
    upper          bool
}

// newBandRow starts an isolated guest for one interaction. Capture or a
// dropped action in one case must not mask failures on other controls.
func newBandRow(t *testing.T, upper bool) bandRow {
    t.Helper()

    m := runControlSample(t, "PMANYWHERE_TEST_PMBAND")
    scene := readStripScene(t, m)
    strip := m.toolbarHandle()

    if m.Title() != "PM Frame Controls 1.0" || strip == nullHandle || scene.upper == nil ||
        scene.upper.Width != bandWidth || scene.upper.Height != bandHeight ||
        scene.body.Width != bandWidth || scene.body.Height != bandBodyHeight ||
        m.parents[strip] != m.frameHWND || m.parents[m.clientHWND] != m.frameHWND {
        t.Fatal("PMBAND did not create two distinct frame siblings")
    }

    if upper {
        return bandRow{m, strip, bandUpperBase, "Upper frame", "upper", bandTopReport, true}
    }

    return bandRow{m, m.clientHWND, bandClientBase, "Client", "client", bandBodyReport, false}
}

// view returns the same client or strip projection used in the two hosts.
func (r bandRow) view(t *testing.T) *ClientView {
    t.Helper()

    scene := readStripScene(t, r.m)

    if r.upper {
        if scene.upper == nil {
            t.Fatal("PMBAND lost the upper strip")
        }

        return scene.upper
    }

    return scene.body
}

// handle resolves the child of this particular row and verifies the owner.
func (r bandRow) handle(t *testing.T, offset int) int {
    t.Helper()

    h := r.m.children[pair{r.owner, r.base + offset}]

    if h == nullHandle || r.m.controlOwner(h) != r.owner {
        t.Fatalf("wrong owner or missing child %d", r.base + offset)
    }

    return h
}

// point translates a lower-left child coordinate to host client space.
// The first row has negative Y, even when the pointer is inside its HWND.
func (r bandRow) point(t *testing.T, offset, x, y int) image.Point {
    t.Helper()

    pos := r.m.origins[r.handle(t, offset)]
    bottom := r.m.sizes[r.owner][1]

    if r.upper {
        bottom -= bandHeight
    }

    return image.Pt(pos[0] + x, bottom - 1 - pos[1] - y)
}

// press uses the native and web adapter entry points for stock
// controls, including the separate pointer protocol above FID_CLIENT.
func (r bandRow) press(t *testing.T, at image.Point) {
    t.Helper()

    var err error

    if r.upper {
        err = r.m.BeginDrag(at.X, at.Y, noModifiers)
    } else {
        _, err = r.m.PressControl(at.X, at.Y, noModifiers)
    }

    if err != nil {
        t.Fatal(err)
    }
}

// release completes a press in client coordinates, even outside its origin.
func (r bandRow) release(t *testing.T, at image.Point) {
    t.Helper()

    var err error

    if r.upper {
        err = r.m.DragTo(at.X, at.Y, true)
    } else {
        err = r.m.Click(at.X, at.Y)
    }

    if err != nil || r.m.Busy() || r.m.Stopped() {
        t.Fatalf("PMBAND did not complete release at %v: %v", at, err)
    }
}

// move follows the same captured motion as the native and web adapters.
func (r bandRow) move(t *testing.T, at image.Point) {
    t.Helper()

    var err error

    if r.upper {
        err = r.m.DragTo(at.X, at.Y, false)
    } else {
        _, err = r.m.TrackControl(at.X, at.Y)
    }

    if err != nil {
        t.Fatal(err)
    }
}

// center locates the visible center of a checkbox or radio button.
func (r bandRow) center(t *testing.T, offset int) image.Point {
    t.Helper()

    size := r.m.sizes[r.handle(t, offset)]

    return r.point(t, offset, size[0] / 2, size[1] / 2)
}

// click presses and releases a choice without moving the pointer.
func (r bandRow) click(t *testing.T, offset int) {
    t.Helper()

    at := r.center(t, offset)

    r.press(t, at)
    r.release(t, at)
}

// read asks the original owner to query its children. Both owners put
// their results in the client so a single screenshot can compare them.
func (r bandRow) read(t *testing.T, local bool) string {
    t.Helper()

    switch {
        case !local:
            pressStripAction(t, r.m, "Read both")

        case r.upper:
            if err := r.m.ToolbarButton(r.handle(t, bandRead)); err != nil {
                t.Fatal(err)
            }

        default:
            pressStripAction(t, r.m, "Read client")
    }

    var lines [2]string

    for _, run := range readStripScene(t, r.m).body.Runs {
        row := r.m.windowID(run.Window) - r.report

        if row >= 0 && row < len(lines) {
            lines[row] = strings.Join(strings.Fields(run.Text), " ")
        }
    }

    result := strings.Join(lines[:], " ")

    t.Log(result)

    return result
}

// want compares the actual owner readback to the expected report.
func (r bandRow) want(t *testing.T, local bool, read int, choices, values string) {
    t.Helper()

    got := r.read(t, local)
    want := fmt.Sprintf("%s Read %d %s %s", r.title, read, choices, values)

    if got != want {
        t.Fatalf("PMBAND reported %q, want %q", got, want)
    }
}

// checkBandButtons exercises both radio choices and the independent check.
func checkBandButtons(t *testing.T, r bandRow) {
    values := fmt.Sprintf("Spin %d Slider %d Entry [%s] Focus ", bandInitial, bandInitial, r.initial)
    count := bandFirstRead

    r.click(t, bandCheck)
    r.want(t, false, count, "Check 1 A 1 B 0 Choice Red List Mercury", values + "Check")

    count++

    r.click(t, bandRadioB)
    r.want(t, false, count, "Check 1 A 0 B 1 Choice Red List Mercury", values + "B")

    count++

    r.click(t, bandRadioA)
    r.want(t, false, count, "Check 1 A 1 B 0 Choice Red List Mercury", values + "A")
}

// checkBandCancel releases a captured checkbox over an unchecked radio.
// Neither control may commit the drag, and the next click must still work.
func checkBandCancel(t *testing.T, r bandRow) {
    from := r.center(t, bandCheck)
    to := r.center(t, bandRadioB)

    r.press(t, from)
    r.move(t, to)
    r.release(t, to)

    if got := r.read(t, false); !strings.Contains(got, " Check 0 A 1 B 0 ") {
        t.Fatalf("choice drag from %v to %v changed state: %s", from, to, got)
    }

    r.click(t, bandRadioB)

    if got := r.read(t, false); !strings.Contains(got, " Check 0 A 0 B 1 ") {
        t.Fatalf("Radio B did not accept a new gesture: %s", got)
    }
}

// checkBandSpin verifies that the captured arrow cancels when released
// over its peer, then accepts a complete click in the upper triangle.
func checkBandSpin(t *testing.T, r bandRow) {
    const quadrant = 4 // Sample well inside each diagonal half.

    h := r.handle(t, bandSpin)
    item := r.m.controls[h].dialogItem
    height := r.m.spinHeight(item) - 2 * spinRim
    x := item.W - spinRim - spinArrowWidth
    up := r.point(t, bandSpin, x + spinArrowWidth / quadrant, spinRim + height - height / quadrant)
    down := r.point(t, bandSpin, x + spinArrowWidth - spinArrowWidth / quadrant, spinRim + height / quadrant)

    r.press(t, up)
    r.release(t, down)

    if s := r.read(t, false); !strings.Contains(s, " Spin 5 Slider 5 ") {
        t.Fatalf("release on the opposite arrow committed a spin: %s", s)
    }

    r.press(t, up)
    r.release(t, up)

    if s := r.read(t, false); !strings.Contains(s, " Spin 6 Slider 5 ") {
        t.Fatalf("spin arrow missed its HWND: %s", s)
    }
}

// checkBandSlider drags the arm beyond its shaft. The upper gesture
// crosses the client boundary before release and must stay captured.
func checkBandSlider(t *testing.T, r bandRow) {
    h := r.handle(t, bandSlider)
    layout := r.m.layoutSlider(r.m.controls[h].dialogItem)
    arm := layout.arm
    from := r.point(t, bandSlider, arm.Min.X + arm.Dx() / 2, arm.Min.Y + arm.Dy() / 2)
    to := from
    to.X += r.m.sizes[h][0]

    if r.upper {
        to.Y += bandHeight
    }

    r.press(t, from)
    r.move(t, to)
    r.release(t, to)

    if got := r.read(t, false); !strings.Contains(got, fmt.Sprintf(" Slider %d ", bandLast)) {
        t.Fatalf("captured slider failed from %v to %v: %s", from, to, got)
    }
}

// checkBandFields uses the host field projection and the guest's messages
// for selection, focus, editing and owner-driven redraw.
func checkBandFields(t *testing.T, r bandRow) {
    const (
        fields = 3 // Closed combo, plain entry and list box.
        green  = 1
        earth  = 2
        draft  = "edited"
    )

    view := r.view(t)
    data := make(map[int]FieldView)

    for _, field := range view.Fields {
        data[field.Handle] = field
    }

    combo := data[r.handle(t, bandCombo)]
    entry := data[r.handle(t, bandEntry)]
    list := data[r.handle(t, bandList)]

    if len(view.Fields) != fields || combo.List || !list.List || entry.Text != r.initial ||
        !slices.Equal(combo.Choices, []string{"Red", "Green", "Blue"}) ||
        !slices.Equal(list.Choices, []string{"Mercury", "Venus", "Earth"}) {
        t.Fatalf(
            "PMBAND %s fields %d, choices %v, list %v, entry %q",
            r.title,
            len(view.Fields),
            combo.Choices,
            list.Choices,
            entry.Text,
        )
    }

    if _, err := r.m.FocusField(combo.Handle); err != nil {
        t.Fatal(err)
    }

    if err := r.m.SetField(combo.Handle, combo.Choices[green], green); err != nil {
        t.Fatal(err)
    }

    if err := r.m.SelectListRow(list.Handle, earth, noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    editStripField(t, r.m, entry, draft)
    pressStripAction(t, r.m, "Redraw")

    r.want(
        t,
        true,
        bandFirstRead,
        "Check 0 A 1 B 0 Choice Green List Earth",
        "Spin 5 Slider 5 Entry [edited] Focus Entry",
    )
}

// TestBandProbe runs PMBAND.EXE with two sets of the same stock controls.
// Set PMANYWHERE_TEST_PMBAND to the private sample on native and WASM.
func TestBandProbe(t *testing.T) {
    probes := []struct {
        name string
        run  func(*testing.T, bandRow)
    }{
        {"Buttons", checkBandButtons},
        {"Cancel", checkBandCancel},
        {"Spin", checkBandSpin},
        {"Slider", checkBandSlider},
        {"Fields", checkBandFields},
    }

    for _, probe := range probes {
        for _, upper := range []bool{false, true} {
            name := "client"

            if upper {
                name = "upper"
            }

            t.Run(probe.name + "/" + name, func(t *testing.T) {
                row := newBandRow(t, upper)

                probe.run(t, row)
                pressStripAction(t, row.m, "Close")

                if !row.m.Stopped() || row.m.ExitCode != bandSuccess {
                    t.Fatalf("PMBAND exited with %d", row.m.ExitCode)
                }
            })
        }
    }
}
