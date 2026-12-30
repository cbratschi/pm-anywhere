package pm

import (
    "bytes"
    "image"
    "strings"
    "testing"
    "unicode/utf8"

    "pmanywhere/internal/pmfont"
)

// editorFixture uses offset edges at fractional zoom and a real PM control
// registration. Only the hosts use EditorLayout. The guest remains idle.
func editorFixture(class, style int, face pmfont.Face) (*Presentation, FieldView) {
    const (
        offsetX = 7 // Odd PM origins exercise half-point backing coordinates.
        offsetY = 5
        width   = 270 // Fits the test phrase in all selected fonts.
        height  = 24  // Room for the entry bevel and line.
        rows    = 4   // Include a final empty row after a hard line break.
    )

    p := newPresentation()
    handle := p.next()
    field := FieldView{
        ControlBox: ControlBox{X: offsetX, Y: offsetY, W: width, H: height},
        Handle:     handle,
        Multiline:  class == wcMLE,
        Limit:      maxMLEBytes,
    }

    if field.Multiline {
        field.H = rows * face.Metrics().Height() + 2 * mleInsetY
    }

    p.parents[handle] = p.clientHWND
    p.fonts[pair{p.clientHWND, 0}] = face

    p.registerControl(dialogItem{Handle: handle, Class: class, Style: style | wsVisible}, p.clientHWND)

    return p, field
}

// TestEditorCells checks Unicode to CP850, hard breaks, tabs, alignment
// and caret-to-pointer round trips at normal and higher display densities.
func TestEditorCells(t *testing.T) {
    const (
        single     = "Élan, A.V. iiii WWW + 42"
        block      = "C:\\PHOTOS\\JULIA.BMP\nÉlan\nA.V. iiii WWW + 42\tend\n"
        large      = 15 // A larger PM strike at 150% occupies fractional host points.
        base       = 12 // Regular PM screen size in logical pels.
        fractional = logicalDPI * 3 / 2
        retina     = logicalDPI * 2
    )

    fonts := []pmfont.Face{
        pmfont.Default,
        pmfont.Caption,
        {Name: "WarpSans", Em: large},
        {Name: "Helv", Em: base},
        {Name: "Courier", Em: base, Mono: true},
    }
    cases := []struct {
        class, style int
        text         string
    }{
        {wcEntryField, entryMargin, single},
        {wcEntryField, entryCenter, single},
        {wcEntryField, entryRight, single},
        {wcMLE, mlsScrollbars, block},
    }

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        for _, face := range fonts {
            for _, sample := range cases {
                p, field := editorFixture(sample.class, sample.style, face)
                draft := EditorDraft{Text: sample.text}

                var e EditorLayout

                for offset := 0; offset <= utf8.RuneCountInString(sample.text); offset++ {
                    draft.Action = "type"
                    draft.Anchor, draft.Cursor = offset, offset

                    if !e.Update(p, field, draft, dpi) || e.face != face || e.Caret().Empty() {
                        t.Fatalf("no caret for %s at %d dpi, character %d", face.Name, dpi, offset)
                    }

                    caret := e.Caret()
                    draft.Action = "pointer"
                    draft.Point = image.Pt(caret.Min.X, caret.Min.Y + caret.Dy() / 2)

                    if !e.Update(p, field, draft, dpi) || e.Anchor != offset || e.Cursor != offset || e.Dirty {
                        t.Fatalf("pointer hit %d:%d instead of %d for %s at %d dpi", e.Anchor, e.Cursor, offset, face.Name, dpi)
                    }
                }
            }
        }
    }
}

