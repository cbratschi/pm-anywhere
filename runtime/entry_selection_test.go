package pm

import "testing"

// TestEntrySelection maps CP850 character positions to host selection
// offsets. A field with an existing title can have a smaller edit limit.
func TestEntrySelection(t *testing.T) {
    const (
        id         = 0x621 // Independent WC_ENTRYFIELD identifier.
        origin     = 0     // Lower-left corner of the client.
        text       = "Äpfel"
        count      = 5      // The first character uses one CP850 byte.
        limit      = 3      // Smaller than the existing title.
        start      = 1      // Select the letters pf.
        cursor     = 2      // Position between p and f.
        throughEnd = 0xffff // EM_SETSEL's high word is at least the edit limit.
        oneField   = 1
    )

    m := newCallbackMachine(t, nil)
    h := m.addSystemControl(id, wcEntryField, wsVisible, text, origin, origin, registryWidth, registryHeight)
    item := m.controls[h].dialogItem
    selection := func(first, last int) FieldView {
        t.Helper()

        if m.send(h, emSetSel, first | last << wordBits, unusedParam) != pmTrue {
            t.Fatal("EM_SETSEL failed")
        }

        view := &ClientView{Width: registryWidth, Height: registryHeight}

        m.addField(view, item)

        if len(view.Fields) != oneField {
            t.Fatal("missing selected field")
        }

        field := view.Fields[0]

        if m.send(h, emQuerySel, unusedParam, unusedParam) != field.Anchor | field.Cursor << wordBits {
            t.Fatal("EM_QUERYSEL and the visible selection disagree")
        }

        return field
    }

    m.send(h, emSetTextLimit, limit, unusedParam)

    partial := selection(start, limit)
    again := selection(start, limit)
    caret := selection(cursor, cursor)
    all := selection(entryStart, throughEnd)
    byLimit := selection(entryStart, limit)

    if partial.Anchor != start || partial.Cursor != limit || partial.SelectSerial == again.SelectSerial ||
        caret.Anchor != cursor || caret.Cursor != cursor || all.Anchor != entryStart || all.Cursor != count ||
        byLimit.Anchor != entryStart || byLimit.Cursor != count || m.titles[h] != text {
        t.Fatal("entry selection, caret or select-all lost its CP850 bounds")
    }
}
