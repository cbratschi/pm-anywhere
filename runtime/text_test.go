package pm

import (
    "os"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestOpaqueTextRefresh replays a progress display that updates rows without
// WinBeginPaint. Older text must disappear even after hundreds of refreshes.
func TestOpaqueTextRefresh(t *testing.T) {
    const (
        rect  = rasterPage
        text  = rasterPage + 16
        erase = 0x8000
    )

    m := newRasterMachine(t, 640, 457)
    h := m.clientHWND
    other := m.next()
    m.sizes[other] = m.sizes[h]

    m.words(rect, 21, 381, 640, 400)
    m.putText(text, "Old", 64)
    m.pmAPI("WinDrawText", params{other, 3, text, rect, 6, -1, erase})
    m.pmAPI("WinDrawText", params{h, 3, text, rect, 6, -1, erase})

    m.words(rect, 21, 400, 640, 419)
    m.pmAPI("WinDrawText", params{h, 3, text, rect, 6, -1, erase})
    m.words(rect, 21, 381, 640, 400)
    m.putText(text, "New", 64)

    for range 520 {
        m.pmAPI("WinDrawText", params{h, 3, text, rect, 6, -1, erase})
    }

    if len(m.Labels) != 3 || m.Labels[0].Window != other ||
        m.Labels[1].Text != "Old" || m.Labels[2].Text != "New" {
        t.Fatalf("wrong retained text after an opaque repaint: %d labels", len(m.Labels))
    }

    if len(m.marks[h]) != 2 || m.markCount != 3 {
        t.Fatal("repeated background fills accumulated")
    }

    m.words(rect, 21, 381, 22, 400)
    m.pmAPI("WinDrawText", params{h, 3, text, rect, 6, -1, erase})
    m.pmAPI("WinDrawText", params{h, 3, text, rect, 6, -1, 0})

    if len(m.Labels) != 5 {
        t.Fatal("partial or transparent repaint discarded an existing label")
    }
}

// TestOpaqueTextClip limits both the background and old label removal to
// the active presentation space clip, including an empty intersection.
func TestOpaqueTextClip(t *testing.T) {
    const (
        rect = rasterPage
        clip = rasterPage + 16
        text = rasterPage + 32
    )

    m := newRasterMachine(t, 120, 80)
    h := m.clientHWND
    args := params{h, 3, text, rect, 6, -1, 0x8000}

    m.putText(text, "Old", 64)
    m.words(rect, 2, 4, 100, 28)
    m.pmAPI("WinDrawText", args)
    m.words(clip, 2, 4, 5, 28)

    region := m.graphicsAPI("GpiCreateRegion", params{h, 1, clip})

    m.graphicsAPI("GpiSetClipRegion", params{h, region})
    m.putText(text, "New", 64)
    m.pmAPI("WinDrawText", args)

    if len(m.Labels) != 2 || len(m.marks[h]) != 2 || m.marks[h][1].W != 3 {
        t.Fatal("partially clipped repaint erased the whole row")
    }

    m.words(rect, 10, 40, 90, 60)
    m.pmAPI("WinDrawText", args)

    if len(m.Labels) != 2 || len(m.marks[h]) != 2 {
        t.Fatal("invisible repaint changed the client")
    }
}

// TestPMTextMetrics exercises packed OS/2 buffers, signed bearings,
// independent PS state and mnemonic versus complete-string underlines.
func TestPMTextMetrics(t *testing.T) {
    if path := os.Getenv("PMANYWHERE_TEST_FONT"); path != "" {
        data, err := os.ReadFile(path)
        if err != nil {
            t.Fatal(err)
        }

        if err := pmfont.InstallWarpSans(data); err != nil {
            t.Fatal(err)
        }

        defer pmfont.Install(nil)
    }

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    const ps = 600
    const ptr = frameSWP
    const dest = ptr + 256

    m.sizes[ps] = pair{300, 100}

    m.putText(ptr, "9.WarpSans", 20)
    m.pmAPI("WinSetPresParam", params{ps, 15, 11, ptr})
    m.pmAPI("GpiQueryFontMetrics", params{ps, 228, dest})

    metrics := m.face(ps).Metrics()

    if m.word(dest + 112) != metrics.Height() ||
        m.word(dest + 188) != metrics.Underline() ||
        m.word(dest + 138) & 65535 != 90 {
        t.Fatal("packed FONTMETRICS")
    }

    if _, ok := metrics.Physical(); ok &&
        (m.word(dest + 72) != 7 || m.word(dest + 100) != 4 || m.word(dest + 104) != 14 || m.word(dest + 188) != 2) {
        t.Fatal("original FOCA metrics")
    }

    n := m.putText(ptr, "Größer", 32)

    m.pmAPI("GpiQueryTextBox", params{ps, n, ptr, 5, dest})

    if m.word(dest + 16) != metrics.Width("Größer") ||
        m.word(dest + 32) != m.word(dest + 16) ||
        int32(m.word(dest + 12)) != -int32(metrics.Descent) {
        t.Fatal("CP850 text extent")
    }

    m.words(dest, 10, 0, 300, 75)

    n = m.putText(ptr, "A~Wi", 32)

    m.pmAPI("WinDrawText", params{ps, n, ptr, dest, 1, 0, 0x2000})

    if len(m.marks[ps]) != 1 ||
        m.marks[ps][0].X != 10 + metrics.Width("A") ||
        m.marks[ps][0].W != metrics.Width("W") ||
        m.Labels[0].Text != "AWi" {
        t.Fatal("mnemonic", m.marks[ps], m.Labels)
    }

    m.clearText(ps)
    m.words(dest, 50, 40)
    m.pmAPI("GpiSetTextAlignment", params{ps, 3, 0x400})
    m.pmAPI("GpiCharStringPosAt", params{ps, dest, 0, 0x200, n, ptr})

    width := metrics.Width("A~Wi")

    if got := m.marks[ps]; len(got) != 1 ||
        got[0].X != 50 - width / 2 ||
        got[0].W != width ||
        got[0].Y != 100 - 40 + metrics.Underline() - 1 {
        t.Fatal("centered underscore", got)
    }

    m.words(ptr, 56 | 32 << 16, 0)
    m.putText(ptr + 8, "WarpSans", 32)
    m.pmAPI("GpiCreateLogFont", params{ps, 0, 2, ptr})
    m.pmAPI("GpiSetCharSet", params{ps, 2})
    m.pmAPI("GpiQueryFontMetrics", params{ps, 228, dest})

    if !m.face(ps).Bold || m.face(ps).Metrics() == metrics || m.word(dest + 148) & 32 == 0 {
        t.Fatal("bold logical font")
    }

    m.pmAPI("GpiSetCharSet", params{ps, 0})
    m.words(ptr, 56 | 2 << 16, 0)
    m.putText(ptr + 8, "Courier", 32)
    m.pmAPI("GpiCreateLogFont", params{ps, 0, 1, ptr})
    m.pmAPI("GpiSetCharSet", params{ps, 1})
    m.words(dest, 9 << 16, 14 << 16)
    m.pmAPI("GpiSetCharBox", params{ps, dest})
    m.pmAPI("GpiQueryCharBox", params{ps, ptr})

    f := m.face(ps)

    if !f.Underscore ||
        !f.Mono ||
        m.word(ptr) != 9 << 16 ||
        m.word(ptr + 4) != 14 << 16 ||
        m.face(client).Mono {
        t.Fatal("logical font", f)
    }

    m.pmAPI("GpiSetCharSet", params{ps, 0})

    if m.face(ps).Metrics() != metrics {
        t.Fatal("default font not restored")
    }
}

// TestGuestHistory uses the original application to size and draw its
// toolbar, open the history window and process mouse and keyboard input.
func TestGuestHistory(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")
    ok := func(err error) {
        t.Helper()

        if err != nil {
            t.Fatal(err)
        }
    }

    _, err := m.Drive.Put("NOTES.TXT", []byte("History test"))

    ok(err)

    ok(m.Run())

    v := m.Browser()

    if len(v.ToolText) != 1 || v.Entry.W >= v.Field.W || v.Entry.X != v.Field.X + 2 {
        t.Fatal("missing guest combo paint", v.ToolText, v.Entry)
    }

    caption := v.ToolText[0]
    metrics := caption.Font.Metrics()
    found := false

    for _, mark := range v.ToolMarks {
        if mark.X == caption.X &&
            mark.Y == caption.Y + metrics.Height() &&
            mark.W == metrics.Width(caption.Text) &&
            mark.H == 1 &&
            mark.RGB == caption.RGB() {
            found = true
        }
    }

    if !found || v.Field.H != metrics.Height() + 6 || v.Caption.W != metrics.Width(caption.Text) + 7 {
        t.Fatal("caption and underline geometry", caption, v.Caption, v.Field)
    }

    ok(m.EnterAddress("C:\\NOTES.TXT"))
    ok(m.ToggleHistory())

    popup := m.Browser().Popup

    if popup == nil ||
        len(popup.Runs) != 2 ||
        popup.W != v.Field.W ||
        popup.X != v.Field.X ||
        len(popup.Icons) != 2 {
        t.Fatal("guest history", popup)
    }

    ok(m.PopupKey(0xf))

    if m.Browser().Popup != nil || m.Browser().Address != "C:\\NOTES.TXT" {
        t.Fatal("Escape changed the location")
    }

    ok(m.ToggleHistory())

    popup = m.Browser().Popup

    if popup == nil || len(popup.Runs) != 2 {
        t.Fatal("reopen after Escape", popup)
    }

    row := popup.Runs[1]

    ok(m.PopupClick(row.X + 2, row.Y + 5))

    if m.Browser().Popup != nil || m.Browser().Address != "C:\\" {
        t.Fatal("history pointer selection")
    }

    ok(m.ToggleHistory())
    ok(m.PopupKey(0x18))

    p := m.Browser().Popup

    if p == nil || len(p.Runs) != 2 || p.Runs[1].Color != -45 {
        t.Fatal("history highlight", p)
    }

    ok(m.PopupKey(0x1e))

    if m.Browser().Popup != nil || m.Browser().Address != "C:\\NOTES.TXT" {
        t.Fatal("keyboard history selection")
    }

    ok(m.Quit())
}

// TestMnemonicBaseline verifies the button accelerator stroke is below the
// text baseline for both short and long captions.
func TestMnemonicBaseline(t *testing.T) {
    p := newPresentation()

    for _, title := range []string{"~OK", "~Cancel"} {
        p.titles[42] = title
        v := ClientView{Width: 200, Height: 50}

        p.drawItem(&v, dialogItem{
            Handle: 42,
            Class:  3,
            W:      80,
            H:      28,
        })

        run := v.Runs[0]
        stroke := v.Marks[len(v.Marks) - 1]
        metrics := run.Font.Metrics()

        if stroke.X != run.X ||
            stroke.Y <= run.Y + metrics.Ascent ||
            stroke.Y >= run.Y + metrics.Height() {
            t.Fatalf("misplaced mnemonic for %q at %v", title, stroke)
        }
    }
}

// TestFixedCellAttributes replays the System VIO request used by SysBench.
// The reported metrics and character positions must describe the same cell,
// even when the host substitutes a scalable font for the screen strike.
func TestFixedCellAttributes(t *testing.T) {
    const (
        attrs   = rasterPage
        metrics = attrs + 64
        text    = metrics + 256
        points  = text + 32
    )

    m := newRasterMachine(t, 320, 200)
    ps := m.clientHWND

    m.words(attrs, 56, 0)
    m.putText(attrs + 8, "System VIO", 32)
    m.words(attrs + 40, 850 << 16, 16, 8, 2 << 16)
    m.putText(text, "Wi m", 32)

    m.pmAPI("GpiCreateLogFont", params{ps, 0, 1, attrs})
    m.pmAPI("GpiSetCharSet", params{ps, 1})
    m.pmAPI("GpiQueryFontMetrics", params{ps, 228, metrics})
    m.pmAPI("GpiQueryCharStringPos", params{ps, 0, 4, text, 0, points})

    if m.word(metrics + 100) != 8 || m.word(metrics + 112) != 16 ||
        m.word(metrics + 76) + m.word(metrics + 80) != 16 {
        t.Fatalf("unexpected fixed cell %d x %d", m.word(metrics + 100), m.word(metrics + 112))
    }

    for i := range 5 {
        if x := m.word(points + 8 * i); x != 8 * i {
            t.Fatalf("character %d starts at %d", i, x)
        }
    }

    match := m.word(metrics + 204)
    original := m.face(ps)

    m.words(attrs + 4, match)
    m.words(attrs + 44, 20, 10)

    if got := m.fontAttributes(attrs, 12); match == 0 || got != original {
        t.Fatalf("explicit font match changed from %+v to %+v", original, got)
    }

    m.words(points, 9 << 16, 15 << 16)
    m.pmAPI("GpiSetCharBox", params{ps, points})

    if got := m.face(ps); got.Width() != 9 || got.Size() != 15 {
        t.Fatalf("character box did not override the cell: %+v", got)
    }
}

// TestFixedCellSelection checks independent dimensions, outline requests
// and truncated FATTRS records at the end of a mapped guest page.
func TestFixedCellSelection(t *testing.T) {
    const attrs = rasterPage

    m := newRasterMachine(t, 320, 200)
    inherited := logicalFace("Courier", 12)

    m.words(attrs, 56, 0)
    m.putText(attrs + 8, "Courier", 32)
    m.words(attrs + 44, 14, 9, 0)

    selected := m.fontAttributes(attrs, 12).Metrics()

    if selected.Height() != 14 || selected.Average != 9 {
        t.Fatalf("substitute cell %d x %d", selected.Average, selected.Height())
    }

    m.words(attrs + 44, 0, 10)

    if f := m.fontAttributes(attrs, 12); f.Em != inherited.Em || f.Metrics().Average != 10 {
        t.Fatalf("width-only selection changed height: %+v", f)
    }

    m.words(attrs + 44, 20, 0)

    if f := m.fontAttributes(attrs, 12); f.Metrics().Height() != 20 || f.BoxWidth != 0 {
        t.Fatalf("height-only selection forced a width: %+v", f)
    }

    for _, use := range []int{4, 8} {
        m.words(attrs + 44, 16, 8, use << 16)

        if f := m.fontAttributes(attrs, 12); f != inherited {
            t.Fatalf("outline flag %d used device dimensions: %+v", use, f)
        }
    }

    for _, invalid := range []int{-1, 0x7fffffff} {
        m.words(attrs + 44, invalid, 8, 0)

        if f := m.fontAttributes(attrs, 12); f != inherited {
            t.Fatalf("invalid cell changed font: %+v", f)
        }
    }

    m.putText(attrs + 8, "Helvetica", 32)
    m.words(attrs + 44, 18, 10, 0)

    if f := m.fontAttributes(attrs, 12); f != logicalFace("Helvetica", 12) {
        t.Fatalf("fixed cell applied to a proportional face: %+v", f)
    }

    const short = rasterPage + 4096 - 40

    m.words(short, 40, 0)
    m.putText(short + 8, "Courier", 32)

    if f := m.fontAttributes(short, 12); f != inherited {
        t.Fatalf("short record changed font: %+v", f)
    }
}
