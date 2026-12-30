package pm

import (
    "image"
    "sort"
    "strings"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"

    "pmanywhere/internal/pmfont"
)

// PM leaves the optional ES_MARGIN bevel and the combo and multiline
// borders on the shared canvas. Positions are in logical PM pels.
const (
    entryTextInset = 2
    spinTextInset  = 4 // Leave room between the spin frame and its readout.
    editorRim      = 1
    editorCaret    = 1  // Insertion line width, in logical PM pels.
    editorStride   = 64 // Cache an advance every 64 CP850 bytes on long lines.
)

// EditorDraft contains a live widget value. Anchor and Cursor are character
// positions in text with one LF per line break. Point is measured from the
// top left of the entire field, in physical pixels at the requested DPI.
type EditorDraft struct {
    Text           string
    Anchor, Cursor int
    Action         string // Empty for a refresh. Navigation and pointer actions are handled by move.
    Point          image.Point
    Extend         bool // Retain the selection anchor during a Shift movement.
}

// editorSpec captures everything that invalidates an active text layout
// except its draft. The field excludes the two PM scrollbar strips.
type editorSpec struct {
    handle, style, dpi int
    multi              bool
    combo              bool
    origin, size       image.Point
    face               pmfont.Face
    colors             editorColors
}

// EditorLayout keeps one focused editor's line index and pointer state.
// Its zero value is ready for Update. The guest's buffer, notifications,
// selection and undo record are unchanged until the host commits the field.
type EditorLayout struct {
    editorSpec
    text           string
    rows           *multilineRows
    hosts          []int         // First host character at each visual row.
    table          map[int][]int // Sparse CP850 advances for long visible lines.
    margin         image.Point
    top, left      int         // First visual row and horizontal origin in PM pels.
    entryOrigin    int         // EM_SETFIRSTCHAR offset converted to PM pels in this draft.
    page           image.Point // Last guest viewport, in horizontal PM pels and visual rows.
    hasPage        bool
    row            int // Retains affinity at a soft line break.
    preferred      int // Device column retained across vertical movements.
    vertical       bool
    Anchor, Cursor int  // Resulting host character positions, preserving direction.
    Dirty          bool // True if the glyph layer needs drawing. The host blinks the caret separately.
}

// Update resolves an entry or MLE through the same PM class and font as
// its inactive text. A false result leaves the native input visible, for
// example during an unrepresentable IME composition or a delayed event.
func (e *EditorLayout) Update(p *Presentation, field FieldView, draft EditorDraft, dpi int) bool {
    c := p.controls[field.Handle]

    if c == nil || c.Class != wcEntryField && c.Class != wcMLE &&
        (c.Class != wcComboBox || c.Style & (cbsSimple | cbsDropdown) == 0) ||
        field.Multiline != (c.Class == wcMLE) || dpi < logicalDPI || dpi > maxControlDPI {
        return false
    }

    spec := editorSpec{
        handle: field.Handle,
        style:  c.Style,
        dpi:    dpi,
        multi:  field.Multiline,
        combo:  c.Class == wcComboBox,
        origin: image.Pt(field.X, field.Y),
        size:   image.Pt(field.W, field.H),
        face:   p.face(field.Handle),
        colors: p.editorColors(field.Handle),
    }

    if page := field.Viewport; page != nil {
        spec.size = image.Pt(page.Width, page.Height)
    }

    if spec.combo {
        //CBS_* control bits are independent of the entry's ES_* alignment
        spec.style = 0
        spec.size.X = c.comboEntryWidth(spec.size.X)
    }

    if spec.face.Vertical || spec.size.X <= 2 * editorRim || spec.size.Y <= 2 * editorRim ||
        spec.size.X > maxSurfaceAxis || spec.size.Y > maxSurfaceAxis ||
        spec.size.X * spec.size.Y > maxControlPixels ||
        max(spec.origin.X, spec.origin.Y) > maxSurfaceAxis || min(spec.origin.X, spec.origin.Y) < -maxSurfaceAxis {
        return false
    }

    oldTop, oldLeft := e.top, e.left
    oldA, oldB := e.Anchor, e.Cursor
    reset := e.rows == nil || spec != e.editorSpec
    changed := reset || draft.Text != e.text

    if changed {
        limit := field.Limit

        //EM_SETTEXTLIMIT can be lowered after a longer CP850 value was displayed
        if !spec.multi && limit > 0 {
            limit = max(limit, utf8.RuneCountInString(p.titles[field.Handle]))
        }

        if !e.index(spec, draft.Text, limit) {
            return false
        }

        if reset {
            e.top, e.left = 0, 0
        }
    }

    //an unchanged guest repaint must not undo a local caret movement
    if page := field.Viewport; page != nil {
        position := image.Pt(page.Left, page.TopRow)
        scrolled := !e.hasPage || position != e.page

        if reset || draft.Action == "focus" || draft.Action == "idle" ||
            draft.Action == "refresh" && field.Text == draft.Text && (scrolled || changed) {
            e.top, e.left = page.TopRow, page.Left
            e.page, e.hasPage = position, true
        }
    } else {
        e.hasPage = false

        //start the live editor at the same CP850 character as the inactive run
        origin := 0

        if !spec.multi && c.firstChar > entryStart {
            origin = e.advance(0, min(c.firstChar, len(e.rows.text)))
        }

        if reset || origin != e.entryOrigin || draft.Action == "idle" || draft.Action == "focus" {
            e.top, e.left = 0, origin
            e.entryOrigin = origin
        }
    }

    if len(e.hosts) == 0 || min(draft.Anchor, draft.Cursor) < 0 ||
        max(draft.Anchor, draft.Cursor) > e.hostPosition(len(e.rows.text)) {
        return false
    }

    e.top = max(0, min(e.top, len(e.hosts) - e.visibleRows()))
    e.left = max(0, min(e.left, max(e.entryOrigin, e.rows.widest - e.visibleWidth())))

    if e.rows.wrap != 0 {
        e.left = 0
    }

    if changed || draft.Cursor != e.Cursor {
        e.row = e.rows.row(e.guestPosition(draft.Cursor))
        e.vertical = false
    }

    e.Anchor, e.Cursor = draft.Anchor, draft.Cursor

    e.move(draft)

    e.Dirty = changed || draft.Action == "focus" ||
        e.top != oldTop || e.left != oldLeft ||
        (oldA != oldB || e.Anchor != e.Cursor) && (oldA != e.Anchor || oldB != e.Cursor)

    return true
}