// TestEntryNoMargin uses a plain WC_ENTRYFIELD inside a frame drawn by
// its owner. The entire surface belongs to the text and the active editor.
func TestEntryNoMargin(t *testing.T) {
    const (
        title      = "A wide title"
        fractional = logicalDPI * 3 / 2 // 150 percent host scale.
        oneRun     = 1
    )

    p, field := editorFixture(wcEntryField, entryAutoScroll, pmfont.Default)
    p.titles[field.Handle] = title

    view := ClientView{Width: field.X + field.W, Height: field.Y + field.H}
    item := dialogItem{
        Handle: field.Handle,
        Class:  wcEntryField,
        Style:  entryAutoScroll | wsVisible,
        X:      field.X,
        W:      field.W,
        H:      field.H,
    }

    p.drawItem(&view, item)

    if len(view.Runs) != oneRun || view.Runs[0].X != field.X {
        t.Fatalf("borderless caption moved from the field origin: %+v", view.Runs)
    }

    for _, dpi := range []int{logicalDPI, fractional, fractional * 2} {
        var editor EditorLayout

        if !editor.Update(p, field, EditorDraft{Text: title}, dpi) {
            t.Fatalf("could not activate borderless field at %d dpi", dpi)
        }

        left, top := textPixel(field.X, dpi), textPixel(field.Y, dpi)
        right, bottom := textPixel(field.X + field.W, dpi), textPixel(field.Y + field.H, dpi)
        want := image.Rect(left, top, right, bottom)
        origin := want.Min

        if editor.Interior() != want.Sub(origin) || editor.Caret().Min.X != want.Sub(origin).Min.X {
            t.Fatalf("unexpected active margin at %d dpi: %v, caret %v", dpi, editor.Interior(), editor.Caret())
        }

        layer := view.ControlLayer(dpi)
        paper := layer.RGBAAt(left + want.Dx() / 2, top + want.Dy() / 2)

        for y := top; y < bottom; y++ {
            for x := left; x < right; x++ {
                if layer.RGBAAt(x, y) != paper {
                    t.Fatalf("unexpected inner border at %d,%d in %d dpi", x, y, dpi)
                }
            }
        }
    }
}

// TestEditorShortClip ensures an inactive short entry never leaves text on
// the bevel after the active field is erased. Compare covered rows against
// the original strip at an odd logical origin to catch baseline shifts.
func TestEditorShortClip(t *testing.T) {
    const (
        text         = "Élan ypq"
        fractional   = logicalDPI * 3 / 2
        retina       = logicalDPI * 2
        zoomedRetina = fractional * 2
    )

    var painter pmfont.Painter

    for _, style := range []int{0, entryMargin} {
        p, field := editorFixture(wcEntryField, style, pmfont.Default)
        p.titles[field.Handle] = text
        field.H = pmfont.Default.Metrics().Height()

        view := ClientView{Width: field.X + field.W, Height: field.Y + field.H}
        item := dialogItem{
            Handle: field.Handle,
            Class:  wcEntryField,
            Style:  style | wsVisible,
            X:      field.X,
            W:      field.W,
            H:      field.H,
        }

        p.drawItem(&view, item)

        if len(view.Runs) != 1 || view.Runs[0].Y != field.Y {
            t.Fatalf("missing or displaced entry text %+v", view.Runs)
        }

        run := view.Runs[0]

        for _, dpi := range []int{logicalDPI, fractional, retina, zoomedRetina} {
            var editor EditorLayout

            remaining := TextPixelBudget
            strip, ok := run.Strip(dpi, &remaining)

            if !ok || !editor.Update(p, field, EditorDraft{Text: text}, dpi) {
                t.Fatalf("no field strip at %d dpi", dpi)
            }

            interior := editor.Interior()
            clipped := strip.Draw(&painter)
            whole := painter.Draw(run.Font, text, run.RGB(), dpi, run.Width())

            for row := range whole.Rect.Dy() {
                from := row * whole.Stride
                to := from + whole.Stride

                if row < interior.Min.Y || row >= interior.Max.Y {
                    clear(whole.Pix[from:to])
                }
            }

            if !bytes.Equal(clipped.Pix, whole.Pix) {
                t.Fatalf("field style %d overpainted the rim or moved text at %d dpi", style, dpi)
            }
        }
    }
}

