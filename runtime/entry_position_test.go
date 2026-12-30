package pm

import (
    "image"
    "math"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestEntryMarginCreation checks WinCreateWindow and DLGTEMPLATE. The
// editing area occupies one whole line even with a recessed border.
func TestEntryMarginCreation(t *testing.T) {
    const (
        outset = 4 // Half the virtual 8-pel cell width, a quarter of its 16-pel height.
        style  = wsVisible | entryMargin
        text   = "File.jpg"
        origin = 0 // Both creation fixtures start at the lower-left corner.
    )

    height := pmfont.Default.Metrics().Height()
    extent := pair{autoFieldWidth + 2 * outset, height + 2 * outset}

    for _, template := range []bool{false, true} {
        m := newAPIMachine(t)
        h := createAutoField(t, m, template, text, autoFieldWidth, height, style)
        c := m.controls[h]

        if c == nil || m.origins[h] != (pair{-outset, -outset}) || m.sizes[h] != extent ||
            (pair{c.W, c.H}) != extent {
            t.Fatalf("template %t field position %v, size %v", template, m.origins[h], m.sizes[h])
        }

        //a move-only proposal must preserve the outer dimensions
        requestPosition(t, m, h, outset, outset, unusedParam, unusedParam, swpMove)

        if m.origins[h] != (pair{origin, origin}) || m.sizes[h] != extent {
            t.Fatal("moving the editor changed its size or lost its margin")
        }
    }
}

// TestEntryMarginSubclass checks the dormant creation and subsequent
// placement of an editor through its saved PM class procedure.
func TestEntryMarginSubclass(t *testing.T) {
    const (
        single     = 1  // Exactly one field and one inactive text run.
        dormant    = 0  // The owner defers layout until after subclassing.
        outset     = 4  // ES_MARGIN on the virtual PM system cell.
        x          = 13 // Requested editable rectangle in parent-relative pels.
        y          = 9
        width      = 60
        height     = 14
        text       = "A.jpg"
        fractional = logicalDPI * 3 / 2 // Fractional host zoom.
        retina     = logicalDPI * 2     // Double-density display.
    )

    m := newCallbackMachine(t, nil)
    h := m.winCreateWindow(params{
        m.clientHWND, systemClassPrefix | wcEntryField, nullPointer, wsVisible | entryMargin,
        dormant, dormant, dormant, dormant, m.clientHWND, hwndTop, autoFieldID,
    })

    if h == nullHandle || m.sizes[h] != (pair{}) {
        t.Fatal("a zero-sized placeholder exposed an editor")
    }

    var original int

    delegate := func(m *Machine, p params) int {
        return m.invoke(original, p[0], p[1], p[2], p[3])
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "EntryObserver", call: delegate}}}
    original = m.winSubclassWindow(params{h, trapAddress(positionObserver)})

    requestPosition(t, m, h, x, y, width, height, positionPropose)

    if m.origins[h] != (pair{x - outset, y - outset}) ||
        m.sizes[h] != (pair{width + 2 * outset, height + 2 * outset}) {
        t.Fatalf("subclass gave position %v, size %v", m.origins[h], m.sizes[h])
    }

    m.titles[h] = text
    view := m.Canvas()

    if view == nil || len(view.Fields) != single || len(view.Runs) != single {
        t.Fatal("missing single-line field")
    }

    field, run := view.Fields[0], view.Runs[0]

    if run.Text != text || run.X != x || run.Y != view.Height - y - height || !run.clip.Empty() {
        t.Fatalf("clipped or displaced inactive text %+v", run)
    }

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        var editor EditorLayout

        if !editor.Update(m.Presentation, field, EditorDraft{Text: text}, dpi) {
            t.Fatalf("missing editor at %d dpi", dpi)
        }

        caret := editor.Caret().Add(image.Pt(textPixel(field.X, dpi), textPixel(field.Y, dpi)))

        if caret.Min != image.Pt(textPixel(run.X, dpi), textPixel(run.Y, dpi)) ||
            caret.Max.Y != textPixel(run.Y + height, dpi) {
            t.Fatalf("displaced or shortened caret %v at %d dpi", caret, dpi)
        }
    }

    requestPosition(t, m, h, x, y, width, height, positionPropose | positionSkip)

    if m.origins[h] != (pair{x, y}) || m.sizes[h] != (pair{width, height}) {
        t.Fatal("SWP_NOADJUST did not preserve the requested outer rectangle")
    }
}

// TestEntryMarginProposal guards against out-of-range SWP writes and
// verifies that a size-only request never alters the origin or live HWND.
func TestEntryMarginProposal(t *testing.T) {
    const (
        bothSides = 8                                         // Two four-pel margins in the virtual desktop cell.
        short     = rasterPage + page - swpBytes + dwordBytes // Truncated final DWORD.
    )

    m := newAPIMachine(t)
    h := createAutoField(t, m, false, autoFieldText, autoFieldWidth, autoFieldHeight, wsVisible | entryMargin)
    before := m.sizes[h]
    request := params{h, hwndTop, adjustOrigin, adjustOrigin, registryWidth, registryHeight, swpSize}

    m.writeSWP(rasterPage, request)

    if m.send(h, positionAdjust, rasterPage, unusedParam) != pmTrue {
        t.Fatal("stock field did not adjust the proposal")
    }

    want := request
    want[4] += bothSides
    want[5] += bothSides

    if got := swpRequest(m.read(rasterPage, swpBytes)); got != want || before != m.sizes[h] {
        t.Fatalf("got proposal %v, actual size %v", got, m.sizes[h])
    }

    request[4] = math.MaxInt32

    m.writeSWP(rasterPage, request)

    if m.send(h, positionAdjust, rasterPage, unusedParam) != pmFalse ||
        swpRequest(m.read(rasterPage, swpBytes)) != request ||
        m.send(h, positionAdjust, short, unusedParam) != pmFalse {
        t.Fatal("adjusted an overflowing or truncated proposal")
    }
}