// SharesText reports whether the editor can leave the field's existing
// glyphs in place and draw only its caret. A selection, an edited value or
// local scrolling needs a separate layer even with the same PM font.
func (e *EditorLayout) SharesText(field FieldView) bool {
    if e.handle != field.Handle || e.Anchor != e.Cursor || e.text == "" || e.text != field.Text {
        return false
    }

    if page := field.Viewport; page != nil {
        return e.top == page.TopRow && e.left == page.Left
    }

    return e.top == 0 && e.left == e.entryOrigin
}

// index builds a draft in exactly the same CP850/CRLF representation as
// SetMultiline. Neither a failed conversion nor an incomplete sequence
// modifies the displayed buffer or the last valid layout.
func (e *EditorLayout) index(spec editorSpec, text string, limit int) bool {
    const maxUTF8Cell = 3 // Longest UTF-8 character in CP850.

    if len(text) > maxUTF8Cell * maxMLEBytes || strings.ContainsAny(text, "\x00\r") ||
        !spec.multi && strings.ContainsRune(text, '\n') {
        return false
    }

    cp, err := charmap.CodePage850.NewEncoder().String(text)

    if err != nil {
        return false
    }

    if spec.multi {
        cp = strings.ReplaceAll(cp, "\n", "\r\n")
    }

    if len(cp) > maxMLEBytes || limit > 0 && len(cp) > limit {
        return false
    }

    metrics := spec.face.Metrics()
    margin := image.Pt(entryPadding(spec.style), (spec.size.Y - metrics.Height()) / 2)
    wrap := 0

    if spec.combo {
        margin.X = entryTextInset
    } else if spec.multi {
        margin = image.Pt(mleInsetX, mleInsetY)

        if spec.style & mlsWordWrap != 0 {
            wrap = max(1, spec.size.X - 2 * mleInsetX)
        }
    }

    entry := multiline{text: cp}
    e.editorSpec, e.margin, e.text = spec, margin, text
    e.rows = entry.indexRows(metrics, wrap)
    e.hosts = make([]int, len(e.rows.starts))
    e.table = nil
    breaks := 0

    for i, start := range e.rows.starts {
        if start > 0 && cp[start - 1] == '\n' {
            breaks++
        }

        e.hosts[i] = start - breaks
    }

    return true
}

// visibleRows counts complete lines, with one clipped line for tiny fields.
func (e *EditorLayout) visibleRows() int {
    return max(1, (e.size.Y - 2 * e.margin.Y) / e.rows.metrics.Height())
}

// visibleWidth excludes the PM text margins from the horizontal range.
func (e *EditorLayout) visibleWidth() int {
    return max(1, e.size.X - 2 * e.margin.X)
}

// end returns the exclusive CP850 text end, omitting only a row terminator.
func (p *EditorLayout) end(row int) int {
    if row + 1 >= len(p.rows.starts) {
        return len(p.rows.text)
    }

    stop := p.rows.starts[row + 1]

    if stop > 0 && p.rows.text[stop - 1] == '\n' {
        stop--

        if stop > 0 && p.rows.text[stop - 1] == '\r' {
            stop--
        }
    }

    return stop
}

