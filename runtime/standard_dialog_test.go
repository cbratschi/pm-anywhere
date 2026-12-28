package pm

import (
    "slices"
    "strings"
    "testing"
)

// TestDialogPointConversion exercises both directions on an array of signed
// POINTLs. The fixture includes the calibration point used by CBXML.
func TestDialogPointConversion(t *testing.T) {
    const (
        width  = 320        // Client width in logical PM pixels.
        height = 200        // Client height in logical PM pixels.
        points = rasterPage // Writable guest memory for the test.
    )

    m := newRasterMachine(t, width, height)
    units := []pair{{100, 100}, {-6, 0}, {24, -13}}
    pixels := []pair{{200, 200}, {-12, 0}, {48, -26}}

    for i, point := range units {
        m.words(points + i * pointBytes, point[0], point[1])
    }

    for _, step := range []struct {
        toWindow int
        want     []pair
    }{{pmTrue, pixels}, {pmFalse, units}} {
        result := m.winMapDlgPoints(params{m.clientHWND, points, len(units), step.toWindow})

        if result != pmTrue {
            t.Fatalf("WinMapDlgPoints returned %d", result)
        }

        for i, want := range step.want {
            if got := m.gpiPoint(points + i * pointBytes); got != want {
                t.Fatalf("point %d mapped to %v, expected %v", i, got, want)
            }
        }
    }

    if m.winMapDlgPoints(params{m.clientHWND, points, maxMappedPoints + 1, pmTrue}) != pmFalse {
        t.Fatal("accepted an oversized array")
    }
}

// TestBrowserDialogSpacing checks positions chosen by the original guest
// after its two WinMapDlgPoints calls, before any adapter applies UI scale.
func TestBrowserDialogSpacing(t *testing.T) {
    const (
        padding = 6 // Three horizontal dialog units in the General page.
        group   = "Links"
        label   = "Home:"
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress("about:settings(general)"); err != nil {
        t.Fatal(err)
    }

    left := make(map[string]int)

    for _, item := range m.formItems() {
        if item.Class == wcStatic {
            left[strings.TrimSpace(m.titles[item.Handle])] = item.X
        }
    }

    if left[group] <= 0 || left[label] - left[group] != padding {
        t.Fatalf("incorrect group padding at %v", left)
    }
}

// TestBitmapStandardDialogs exercises the unmodified Bitmap Viewer through
// WinFileDlg and WinMessageBox, including cancel, import and guest resumption.
func TestBitmapStandardDialogs(t *testing.T) {
    const (
        open     = 24330 // PMApp File Open.
        about    = 999   // Bitmap Viewer Help About.
        original = "Bitmap Viewer 1.20"
        name     = "IMAGE.BMP"
        bitmapID = 100 // Embedded 16 by 15 toolbar resource.
        width    = 16
        height   = 15
    )

    m := loadTest(t, "bitmap.zip", "", "")
    m.StandardDialogs = true

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(open); err != nil {
        t.Fatal(err)
    }

    if !m.Modal() || m.Title() != "Open" || m.modal.files == nil {
        t.Fatal("missing PM file dialog", m.Title())
    }

    const (
        firstTabItem = 0 // EDI_FIRSTTABITEM
        nextTabItem  = 2 // EDI_NEXTTABITEM
    )

    first := m.enumDialogItem(m.clientHWND, nullHandle, firstTabItem)
    next := m.enumDialogItem(m.clientHWND, first, nextTabItem)

    if first != m.children[pair{m.clientHWND, didFilenameEd}] ||
        next != m.children[pair{m.clientHWND, didDriveCB}] {
        t.Fatal("WinEnumDlgItem does not follow the file dialog's Tab order")
    }

    for _, step := range []struct {
        key, modifiers, want int
    }{
        {vkTab, noModifiers, didFilenameEd},
        {vkTab, noModifiers, didDriveCB},
        {vkTab, kcShift, didFilenameEd},
        {vkBackTab, noModifiers, didCancel},
        {vkTab, noModifiers, didFilenameEd},
    } {
        if err := m.Key(noCharacter, step.key, step.modifiers); err != nil {
            t.Fatal(err)
        }

        if got := m.Canvas().Focus; got != m.children[pair{m.clientHWND, step.want}] {
            t.Fatalf("file picker tab %#x focused %#x instead of control %d", step.key, got, step.want)
        }
    }

    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil {
        t.Fatal(err)
    }

    if !m.Modal() || m.titles[m.modal.files.notice] != "Enter a file name." {
        t.Fatal("empty name dismissed the picker")
    }

    picker := m.modal.files

    if !slices.Equal(picker.drive.items, []string{"A:", "B:", "C:"}) {
        t.Fatalf("unexpected drive list %v", picker.drive.items)
    }

    for index, letter := range []string{"A:", "B:"} {
        if err := m.SetField(picker.drive.Handle, letter, index); err != nil {
            t.Fatal(err)
        }

        if picker.folder != "C:\\" || m.titles[picker.drive.Handle] != "C:" ||
            m.titles[picker.notice] != letter + " Drive not ready." {
            t.Fatalf(
                "selected %s, got folder %q, drive %q and notice %q",
                letter,
                picker.folder,
                m.titles[picker.drive.Handle],
                m.titles[picker.notice],
            )
        }
    }

    file, err := m.Drive.Put(name, m.Image.Resource(rtBitmap, bitmapID))

    if err != nil {
        t.Fatal(err)
    }

    if !m.SelectImportedFile(file) || !m.Modal() ||
        !slices.Contains(m.modal.files.files.items, name) {
        t.Fatal("import did not update the open file dialog")
    }

    if err := m.Key(noCharacter, vkEsc, noModifiers); err != nil {
        t.Fatal(err)
    }

    if m.Modal() || m.Title() != original || m.Drawing != nil {
        t.Fatal("cancel changed the document")
    }

    if err := m.Command(open); err != nil {
        t.Fatal(err)
    }

    if !m.Modal() || m.modal.files == nil {
        t.Fatal("picker failed to reopen")
    }

    list := m.modal.files.files

    if err := m.SetField(list.Handle, name, slices.Index(list.items, name)); err != nil {
        t.Fatal(err)
    }

    pressDialogButton(t, m, didOK)

    if m.Modal() || !strings.HasSuffix(m.Title(), file) ||
        m.Drawing == nil || m.Drawing.W != width || m.Drawing.H != height {
        t.Fatal("guest did not receive the selected image", m.Title())
    }

    if err := m.Command(about); err != nil {
        t.Fatal(err)
    }

    if !m.Modal() || m.Title() != "About" || len(m.TakeDialogs()) != 0 {
        t.Fatal("About bypassed the PM dialog")
    }

    if err := m.Key(noCharacter, vkTab, noModifiers); err != nil {
        t.Fatal(err)
    }

    checkButtonFocus(t, m.Canvas())

    if err := m.Key(noCharacter, vkSpace, noModifiers); err != nil {
        t.Fatal(err)
    }

    if m.Modal() || !strings.HasSuffix(m.Title(), file) || m.Drawing == nil {
        t.Fatal("About did not restore the selected bitmap")
    }
}
