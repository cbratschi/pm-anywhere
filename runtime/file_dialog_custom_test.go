package pm

import (
    "slices"
    "testing"

    "pmanywhere/program"
)

// TestPMViewPaletteFiles exercises both PMView Pro 3.23 palette templates
// through their original guest procedures. An indexed BMP enables the menus.
func TestPMViewPaletteFiles(t *testing.T) {
    const (
        savePalette  = 1090 // Menu resources and DLGTEMPLATE ordinals.
        loadPalette  = 1089
        saveTemplate = 1095
        loadTemplate = 1088
        didHelpPB    = 267 // DID_HELP_PB in PMSTDDLG.H.
        folderStyle  = lsOwnerDraw | lsHorzScroll
        name         = "TEST.PAL"
        first        = 0 // Only a single PAL file is present.
    )

    m := loadTest(t, program.PMViewInstaller, "", "C:\\PAL.BMP")
    m.StandardDialogs = true

    if _, err := m.Drive.Put("PAL.BMP", paletteBMP(t)); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put("DOCUMENTS/KEEP.TXT", nil); err != nil {
        t.Fatal(err)
    }

    finishPMViewStep(t, m, m.Run())

    owner := m.clientHWND

    for _, id := range []int{savePalette, loadPalette} {
        template := loadTemplate

        if id == savePalette {
            template = saveTemplate
        }

        finishPMViewStep(t, m, m.Command(id))

        if !m.Modal() || m.modal.files == nil || m.ResourceID != template || m.procs[m.clientHWND] == nullPointer {
            t.Fatalf("menu %d did not run custom template %d", id, template)
        }

        picker := m.modal.files

        if m.winQueryWindowULong(params{m.clientHWND, qwlUser}) != picker.address ||
            m.winQueryWindowULong(params{m.frameHWND, qwlUser}) != picker.address {
            t.Fatal("FILEDLG is not available through the active dialog")
        }

        if picker.field(didHelpPB, wcButton) == nil || picker.name == nil ||
            picker.files == nil || picker.files.Style & lsHorzScroll == 0 ||
            picker.folders == nil || picker.folders.Style & folderStyle != folderStyle ||
            !slices.Equal(picker.directories, []string{"C:\\", "C:\\DOCUMENTS", "C:\\OS2"}) {
            t.Fatal("custom controls, list styles or virtual directory rows were replaced", picker.directories)
        }

        if id == savePalette {
            finishPMViewStep(t, m, m.SetField(picker.name.Handle, name, litNone))
            finishPMViewStep(t, m, m.Key(noCharacter, vkEnter, noModifiers))
        } else {
            if m.titles[picker.name.Handle] != "*.PAL" || !slices.Equal(picker.files.items, []string{name}) {
                t.Fatal("palette filter", picker.files.items)
            }

            finishPMViewStep(t, m, m.SetField(picker.files.Handle, "", first))
            finishPMViewStep(t, m, m.SelectListRow(picker.files.Handle, first, vkEnter, noModifiers))
        }

        if m.Modal() || m.clientHWND != owner {
            t.Fatalf("menu %d did not return to the image", id)
        }

        if data, err := m.Drive.CopyFile(name); err != nil || len(data) == 0 {
            t.Fatal("guest did not write a palette", err)
        }
    }
}

// TestFileDialogDirectoryRows checks import, single selection, activation
// and navigation to an ancestor without changing the working directory.
func TestFileDialogDirectoryRows(t *testing.T) {
    const (
        leaf   = "SUB.TXT"
        root   = "C:\\"
        folder = root + "WORK"
        inner  = folder + "\\INNER"
        first  = 0 // The root is always first.
        next   = 1 // WORK follows the root when it is the active folder.
    )

    m := multipleFileDialog(t)
    picker := m.modal.files
    list := picker.folders.Handle
    original := m.Drive.resolve(".")
    path, err := m.Drive.Put("WORK/INNER/" + leaf, nil)

    if err != nil || !m.SelectImportedFile(path) {
        t.Fatal("import under an open dialog", err)
    }

    if !slices.Equal(picker.directories, []string{root, folder, inner}) ||
        m.titles[picker.name.Handle] != leaf || picker.folder != inner {
        t.Fatal("import path", picker.folder, picker.directories)
    }

    for _, target := range []string{root, folder} {
        row := slices.Index(picker.directories, target)

        if row < 0 {
            t.Fatal("missing directory", target, picker.directories)
        }

        if err := m.SetField(list, "", row); err != nil || picker.folder == target {
            t.Fatal("single click navigated or lost the row", row, err)
        }

        if err := m.SelectListRow(list, row, vkEnter, noModifiers); err != nil || picker.folder != target {
            t.Fatal("activation did not navigate", picker.folder, target, err)
        }
    }

    if picker.directories[first] != root || picker.directories[next] != folder ||
        m.Drive.resolve(".") != original {
        t.Fatal("incorrect ancestor path or working directory")
    }

    pressDialogButton(t, m, didCancel)
}