// hostPosition converts a PM byte to a normalized editable input offset.
func (p *EditorLayout) hostPosition(pos int) int {
    pos = min(max(pos, 0), len(p.rows.text))
    row := p.rows.row(pos)

    return p.hosts[row] + min(p.end(row), pos) - p.rows.starts[row]
}

// guestPosition converts a host offset back to PM bytes. A hard line break
// advances two bytes in PM and one character in the host.
func (p *EditorLayout) guestPosition(host int) int {
    host = max(0, host)
    row := sort.Search(len(p.hosts), func(i int) bool { return p.hosts[i] > host }) - 1

    return min(p.end(row), p.rows.starts[row] + host - p.hosts[row])
}

// advance computes a caret x in logical pels. Long lines reuse sparse
// checkpoints so pointer hits never rescan the entire document.
func (p *EditorLayout) advance(row, pos int) int {
    start := p.rows.starts[row]
    stop := p.end(row)
    pos = min(stop, max(start, pos))
    x := 0

    if stop - start >= editorStride {
        if p.table == nil {
            p.table = map[int][]int{}
        }

        widths := p.table[row]

        if len(widths) == 0 {
            widths = make([]int, 1, (stop - start) / editorStride + 1)
            sum := 0

            for i := start; i < stop; i++ {
                sum += p.rows.advance(p.rows.text[i])

                if (i + 1 - start) % editorStride == 0 {
                    widths = append(widths, sum)
                }
            }

            p.table[row] = widths
        }

        bucket := (pos - start) / editorStride
        x = widths[bucket]
        start += bucket * editorStride
    }

    for i := start; i < pos; i++ {
        x += p.rows.advance(p.rows.text[i])
    }

    return x
}

// px rounds an accumulated logical distance once, including negative origins.
func (p *EditorLayout) px(value int) int {
    return textPixel(value, p.dpi)
}

// rowStart returns the absolute logical origin before device rounding.
func (p *EditorLayout) rowStart() int {
    x := p.margin.X

    if !p.multi && p.left == 0 && p.rows.widest <= p.visibleWidth() {
        switch p.style & entryAlignment {
            case entryCenter:
                x = (p.size.X - p.rows.widest) / 2

            case entryRight:
                x = p.size.X - p.rows.widest - x
        }
    }

    return p.origin.X + x - p.left
}

// rowOrigin preserves the inactive run's exact PM alignment while it fits.
func (p *EditorLayout) rowOrigin(row int) int {
    return p.px(p.rowStart()) - p.px(p.origin.X)
}

// edge returns a device column relative to the whole field.
func (p *EditorLayout) edge(row, pos int) int {
    return p.rowOrigin(row) + p.px(p.advance(row, pos))
}

// lineY returns the top of a visual row relative to the whole field.
func (p *EditorLayout) lineY(row int) int {
    return p.px(p.origin.Y + p.margin.Y + (row - p.top) * p.rows.metrics.Height()) - p.px(p.origin.Y)
}

// entryRim returns the optional WC_ENTRYFIELD bevel width in logical
// pels. A plain edit control can occupy its entire window.
func entryRim(style int) int {
    if style & entryMargin != 0 {
        return entryTextInset
    }

    const borderless = 0 // No margin or recessed edge without ES_MARGIN.

    return borderless
}

// Interior is the field-relative clipping rectangle in physical pixels.
// Neither host paints the editor over a border requested by the guest.
func (p *EditorLayout) Interior() image.Rectangle {
    rim := editorRim

    if p.combo {
        rim = comboRim
    } else if !p.multi {
        rim = entryRim(p.style)
    }

    x, y := p.origin.X, p.origin.Y

    return image.Rect(
        p.px(x + rim),
        p.px(y + rim),
        p.px(x + max(rim, p.size.X - rim)),
        p.px(y + max(rim, p.size.Y - rim)),
    ).Sub(image.Pt(p.px(x), p.px(y)))
}

// Caret returns the clipped field-relative device rectangle. The separate
// insertion mark lets a host blink it without redrawing any text.
func (p *EditorLayout) Caret() image.Rectangle {
    if p.Anchor != p.Cursor || p.row < p.top || p.row >= p.top + p.visibleRows() {
        return image.Rectangle{}
    }

    start := p.rowStart()
    advance := p.advance(p.row, p.guestPosition(p.Cursor))
    origin := p.px(p.origin.X)
    x := p.px(start) - origin + p.px(advance)
    width := p.px(editorCaret)
    bounds := p.Interior()

    //an exactly fitting line can round one pixel past the field when
    //the glyph origin and advance are rounded separately
    if x == bounds.Max.X || p.px(start + advance) - origin == bounds.Max.X {
        x = bounds.Max.X - width
    }

    return image.Rect(x, p.lineY(p.row), x + width, p.lineY(p.row + 1)).Intersect(bounds)
}