// TestEditorSelection preserves the original glyph mask across a selection.
// A reverse selection and a forward one must produce identical pixels.
func TestEditorSelection(t *testing.T) {
    const (
        text  = "Élan AV à Zürich"
        start = 2 // The test includes an accented CP850 character after the selection.
        end   = 7
        dpi   = logicalDPI * 3 / 2
        green = 0x008000 // Custom PP_HILITEBACKGROUNDCOLOR.
    )

    p, field := editorFixture(wcEntryField, entryMargin, pmfont.Default)
    p.windows.parameters = map[pair][]byte{
        {p.clientHWND, ppBackgroundColorIndex}:  le.AppendUint32(nil, clrDarkGray),
        {field.Handle, ppHiliteBackgroundColor}: le.AppendUint32(nil, green),
    }

    var e EditorLayout
    var painter pmfont.Painter

    render := func(anchor, cursor int) *image.RGBA {
        t.Helper()

        draft := EditorDraft{Text: text, Anchor: anchor, Cursor: cursor, Action: "type"}

        if !e.Update(p, field, draft, dpi) || e.colors.selectedPaper != green ||
            e.colors.paper != pmColor(clrWhite) {
            t.Fatal("presentation parameters were not resolved")
        }

        layer := e.Draw(&painter)

        if layer == nil {
            t.Fatal("empty glyph strip")
        }

        return layer
    }

    plain := render(start, start)
    selected := render(start, end)
    reverse := render(end, start)

    if !bytes.Equal(selected.Pix, reverse.Pix) || !e.Caret().Empty() {
        t.Fatal("selection direction changed the text layer")
    }

    mark := e.selection(e.row, start, end).Sub(e.Interior().Min)
    highlighted := false

    for y := range plain.Rect.Dy() {
        for x := range plain.Rect.Dx() {
            pixel := selected.RGBAAt(x, y)

            if image.Pt(x, y).In(mark) {
                highlighted = highlighted || pixel == rasterColor(green)
            } else if pixel != plain.RGBAAt(x, y) {
                t.Fatalf("selection moved another glyph at %d,%d", x, y)
            }
        }
    }

    if !highlighted {
        t.Fatal("no selected background")
    }

    if e.Update(p, field, EditorDraft{Text: "\u2603"}, dpi) || e.text != text ||
        p.titles[field.Handle] != "" || p.focus == field.Handle {
        t.Fatal("unrepresentable composition changed PM state or draft")
    }
}

// TestEditorNavigation checks preferred columns, word selection, Shift
// extension, soft-wrap affinity and the independent PM scrollbar viewport.
func TestEditorNavigation(t *testing.T) {
    const (
        phrase = "Élan in Zürich"
        narrow = "i"
        first  = 6 // After the first two words.
        dpi    = logicalDPI * 3 / 2
        pages  = 3 // Enough lines to scroll beyond a screenful.
    )

    p, field := editorFixture(wcMLE, mlsScrollbars, pmfont.Default)
    draft := EditorDraft{
        Text:   strings.Repeat(phrase + "\n" + narrow + "\n", pages),
        Anchor: first, Cursor: first,
    }

    var e EditorLayout

    field.Text = draft.Text

    step := func(action string) {
        t.Helper()

        draft.Action = action

        if !e.Update(p, field, draft, dpi) {
            t.Fatalf("could not apply %q", action)
        }

        draft.Anchor, draft.Cursor = e.Anchor, e.Cursor
    }

    step("focus")

    if !e.SharesText(field) {
        t.Fatal("an untouched field must retain its original text")
    }

    step("down")

    width := utf8.RuneCountInString(phrase)

    if e.Cursor != width + 1 + len(narrow) {
        t.Fatal("cursor should stop at the short row end")
    }

    draft.Extend = true

    step("down")

    if e.Cursor != width + len(narrow) + 2 + first || e.Anchor != width + 1 + len(narrow) {
        t.Fatal("vertical movement lost preferred column or selection anchor")
    }

    draft.Extend = false
    draft.Point = e.Interior().Min

    step("word")

    if e.Anchor != 0 || e.Cursor != utf8.RuneCountInString("Élan") {
        t.Fatal("word selection cut a CP850 letter")
    }

    if e.SharesText(field) {
        t.Fatal("a selection needs its own highlight and text")
    }

    step("pageDown")

    if e.top == 0 || e.Caret().Empty() || e.SharesText(field) {
        t.Fatal("page down left caret off screen")
    }

    field.Viewport = &TextViewport{Width: field.W, Height: field.H}

    step("refresh")

    if e.top != 0 || !e.Caret().Empty() || !e.SharesText(field) {
        t.Fatal("manual scroll should keep the original insertion point off screen")
    }

    before := field
    before.Text = narrow

    if e.SharesText(before) {
        t.Fatal("a draft cannot reuse glyphs of a different value")
    }

    step("end")

    visible := e.Caret()

    step("refresh")

    if visible.Empty() || e.Caret() != visible {
        t.Fatal("an unchanged guest viewport hid the local caret")
    }

    p.controls[field.Handle].Style |= mlsWordWrap
    field.Viewport.Width = e.rows.metrics.Width("Élan ") + 2 * mleInsetX
    draft.Anchor, draft.Cursor = 0, 0

    step("end")

    if e.row != 0 || e.Cursor != e.hosts[1] || e.Caret().Empty() {
        t.Fatal("End jumped to the start of the following visual row")
    }

    step("home")

    if e.Cursor != 0 || e.row != 0 {
        t.Fatal("Home lost the visual line at the soft break")
    }
}

