package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// PMPAGE.PAS displays six lines from IdLines onward and gives each page
// its own label and Target button. IDs are shared only across page windows.
const (
    sizingNotebook  = 101
    sizingBody      = 121
    sizingTarget    = 122
    sizingBookRow   = 301
    sizingPageRow   = 302
    sizingAutoRow   = 303
    sizingManualRow = 304
    sizingNoticeRow = 305
    sizingOrderRow  = 306
)

// sizingState predicts the observations made by the original program.
// Events use the three letters in the legend at the bottom of its window.
type sizingState struct {
    manual                 bool
    offset                 image.Point
    notices                int
    autoSizes, manualSizes int
    autoHits, manualHits   int
    events                 string
}

// sizingBounds formats a lower-left PM rectangle like the guest.
func sizingBounds(r image.Rectangle) string {
    return fmt.Sprintf("(%d,%d) %d x %d", r.Min.X, r.Min.Y, r.Dx(), r.Dy())
}

// sizingWindow returns a page's actual rectangle in notebook coordinates.
func sizingWindow(m *Machine, h int) image.Rectangle {
    at, dimensions := m.origins[h], m.sizes[h]

    return image.Rectangle{Max: image.Pt(dimensions[0], dimensions[1])}.Add(image.Pt(at[0], at[1]))
}

// check compares the visible Pascal readout to the underlying HWNDs. Only
// the Target label may be clipped. Return its exported button hit rectangle
// so the test can press both sides of a partially clipped button.
func (state sizingState) check(t *testing.T, m *Machine, book *notebook) image.Rectangle {
    t.Helper()

    view := m.Canvas()

    if view == nil || m.Stopped() || m.Busy() {
        t.Fatal("PMPAGE has no settled client")
    }

    rows := make(map[int]string)
    client := image.Rectangle{Max: image.Pt(view.Width, view.Height)}

    var target image.Rectangle

    for _, run := range view.Runs {
        id := m.windowID(run.Window)

        if id != sizingBody && id != sizingTarget && (id < sizingBookRow || id > sizingOrderRow) {
            continue
        }

        if _, duplicate := rows[id]; duplicate {
            t.Fatalf("PMPAGE painted two labels with ID %d", id)
        }

        rows[id] = strings.Join(strings.Fields(run.Text), " ")
        at := image.Pt(run.Left(), run.Y)
        bounds := image.Rectangle{Min: at, Max: at.Add(image.Pt(run.Width(), run.Font.Metrics().Height()))}

        if !bounds.In(client) {
            t.Fatalf("PMPAGE label %d is outside the client at %v", id, bounds)
        }

        if id == sizingTarget {
            target = bounds

            continue
        }

        left, right := run.Font.Overhang()

        if run.Width() < left + run.Font.Metrics().Width(run.Text) + right {
            t.Fatalf("clipped report line %d (%q)", id, run.Text)
        }
    }

    caption, body := "Automatic", "Automatic sizing"

    if state.manual {
        caption, body = "Manual", "Use Fit manual to resize"
    }

    outer := m.clientRect(book.handle)
    automatic := sizingWindow(m, book.pages[0].window)
    manual := sizingWindow(m, book.pages[1].window)
    id, code, hwnd := unusedParam, unusedParam, nullHandle

    if state.notices > 0 {
        id, code, hwnd = sizingNotebook, bknNewPageSize, book.handle
    }

    pageSize := sizingBounds(automatic.Add(state.offset))
    bookSize := sizingBounds(outer.Add(state.offset))
    autoSize := sizingBounds(automatic)
    manualSize := sizingBounds(manual)
    want := map[int]string{
        sizingBody:      body,
        sizingBookRow:   fmt.Sprintf("Top %s Book %d x %d HWND %d", caption, outer.Dx(), outer.Dy(), book.handle),
        sizingPageRow:   "Page " + pageSize + " Back " + bookSize,
        sizingAutoRow:   fmt.Sprintf("Automatic %s WM_SIZE %d Hits %d", autoSize, state.autoSizes, state.autoHits),
        sizingManualRow: fmt.Sprintf("Manual %s WM_SIZE %d Hits %d", manualSize, state.manualSizes, state.manualHits),
        sizingNoticeRow: fmt.Sprintf("BKN_NEWPAGESIZE %d ID %d Code %d mp2 %d", state.notices, id, code, hwnd),
        sizingOrderRow:  "Order [" + state.events + "] N notice A auto size M manual size",
    }

    for line, text := range want {
        if rows[line] != text {
            t.Fatalf("PMPAGE line %d is %q, want %q", line, rows[line], text)
        }
    }

    //the manual page can leave a narrow edge of the button with no text
    box := sizingWindow(m, book.handle)
    panel := image.Rect(box.Min.X, view.Height - box.Max.Y, box.Max.X, view.Height - box.Min.Y)

    var hit image.Rectangle

    for _, button := range view.Buttons {
        r := button.bounds()

        if !r.Overlaps(panel) {
            continue
        }

        if !r.In(panel) || !hit.Empty() {
            t.Fatalf("unexpected button %v on panel %v with prior hit area %v", r, panel, hit)
        }

        hit = r
    }

    if !target.Empty() && (!target.In(hit) || rows[sizingTarget] != "Target") {
        t.Fatalf("Target caption %v is outside the exported button %v", target, hit)
    }

    t.Logf(
        "%s | %s | %s | %s | %s | %s | Target %v | Hit %v",
        rows[sizingBookRow],
        rows[sizingPageRow],
        rows[sizingAutoRow],
        rows[sizingManualRow],
        rows[sizingNoticeRow],
        rows[sizingOrderRow],
        target,
        hit,
    )

    return hit
}

