package pm

import (
    "image"
    "slices"
    "strings"
    "testing"
)

// pmViewFileOpen and related command IDs come from the English PMView 3.23
// trial. Coordinates for the two bitmap fixtures loaded by pmViewPair are
// in unscaled pixels relative to the upper left of the File Open client.
const (
    pmViewFileOpen    = 1003
    pmViewRefresh     = 1320
    pmViewNewWindow   = 1348
    pmViewOpenShow    = 1349
    pmViewFileInfo    = 1350
    pmViewRename      = 1354
    pmViewCreateIcons = 1357
    pmViewThumbSize   = 1450
    pmViewJuliaX      = 240
    pmViewJuliaY      = 99
)

// pmViewStep stops a sequence of guest input events on its first failure.
func pmViewStep(t *testing.T, err error) {
    t.Helper()

    if err != nil {
        t.Fatal(err)
    }
}

// finishPMViewStep drains any suspended turn before inspecting a UI result.
// The web host can yield while the original trial creates thumbnail icons
// or initializes a dialog. Deferred-input tests use pmViewStep directly.
func finishPMViewStep(t *testing.T, m *Machine, err error) {
    t.Helper()
    pmViewStep(t, err)

    for m.Busy() {
        pmViewStep(t, m.Run())
    }
}

// openPMViewPair opens the private trial with a selected SPIRAL.BMP and
// the neighboring JULIA.BMP thumbnail. The guest owns the entire dialog.
func openPMViewPair(t *testing.T) *Machine {
    t.Helper()

    m, _ := pmViewPair(t)

    pmViewBook(t, m)
    finishPMViewStep(t, m, m.Command(pmViewFileOpen))

    if !m.Modal() || m.Title() != "File Open" {
        t.Fatalf("missing File Open, got %q", m.Title())
    }

    return m
}

// checkPMViewEdit checks the live action bar after a modal file operation.
func checkPMViewEdit(t *testing.T, m *Machine) {
    t.Helper()

    const commands = 8 // Includes separators in the trial's bitmap Edit menu.

    for _, menu := range m.Menu {
        if menu.Label == "~Edit" && len(menu.Children) == commands &&
            strings.Contains(menu.Children[0].Label, "Undo") {
            return
        }
    }

    t.Fatalf("missing Edit commands after returning to %q", m.Title())
}

// TestPMViewOpenMenus checks that the guest chooses each popup by location,
// initializes the size cascade and opens File Information above File Open.
func TestPMViewOpenMenus(t *testing.T) {
    const (
        newFolder   = 1376 // Folder tree popup.
        showStatus  = 1472 // File Open options.
        sizeChoices = 17   // Thumbnail Size entries supplied during WM_INITMENU.
        nestedDepth = 2    // File Information over File Open.
    )

    m := openPMViewPair(t)
    parent := m.DialogHandle()

    for _, target := range []struct {
        x, y, command int
    }{
        {55, 44, newFolder},
        {650, 340, showStatus},
        {440, 210, pmViewThumbSize},
        {pmViewJuliaX, pmViewJuliaY, pmViewFileInfo},
    } {
        pmViewStep(t, m.ContextAt(target.x, target.y))

        if m.Context == nil || !slices.ContainsFunc(m.Context.Items, func(item Menu) bool {
            return item.ID == target.command
        }) {
            t.Fatalf("wrong File Open popup at %v", target)
        }

        if target.command == pmViewThumbSize {
            sizes, err := m.TrackSubmenu(target.command, true)

            if err != nil {
                t.Fatal(err)
            }

            if len(sizes) != sizeChoices || sizes[0].Label != "32x32" {
                t.Fatalf("missing guest thumbnail sizes: %v", sizes)
            }

            if _, err := m.TrackSubmenu(target.command, false); err != nil {
                t.Fatal(err)
            }
        }

        if target.command == pmViewFileInfo {
            pmViewStep(t, m.Command(target.command))

            if m.ModalDepth() != nestedDepth || m.Title() != "File Information" {
                t.Fatalf("Info did not open immediately over File Open: %q", m.Title())
            }

            pmViewStep(t, m.Key(noCharacter, vkEsc, noModifiers))
        } else {
            pmViewStep(t, m.DismissContext())
        }

        if m.Context != nil || m.DialogHandle() != parent || m.Title() != "File Open" {
            t.Fatalf("popup at %v did not release the dialog", target)
        }
    }

    pmViewStep(t, m.Key(noCharacter, vkEsc, noModifiers))
    checkPMViewEdit(t, m)
}

