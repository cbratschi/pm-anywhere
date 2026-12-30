package pm

import (
    "bytes"
    "image"
    "image/png"
    "os"
    "slices"
    "strings"
    "testing"
    "time"

    "pmanywhere/program"
)

// pmViewPair starts the English trial with two local bitmaps and returns
// the import counters for the original executable and its dialog callbacks.
func pmViewPair(t *testing.T) (*Machine, *Observations) {
    t.Helper()

    m := loadTest(t, program.PMViewInstaller, "", "C:\\SPIRAL.BMP")

    for _, name := range []string{"SPIRAL.BMP", "JULIA.BMP"} {
        data, err := os.ReadFile("../apps/" + name)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := m.Drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    stats := m.ObserveImports()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    return m, stats
}

// TestPMViewClickRelease checks image and margin clicks without drag motion.
// PMView redirects the press to its image child and can open an independent
// tool after dropping capture. Hover must never extend the marked region.
func TestPMViewClickRelease(t *testing.T) {
    const selectionInfo = 1126 // PMView's View menu command.

    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    for _, point := range []pair{{240, 180}, {1, 1}, {736, 450}} {
        if err := m.Click(point[0], point[1]); err != nil {
            t.Fatal(err)
        }

        if m.capture != 0 || m.dragTarget != 0 || m.Modal() {
            t.Fatalf("click at %v left capture %#x or opened a modal dialog", point, m.capture)
        }

        before := m.DisplayDrawing()

        if _, err := m.MovePointer(390, 241); err != nil {
            t.Fatal(err)
        }

        if m.DisplayDrawing() != before || m.capture != 0 {
            t.Fatalf("hover extended the selection after clicking %v", point)
        }
    }

    if err := m.BeginDrag(130, 130, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(310, 250, false); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(310, 250, true); err != nil {
        t.Fatal(err)
    }

    original := m.FloatingWindow()
    selected := m.DisplayDrawing()

    if original == nil || selected == m.Drawing {
        t.Fatal("missing selection before toggling its tool window")
    }

    if err := m.Command(selectionInfo); err != nil {
        t.Fatal(err)
    }

    if m.FloatingWindow() != nil || m.DisplayDrawing() != selected {
        t.Fatal("hiding the tool changed the selection")
    }

    if err := m.Command(selectionInfo); err != nil {
        t.Fatal(err)
    }

    tool := m.FloatingWindow()

    if tool == nil || tool.Title != original.Title || m.Modal() ||
        m.capture != 0 || m.DisplayDrawing() != selected {
        t.Fatal("reopening the tool blocked the document or changed its selection")
    }

    if err := m.CloseTool(tool.Handle); err != nil {
        t.Fatal(err)
    }

    if m.FloatingWindow() != nil || m.capture != 0 || m.Modal() {
        t.Fatal("could not close the reopened tool")
    }

    if err := m.Click(420, 288); err != nil {
        t.Fatal(err)
    }

    if m.capture != 0 || m.DisplayDrawing() != m.Drawing {
        t.Fatal("clicking outside the selection failed to clear it")
    }
}

// TestPMViewDeferredRelease interrupts a real PMView selection at the host
// boundary. The suspended job must retain capture until the next input wait,
// then deliver one release and leave ordinary pointer motion uncaptured.
func TestPMViewDeferredRelease(t *testing.T) {
    m, _ := pmViewPair(t)

    if err := m.BeginDrag(90, 86, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(192, 134, false); err != nil {
        t.Fatal(err)
    }

    //simulate a CPU yield at a deterministic point between two host events
    m.computing = true

    if err := m.DragTo(274, 180, true); err != nil {
        t.Fatal(err)
    }

    if m.pendingRelease == nil || m.capture == 0 || !m.Busy() {
        t.Fatal("release either lost or dispatched inside a suspended job")
    }

    m.computing = false

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.pendingRelease != nil || m.capture != 0 || m.dragTarget != 0 || m.Modal() {
        t.Fatal("resuming the document left the pointer captured")
    }

    selected := m.DisplayDrawing()

    if _, err := m.MovePointer(365, 245); err != nil {
        t.Fatal(err)
    }

    if selected == m.Drawing || m.DisplayDrawing() != selected {
        t.Fatal("hover changed the completed selection")
    }
}

// TestPMViewSelection follows a captured rectangle through growth, reversal,
// release, Crop and Undo. PMView must operate on the marked pixels while the
// original host window and the image client remain active.
func TestPMViewSelection(t *testing.T) {
    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    frame, client := m.FrameHandle(), m.clientHWND

    if err := m.BeginDrag(100, 100, 0); err != nil {
        t.Fatal(err)
    }

    for _, step := range []struct {
        x, y    int
        release bool
        extent  string
    }{{
        x:      140,
        y:      120,
        extent: "(41 x 21)",
    }, {
        x:      360,
        y:      280,
        extent: "(261 x 181)",
    }, {
        x:      320,
        y:      250,
        extent: "(221 x 151)",
    }, {
        x:       320,
        y:       250,
        release: true,
        extent:  "(221 x 151)",
    }} {
        if err := m.DragTo(step.x, step.y, step.release); err != nil {
            t.Fatal(err)
        }

        tool := m.FloatingWindow()

        if tool == nil || tool.Title != "Selection Info" ||
            m.FrameHandle() != frame || m.clientHWND != client || m.Modal() ||
            (m.capture == 0) != step.release {
            t.Fatalf("document lost capture or focus at %v", step)
        }

        marked := m.DisplayDrawing()

        if marked == m.Drawing || marked != m.DisplayDrawing() {
            t.Fatalf("no retained selection at %v", step)
        }

        found := false

        for _, run := range tool.Client.Runs {
            if run.Text == step.extent {
                found = true
            }
        }

        if !found {
            t.Fatalf("missing selection extent %q", step.extent)
        }
    }

    tool := m.FloatingWindow()

    checkSelectionInfo(t, m, tool)

    if err := m.CloseTool(tool.Handle); err != nil {
        t.Fatal(err)
    }

    if m.FloatingWindow() != nil || m.DisplayDrawing() == m.Drawing {
        t.Fatal("closing Selection Info also dismissed the selection")
    }

    checkSelectionResize(t, m)

    if err := m.Command(1044); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil || m.Drawing.W != 221 || m.Drawing.H != 151 {
        t.Fatalf("unexpected crop result %q", m.Title())
    }

    if err := m.Command(1037); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil || m.Drawing.W != 640 || m.Drawing.H != 420 ||
        m.FrameHandle() != frame || m.ExitCode != -1 {
        t.Fatalf("undo did not restore the image, got %q", m.Title())
    }
}

// checkSelectionInfo verifies the original palette's client area, colors, four
// handles and centered spin values. Changing the left boundary must update
// the selection in the guest, and undoing the step must restore its extent.
func checkSelectionInfo(t *testing.T, m *Machine, tool *ToolWindow) {
    t.Helper()

    const (
        corners   = 4  // One handle per corner of the selection.
        sides     = 4  // One spin button per edge.
        labels    = 10 // Corners, edge names, dimensions and angle.
        normalDPI = 96 // Logical pixels used by the PM dialog template.

        //English PMView 3.23 help shows a 310-by-209 frame including borders and title
        paletteWidth  = 304
        paletteHeight = 176
    )

    view := tool.Client

    if view.Width != paletteWidth || view.Height != paletteHeight {
        t.Fatalf(
            "Selection Info client is %dx%d, want %dx%d",
            view.Width,
            view.Height,
            paletteWidth,
            paletteHeight,
        )
    }

    client := tool.Image(normalDPI)
    items := m.frameItems(tool.Handle)

    m.locateItems(tool.Handle, items)

    var left, corner dialogItem
    var spins, handles, captions int

    for _, item := range items {
        if item.Class == wcSpinButton {
            //the original help illustration shows the outline stopping at all four spin faces
            isolated := &ClientView{Width: view.Width, Height: view.Height, Dialog: true}
            top := view.Height - item.Y - m.spinHeight(item)
            face := image.Rect(item.X, top, item.X + item.W, view.Height - item.Y)
            expected := image.NewRGBA(face)
            actual := image.NewRGBA(face)

            m.drawItem(isolated, item)
            isolated.PaintAtDPI(expected, normalDPI)
            view.PaintAtDPI(actual, normalDPI)

            if !bytes.Equal(expected.Pix, actual.Pix) {
                t.Fatalf("selection outline crossed the spin face at %v", face)
            }
        }

        if item.Class == wcStatic && item.Style & staticKindMask == ssText && m.titles[item.Handle] == "" {
            if got := packedRGB(client.At(item.X, view.Height - item.Y - item.H)); got != pmColor(clrBlack) {
                t.Fatalf("missing black corner at %d,%d, got %#x", item.X, item.Y, got)
            }

            corner = item

            handles++
        }

        for _, run := range view.Runs {
            if run.Window != item.Handle {
                continue
            }

            switch item.Class {
                case wcSpinButton:
                    centered := item.X + (item.W - spinArrowWidth - run.Width()) / 2

                    if run.Left() != centered || run.RGB() != pmColor(clrBlack) {
                        t.Fatalf("misaligned numeric value %+v, centered at %d", run, centered)
                    }

                    if spins == 0 || item.X < left.X {
                        left = item
                    }

                    spins++

                case wcStatic:
                    if run.RGB() != pmColor(clrDarkBlue) {
                        t.Fatalf("wrong annotation color for %q, got %#x", run.Text, run.RGB())
                    }

                    captions++
            }
        }
    }

    if spins != sides || handles != corners || captions != labels {
        t.Fatalf(
            "Selection Info showed %d spin buttons, %d handles and %d labels",
            spins,
            handles,
            captions,
        )
    }

    //a user may leave the palette idle before moving back over its subclassed controls
    m.deadline = time.Time{}
    x := corner.X + corner.W / 2
    y := view.Height - 1 - corner.Y - corner.H / 2

    if _, err := m.MoveToolPointer(tool.Handle, x, y, false); err != nil {
        t.Fatal(err)
    }

    //sample the middle of each diagonal half, away from the dividing line
    const quarter = 4

    width := spinArrowWidth / quarter
    height := m.spinHeight(left) / quarter
    right, bottom := left.X + left.W - spinRim, view.Height - left.Y - spinRim
    up := pair{right - spinArrowWidth + width, bottom - m.spinHeight(left) + height}
    down := pair{right - width, bottom - height}

    if !m.PressTool(tool.Handle, up[0], up[1]) ||
        bytes.Equal(client.Pix, m.FloatingWindow().Image(normalDPI).Pix) {
        t.Fatal("the tool did not paint the pressed spin half")
    }

    if err := m.ClickTool(tool.Handle, down[0], down[1]); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(client.Pix, m.FloatingWindow().Image(normalDPI).Pix) {
        t.Fatal("crossing the diagonal activated a spin button")
    }

    for _, step := range []struct {
        at     pair
        extent string
    }{
        {up, "(220 x 151)"},
        {down, "(221 x 151)"},
    } {
        m.PressTool(tool.Handle, step.at[0], step.at[1])

        if err := m.ClickTool(tool.Handle, step.at[0], step.at[1]); err != nil {
            t.Fatal(err)
        }

        found := false

        for _, run := range m.FloatingWindow().Client.Runs {
            if run.Text == step.extent {
                found = true
            }
        }

        if !found {
            t.Fatalf("spin did not update the guest extent to %q", step.extent)
        }
    }
}

// checkSelectionResize follows a 1:1 image through several changes of the
// surrounding margins. The guest can move its child without sending any new
// pixels, including while a reversible rectangle is visible.
func checkSelectionResize(t *testing.T, m *Machine) {
    t.Helper()

    source := m.Drawing
    marked := m.DisplayDrawing()
    original := pair{source.X, source.Y}
    sizes := []pair{{810, 480}, {1030, 712}, {889, 555}, {889, 666}, {742, 478}}

    for _, area := range sizes {
        if err := m.Resize(area[0], area[1]); err != nil {
            t.Fatal(err)
        }

        checkImagePosition(t, m)

        next := m.DisplayDrawing()

        if next == m.Drawing || next.X != m.Drawing.X || next.Y != m.Drawing.Y ||
            next.Image != marked.Image || m.Drawing.Image != source.Image {
            t.Fatalf("moving the selection in %v lost its position or pixels", area)
        }

        if (pair{source.X, source.Y}) != original || (pair{marked.X, marked.Y}) != original {
            t.Fatal("moving the image changed an earlier host snapshot")
        }
    }
}

// TestPMViewPointers verifies the control owner's eight sizing pointers
// and its move pointer after the mouse is released over the selection.
func TestPMViewPointers(t *testing.T) {
    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    if err := m.BeginDrag(100, 100, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(320, 250, false); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(320, 250, true); err != nil {
        t.Fatal(err)
    }

    if m.ResizeCursor() != "nwse-resize" {
        t.Fatal("release did not select the corner pointer", m.ResizeCursor())
    }

    source := m.DisplayDrawing()
    frame := m.FrameHandle()
    tool := m.FloatingWindow()

    for _, point := range []struct {
        x, y int
        want string
    }{
        {100, 100, "nwse-resize"},
        {210, 100, "ns-resize"},
        {320, 100, "nesw-resize"},
        {320, 175, "ew-resize"},
        {320, 250, "nwse-resize"},
        {210, 250, "ns-resize"},
        {100, 250, "nesw-resize"},
        {100, 175, "ew-resize"},
        {145, 145, "move"},
        {100, 118, "move"},
        {380, 330, ""},
        {319, 248, "nwse-resize"},
        {12, 20, ""},
        {100, 100, "nwse-resize"},
        {-1, -1, ""},
    } {
        changed, err := m.MovePointer(point.x, point.y)

        if err != nil || changed || m.ResizeCursor() != point.want {
            t.Fatalf(
                "pointer at (%d, %d) = %q, want %q, repaint %t, error %v",
                point.x,
                point.y,
                m.ResizeCursor(),
                point.want,
                changed,
                err,
            )
        }

        if m.FrameHandle() != frame || m.DisplayDrawing() != source ||
            tool == nil || m.FloatingWindow() == nil || m.FloatingWindow().Handle != tool.Handle {
            t.Fatalf("hover changed the document at %v", point)
        }
    }

    checkPMViewHandleDrag(t, m, 100, 100, "(197 x 135)")
    checkPMViewHandleDrag(t, m, 320, 250, "(221 x 151)")
    checkPMViewHandleDrag(t, m, 209, 185, "(221 x 151)")
}

// checkPMViewHandleDrag moves a grip or the selection interior and checks
// the dimensions reported by PMView's own Selection Info window.
func checkPMViewHandleDrag(t *testing.T, m *Machine, x, y int, want string) {
    t.Helper()

    if _, err := m.MovePointer(x, y); err != nil {
        t.Fatal(err)
    }

    if err := m.BeginDrag(x, y, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x + 24, y + 16, false); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x + 24, y + 16, true); err != nil {
        t.Fatal(err)
    }

    tool := m.FloatingWindow()

    if tool == nil || m.capture != 0 {
        t.Fatal("handle drag lost the selection or retained capture")
    }

    for _, run := range tool.Client.Runs {
        if run.Text == want {
            return
        }
    }

    t.Fatalf("dragging from (%d, %d) did not produce %s", x, y, want)
}

// finishPMViewDialogStep lets the guest finish its current UI turn before
// reading dialog state or sending more input. Closing a dialog must leave
// the original document process alive even when its last worker has finished.
func finishPMViewDialogStep(t *testing.T, m *Machine, err error) {
    t.Helper()
    finishPMViewStep(t, m, err)

    if m.Stopped() {
        t.Fatalf("PMView exited during a dialog action after %s with status %d", m.LastAPI, m.ExitCode)
    }
}

// TestPMViewSecondaryFrames reopens the same guest windows in sequence.
// A fresh process per command would miss stale document and window pointers.
func TestPMViewSecondaryFrames(t *testing.T) {
    m, stats := pmViewPair(t)

    const (
        clientWidth  = 742 // Logical pels for the resized document and its restored owner.
        clientHeight = 478
        labelX       = 4 // Interior click offsets from the top left of each guest label.
        labelY       = 6
    )

    finishPMViewDialogStep(t, m, m.Resize(clientWidth, clientHeight))

    owner, size := m.clientHWND, m.sizes[m.clientHWND]

    for _, id := range []int{1128, 1027, 1003, 1007, 1031, 1128, 1027, 1003} {
        finishPMViewDialogStep(t, m, m.Command(id))

        view := m.Canvas()

        if !m.Modal() || view == nil || !view.Dialog || m.ModalOwner() == nil ||
            view.Width <= 0 || view.Width > systemValue(20) ||
            view.Height <= 0 || view.Height > systemValue(21) {
            t.Fatalf("invalid dialog for command %d, title %q", id, m.Title())
        }

        switch id {
            case 1128:
                checkPreferencePages(t, m)

            case 1027:
                requireDialogLabel(t, m, "SPIRAL.BMP")
                requireDialogLabel(t, m, "806" + m.localeFor(nullHandle).thousands + "454 bytes")

                run := requireDialogLabel(t, m, "640 x 420 pixels")

                if run.Font.Mono || run.Font.BoxWidth != 0 ||
                    run.Font.Metrics().Width(run.Text) > run.clipWidth {
                    t.Fatalf("compressed or clipped image information column, %+v", run)
                }

                if view.Picture == nil {
                    t.Fatal("missing guest preview")
                }

            case 1003, 1007:
                checkPMViewThumbnails(t, m, view)

            case 1031:
                requireDialogLabel(t, m, "Convert")
        }

        if id == 1027 {
            finishPMViewDialogStep(t, m, m.Quit())
        } else {
            pressDialogButton(t, m, didCancel)
            finishPMViewDialogStep(t, m, nil)
        }

        if m.ExitCode != -1 || m.Modal() ||
            m.clientHWND != owner || m.sizes[owner] != size ||
            m.Drawing == nil || !strings.Contains(m.Title(), "SPIRAL.BMP") {
            t.Fatalf("command %d did not restore the image owner, title %q", id, m.Title())
        }
    }

    finishPMViewDialogStep(t, m, m.Command(pmViewFileOpen))

    checkPMViewFilter(t, m)

    for _, label := range []string{"JULIA.BMP", "Open"} {
        run := requireDialogLabel(t, m, label)

        finishPMViewDialogStep(t, m, m.Click(run.X + labelX, run.Y + labelY))
    }

    if m.Modal() || m.ExitCode != -1 ||
        !strings.Contains(m.Title(), "JULIA.BMP") || m.Drawing == nil {
        t.Fatalf("opening a selected image failed, title %q", m.Title())
    }

    checkPMViewImports(t, stats)
}

// checkPMViewImports checks the pinned 3.23 trial's complete import table.
// File Open and File Save must also execute balanced PS save and restore calls.
func checkPMViewImports(t *testing.T, stats *Observations) {
    t.Helper()

    if len(stats.Imports) != 422 {
        t.Fatalf("expected 422 host imports, found %d", len(stats.Imports))
    }

    var saved, restored uint64

    for _, entry := range stats.Imports {
        switch entry.Name {
            case "":
                t.Errorf("unresolved PMView import %s", entry.Key)

            case "GpiSavePS":
                saved = entry.Calls

            case "GpiRestorePS":
                restored = entry.Calls
        }
    }

    if saved < 2 || saved != restored {
        t.Fatalf("file dialog PS state saved %d times and restored %d times", saved, restored)
    }
}

// checkPMViewFilter switches file types in a reused file dialog. The
// native PM handler inspects the focused combo child before starting its
// directory worker. Clearing a filter must also restore both thumbnails.
func checkPMViewFilter(t *testing.T, m *Machine) {
    t.Helper()

    for _, field := range m.Canvas().Fields {
        if field.Text != "<All Types>" {
            continue
        }

        for _, prefix := range []string{"TIF -", "<All Types>"} {
            index := -1

            for i, caption := range field.Choices {
                if strings.HasPrefix(caption, prefix) {
                    index = i

                    break
                }
            }

            if index < 0 {
                t.Fatalf("missing file type %q", prefix)
            }

            finishPMViewDialogStep(t, m, m.SetField(field.Handle, "", index))

            if prefix == "TIF -" {
                for _, row := range m.Canvas().Runs {
                    if row.Text == "JULIA.BMP" || row.Text == "SPIRAL.BMP" {
                        t.Fatalf("unfiltered bitmap after changing file type, %s", row.Text)
                    }
                }
            }
        }

        checkPMViewThumbnails(t, m, m.Canvas())

        return
    }

    t.Fatal("missing file type combo box")
}

// checkPMViewThumbnails verifies the window fill beneath PMView's transparent
// preview plane and checks both guest-drawn thumbnails independently.
func checkPMViewThumbnails(t *testing.T, m *Machine, view *ClientView) {
    t.Helper()

    const windowRGB = 0xffffff // SYSCLR_WINDOW in the default PM color scheme.

    picture := view.Picture

    if picture == nil {
        t.Fatalf("missing bitmap plane in %s", m.Title())
    }

    //File Save combines several child bitmaps into a larger transparent plane
    labels := []string{"JULIA.BMP", "SPIRAL.BMP"}
    thumbnail := requireDialogLabel(t, m, labels[0])
    pane, found := m.activeDialogItem(thumbnail.Window)

    if !found {
        t.Fatalf("missing preview pane in %s", m.Title())
    }

    background := Mark{
        X:   pane.X,
        Y:   view.Height - pane.Y - pane.H,
        W:   pane.W,
        H:   pane.H,
        RGB: windowRGB,
    }

    if !slices.Contains(view.Marks, background) {
        t.Fatalf("missing white preview background in %s", m.Title())
    }

    for _, label := range labels {
        run := requireDialogLabel(t, m, label)
        middle := run.Left() + run.Width() / 2 - picture.X
        colors := make(map[int]bool)

        for y := run.Y - picture.Y - 75; y < run.Y - picture.Y; y++ {
            for x := middle - 32; x < middle + 32; x++ {
                pixel := picture.Image.At(x, y)
                _, _, _, alpha := pixel.RGBA()

                if alpha != 0 {
                    colors[packedRGB(pixel)] = true
                }
            }
        }

        if len(colors) < 16 {
            t.Fatalf("missing or blank preview for %s in %s", label, m.Title())
        }
    }
}

// clickPMViewLabel sends both halves of a mouse click to a visible guest label
// and waits for the next input turn.
func clickPMViewLabel(t *testing.T, m *Machine, label string) {
    t.Helper()

    run := requireDialogLabel(t, m, label)
    x, y := run.Left() + 3, run.Y + 4

    m.PressButton(x, y)

    finishPMViewDialogStep(t, m, m.Click(x, y))
}

// TestPMViewFolderTree follows the guest's own lazy directory enumeration
// from drive C through two expandable nodes and opens a nested bitmap.
func TestPMViewFolderTree(t *testing.T) {
    m, _ := pmViewPair(t)
    data, err := m.Drive.CopyFile("JULIA.BMP")

    if err != nil {
        t.Fatal(err)
    }

    files := []string{
        "ALBUM/FIRST.BMP",
        "ALBUM/BEACH/SECOND.BMP",
        "LANDSCAPES/THIRD.BMP",
    }

    for _, name := range files {
        if _, err := m.Drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    finishPMViewDialogStep(t, m, m.Command(pmViewFileOpen))

    expandPMViewRow(t, m, "Drive C")
    requireDialogLabel(t, m, "LANDSCAPES")
    clickPMViewLabel(t, m, "ALBUM")
    requireDialogLabel(t, m, "FIRST.BMP")
    expandPMViewRow(t, m, "ALBUM")
    clickPMViewLabel(t, m, "BEACH")
    clickPMViewLabel(t, m, "SECOND.BMP")
    clickPMViewLabel(t, m, "Open")

    if m.Modal() || m.ExitCode != -1 ||
        !strings.Contains(m.Title(), "SECOND.BMP") || m.Drawing == nil {
        t.Fatalf("nested document did not open, title %q", m.Title())
    }
}

// expandPMViewRow checks the owner's actual WM_DRAWITEM mask and color
// output before activating the PM expansion marker beside a tree node.
func expandPMViewRow(t *testing.T, m *Machine, label string) {
    t.Helper()

    run := requireDialogLabel(t, m, label)
    c := m.containers[run.Window]
    item, ok := m.activeDialogItem(run.Window)

    if !ok || c == nil {
        t.Fatalf("%q has no container", label)
    }

    for _, row := range c.tree {
        if row.label != label {
            continue
        }

        if !row.children || row.pixels == nil || row.icon.Dx() != 20 || row.icon.Dy() != 15 ||
            row.icon.Max.X >= row.text.Min.X {
            t.Fatalf("missing or misplaced tree bitmap for %q", label)
        }

        colors := make(map[int]bool)

        for y := row.icon.Min.Y; y < row.icon.Max.Y; y++ {
            for x := row.icon.Min.X; x < row.icon.Max.X; x++ {
                colors[packedRGB(row.pixels.At(x, y))] = true
            }
        }

        if len(colors) < 4 {
            t.Fatalf("missing mask or color plane for %q", label)
        }

        x := item.X + row.line.Min.X + 5
        y := m.Canvas().Height - item.Y - item.H + row.line.Min.Y + row.line.Dy() / 2

        finishPMViewDialogStep(t, m, m.Click(x, y))

        return
    }

    t.Fatalf("missing tree row %q", label)
}

// TestPMViewSaveCopy checks the owner after a nested options dialog, commits
// an editable combo and compares the two guest files without their BMP headers.
func TestPMViewSaveCopy(t *testing.T) {
    const pmViewFileSave = 1007 // File Save As in the English 3.23 trial.

    m, _ := pmViewPair(t)

    finishPMViewDialogStep(t, m, m.Command(pmViewFileSave))

    owner := m.DialogHandle()

    clickPMViewLabel(t, m, "Options...")

    if m.ModalDepth() != 2 || m.DialogHandle() == owner ||
        m.ModalOwner() == nil || m.ModalOwner().DialogHandle() != owner {
        t.Fatal("the nested options dialog lost its file dialog owner")
    }

    requireDialogLabel(t, m, "OS/2 2.x")
    clickPMViewLabel(t, m, "Cancel")

    view := m.Canvas()

    if m.ModalDepth() != 1 || m.DialogHandle() != owner ||
        view == nil || m.Title() != "File Save" {
        t.Fatalf("lost file dialog after closing the options, title %q", m.Title())
    }

    checkPMViewThumbnails(t, m, view)

    name := requireDialogLabel(t, m, "SPIRAL.bmp")

    finishPMViewDialogStep(t, m, m.SetField(name.Window, "NEWCOPY.bmp", litNone))

    clickPMViewLabel(t, m, "Save")

    if m.Modal() || m.ExitCode != -1 ||
        !strings.Contains(strings.ToUpper(m.Title()), "NEWCOPY.BMP") {
        t.Fatalf("save did not return to the new image, title %q", m.Title())
    }

    source := pmViewBMPPixels(t, m, "C:\\SPIRAL.BMP")
    saved := pmViewBMPPixels(t, m, "C:\\NEWCOPY.BMP")

    if len(source) != 640 * 420 * 3 || !bytes.Equal(source, saved) {
        t.Fatal("PMView changed the bitmap pixels when saving a copy")
    }
}

// TestPMViewConvert exercises both secondary windows in File Convert,
// then saves a BMP and a lossless PNG without replacing the open document.
func TestPMViewConvert(t *testing.T) {
    m, stats := pmViewPair(t)
    source := pmViewBMPPixels(t, m, "C:\\SPIRAL.BMP")

    if err := m.Command(1031); err != nil {
        t.Fatal(err)
    }

    owner := m.DialogHandle()

    for _, button := range []string{"New...", "Browse..."} {
        clickPMViewLabel(t, m, button)

        if m.ModalDepth() != 2 || m.DialogHandle() == owner {
            t.Fatalf("%s did not open its own window", button)
        }

        if button == "New..." {
            requireDialogLabel(t, m, "Operation")
        } else {
            requireDialogLabel(t, m, "Drive C")
        }

        clickPMViewLabel(t, m, "Cancel")

        if m.ModalDepth() != 1 || m.DialogHandle() != owner {
            t.Fatalf("%s lost the conversion window", button)
        }
    }

    convertPMViewCopy(t, m, "bmp")

    if !bytes.Equal(source, pmViewBMPPixels(t, m, "C:\\COPY.BMP")) {
        t.Fatal("the converted bitmap has different pixels")
    }

    if err := m.Command(1031); err != nil {
        t.Fatal(err)
    }

    convertPMViewCopy(t, m, "png")
    checkPMViewPNG(t, m, source)

    for _, entry := range stats.Imports {
        if entry.Name == "DosCopy" && entry.Calls != 0 {
            return
        }
    }

    t.Fatal("the guest never copied a converted file")
}

// convertPMViewCopy selects a format in the guest combo, edits the output
// name and resumes long encoders until the original owner returns to idle.
func convertPMViewCopy(t *testing.T, m *Machine, format string) {
    t.Helper()

    for _, field := range m.Canvas().Fields {
        if len(field.Choices) != 38 {
            continue
        }

        for index, choice := range field.Choices {
            if !strings.HasPrefix(choice, strings.ToUpper(format) + " - ") {
                continue
            }

            if err := m.SetField(field.Handle, choice, index); err != nil {
                t.Fatal(err)
            }

            break
        }
    }

    const original = "Use same directory as original"

    if m.checks[requireDialogLabel(t, m, original).Window] == 0 {
        clickPMViewLabel(t, m, original)
    }

    name := requireDialogLabel(t, m, "SPIRAL." + format)

    if err := m.SetField(name.Window, "COPY." + format, -1); err != nil {
        t.Fatal(err)
    }

    clickPMViewLabel(t, m, "Convert")

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if m.Modal() || m.ExitCode != -1 || !strings.Contains(m.Title(), "SPIRAL.BMP") {
        t.Fatalf("unexpected owner after conversion to %s, title %q", format, m.Title())
    }
}

// checkPMViewPNG compares every output pixel against the bottom-up BGR
// scan lines of the original 640 by 420 bitmap.
func checkPMViewPNG(t *testing.T, m *Machine, source []byte) {
    t.Helper()

    const width, height = 640, 420

    data, err := m.Drive.CopyFile("C:\\COPY.PNG")

    if err != nil {
        t.Fatal(err)
    }

    img, err := png.Decode(bytes.NewReader(data))

    if err != nil {
        t.Fatal(err)
    }

    if img.Bounds().Dx() != width || img.Bounds().Dy() != height ||
        len(source) != width * height * 3 {
        t.Fatal("unexpected conversion dimensions")
    }

    for y := range height {
        for x := range width {
            offset := ((height - 1 - y) * width + x) * 3
            r, g, b, a := img.At(x, y).RGBA()

            if byte(b >> 8) != source[offset] || byte(g >> 8) != source[offset + 1] ||
                byte(r >> 8) != source[offset + 2] || a != 0xffff {
                t.Fatalf("PNG conversion changed the pixel at (%d, %d)", x, y)
            }
        }
    }
}

// pmViewBMPPixels extracts the pixel array from a bitmap on the virtual drive.
// The two files use different Windows and OS/2 information headers.
func pmViewBMPPixels(t *testing.T, m *Machine, name string) []byte {
    t.Helper()

    data, err := m.Drive.CopyFile(name)

    if err != nil {
        t.Fatal(err)
    }

    if len(data) < 14 || string(data[:2]) != "BM" {
        t.Fatalf("invalid bitmap file header in %s", name)
    }

    offset := int(le.Uint32(data[10:]))

    if offset < 14 || offset >= len(data) {
        t.Fatalf("invalid bitmap offset %d in %s", offset, name)
    }

    return data[offset:]
}

// requireDialogLabel locates visible guest text for input and rendering checks.
func requireDialogLabel(t *testing.T, m *Machine, label string) TextRun {
    t.Helper()

    view := m.Canvas()

    if view != nil {
        for _, run := range view.Runs {
            if run.Text == label &&
                run.X >= 0 && run.X < view.Width &&
                run.Y >= 0 && run.Y < view.Height {
                return run
            }
        }
    }

    t.Fatalf("missing %q in %q", label, m.Title())

    return TextRun{}
}

// checkPreferencePages turns all twelve pages through the PM notebook and
// checks that another page's controls disappear after a tab switch.
func checkPreferencePages(t *testing.T, m *Machine) {
    t.Helper()

    requireDialogLabel(t, m, "Normal screen view")

    for _, item := range m.dialogItems {
        book := m.books[item.Handle]

        if book == nil || len(book.pages) != 12 {
            continue
        }

        for i, page := range book.pages {
            m.post(event{item.Handle, 0x357, i + 1})

            if err := m.Run(); err != nil {
                t.Fatal(err)
            }

            if book.active != i + 1 || len(m.pages[page.window]) == 0 {
                t.Fatalf("empty or inactive notebook page %q", page.tab)
            }

            if i == 1 {
                requireDialogLabel(t, m, "Window size")

                for _, run := range m.Canvas().Runs {
                    if run.Text == "Normal screen view" {
                        t.Fatal("View controls overlapped the Window page")
                    }
                }
            }
        }

        return
    }

    t.Fatal("missing Preferences notebook")
}

// TestPMViewPicker verifies that the dynamic PMCTLS calls suspend and resume
// without reissuing the original command or committing a canceled file.
func TestPMViewPicker(t *testing.T) {
    m := loadTest(t, program.PMViewInstaller, "", "C:\\SPIRAL.BMP")
    data, err := os.ReadFile("../apps/SPIRAL.BMP")

    if err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("SPIRAL.BMP", data); err != nil {
        t.Fatal(err)
    }

    m.AsyncFiles = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for i, mode := range []string{"open", "save"} {
        if err := m.Command(1089 + i); err != nil {
            t.Fatal(err)
        }

        if m.FileRequest() != mode {
            t.Fatalf("expected %s picker, got %q", mode, m.FileRequest())
        }

        if err := m.ReplyFile(""); err != nil {
            t.Fatal(err)
        }

        if m.FileRequest() != "" || m.Modal() || m.ExitCode != -1 || m.Drawing == nil {
            t.Fatal("failed to resume from", mode)
        }
    }
}