// TestEditorLargeLine limits active storage to a sparse index and a visible
// text strip, even at the end of the largest supported guest document.
func TestEditorLargeLine(t *testing.T) {
    p, field := editorFixture(wcMLE, mlsScrollbars, pmfont.Default)
    draft := EditorDraft{
        Text:   strings.Repeat("W", maxMLEBytes),
        Anchor: maxMLEBytes, Cursor: maxMLEBytes,
        Action: "type",
    }

    var e EditorLayout
    var painter pmfont.Painter

    field.Text = draft.Text

    if !e.Update(p, field, draft, logicalDPI) || e.left == 0 || e.Caret().Empty() || e.SharesText(field) {
        t.Fatal("long line did not reveal the caret")
    }

    run, _ := e.visibleRun(e.row)
    layer := e.Draw(&painter)

    if len(e.table[e.row]) > maxMLEBytes / editorStride + 1 || len(run.Text) > field.W ||
        layer == nil || layer.Rect.Dx() > field.W || layer.Rect.Dy() > field.H {
        t.Fatal("long line escaped the visible strip or advance checkpoint budget")
    }

    previous := e.rows
    draft.Action = "pointer"
    draft.Point = e.Caret().Min

    if !e.Update(p, field, draft, logicalDPI) || e.Cursor != maxMLEBytes || e.rows != previous || e.Dirty {
        t.Fatal("pointer movement rescanned or repainted the entire document")
    }

    field.W = maxSurfaceAxis + 1

    if e.Update(p, field, draft, logicalDPI) {
        t.Fatal("oversized editor was accepted")
    }
}

// TestEntryEndCaret checks the trailing insertion point in a borderless
// field. The glyph advance and the distance between rounded field edges
// can differ by one device pixel at fractional zoom.
func TestEntryEndCaret(t *testing.T) {
    const (
        text       = "projects.xls" // The standard PM entry example has an odd advance.
        overflow   = "folder/" + text
        oddOrigin  = 7 // Test both phases of the half-device-pixel boundary.
        fractional = logicalDPI * 3 / 2
        retina     = logicalDPI * 2
    )

    width := pmfont.Default.Metrics().Width(text)

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        for _, origin := range []int{oddOrigin, oddOrigin + 1} {
            for _, alignment := range []int{entryAutoScroll, entryAutoScroll | entryRight} {
                p, field := editorFixture(wcEntryField, alignment, pmfont.Default)
                field.X, field.W = origin, width

                if alignment & entryRight != 0 {
                    //the first glyph starts one pel inside a wider field
                    field.W++
                }

                var layout EditorLayout

                hidden := EditorDraft{
                    Text:   overflow,
                    Anchor: len(overflow),
                    Cursor: len(overflow),
                    Action: "focus",
                }

                if !layout.Update(p, field, hidden, dpi) || !layout.Caret().Empty() {
                    t.Fatal("an offscreen cursor appeared at the edge")
                }

                for _, value := range []string{text, overflow} {
                    draft := EditorDraft{Text: value, Action: "end"}

                    if !layout.Update(p, field, draft, dpi) {
                        t.Fatal("missing editor")
                    }

                    area, caret := layout.Interior(), layout.Caret()

                    if caret.Empty() || caret.Max.X != area.Max.X || caret.Dx() != textPixel(editorCaret, dpi) {
                        t.Errorf("x=%d dpi=%d text=%q: caret %v in %v", origin, dpi, value, caret, area)
                    }
                }
            }
        }
    }
}