// TestFileDialogTemplateErrors rejects short structures, inaccessible pointers
// and missing resources before replacing the guest's current presentation.
func TestFileDialogTemplateErrors(t *testing.T) {
    const (
        custom = fdsOpenDialog | fdsCustom
        absent = wordMask // No such dialog or module in an empty test image.
        noID   = 0        // No button was pressed on a creation failure.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    owner := m.Presentation
    args := params{hwndDesktop, hwndDesktop, testFileDialog}

    for _, sample := range []struct {
        size, flags, module, procedure, failure int
    }{
        {testFileDialogSize, fdsCustom, nullHandle, nullPointer, fdsErrInvalidDialog},
        {testFileDialogSize, custom | fdsSaveAsDialog, nullHandle, nullPointer, fdsErrInvalidDialog},
        {testFileDialogSize, custom | fdsModeless, nullHandle, nullPointer, fdsErrInvalidDialog},
        {fileTemplateOffset, custom, nullHandle, nullPointer, fdsErrInvalidVersion},
        {testFileDialogSize, custom, absent, nullPointer, fdsErrInvalidCustomHandle},
        {testFileDialogSize, custom, nullHandle, absent, fdsErrInvalidCustomHandle},
        {testFileDialogSize, custom, nullHandle, nullPointer, fdsErrDialogLoadError},
    } {
        m.words(testFileDialog, sample.size, sample.flags)
        m.words(testFileDialog + fileModuleOffset, sample.module)
        m.words(testFileDialog + fileProcOffset, sample.procedure)
        m.putShort(testFileDialog + fileTemplateOffset, absent)

        if m.chooseDocument(args) != nullHandle || m.Presentation != owner ||
            m.word(testFileDialog + fileResultOffset) != noID ||
            m.word(testFileDialog + fileResultOffset + dwordBytes) != sample.failure {
            t.Fatalf("invalid FILEDLG accepted or wrong error for %+v", sample)
        }
    }

    //a truncated array must fail before any children or callbacks are created
    template := registryDialog([]dialogItem{{ID: didFilenameEd, Class: wcEntryField}}, wsVisible)
    short := template[:len(template) - wordBytes]

    le.PutUint16(short, uint16(len(short)))

    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: short}

    m.putShort(testFileDialog + fileTemplateOffset, registryDialogID)

    if m.chooseDocument(args) != nullHandle || m.Presentation != owner ||
        m.word(testFileDialog + fileResultOffset + dwordBytes) != fdsErrDialogLoadError {
        t.Fatal("incomplete DLGTEMPLATE replaced the active frame")
    }

    m.words(testFileDialog + fileTitleOffset, absent)

    if m.chooseDocument(args) != nullHandle || m.Presentation != owner ||
        m.word(testFileDialog + fileResultOffset + dwordBytes) != fdsErrInvalidCustomHandle {
        t.Fatal("inaccessible title reached the dialog")
    }
}

// dialogCaller supplies a tiny guest image that calls PMCTLS.4. Optional
// procedure bytes may forward unhandled messages through PMCTLS.5.
func dialogCaller(t *testing.T, flags int, proc []byte) *Machine {
    t.Helper()

    const (
        dialogSlot = 0                   // First import is WinFileDlg.
        procedure  = rasterPage + page / 8 // Between code and FILEDLG.
    )

    //push FILEDLG, owner and parent, call WinFileDlg, drop arguments and return
    code := []byte{0x68}
    code = le.AppendUint32(code, testFileDialog)
    code = append(code, 0x6a, hwndDesktop, 0x6a, hwndDesktop, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(dialogSlot)))
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, 0x0c, nearReturn)

    image := make([]byte, procedure - rasterPage)

    copy(image, code)

    m := newCallbackMachine(t, append(image, proc...))
    m.Drive = NewDrive()
    m.Name = "C:\\SELECT.EXE"
    m.StandardDialogs = true
    m.canOpenModal = m.bindImports([]string{testFileDialogAPI, "PMCTLS.5"}) & mayOpenModal != 0

    m.set(ip, rasterPage)
    m.words(testFileDialog, testFileDialogSize, flags)

    if len(proc) != 0 {
        m.words(testFileDialog + fileProcOffset, procedure)
    }

    return m
}

