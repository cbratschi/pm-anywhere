package desktop

import (
    "fmt"
    "image"
    "unicode/utf8"

    pm "pmanywhere/runtime"
)

// checkEditorSurface exercises the native input owner and its PM painting
// layer in place. A draft and its selection must survive a reverse
// pointer drag and an intervening client paint.
func (w *window) checkEditorSurface(field pm.FieldView) error {
    const (
        text      = "Élan in Zürich"
        leftInset = 2   // Points beyond the parent bevel, close to the first glyph.
        topInset  = 4   // The upper text row even in a narrow WC_MLE.
        origin    = "0" // First Tk entry position.
    )

    surface := w.editors[field.Handle]

    if surface == nil {
        return fmt.Errorf("no PM surface for field %d", field.Handle)
    }

    path := surface.path
    layer := path + ".glyphs"
    original := call("editorText", path)

    if field.Editable {
        if err := w.clickClient(field.X + leftInset, field.Y + topInset); err != nil {
            return err
        }
    }

    call("focus", "-force", path)
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if !surface.painted || call("winfo", "ismapped", layer) != "1" ||
        call(layer, "find", "withtag", "glyphs") == "" || call("focus") != path {
        return fmt.Errorf("unmapped PM entry %s, focus %q", path, call("focus"))
    }

    if dpi := rasterDPI(w.dpi); dpi > w.dpi {
        size := image.Pt(
            number(call("image", "width", surface.image)),
            number(call("image", "height", surface.image)),
        )
        expected := editorPoint(size, dpi, w.dpi)
        actual := w.editorRasters.backingSize(surface.image)

        if call("image", "type", surface.image) != "nsimage" || actual != expected {
            return fmt.Errorf("PM entry %s has backing %v, expected %v at %d dpi", path, actual, expected, dpi)
        }
    }

    //the native input method temporarily owns the text and its position
    call("event", "generate", path, "<<TkStartIMEMarkedText>>")
    call(path, "insert", "insert", "é")
    call("event", "generate", path, "<<TkEndIMEMarkedText>>")
    call("update")

    if call("winfo", "ismapped", layer) != "0" || call("focus") != path ||
        call("editorText", path) == original {
        return fmt.Errorf("PM editor %s obscured native preedit", path)
    }

    call("event", "generate", path, "<<TkClearIMEMarkedText>>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if call("winfo", "ismapped", layer) != "1" || call("editorText", path) != original {
        return fmt.Errorf("PM editor %s did not resume after preedit", path)
    }

    before := call("winfo", "geometry", path)

    if field.Multiline {
        if err := w.checkEditorColumn(path); err != nil {
            return err
        }

        call(path, "replace", "1.0", "end", text)
        call("selectMultiline", path, origin, origin)
    } else {
        call(path, "delete", origin, "end")
        call(path, "insert", origin, text)
        call(path, "icursor", origin)
    }

    w.refresh()
    call("update")

    if call("editorText", path) != text || call("winfo", "geometry", path) != before {
        return fmt.Errorf("PM editor %s moved or lost its draft", path)
    }

    if !field.Multiline {
        if err := w.checkEntryEdges(path, text); err != nil {
            return err
        }
    }

    right := number(call("winfo", "width", layer)) - leftInset

    call("event", "generate", layer, "<ButtonPress-1>", "-x", num(right), "-y", num(topInset))
    call("event", "generate", layer, "<B1-Motion>", "-x", origin, "-y", num(topInset))
    call("event", "generate", layer, "<ButtonRelease-1>", "-x", origin, "-y", num(topInset))
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    selection := call("pmEditor::selection", path)
    expected := "1 " + num(utf8.RuneCountInString(text)) + " " + origin

    if selection != expected || call(layer, "find", "withtag", "insertion") != "" {
        return fmt.Errorf("PM editor %s reverse selection %q, want %q", path, selection, expected)
    }

    if field.Multiline {
        call("event", "generate", path, "<KeyPress-Escape>")
    } else {
        //Escape belongs to the PM owner and may dismiss this dialog
        call("pmEditor::setText", path, original)
    }

    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if call("editorText", path) != original {
        return fmt.Errorf("could not restore the uncommitted field %s", path)
    }

    return nil
}

