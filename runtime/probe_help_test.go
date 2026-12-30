package pm

import (
    "strings"
    "testing"
)

// TestProbeHelpRouting uses the PMApp THelpButton styles with an independent
// entry field and a default action. No named LX guest or help book is loaded.
func TestProbeHelpRouting(t *testing.T) {
    const (
        editorID      = 601 // Separate, arbitrary guest control IDs.
        acceptID      = 602
        helpID        = 603
        margin        = 8 // Coordinates in logical PM pels.
        width         = 80
        height        = 24
        step          = width + margin
        middle        = 2 // Pick the center pel of the Help push button.
        helpX         = margin + step
        helpY         = margin
        pointerSource = cmdSrcPushButton | pmTrue << wordBits
        oneMessage    = 1
    )

    m := newCallbackMachine(t, nil)
    m.frameFlags |= fcfDlgBorder
    m.process.mainSuspended = true

    editor := m.addSystemControl(editorID, wcEntryField, wsTabStop, "draft", margin, height + margin + margin, width, height)

    m.addSystemControl(acceptID, wcButton, bsDefault, "OK", margin, margin, width, height)

    help := m.addSystemControl(helpID, wcButton, bsHelp | bsNoPointerFocus | wsTabStop, "~Help", helpX, helpY, width, height)
    m.focus = editor
    m.queue = nil
    x := helpX + width / middle
    y := m.sizes[m.clientHWND][1] - helpY - height / middle

    check := func(err error, want event) {
        t.Helper()

        if err != nil || len(m.queue) != oneMessage || m.queue[0].event != want {
            t.Fatalf("got %+v, want %+v, error %v", m.queue, want, err)
        }

        m.queue = nil
    }

    check(m.Click(x, y), event{m.clientHWND, wmHelp, helpID, pointerSource})

    if m.focus != editor || m.inputFocus == help {
        t.Fatal("Help took focus from the editor")
    }

    //the focused guest editor receives the activation key before default handling
    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil || len(m.queue) != oneMessage ||
        m.queue[0].event[0] != editor || m.queue[0].event[1] != wmChar {
        t.Fatalf("wrong key after Help: %+v, %v", m.queue, err)
    }

    m.queue = nil
    m.focus = m.clientHWND

    check(m.Key(noCharacter, vkEnter, noModifiers), event{m.clientHWND, command, acceptID, cmdSrcPushButton})

    m.focus = help

    check(m.Key(noCharacter, vkSpace, noModifiers), event{m.clientHWND, wmHelp, helpID, cmdSrcPushButton})
}

// TestProbeInstructions opens the guest's own help from the visible label in
// each compiled demo. The button must stay clear of the controls under test,
// including when the frame positions them during startup.
func TestProbeInstructions(t *testing.T) {
    const (
        purposeID = 975 // IdPurpose in the PMApp examples.
        center    = 2   // Click halfway across the label and down its text cell.
    )

    probes := []struct {
        name, topic string
    }{
        {"CONTROLS", "controls and standard dialogs"},
        {"PMBAND", "controls in a frame strip"},
        {"PMBOOK", "when notebook pages are created"},
        {"PMBOUND", "with and without a margin"},
        {"PMCHECK", "numeric input and scrolling"},
        {"PMCLIP", "overlapping controls"},
        {"PMDESK", "desktop windows"},
        {"PMDLG", "dialog template"},
        {"PMENTRY", "editable combo box"},
        {"PMKEYS", "translates accelerators"},
        {"PMLIMIT", "text limits"},
        {"PMLIST", "list drawn by the application"},
        {"PMORDER", "sibling order"},
        {"PMPAGE", "notebook page sizes"},
        {"PMPANE", "sibling and child windows"},
        {"PMPS", "graphics state"},
        {"PMRGN", "device regions and world clipping"},
        {"PMSBMP", "system bitmap"},
        {"PMSIZE", "frame and client in PM pels"},
        {"PMSTACK", "overlapping push buttons"},
        {"PMSTRIP", "entries in a frame strip"},
        {"PMERASE", "a clipped erase"},
        {"PMPIPE", "both ends of a local named pipe"},
        {"PMTEXT", "code pages and message inserts"},
        {"PMTHREAD", "four workers"},
        {"PMTRACE", "mouse capture"},
    }

    for _, probe := range probes {
        t.Run(probe.name, func(t *testing.T) {
            m := runControlSample(t, "PMANYWHERE_TEST_" + probe.name)
            view := m.Canvas()

            if frame := m.Browser(); frame != nil {
                view = &frame.ClientView
            }

            if view == nil {
                t.Fatal("missing sample client")
            }

            items := m.clientItems()

            var help dialogItem

            for _, item := range items {
                if item.ID == purposeID && item.Class == wcButton && item.Style & bsHelp != 0 {
                    help = item
                }
            }

            if help.Handle == nullHandle || help.Style & wsVisible == 0 {
                t.Fatal("expected a visible BS_HELP button")
            }

            rect := m.controlArea(help)

            if rect.Empty() || !rect.In(view.deviceClient(logicalDPI)) {
                t.Fatalf("Help outside client at %v", rect)
            }

            for _, item := range items {
                if item.Handle != help.Handle && item.Style & wsVisible != 0 &&
                    m.controlArea(item).Overlaps(rect) {
                    t.Errorf("Help overlaps control %d", item.ID)
                }
            }

            focus := m.focus

            for _, run := range view.Runs {
                if run.Text == "Help" {
                    x := run.Left() + run.Width() / center
                    y := run.Y + run.Font.Metrics().Height() / center

                    if err := m.Click(x, y); err != nil {
                        t.Fatal(err)
                    }

                    break
                }
            }

            if !m.Modal() || m.Canvas() == nil {
                t.Fatal("the painted Help label did not open a dialog")
            }

            var text []string

            for _, run := range m.Canvas().Runs {
                text = append(text, run.Text)
            }

            if !strings.Contains(strings.Join(text, " "), probe.topic) {
                t.Errorf("missing %q in %q", probe.topic, text)
            }

            if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil {
                t.Fatal(err)
            }

            if m.Modal() || m.focus != focus {
                t.Fatalf("dismissing Help left a modal dialog or moved focus from %d to %d", focus, m.focus)
            }
        })
    }
}
