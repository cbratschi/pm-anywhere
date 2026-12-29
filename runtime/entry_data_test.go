package pm

import (
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestEntryCreation compares ENTRYFDATA in WinCreateWindow and a resource
// record with a plain entry and an incomplete control data prefix.
func TestEntryCreation(t *testing.T) {
    const (
        fieldID      = 0x8314 // Arbitrary guest control ID.
        defaultBytes = 32     // PM Programming Guide, Changing the Default Size of an Entry Field.
        initial      = 12     // cchEditLimit and later EM_SETTEXTLIMIT in the guide's example.
        raised       = 20
        start        = 2 // Nonempty CP850 byte range packed into EM_QUERYSEL.
        end          = 7
        selection    = start | end << wordBits
        editOnly     = litNone // A typed value has no selected list item.
    )

    m := newAPIMachine(t)
    data := []byte{8, 0, initial, 0, start, 0, end, 0} // Four little-endian USHORTs.
    field := func(id, at int) int {
        return m.winCreateWindow(params{
            m.clientHWND,
            systemClassPrefix | wcEntryField,
            nullPointer,
            wsVisible,
            0,
            0,
            registryWidth,
            registryHeight,
            m.clientHWND,
            hwndTop,
            id,
            at,
        })
    }

    plain := field(fieldID, nullPointer)

    //a declared length of four bytes is missing both selection offsets
    m.write(rasterPage, []byte{4, 0, initial, 0})

    truncated := field(fieldID + 1, rasterPage)

    for _, h := range []int{plain, truncated} {
        if got := m.controls[h].entryLimit(); got != defaultBytes {
            t.Fatalf("entry without a complete record has capacity %d", got)
        }
    }

    //later toolkits append a reserved 32-bit pointer to the same prefix
    extended := append([]byte(nil), data...)
    extended = append(extended, make([]byte, dwordBytes)...)

    le.PutUint16(extended, uint16(len(extended)))
    m.write(rasterPage, extended)

    dynamic := field(fieldID + 2, rasterPage)
    items := []dialogItem{{Class: wcEntryField, ID: fieldID, Style: wsVisible}}
    raw := registryDialog(items, wsVisible)

    //the last USHORT of DLGTITEM is the offset of its control data
    le.PutUint16(raw[len(raw) - wordBytes:], uint16(len(raw)))

    raw = append(raw, data...)

    le.PutUint16(raw, uint16(len(raw)))

    resource := &Machine{Presentation: newPresentation(), Image: &Image{}}
    resource.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}

    resource.loadDialog(params{hwndDesktop, hwndDesktop, nullPointer, nullHandle, registryDialogID})

    embedded := resource.winWindowFromID(params{resource.clientHWND, fieldID})
    verify := func(guest *Machine, h int) {
        t.Helper()

        item := guest.controls[h].dialogItem
        view := &ClientView{Width: registryWidth, Height: registryHeight}

        guest.addField(view, item)

        if len(view.Fields) != 1 || view.Fields[0].Limit != initial ||
            guest.send(h, emQuerySel, unusedParam, unusedParam) != selection {
            t.Fatalf("entry %d lost its initial capacity or selection", h)
        }

        if err := guest.SetField(h, "projects.xls!", editOnly); err == nil {
            t.Fatal("accepted text beyond cchEditLimit")
        }

        if guest.send(h, emSetTextLimit, raised, unusedParam) != pmTrue ||
            guest.controls[h].entryLimit() != raised {
            t.Fatal("EM_SETTEXTLIMIT did not replace the creation limit")
        }
    }

    verify(m, dynamic)
    verify(resource, embedded)
}

// TestEntryReducedLimit preserves committed CP850 text across a lower
// limit, while rejecting additions and keeping deletions visible.
func TestEntryReducedLimit(t *testing.T) {
    const (
        text     = "Zürich"
        reduced  = 4       // Bytes, below the length of the existing text.
        editOnly = litNone // An entry edit has no selected list item.
    )

    p, field := editorFixture(wcEntryField, entryMargin, pmfont.Default)
    m := &Machine{Presentation: p}
    m.titles[field.Handle] = text
    field.Text = text

    if m.send(field.Handle, emSetTextLimit, reduced, unusedParam) != pmTrue {
        t.Fatal("entry rejected a lower limit")
    }

    field.Limit = m.controls[field.Handle].entryLimit()

    var layout EditorLayout

    for _, value := range []string{text, "Züric", "Züri"} {
        if !layout.Update(p, field, EditorDraft{Text: value}, logicalDPI) {
            t.Fatalf("editor lost %q while shortening its text", value)
        }
    }

    if err := m.SetField(field.Handle, text, editOnly); err != nil {
        t.Fatal(err)
    }

    if err := m.SetField(field.Handle, text + "!", editOnly); err == nil || m.titles[field.Handle] != text {
        t.Fatal("an overlong edit replaced the guest value")
    }
}