// TestPMViewRename checks both exit paths of the inline container editor.
// A stale field must not intercept the next click on a thumbnail.
func TestPMViewRename(t *testing.T) {
    const renamed = "ANDES.BMP"

    m := openPMViewPair(t)
    fields := len(m.Canvas().Fields)

    for _, accept := range []bool{false, true} {
        pmViewStep(t, m.ContextAt(pmViewJuliaX, pmViewJuliaY))
        pmViewStep(t, m.Command(pmViewRename))

        editor := m.focus

        if !m.inlineEditor(editor) || len(m.Canvas().Fields) != fields + 1 {
            t.Fatal("missing inline rename editor")
        }

        pmViewStep(t, m.FinishEdit(editor, renamed, accept))

        if m.focus == editor || len(m.Canvas().Fields) != fields ||
            slices.Contains(m.Documents(), "C:\\" + renamed) != accept ||
            slices.Contains(m.Documents(), "C:\\JULIA.BMP") == accept {
            t.Fatalf("rename with accept=%t left stale state: %v", accept, m.Documents())
        }
    }
}

// selectPMViewJulia sends an actual press and release to the container.
func selectPMViewJulia(t *testing.T, m *Machine, modifiers int) {
    t.Helper()

    if _, err := m.PressControl(pmViewJuliaX, pmViewJuliaY, modifiers); err != nil {
        t.Fatal(err)
    }

    pmViewStep(t, m.ClickWithModifiers(pmViewJuliaX, pmViewJuliaY, modifiers))
}

// TestPMViewDeferredThumbnail simulates a CPU yield between pointer down
// and release while File Open is preparing previews. Open must act on the
// completed selection even when another click arrived during the same yield.
func TestPMViewDeferredThumbnail(t *testing.T) {
    m := openPMViewPair(t)

    if _, err := m.PressControl(pmViewJuliaX, pmViewJuliaY, noModifiers); err != nil {
        t.Fatal(err)
    }

    m.computing = true

    pmViewStep(t, m.Click(pmViewJuliaX, pmViewJuliaY))
    pmViewStep(t, m.Click(pmViewJuliaX, pmViewJuliaY))

    if m.pendingRelease == nil || !m.trackingButton || !m.Busy() {
        t.Fatal("thumbnail release lost or dispatched during a suspended callback")
    }

    m.computing = false

    pmViewStep(t, m.Run())

    if m.pendingRelease != nil || m.trackingButton || m.capture != nullHandle {
        t.Fatal("thumbnail release left a pending press or mouse capture")
    }

    clickPMViewLabel(t, m, "Open")

    if m.Modal() || m.Drawing == nil || !strings.Contains(m.Title(), "JULIA.BMP") {
        t.Fatalf("Open missed the selected thumbnail: %q", m.Title())
    }
}

// TestPMViewDoubleClick checks that the selected thumbnail opens in the
// original document and leaves the live Edit menu populated.
func TestPMViewDoubleClick(t *testing.T) {
    m := openPMViewPair(t)

    selectPMViewJulia(t, m, noModifiers)

    if _, err := m.PressControl(pmViewJuliaX, pmViewJuliaY, noModifiers); err != nil {
        t.Fatal(err)
    }

    pmViewStep(t, m.DoubleClick(pmViewJuliaX, pmViewJuliaY, noModifiers))

    if m.Modal() || m.Drawing == nil || !strings.Contains(m.Title(), "JULIA.BMP") {
        t.Fatalf("double-click did not load the selected image: %q", m.Title())
    }

    checkPMViewEdit(t, m)
}

// TestPMViewNewWindows asks the guest to launch one session per selected
// file. The parent must stay in File Open while each document starts.
func TestPMViewNewWindows(t *testing.T) {
    for _, gesture := range []string{"Control", "Shift", "Select all", "Rectangle"} {
        t.Run(gesture, func(t *testing.T) {
            checkPMViewNewWindows(t, gesture)
        })
    }
}