// TestNotebookSizingDemo drives the optional PMPAGE.EXE through the same
// client coordinates on both engines. Set PMANYWHERE_TEST_PMPAGE to its path.
func TestNotebookSizingDemo(t *testing.T) {
    const (
        pages        = 2
        initialSizes = 1   // Initial automatic association and one manual fit.
        offsetX      = -32 // Signed input to the Offset action in PMPAGE.PAS.
        offsetY      = 17
        success      = 0 // Guest returned normally.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMPAGE")
    book := m.books[m.children[pair{m.clientHWND, sizingNotebook}]]

    if m.Title() != "PM Page Sizing 1.0" || book == nil || len(book.pages) != pages {
        t.Fatal("missing PMPAGE notebook or page")
    }

    auto, manual := book.pages[0].window, book.pages[1].window
    wide := sizingWindow(m, auto)
    state := sizingState{autoSizes: initialSizes, manualSizes: initialSizes, events: "AM"}
    full := state.check(t, m, book)

    if wide.Empty() || sizingWindow(m, manual) != wide || full.Empty() {
        t.Fatal("the two page windows did not start at the same size")
    }

    clickTrace(t, m, "Offset")

    state.offset = image.Pt(offsetX, offsetY)

    state.check(t, m, book)
    clickTrace(t, m, "Read")

    state.offset = image.Point{}

    state.check(t, m, book)
    clickTrace(t, m, "Target")

    state.autoHits++

    state.check(t, m, book)
    clickTrace(t, m, "Edge")

    state.notices++
    state.autoSizes++

    state.events = "NA"
    edge := state.check(t, m, book)

    if edge.Empty() || edge.Min != full.Min || edge.Dx() != full.Dx() / 2 ||
        edge.Dy() != full.Dy() || sizingWindow(m, manual) != wide {
        t.Fatalf("Edge did not clip half the button from %v to %v", full, edge)
    }

    //the right edge is exclusive, and still lies inside the original button
    if err := m.Click(edge.Max.X, edge.Min.Y + edge.Dy() / 2); err != nil {
        t.Fatal(err)
    }

    clickTrace(t, m, "Read")
    state.check(t, m, book)
    clickTrace(t, m, "Target")

    state.autoHits++

    state.check(t, m, book)

    //the same width and height must not produce another size notification
    clickTrace(t, m, "Edge")

    state.events = ""

    state.check(t, m, book)
    clickTrace(t, m, "Narrow")

    state.notices++
    state.autoSizes++

    state.events = "NA"

    narrow := sizingWindow(m, auto)

    if narrow.Dx() >= wide.Dx() || narrow.Dy() >= wide.Dy() || sizingWindow(m, manual) != wide ||
        !state.check(t, m, book).Empty() {
        t.Fatal("Narrow did not hide Target while preserving the manual page")
    }

    if err := m.Click(full.Min.X + full.Dx() / 2, full.Min.Y + full.Dy() / 2); err != nil {
        t.Fatal(err)
    }

    clickTrace(t, m, "Read")
    state.check(t, m, book)
    clickTrace(t, m, "Manual")

    state.manual = true

    state.check(t, m, book)
    clickTrace(t, m, "Fit manual")

    state.manualSizes++

    state.events = "M"

    if sizingWindow(m, manual) != narrow || !state.check(t, m, book).Empty() {
        t.Fatal("Fit manual failed to clip the manual Target")
    }

    clickTrace(t, m, "Wide")

    state.notices++
    state.autoSizes++

    state.events = "NA"

    if sizingWindow(m, auto) != wide || sizingWindow(m, manual) != narrow || !state.check(t, m, book).Empty() {
        t.Fatal("Wide failed to resize the inactive automatic page alone")
    }

    clickTrace(t, m, "Fit manual")

    state.manualSizes++

    state.events = "M"

    if sizingWindow(m, manual) != wide || state.check(t, m, book) != full {
        t.Fatal("Fit manual failed to restore the visible Target")
    }

    clickTrace(t, m, "Target")

    state.manualHits++

    state.check(t, m, book)
    clickTrace(t, m, "Automatic")

    state.manual = false

    state.check(t, m, book)
    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatalf("PMPAGE exited with %d", m.ExitCode)
    }
}