// TestFileDialogModule verifies that the requested guest DLL wins over
// an EXE template of the same ID. No default selectors should be added.
func TestFileDialogModule(t *testing.T) {
    const (
        titleAt = testFileDialog + testFileDialogSize
        title   = "Pick a document"
        name    = "REPORT.TXT"
        mask    = "*.TXT"
    )

    m := dialogCaller(t, fdsCustom | fdsOpenDialog, nil)
    key := resourceID{rtDialog, registryDialogID}
    controls := []dialogItem{{ID: didFilenameEd, Class: wcEntryField, Style: wsVisible | wsTabStop}}
    module := &Image{resources: map[resourceID][]byte{key: registryDialog(controls, wsVisible)}}
    m.Image.resources = map[resourceID][]byte{key: registryDialog(nil, wsVisible)}
    m.Image.libraries = []library{{name: "C:\\LAYOUT.DLL", image: module, handle: firstDLLHandle}}

    m.words(testFileDialog + fileModuleOffset, firstDLLHandle)
    m.words(testFileDialog + fileTitleOffset, titleAt)
    m.putText(titleAt, title, guestPathBytes)
    m.putText(testFileDialog + filePathOffset, mask, guestPathBytes)
    m.putShort(testFileDialog + fileTemplateOffset, registryDialogID)

    if _, err := m.Drive.Put(name, nil); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil || !m.Modal() || m.modal.files == nil {
        t.Fatal("guest DLL template failed", err)
    }

    picker := m.modal.files

    if m.Title() != title || picker.name == nil || m.titles[picker.name.Handle] != mask ||
        len(m.clientItems()) != len(controls) || picker.files != nil || picker.folders != nil {
        t.Fatal("custom selectors or initial caption", m.Title(), m.clientItems())
    }

    if err := m.SetField(picker.name.Handle, name, litNone); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(didOK); err != nil || m.Modal() ||
        m.text(testFileDialog + filePathOffset) != "C:\\" + name {
        t.Fatal("entry-only dialog did not return the selected virtual path", err)
    }
}

// TestFileDialogProcedure runs a small guest with a custom file procedure
// and the stock dialog. Rejecting FDM_FILTER hides a row. Rejecting
// FDM_VALIDATE keeps the dialog open and preserves szFullFile on cancel.
func TestFileDialogProcedure(t *testing.T) {
    const (
        defaultSlot = 1 // Second guest import is WinDefFileDlgProc.
        mask        = "*.TXT"
        name        = "PRIMARY.TXT"
    )

    for _, veto := range []int{fdmFilter, fdmValidate} {
        //cmp [esp + 8], veto; jne delegate; xor eax, eax; ret
        proc := []byte{0x81, 0x7c, 0x24, 0x08}
        proc = le.AppendUint32(proc, uint32(veto))
        proc = append(proc, 0x75, 0x03, 0x31, 0xc0, nearReturn)

        //tail-call WinDefFileDlgProc with the original four arguments
        proc = append(proc, 0xb8)
        proc = le.AppendUint32(proc, uint32(trapAddress(defaultSlot)))
        proc = append(proc, 0xff, 0xe0)

        m := dialogCaller(t, fdsOpenDialog, proc)

        m.putText(testFileDialog + filePathOffset, mask, guestPathBytes)

        if _, err := m.Drive.Put(name, nil); err != nil {
            t.Fatal(err)
        }

        if err := m.Run(); err != nil || !m.Modal() || m.modal.files == nil {
            t.Fatal("stock dialog with a guest procedure", err)
        }

        picker := m.modal.files

        if !picker.initialized || (len(picker.files.items) == 0) != (veto == fdmFilter) {
            t.Fatal("WM_INITDLG or FDM_FILTER did not reach the procedure", veto)
        }

        if veto == fdmValidate {
            if err := m.SetField(picker.name.Handle, name, litNone); err != nil {
                t.Fatal(err)
            }

            pressDialogButton(t, m, didOK)

            if !m.Modal() {
                t.Fatal("a rejected validation returned a filename")
            }
        }

        pressDialogButton(t, m, didCancel)

        if m.Modal() || m.word(testFileDialog + fileResultOffset) != didCancel ||
            m.text(testFileDialog + filePathOffset) != mask {
            t.Fatal("cancel did not preserve the original mask")
        }
    }
}
