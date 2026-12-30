package pm

import (
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// The synthetic owner mutates the same list during synchronous PM calls.
// The two list IDs route measurement and drawing to separate test cases.
const (
    shrinkListID   = 0x5401
    releaseListID  = 0x5402
    paintListID    = 0x5403
    listDrawCount  = rasterPage + page / 2 // Above the test's LBOXINFO and strings.
    listDrawIndex  = listDrawCount + dwordBytes
    listReusedPS   = listDrawIndex + dwordBytes
    listPaintColor = 0x205080 // A unique owner brush, distinct from all PM defaults.
)

// reenterList simulates an owner clearing the list in WM_MEASUREITEM,
// releasing its window during WM_DRAWITEM or declining a later paint.
func reenterList(m *Machine, p params) int {
    const (
        ownerRect  = 6 * dwordBytes // RECTL after handles and state words in OWNERITEM.
        ownerIndex = ownerRect + 4 * dwordBytes
    )

    id := p[2] & wordMask

    if id == shrinkListID && p[1] == wmMeasureItem && int16(p[3]) >= 0 {
        h := m.children[pair{m.clientHWND, id}]

        m.send(h, lmDeleteAll, unusedParam, unusedParam)
    }

    if p[1] != wmDrawItem {
        return pmFalse
    }

    h := m.word(p[3])

    if id == releaseListID {
        m.destroyWindow(h)
        m.words(listReusedPS, m.winGetPS(params{m.clientHWND}))

        return pmTrue
    }

    if id == paintListID {
        index := m.word(p[3] + ownerIndex)
        count := m.word(listDrawCount)
        box := m.gpiRect(p[3] + ownerRect)

        m.words(listDrawCount, count + 1, index)

        if count < len(m.controls[h].items) {
            m.colorMark(h, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y, listPaintColor, false)

            return pmTrue
        }
    }

    return pmFalse
}

// reentrantList installs a synchronous guest procedure and a visible,
// owner-drawn list large enough for two full rows.
func reentrantList(t *testing.T, id int) (*Machine, int) {
    t.Helper()

    const (
        owner  = 0 // First import, acting as the procedure of the list owner.
        origin = 0
        width  = 104
        height = 66
    )

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "ListOwner", call: reenterList}}}
    m.procs[m.clientHWND] = trapAddress(owner)
    h := m.addSystemControl(id, wcListBox, lsOwnerDraw, "", origin, origin, width, height)

    return m, h
}

// TestListOwnerMutation protects both the insertion cursor and the lifetime
// of an HPS reused by an owner before the nested call has returned.
func TestListOwnerMutation(t *testing.T) {
    const firstOnly = 1 // WM_MEASUREITEM removed the first row during insertion.

    m, h := reentrantList(t, shrinkListID)
    info, array := listBatchPacket(m, litEnd, "A", "B")
    count := m.send(h, lmInsertMultItems, info, array)

    if count != firstOnly || len(m.controls[h].items) != 0 {
        t.Fatalf("inserted %d rows into a list cleared during measurement", count)
    }

    m, h = reentrantList(t, releaseListID)

    insertListText(m, h, litEnd, "A")
    m.prepareOwnerLists()

    ps := m.word(listReusedPS)

    if m.liveWindow(h) || m.cachedSpaces[ps].target != m.clientHWND ||
        m.winReleasePS(params{ps}) != pmTrue {
        t.Fatal("owner destruction returned a replacement presentation space to the cache")
    }

    first := m.winGetPS(params{m.clientHWND})
    second := m.winGetPS(params{m.clientHWND})

    if first == second {
        t.Fatal("cached HPS was released twice")
    }
}

// TestListOwnerDamage invalidates the second visible row only. When the
// owner declines its repaint, stock drawing must erase the old custom ink.
func TestListOwnerDamage(t *testing.T) {
    const (
        first   = 0
        second  = 1
        count   = 2
        damaged = 1          // Only the second row intersects the invalid rectangle.
        rect    = rasterPage // Reuse the initial string buffer after insertion.
    )

    m, h := reentrantList(t, paintListID)

    for range count {
        insertListText(m, h, litEnd, "")
    }

    m.prepareOwnerLists()
    m.finishUpdate(h)

    c := m.controls[h]
    layout := m.ownerLayout(c)
    x := layout.bounds.Min.X
    y := layout.bounds.Max.Y - count * layout.cell

    m.words(rect, x, y, x + 1, y + 1)

    if m.winInvalidateRect(params{h, rect, pmFalse}) != pmTrue {
        t.Fatal("failed to invalidate part of the second row")
    }

    m.prepareOwnerLists()

    if m.word(listDrawCount) != count + damaged || m.word(listDrawIndex) != second {
        t.Fatalf("paint count %d, last index %d", m.word(listDrawCount), m.word(listDrawIndex))
    }

    var painter pmfont.Painter

    request := ChoiceRows{Handle: h, Width: layout.bounds.Dx(), Height: layout.bounds.Dy()}
    layer := m.ChoiceImage(request, logicalDPI, &painter)
    sample := image.Pt(request.Width / 2, layout.cell / 2)

    if layer == nil || layer.RGBAAt(sample.X, first * layout.cell + sample.Y) != rasterColor(listPaintColor) ||
        layer.RGBAAt(sample.X, second * layout.cell + sample.Y) != rasterColor(m.editorColors(h).paper) {
        t.Fatal("partial repaint left stale owner ink or cleared another row")
    }
}
