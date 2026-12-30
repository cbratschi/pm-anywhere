package desktop

import (
    "fmt"
    "strings"
)

// checkMDIEditor verifies both ways an editable WC_MLE can commit its text
// and selection. PM menu tracking retains focus, while Tab moves it away.
func (w *window) checkMDIEditor() error {
    const (
        newFile   = 24331 // Commands from the original File and Edit menus.
        cut       = 24320
        copyText  = 24321
        paste     = 24322
        undo      = 24325
        text      = "Élan\nSecond line"
        shortened = "Élan\n line"
        single    = 1 // One FID_CLIENT field after File > New.
    )

    command := func(id int) error {
        if err := w.dispatch([]string{"command", num(id)}); err != nil {
            return err
        }

        w.refresh()
        call("update")

        return nil
    }

    if err := command(newFile); err != nil {
        return err
    }

    fields := w.guest.Canvas().Fields

    if len(fields) != single || !fields[0].Multiline {
        return fmt.Errorf("MDI Editor did not create its WC_MLE")
    }

    if err := w.checkEditorSurface(fields[0]); err != nil {
        return err
    }

    field := ".paper.view.f" + num(fields[0].Handle)
    edit := ""

    for _, menu := range w.guest.Menu {
        if strings.ReplaceAll(menu.Label, "~", "") == "Edit" {
            edit = num(menu.ID)
        }
    }

    if edit == "" {
        return fmt.Errorf("missing Edit menu")
    }

    call("focus", "-force", field)
    call("update")
    call(field, "replace", "1.0", "end", text)
    call(field, "tag", "add", "sel", "2.0", "2.6")
    call(field, "mark", "set", "insert", "2.0")

    if err := w.dispatch([]string{"submenu", edit, "1"}); err != nil {
        return err
    }

    selected := w.guest.Canvas().Fields[0]
    cursor := len([]rune("Élan\n"))
    anchor := cursor + len("Second")

    if selected.Text != text || selected.Anchor != anchor || selected.Cursor != cursor {
        return fmt.Errorf("Edit opened with %q, selection %d..%d", selected.Text, selected.Anchor, selected.Cursor)
    }

    if err := w.dispatch([]string{"submenu", edit, "0"}); err != nil {
        return err
    }

    for _, step := range []struct {
        id       int
        expected string
    }{{copyText, text}, {cut, shortened}, {paste, text}, {undo, shortened}} {
        if err := command(step.id); err != nil {
            return err
        }

        if got := call("editorText", field); got != step.expected {
            return fmt.Errorf("Edit command %d produced %q", step.id, got)
        }
    }

    call("set", "::pending", "")
    call(field, "replace", "1.0", "end", text)
    call(field, "mark", "set", "insert", "2.6")
    call("focus", "-force", ".")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    committed := w.guest.Canvas().Fields[0]

    if committed.Text != text || committed.Anchor != anchor || committed.Cursor != anchor {
        return fmt.Errorf("WC_MLE lost the draft or caret on focus change")
    }

    if err := w.checkChildFrameGestures(); err != nil {
        return err
    }

    if err := w.checkMDIScroll(field); err != nil {
        return err
    }

    return w.checkMDIMenuDialogs()
}

// checkMDIScroll commits a long draft with a backward selection on the
// first wheel event. Neither scrolling axis should move the insertion point.
func (w *window) checkMDIScroll(field string) error {
    const (
        columns   = 10 // Longer than the document viewport in either font.
        rows      = 40 // More than one visible page after sizing.
        anchor    = 4  // Four characters of the first word, including the accent.
        cursor    = 0  // Insertion point at the start of the document.
        secondRow = 1  // Zero-based visual row after one wheel event.
    )

    line := strings.Repeat("Élan and a sample column ", columns) + "\n"
    draft := strings.Repeat(line, rows)

    call("focus", "-force", field)
    call("update")
    call(field, "replace", "1.0", "end", draft)
    call("selectMultiline", field, num(anchor), num(cursor))

    for _, axis := range []string{"vertical", "horizontal"} {
        if err := w.dispatch([]string{"scroll", "down", "line", axis}); err != nil {
            return err
        }

        w.refresh()
        call("update")
    }

    edited := w.guest.Canvas().Fields[0]
    page := edited.Viewport

    if page == nil || page.TopRow != secondRow || page.First != len([]rune(line)) || page.Left <= 0 ||
        edited.Text != draft || edited.Anchor != anchor || edited.Cursor != cursor {
        return fmt.Errorf("scrolling changed the MLE draft or selection, viewport %+v", page)
    }

    if call("focus") != field || call("editorText", field) != draft ||
        call("multilineSelection", field) != num(anchor) + " " + num(cursor) ||
        !strings.HasPrefix(call(field, "index", "@0,0"), "2.") {
        return fmt.Errorf("native multiline editor lost focus, selection or scroll position")
    }

    return nil
}

