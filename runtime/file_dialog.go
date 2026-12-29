package pm

import (
    "path"
    "slices"
    "strings"
)

// FILEDLG is packed for a 32-bit OS/2 guest. szFullFile is an inline
// CCHMAXPATH buffer. Title and button captions are guest pointers.
const (
    fileFlagsOffset  = 4
    fileResultOffset = 12
    fileTitleOffset  = 20
    fileButtonOffset = 24
    filePathOffset   = 52
    fdsSaveAsDialog  = 0x0200
)

// Stock OS/2 file dialog child IDs from PMSTDDLG.H.
const (
    didFilenameTxt  = 257
    didFilenameEd   = 258
    didDriveTxt     = 259
    didDriveCB      = 260
    didFilterTxt    = 261
    didFilterCB     = 262
    didDirectoryTxt = 263
    didDirectoryLB  = 264
    didFilesTxt     = 265
    didFilesLB      = 266
    fileNoticeID    = 300 // Internal validation line, outside the standard controls.
)

// filePicker owns one modal file selector. Browsing does not change the
// guest process's current directory, and no host path reaches this structure.
type filePicker struct {
    *Machine
    save                bool
    folder              string
    result              string
    name, drive, filter *standardControl
    folders, files      *standardControl
    notice              int
}

// chooseDocument handles a single selection on the guest's private drive
// or read-only mounts. Cancel preserves the caller's original path buffer.
func (m *Machine) chooseDocument(address int, save bool) int {
    const (
        width   = 448 // PM client size in logical pixels.
        height  = 316
        success = 0 // FILEDLG.lSRC, no system error.
    )

    if address == nullPointer || m.word(address) < filePathOffset + guestPathBytes {
        return nullHandle
    }

    title := m.text(m.word(address + fileTitleOffset))
    ok := m.text(m.word(address + fileButtonOffset))
    initial := m.textLimit(address + filePathOffset, guestPathBytes)
    picker := filePicker{Machine: m, save: save}

    if title == "" {
        title = m.dialogLabel("Open", "Öffnen")

        if save {
            title = m.dialogLabel("Save as", "Speichern unter")
        }
    }

    if ok == "" {
        ok = m.dialogLabel("~Open", "Ö~ffnen")

        if save {
            ok = m.dialogLabel("~Save", "~Speichern")
        }
    }

    m.startSystemDialog(title, width, height, didCancel, picker.message)

    m.modal.files = &picker

    picker.create(initial, ok)

    handle := m.clientHWND
    result := m.processDialog(handle, m.modal)

    m.words(address + fileResultOffset, result, success)

    if result == didOK {
        m.putText(address + filePathOffset, picker.result, guestPathBytes)
    }

    return handle
}

// fileField registers a stock editor or list in the shared PM field model.
func (p *filePicker) fileField(id, class, style, x, y, width, height int) *standardControl {
    if class == wcListBox {
        height = p.listBoxHeight(p.clientHWND, style, height)
    }

    handle := p.addSystemControl(id, class, style, "", x, y, width, height)
    control := &standardControl{
        dialogItem: p.dialogItems[len(p.dialogItems) - 1],
        owner:      p.clientHWND,
        selection:  litNone,
        limit:      guestPathBytes - 1,
    }

    p.controls[handle] = control

    return control
}

// choices replaces the list and its optional selected value together,
// without synthesizing user notifications during a directory change.
func (p *filePicker) choices(c *standardControl, values []string, selected string) {
    c.items = values
    c.handles = make([]int, len(values))
    c.selection = slices.Index(values, selected)
    p.titles[c.Handle] = selected
}