// checkEntryEdges uses both ends of the current PM entry to extend and
// collapse a selection without changing its text or losing its insertion point.
func (w *window) checkEntryEdges(path, text string) error {
    const (
        start   = "0" // First character in a Tk entry.
        focused = "1" // pmEditor::selection reports keyboard focus first.
    )

    end := num(utf8.RuneCountInString(text))

    steps := []struct {
        key    string
        anchor string
        cursor string
    }{{
        key:    "<KeyPress-Home>",
        anchor: start,
        cursor: start,
    }, {
        key:    "<Shift-KeyPress-End>",
        anchor: start,
        cursor: end,
    }, {
        key:    "<KeyPress-Home>",
        anchor: start,
        cursor: start,
    }, {
        key:    "<KeyPress-End>",
        anchor: end,
        cursor: end,
    }, {
        key:    "<Shift-KeyPress-Home>",
        anchor: end,
        cursor: start,
    }}

    for _, step := range steps {
        call("event", "generate", path, step.key)
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        expected := focused + " " + step.anchor + " " + step.cursor

        if got := call("pmEditor::selection", path); got != expected || call("editorText", path) != text {
            return fmt.Errorf("entry %s after %s reports %q, want %q with original text", path, step.key, got, expected)
        }
    }

    return nil
}

// checkEditorColumn uses actual Tk key bindings to move down over a short
// row. The subsequent Shift movement must remember the original PM column.
func (w *window) checkEditorColumn(field string) error {
    const (
        phrase = "Élan in Zürich"
        middle = "i"
        prefix = phrase + "\n" + middle
        draft  = prefix + "\n" + phrase
    )

    column := utf8.RuneCountInString("Élan i")
    start := utf8.RuneCountInString(prefix)
    end := utf8.RuneCountInString(prefix + "\n") + column

    call(field, "replace", "1.0", "end", draft)
    call("selectMultiline", field, num(column), num(column))

    for _, event := range []string{"<KeyPress-Down>", "<Shift-KeyPress-Down>"} {
        call("event", "generate", field, event)
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }
    }

    expected := num(start) + " " + num(end)

    if got := call("multilineSelection", field); got != expected {
        return fmt.Errorf("PM vertical extension %s, expected %s", got, expected)
    }

    return nil
}

// checkFileOpenEditor uses the editable text portion of the original PMView
// combo while preserving the independently painted drop-down button.
func (w *window) checkFileOpenEditor() error {
    const fileOpen = 1003 // File > Open in the English 3.23 trial's RT_MENU.

    if err := w.guest.Command(fileOpen); err != nil {
        return err
    }

    w.refresh()
    call("update")

    client := w.guest.Canvas()

    if client == nil || !client.Dialog || w.guest.Title() != "File Open" {
        return fmt.Errorf("missing File Open dialog")
    }

    for _, field := range client.Fields {
        if !field.Editable || field.ReadOnly {
            continue
        }

        if err := w.checkEditorSurface(field); err != nil {
            return err
        }

        path := w.editors[field.Handle].path

        //return through the combo's own tab stop before sending a mask
        for _, key := range []string{"<Shift-KeyPress-Tab>", "<KeyPress-Tab>"} {
            call("event", "generate", call("focus"), key)
            call("update")

            if err := w.dispatchClientInput(); err != nil {
                return err
            }
        }

        if call("focus") != path || w.guest.Canvas().Focus != field.Handle {
            return fmt.Errorf("Tab did not restore the File Open editor")
        }

        keypadEnter := "<KeyPress-KP_Enter>"

        if call("tk", "windowingsystem") == "win32" {
            //Tk on Windows reports VK_RETURN with the extended flag for the keypad
            keypadEnter = "<Extended-KeyPress-Return>"
        }

        //the PMView help describes Enter on a file mask as a request
        //to filter the directory without dismissing File Open
        for _, step := range []struct {
            key     string
            mask    string
            visible bool
        }{{
            key:  "<KeyPress-Return>",
            mask: "JUL*.BMP",
        }, {
            key:     keypadEnter,
            mask:    "*.BMP",
            visible: true,
        }} {
            call("pmEditor::setText", path, step.mask)
            call("event", "generate", path, step.key)

            if err := w.dispatchClientInput(); err != nil {
                return err
            }

            if !w.guest.Modal() || call("focus") != path {
                return fmt.Errorf("file mask %q lost its editor after %s", step.mask, step.key)
            }

            visible := false

            for _, run := range w.guest.Canvas().Runs {
                if run.Text == "SPIRAL.BMP" {
                    visible = true
                }
            }

            if visible != step.visible {
                return fmt.Errorf("SPIRAL.BMP visible=%v after %q and %s", visible, step.mask, step.key)
            }
        }

        call("event", "generate", path, "<KeyPress-Escape>")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if w.guest.Modal() || w.editors[field.Handle] != nil {
            return fmt.Errorf("closed File Open dialog retained its entry")
        }

        return nil
    }

    return fmt.Errorf("missing editable file name")
}