// checkChildFrameGestures sends Tk events through the same client bindings
// as a physical mouse. Moving or sizing a child preserves the live editor.
func (w *window) checkChildFrameGestures() error {
    const (
        client     = ".paper.view"
        titleInset = 9  // Center of the 18-pel title bar above the multiline editor.
        edgeInset  = 2  // Center of the four-pel sizing border below and to the right.
        moveX      = 18 // Unequal distances check the PM vertical-axis conversion.
        moveY      = 23
        shrinkX    = 36
        shrinkY    = 28
    )

    drag := func(x, y, dx, dy int) error {
        call("set", "::pending", "")
        sendPointer(client, "<ButtonPress-1>", x, y, w.dpi)
        sendPointer(client, "<B1-Motion>", x + dx, y + dy, w.dpi)
        call("event", "generate", client, "<ButtonRelease-1>",
            "-x", num(pixels(x + dx, w.dpi)),
            "-y", num(pixels(y + dy, w.dpi)),
        )

        return w.dispatchClientInput()
    }
    field := w.guest.Canvas().Fields[0]

    if err := drag(field.X + field.W / 2, field.Y - titleInset, moveX, moveY); err != nil {
        return err
    }

    moved := w.guest.Canvas().Fields[0]

    if moved.X != field.X + moveX || moved.Y != field.Y + moveY {
        return fmt.Errorf("dragging the title did not move the child window")
    }

    if err := drag(moved.X + moved.W + edgeInset, moved.Y + moved.H + edgeInset, -shrinkX, -shrinkY); err != nil {
        return err
    }

    resized := w.guest.Canvas().Fields[0]

    if resized.X != moved.X || resized.Y != moved.Y || resized.W != field.W - shrinkX ||
        resized.H != field.H - shrinkY || resized.Handle != field.Handle || resized.Text != field.Text {
        return fmt.Errorf("sizing the child changed its origin or document")
    }

    return nil
}

// checkMDIMenuDialogs opens actual action bar headings with an active MLE.
// WM_INITMENU adds the current check mark and WM_MENUEND clears it. A quick
// Find selection must map the dialog before another input event is needed.
func (w *window) checkMDIMenuDialogs() error {
    const (
        newDocument    = 24331 // Original MDI Editor command and dynamic window list.
        firstDocument  = 24345
        secondDocument = firstDocument + 1
        windowHeading  = ".bar.b2" // Window follows File and Edit in the guest action bar.
        checkMark      = `
update idletasks
set row [$::pmMenu::source(0) index end]
if {![llength [.pmMenu0.rows coords check$row]]} {error "missing active document check mark"}
pmMenu::close
`
        find = `
# Edit is the second heading. Queue a complete click before the next PM turn.
pmMenu::open .bar.b1
update
set row [$::pmMenu::source(0) index "Find..."]
set rows .pmMenu0.rows
if {![winfo viewable $rows]} {error "Edit menu rows are not visible"}

set x [expr {[winfo width $rows]/2}]
set y [expr {[lindex $::pmMenu::bounds(0) $row]+$::pmMenu::rowHeight/2}]
event generate $rows <Motion> -x $x -y $y
event generate $rows <ButtonPress-1> -x $x -y $y
event generate $rows <ButtonRelease-1> -x $x -y $y

# Windows can defer delivery through the menu grab. Service Tk before
# dispatching any PM events so the original click must queue the command.
update
set commands [lsearch -all -index 0 -exact $::pending command]
set expectedCommands 1
if {[llength $commands] != $expectedCommands} {error "expected one command from the Find click"}
`
    )

    for _, active := range []int{firstDocument, secondDocument} {
        if active == secondDocument {
            if err := w.dispatch([]string{"command", num(newDocument)}); err != nil {
                return err
            }

            w.refresh()
            call("update")
        }

        call("pmMenu::open", windowHeading)

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if _, checked := w.guest.MenuState(active); !checked {
            return fmt.Errorf("Window did not mark the active document %d", active)
        }

        if _, err := evalScript(checkMark); err != nil {
            return err
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if _, checked := w.guest.MenuState(active); checked {
            return fmt.Errorf("the dismissed menu kept the check mark for %d", active)
        }

        if _, err := evalScript(find); err != nil {
            return err
        }

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if w.guest.Title() != "Find" || w.dialogID == noDialog ||
            call("winfo", "ismapped", ".") != "1" {
            return fmt.Errorf("Find was not presented on the first command")
        }

        fields := w.guest.Canvas().Fields

        if len(fields) == 0 || call("focus") != call("fieldPath", num(fields[0].Handle)) {
            return fmt.Errorf("Find did not focus its entry")
        }

        call("event", "generate", call("focus"), "<KeyPress-Escape>")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        if w.guest.Modal() || w.dialogID != noDialog {
            return fmt.Errorf("Escape did not return to the document")
        }
    }

    return nil
}