// create lays out PM controls in logical pixels. Initial wildcard masks
// are offered alongside the all-files filter and never used as save names.
func (p *filePicker) create(initial, ok string) {
    const (
        margin       = 12
        labelHeight  = 16
        fieldHeight  = 22
        nameY        = 261
        nameLabelY   = nameY + fieldHeight
        wide         = 424
        optionY      = 216
        optionLabelY = optionY + fieldHeight
        driveWidth   = 114
        filterX      = margin + driveWidth + margin
        filterWidth  = wide - driveWidth - margin
        listWidth    = (wide - margin) / 2
        listX        = margin + listWidth + margin
        listY        = 68
        listHeight   = 124
        listLabelY   = listY + listHeight
        noticeY      = 46
        buttonWidth  = 96
        buttonHeight = 26
        okX          = margin + (wide - margin) / 2 - buttonWidth
        cancelX      = okX + buttonWidth + margin
        noStyle      = 0 // No additional PM style bits.
        all          = "*.*"
    )

    nameLabel := p.dialogLabel("File ~name", "Datei~name")
    driveLabel := p.dialogLabel("~Drive", "~Laufwerk")
    folderLabel := p.dialogLabel("Directories", "Verzeichnisse")
    filesLabel := p.dialogLabel("Files", "Dateien")
    cancel := p.dialogLabel("~Cancel", "~Abbrechen")

    p.addSystemControl(didFilenameTxt, wcStatic, ssText, nameLabel, margin, nameLabelY, wide, labelHeight)

    p.name = p.fileField(didFilenameEd, wcEntryField, noStyle, margin, nameY, wide, fieldHeight)

    p.addSystemControl(didDriveTxt, wcStatic, ssText, driveLabel, margin, optionLabelY, driveWidth, labelHeight)
    p.addSystemControl(didFilterTxt, wcStatic, ssText, "~Filter", filterX, optionLabelY, filterWidth, labelHeight)

    p.drive = p.fileField(didDriveCB, wcComboBox, cbsDropdownList, margin, optionY, driveWidth, fieldHeight)
    p.filter = p.fileField(didFilterCB, wcComboBox, cbsDropdownList, filterX, optionY, filterWidth, fieldHeight)

    p.addSystemControl(didDirectoryTxt, wcStatic, ssText, folderLabel, margin, listLabelY, listWidth, labelHeight)
    p.addSystemControl(didFilesTxt, wcStatic, ssText, filesLabel, listX, listLabelY, listWidth, labelHeight)

    p.folders = p.fileField(didDirectoryLB, wcListBox, noStyle, margin, listY, listWidth, listHeight)
    p.files = p.fileField(didFilesLB, wcListBox, noStyle, listX, listY, listWidth, listHeight)
    p.notice = p.addSystemControl(fileNoticeID, wcStatic, ssText, "", margin, noticeY, wide, labelHeight)

    p.addSystemControl(didOK, wcButton, bsDefault, ok, okX, margin, buttonWidth, buttonHeight)
    p.addSystemControl(didCancel, wcButton, bsPushButton, cancel, cancelX, margin, buttonWidth, buttonHeight)

    folder := p.Drive.resolve(".")
    name := p.Drive.resolve(initial)

    if name != "" && p.Drive.dirs[parentDir(name)] {
        folder = parentDir(name)
        name = fileLeaf(name)
    } else {
        name = ""
    }

    if p.save && folder[0] != 'C' {
        folder = "C:\\"
    }

    masks := []string{all}

    if strings.ContainsAny(name, "*?") {
        if name != all {
            masks = []string{name, all}
        }

        name = ""
    }

    p.choices(p.filter, masks, masks[0])
    p.visit(folder)

    p.titles[p.name.Handle] = name
}

// fileLeaf returns a canonical virtual path's final component.
func fileLeaf(name string) string {
    return name[strings.LastIndexByte(name, '\\') + 1:]
}

