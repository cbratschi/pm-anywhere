package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"
)

// TestBrowserPreviewDisk checks the original File Browser's GpiFullArc.
// The inclusive center and radius must survive scaling on either host.
func TestBrowserPreviewDisk(t *testing.T) {
    const (
        radius   = 20 // FBROWSER.EXE places its icon inside a circle of this radius.
        center   = 25 // Inset of the center from the pane's upper and left edges.
        diameter = radius * 2 + 1
        blue     = 0x0000ff // CLR_BLUE on the standard logical palette.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    v := m.Browser()

    for _, mark := range v.Marks {
        if !mark.Disk {
            continue
        }

        if mark.W != diameter || mark.H != diameter || mark.RGB != blue ||
            mark.X + radius != v.TreeWidth + center || mark.Y + radius != center - 1 {
            t.Fatal("incorrect full arc", mark)
        }

        y := m.sizes[m.clientHWND][1] - center

        if m.markColor(m.clientHWND, center, y) != blue ||
            m.markColor(m.clientHWND, center - radius, y - radius) == blue {
            t.Fatal("circle changed destination color outside the arc")
        }

        return
    }

    t.Fatal("full arc was flattened to independent pixels")
}

// TestBrowserFormChecks compares the actual CBXML form paint before and
// after a click. A changed BM_QUERYCHECK alone cannot prove the X was drawn.
func TestBrowserFormChecks(t *testing.T) {
    const saveLastLink = 102 // Automatic checkbox in the General page.

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress("about:settings(general)"); err != nil {
        t.Fatal(err)
    }

    for _, item := range m.formItems() {
        if item.ID != saveLastLink || item.Class != wcButton {
            continue
        }

        if m.Disabled[item.Handle] {
            t.Fatal("active CBXML checkbox was disabled")
        }

        before := m.Browser().Marks
        checked := m.checks[item.Handle]
        x := item.X + item.H / 2
        y := m.sizes[m.clientHWND][1] - item.Y - item.H / 2

        if err := m.Click(x, y); err != nil {
            t.Fatal(err)
        }

        if m.checks[item.Handle] == checked || slices.Equal(before, m.Browser().Marks) {
            t.Fatal("CBXML checkbox did not change visible state")
        }

        return
    }

    t.Fatal("missing General page checkbox")
}

// TestBrowserScrollChildren exercises WC_SCROLLBARs created and replaced
// by the actual directory and text viewers on the same PM client.
func TestBrowserScrollChildren(t *testing.T) {
    const (
        files  = 82  // Force a second column offscreen.
        lines  = 80  // Force more than one page in the text viewer.
        width  = 512 // A narrow document pane in logical PM pixels.
        height = 234 // Keep arrows and a proportional thumb visible.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    for i := range files {
        if _, err := m.Drive.Put(fmt.Sprintf("FOLDER%02d.TXT", i), []byte("hello")); err != nil {
            t.Fatal(err)
        }
    }

    if _, err := m.Drive.Put("LONG.TXT", []byte(strings.Repeat("Line\r\n", lines))); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    checkScrollChild(t, m, wmHScroll)

    if err := m.EnterAddress("C:\\LONG.TXT"); err != nil {
        t.Fatal(err)
    }

    checkScrollChild(t, m, wmVScroll)

    if err := m.EnterAddress("C:\\"); err != nil {
        t.Fatal(err)
    }

    checkScrollChild(t, m, wmHScroll)
}

// checkScrollChild verifies a line press, repeat and complete thumb drag
// in the logical coordinates exported to the browser and desktop adapters.
func checkScrollChild(t *testing.T, m *Machine, message int) {
    t.Helper()

    const noModifiers = 0 // Plain primary-button gesture.

    view := m.Browser()
    box := view.Scroll
    target := m.fileBar()
    bar := target.bar

    if target.message != message || box.W <= 0 || box.H <= 0 ||
        len(view.ScrollMarks) == 0 || bar.length == 0 {
        t.Fatal("missing interactive document scrollbar", target)
    }

    for _, mark := range view.ScrollMarks {
        if mark.X < box.X || mark.Y < box.Y ||
            mark.X + mark.W > box.X + box.W || mark.Y + mark.H > box.Y + box.H {
            t.Fatal("scrollbar painted outside its window", mark, box)
        }
    }

    point := func(offset int) (int, int) {
        if message == wmHScroll {
            return box.X + offset, box.Y + box.H / 2
        }

        return box.X + box.W / 2, box.Y + offset
    }

    x, y := point(bar.height - bar.arrow / 2)

    if err := m.BeginDrag(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    first := m.fileBar().bar.position

    if first <= bar.position || m.Browser().ScrollDelay <= 0 {
        t.Fatal("arrow did not move the child or arm repeat", first, bar)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    bar = m.fileBar().bar

    if bar.position <= first || m.Browser().ScrollDelay != 0 {
        t.Fatal("repeat or release failed", bar)
    }

    x, y = point(bar.top + bar.length / 2)

    if err := m.BeginDrag(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    x, y = point(bar.height)

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    if last := m.fileBar().bar; last.position != last.last || m.thumbDrag != nil {
        t.Fatal("thumb did not reach the last position", last)
    }
}