// checkPMViewNewWindows verifies that a selection gesture launches one
// independent session per image while leaving the parent dialog open.
func checkPMViewNewWindows(t *testing.T, gesture string) {
    t.Helper()

    const (
        sessions = 2 // One reservation for each of the two fixture images.
        blankX   = 394
        blankY   = 180
    )

    m := openPMViewPair(t)
    parent := m.DialogHandle()

    switch gesture {
        case "Control":
            selectPMViewJulia(t, m, kcCtrl)

        case "Shift":
            selectPMViewJulia(t, m, kcShift)

        case "Select all":
            selectPMViewJulia(t, m, noModifiers)
            pmViewStep(t, m.Key('/', noVirtualKey, kcCtrl))

        case "Rectangle":
            if _, err := m.PressControl(blankX, blankY, noModifiers); err != nil {
                t.Fatal(err)
            }

            for _, point := range []pair{{320, 110}, {pmViewJuliaX, pmViewJuliaY}} {
                if _, err := m.TrackControl(point[0], point[1]); err != nil {
                    t.Fatal(err)
                }
            }

            pmViewStep(t, m.Click(pmViewJuliaX, pmViewJuliaY))
    }

    pmViewStep(t, m.ContextAt(pmViewJuliaX, pmViewJuliaY))

    starts, err := m.SessionStarts(pmViewNewWindow, firstChildSession, sessions)

    if err != nil {
        t.Fatal(err)
    }

    if len(starts) != sessions || m.DialogHandle() != parent || m.Context != nil {
        t.Fatalf("got %d child sessions over %q", len(starts), m.Title())
    }

    for i, file := range []string{"JULIA.BMP", "SPIRAL.BMP"} {
        if starts[i].Document != "C:\\" + file {
            t.Fatalf("document %d is %q", i, starts[i].Document)
        }

        if gesture == "Control" {
            child, err := starts[i].Open()

            if err != nil {
                t.Fatal(err)
            }

            defer child.Close()

            pmViewStep(t, child.Run())

            if child.Modal() || child.Drawing == nil || !strings.Contains(child.Title(), file) {
                t.Fatalf("wrong child window for %s: %q", file, child.Title())
            }
        }
    }
}

// TestPMViewOpenTracking checks the guest's splitter and corner sizing
// controls. The drag strip inverts composed pixels until release.
func TestPMViewOpenTracking(t *testing.T) {
    const (
        splitterX = 181 // Tree separator center in the initial dialog.
        splitterY = 110
        strip     = 6   // PMView's requested TRACKINFO.cxBorder.
        cornerX   = 719 // Bottom-right sizing grip.
        cornerY   = 368
        dx        = 54 // Move far enough to clear both original grips.
        dy        = 23
    )

    m := openPMViewPair(t)
    view := m.Canvas()
    before := image.NewRGBA(image.Rect(0, 0, view.Width, view.Height))

    view.PaintAtDPI(before, logicalDPI)

    if _, err := m.MovePointer(splitterX, splitterY); err != nil {
        t.Fatal(err)
    }

    //the original PT mask contains separate black and white pixels
    const (
        splitterPointer = 214
        hotspotX        = 16
        hotspotY        = 15
        blackPels       = 74
        whitePels       = 76
    )

    requireOriginalPointer(t, m, splitterPointer, hotspotX, hotspotY, blackPels + whitePels)

    pmViewStep(t, m.BeginDrag(splitterX, splitterY, noModifiers))
    pmViewStep(t, m.DragTo(splitterX + dx, splitterY, false))

    tracking := m.Canvas()

    if len(tracking.Outline) != 1 || tracking.Outline[0].W != strip {
        t.Fatalf("wrong tracking outline: %+v", tracking.Outline)
    }

    after := image.NewRGBA(before.Bounds())

    tracking.PaintAtDPI(after, logicalDPI)

    x := splitterX + dx
    old, moved := before.RGBAAt(x, splitterY), after.RGBAAt(x, splitterY)

    if old.R != ^moved.R || old.G != ^moved.G || old.B != ^moved.B || old.A != moved.A {
        t.Fatalf("splitter did not invert the underlying picture: %v to %v", old, moved)
    }

    pmViewStep(t, m.DragTo(x, splitterY, true))

    if moved := m.Canvas(); len(moved.Outline) != 0 || moved.Fields[0].X != view.Fields[0].X + dx {
        t.Fatal("splitter release did not reflow controls")
    }

    pmViewStep(t, m.BeginDrag(cornerX, cornerY, noModifiers))
    pmViewStep(t, m.DragTo(cornerX + dx, cornerY + dy, false))
    pmViewStep(t, m.DragTo(cornerX + dx, cornerY + dy, true))

    resized := m.Canvas()

    if resized.Width != view.Width + dx || resized.Height != view.Height + dy ||
        len(resized.Outline) != 0 || m.windows.tracking != nil {
        t.Fatalf("wrong dialog dimensions on release: %dx%d", resized.Width, resized.Height)
    }
}