// visit enumerates one guest directory. Parent navigation stops at the
// mounted root. Save As only exposes the writable session drive.
func (p *filePicker) visit(folder string) {
    const (
        all       = "*.*" // OS/2 also matches names without extensions.
        rootBytes = len("C:\\")
    )

    var drives, folders, files []string

    for _, letter := range disketteLetters + p.Drive.Letters() {
        if !p.save || letter == 'C' {
            drives = append(drives, string(letter) + ":")
        }
    }

    p.folder = folder

    p.choices(p.drive, drives, string(folder[0]) + ":")

    for dir := range p.Drive.dirs {
        if dir != folder && parentDir(dir) == folder {
            folders = append(folders, fileLeaf(dir))
        }
    }

    slices.Sort(folders)

    if len(folder) > rootBytes {
        folders = append([]string{".."}, folders...)
    }

    mask := p.titles[p.filter.Handle]

    for _, name := range p.Documents() {
        if parentDir(name) != folder {
            continue
        }

        leaf := fileLeaf(name)
        matched, _ := path.Match(mask, leaf)

        if mask == all || matched {
            files = append(files, leaf)
        }
    }

    p.choices(p.folders, folders, "")
    p.choices(p.files, files, "")

    p.titles[p.notice] = folder

    if !p.save {
        p.titles[p.name.Handle] = ""
    }
}

// path resolves one component under the displayed folder. Typed host
// separators and drive prefixes cannot bypass the directory selectors.
func (p *filePicker) path(leaf string) string {
    if leaf == "" || leaf == "." || leaf == ".." || strings.ContainsAny(leaf, "\\/:*?\"<>|") {
        return ""
    }

    return p.Drive.resolve(strings.TrimSuffix(p.folder, "\\") + "\\" + leaf)
}

// message processes list selection and button notifications. Only an
// existing document or a valid virtual save destination can return DID_OK.
func (p *filePicker) message(msg event) {
    id := msg[2] & wordMask

    switch msg[1] {
        case closeMsg:
            p.modal.done = true

        case wmControl:
            switch id {
                case didDriveCB:
                    //CBN_ENTER follows CBN_LBSELECT and must not clear a drive error
                    if msg[2] >> wordBits & wordMask != cbnLBSelect {
                        return
                    }

                    selected := p.titles[p.drive.Handle]

                    if diskettePath(selected) {
                        p.choices(p.drive, p.drive.items, string(p.folder[0]) + ":")

                        p.titles[p.notice] = selected + " " + p.dialogLabel("Drive not ready.", "Laufwerk nicht bereit.")

                        return
                    }

                    p.visit(selected + "\\")

                case didDirectoryLB:
                    name := p.titles[p.folders.Handle]

                    if name == ".." {
                        p.visit(parentDir(p.folder))
                    } else if dir := p.path(name); p.Drive.dirs[dir] {
                        p.visit(dir)
                    }

                case didFilterCB:
                    p.visit(p.folder)

                case didFilesLB:
                    p.titles[p.name.Handle] = p.titles[p.files.Handle]
                    p.titles[p.notice] = p.folder

                case didFilenameEd:
                    p.titles[p.notice] = p.folder
            }

        case command:
            switch id {
                case didCancel:
                    p.modal.done = true

                case didOK:
                    name := strings.TrimSpace(p.titles[p.name.Handle])
                    file := p.path(name)

                    if file == "" || p.Drive.dirs[file] || p.save && file[0] != 'C' {
                        p.titles[p.notice] = p.dialogLabel("Enter a file name.", "Dateinamen eingeben.")

                        return
                    }

                    if !p.save && !slices.Contains(p.Documents(), file) {
                        p.titles[p.notice] = p.dialogLabel("File not found.", "Datei nicht gefunden.")

                        return
                    }

                    p.result = file
                    p.modal.result = didOK
                    p.modal.done = true
            }
    }
}

// SelectImportedFile selects a newly imported virtual document in the open
// file dialog. Importing alone never confirms a selection for the guest.
func (m *Machine) SelectImportedFile(name string) bool {
    if m.modal == nil || m.modal.files == nil || m.modal.files.save {
        return false
    }

    name = m.Drive.resolve(name)

    if name == "" || !slices.Contains(m.Documents(), name) {
        return false
    }

    picker := m.modal.files

    picker.visit(parentDir(name))

    m.titles[picker.name.Handle] = fileLeaf(name)

    return true
}
