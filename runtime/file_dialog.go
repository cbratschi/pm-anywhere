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
    multiple            bool // FDS_MULTIPLESEL enables an extended file list.
    folder              string
    result              string
    selected            []string // Confirmed virtual paths in list order.
    name, drive, filter *standardControl
    folders, files      *standardControl
    notice              int
    address             int // FILEDLG lives until the modal call returns.
    flags               int
    initialized         bool
    mask                string // The initial mask also works without a DID_FILTER_CB.
    visiting            bool
    imported            string   // Virtual host-import path awaiting a guest turn.
    directories         []string // Virtual paths indexed by the displayed directory rows.
}

// fileField registers a stock editor or list in the shared PM field model.
func (p *filePicker) fileField(id, class, style, x, y, width, height int) *standardControl {
    handle := p.addSystemControl(id, class, style, "", x, y, width, height)
    control := p.controls[handle]
    control.limit = guestPathBytes - 1

    return control
}

// choices replaces the list and its optional selected value together,
// without synthesizing user notifications during a directory change.
func (p *filePicker) choices(c *standardControl, values []string, selected string) {
    if c == nil || p.modal.done || p.controls[c.Handle] != c {
        return
    }

    p.controlMessage(c, lmDeleteAll, unusedParam, unusedParam)

    if c.Class == wcListBox && c.Style & lsOwnerDraw != 0 {
        for _, value := range values {
            if p.modal.done || p.controls[c.Handle] != c || len(c.items) >= maxListItems {
                return
            }

            p.insertListRow(c, len(c.items), value)
        }
    } else {
        c.items = values
        c.handles = make([]int, len(values))
    }

    c.selection = slices.Index(c.items, selected)
    p.titles[c.Handle] = selected
}

// create lays out PM controls in logical pixels. Initial wildcard masks
// are offered alongside the all-files filter and never used as save names.
func (p *filePicker) create(ok string) {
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

    fileStyle := lsHorzScroll

    if p.multiple {
        fileStyle |= lsMultipleSel | lsExtendedSel
    }

    p.folders = p.fileField(didDirectoryLB, wcListBox, lsHorzScroll, margin, listY, listWidth, listHeight)
    p.files = p.fileField(didFilesLB, wcListBox, fileStyle, listX, listY, listWidth, listHeight)
    p.notice = p.addSystemControl(fileNoticeID, wcStatic, ssText, "", margin, noticeY, wide, labelHeight)

    p.addSystemControl(didOK, wcButton, bsDefault, ok, okX, margin, buttonWidth, buttonHeight)
    p.addSystemControl(didCancel, wcButton, bsPushButton, cancel, cancelX, margin, buttonWidth, buttonHeight)
}

// populate initializes the name, filter and directory contents for the
// default dialog and for controls supplied by a custom template.
func (p *filePicker) populate(initial string) {
    const all = "*.*"

    folder := p.Drive.resolve(".")
    name := p.Drive.resolve(initial)

    if name != "" && p.selectablePath(name) && p.Drive.dirs[parentDir(name)] {
        folder = parentDir(name)
        name = p.pathLabel(fileLeaf(name))
    } else {
        name = ""
    }

    if folder == "" || !p.selectablePath(folder) || p.save && !p.Drive.writablePath(folder) {
        folder = "C:\\"
    }

    masks := []string{all}

    if strings.ContainsAny(name, "*?") && name != all {
        masks = []string{name, all}
    }

    p.mask = masks[0]

    p.choices(p.filter, masks, p.mask)
    p.visit(folder)

    if p.name != nil && !p.modal.done && p.controls[p.name.Handle] == p.name {
        p.titles[p.name.Handle] = name

        p.scrollToName(name)
    }
}

// scrollToName follows the File Name field in the sorted virtual file list.
// Leave the selection unchanged until the user chooses a row.
func (p *filePicker) scrollToName(name string) {
    if p.files == nil || len(p.files.items) == 0 || strings.ContainsAny(name, "*?") {
        return
    }

    row, _ := slices.BinarySearch(p.files.items, p.pathLabel(strings.ToUpper(name)))

    p.files.setListTop(min(row, len(p.files.items) - 1))
}

// fileLeaf returns a canonical virtual path's final component.
func fileLeaf(name string) string {
    return name[strings.LastIndexByte(name, '\\') + 1:]
}

// pathLabel projects a validated filename into a reversible display spelling.
// The picker keeps canonical keys for lookup and returns only process bytes.
func (p *filePicker) pathLabel(name string) string {
    text, _ := p.fileEncoding().spelling(name)

    return text
}

// visit enumerates one guest directory. Parent navigation stops at the
// mounted root. Save As exposes every drive with guest write access.
func (p *filePicker) visit(folder string) {
    const all = "*.*" // OS/2 also matches names without extensions.

    if p.visiting || p.modal.done || !p.Drive.dirs[folder] {
        return
    }

    p.visiting = true

    defer func() {
        p.visiting = false
    }()

    var drives, folders, files []string

    for _, letter := range disketteLetters + p.Drive.Letters() {
        if !p.save || p.Drive.Writable(string(letter)) {
            drives = append(drives, string(letter) + ":")
        }
    }

    p.folder = folder

    p.choices(p.drive, drives, string(folder[0]) + ":")

    for dir := range p.Drive.dirs {
        if dir != folder && parentDir(dir) == folder && p.selectablePath(dir) {
            folders = append(folders, dir)
        }
    }

    slices.Sort(folders)

    mask := p.mask

    if p.filter != nil {
        mask = p.titles[p.filter.Handle]
    }

    for _, name := range p.GuestDocuments() {
        if parentDir(name) != folder {
            continue
        }

        leaf := fileLeaf(name)
        matched, _ := path.Match(mask, leaf)

        if (mask == all || matched) && p.fileRequest(fdmFilter, leaf, nullPointer) {
            files = append(files, p.pathLabel(leaf))
        }
    }

    slices.Sort(files)
    p.directoryRows(folder, folders)
    p.choices(p.files, files, "")

    p.showNotice(p.pathLabel(folder))

    if !p.save && p.name != nil && !p.modal.done && p.controls[p.name.Handle] == p.name {
        if strings.ContainsAny(p.titles[p.name.Handle], "*?") {
            p.titles[p.name.Handle] = mask
        } else {
            p.titles[p.name.Handle] = ""
        }
    }
}

// showNotice updates the stock dialog's status area. Guest templates need
// not supply this auxiliary control.
func (p *filePicker) showNotice(text string) {
    if p.notice != nullHandle {
        p.titles[p.notice] = text
    }
}

// directoryRows follows PM4 topic 1507. Parent rows come first, with each
// level indented. Keep canonical paths separate from the displayed text.
func (p *filePicker) directoryRows(folder string, children []string) {
    if p.folders == nil {
        return
    }

    const indent = "  " // One directory level in the text fallback.

    var paths []string

    for current := folder; ; current = parentDir(current) {
        paths = append(paths, current)

        if current == parentDir(current) {
            break
        }
    }

    slices.Reverse(paths)

    active := len(paths) - 1
    p.directories = append(paths, children...)
    labels := make([]string, len(p.directories))
    labels[0] = paths[0]

    for i := 1; i < len(labels); i++ {
        labels[i] = strings.Repeat(indent, min(i, active + 1)) + p.pathLabel(fileLeaf(p.directories[i]))
    }

    p.choices(p.folders, labels, labels[active])
}

// path resolves a leaf, a relative path or an absolute OS/2 path entirely
// inside the displayed virtual drive or another mounted drive. A typed
// path cannot create directories or change the process working directory.
func (p *filePicker) path(name string) string {
    const volume = len("C:") // Drive letter and colon before an OS/2 root.

    if strings.Contains(name, "/") || len(p.folder) <= volume {
        return ""
    }

    folder := p.folder

    if drive, rest, qualified := strings.Cut(name, ":"); qualified {
        if len(drive) != len("C") || !strings.HasPrefix(rest, "\\") {
            return ""
        }

        folder = drive + ":\\"
        name = rest
    }

    if strings.HasPrefix(name, "\\") {
        folder = folder[:volume] + "\\"
        name = name[1:]
    }

    if !validTreePath(strings.ReplaceAll(name, "\\", "/")) {
        return ""
    }

    file := p.Drive.resolve(strings.TrimSuffix(folder, "\\") + "\\" + name)

    if file == "" || !p.selectablePath(file) || !p.Drive.dirs[parentDir(file)] ||
        p.save && !p.Drive.writablePath(file) ||
        strings.HasPrefix(file[volume:], "\\DEV\\") || strings.HasPrefix(file[volume:], "\\PIPE\\") ||
        reservedFileDevice(fileLeaf(file)) {
        return ""
    }

    return file
}

// reservedFileDevice excludes device names from the file selector. The
// virtual drive has already folded the leaf to uppercase.
func reservedFileDevice(leaf string) bool {
    device, _, _ := strings.Cut(leaf, ".")
    device = strings.TrimSpace(device)

    switch device {
        case "CON", "PRN", "AUX", "NUL", "CLOCK$", "KBD$", "MOUSE$", "SCREEN$":
            return true
    }

    for _, prefix := range []string{"COM", "LPT"} {
        if port, ok := strings.CutPrefix(device, prefix); ok && port != "" &&
            strings.Trim(port, "0123456789") == "" {
            return true
        }
    }

    return configDeviceName(device) != ""
}

// message processes list selection and button notifications. Only an
// existing document or a valid virtual save destination can return DID_OK.
func (p *filePicker) message(msg event) {
    if !p.initialized {
        return
    }

    id := msg[2] & wordMask

    switch msg[1] {
        case closeMsg:
            p.modal.done = true

        case wmControl:
            switch id {
                case didDriveCB:
                    //CBN_ENTER follows CBN_LBSELECT and must not clear a drive error
                    if p.drive == nil || msg[2] >> wordBits & wordMask != cbnLBSelect {
                        return
                    }

                    selected := p.titles[p.drive.Handle]

                    if diskettePath(selected) {
                        p.choices(p.drive, p.drive.items, string(p.folder[0]) + ":")

                        p.showNotice(selected + " " + p.dialogLabel("Drive not ready.", "Laufwerk nicht bereit."))

                        return
                    }

                    root := selected + "\\"

                    if p.Drive.dirs[root] && (!p.save || p.Drive.writablePath(root)) {
                        p.visit(root)
                    }

                case didDirectoryLB:
                    if p.folders == nil || msg[2] >> wordBits & wordMask != lnEnter {
                        return
                    }

                    row := p.folders.selection

                    if row >= 0 && row < len(p.directories) && p.Drive.dirs[p.directories[row]] {
                        p.visit(p.directories[row])
                    }

                case didFilterCB:
                    if msg[2] >> wordBits & wordMask == cbnLBSelect {
                        p.visit(p.folder)
                    }

                case didFilesLB:
                    if p.files == nil || p.name == nil {
                        return
                    }

                    switch msg[2] >> wordBits & wordMask {
                        case lnSelect:
                            p.titles[p.name.Handle] = p.titles[p.files.Handle]

                            p.showNotice(p.folder)

                        case lnEnter:
                            if p.files.selection != litNone {
                                p.accept()
                            }
                    }

                case didFilenameEd:
                    if p.name == nil || msg[2] >> wordBits & wordMask != enChange {
                        return
                    }

                    p.scrollToName(p.titles[p.name.Handle])

                    if p.multiple && p.files != nil {
                        p.files.selection = litNone
                        p.files.list = nil
                        p.titles[p.files.Handle] = ""
                    }

                    p.showNotice(p.folder)
            }

        case command:
            switch id {
                case didCancel:
                    p.modal.done = true

                case didOK:
                    p.accept()
            }
    }
}

// accept applies the same virtual path, device and selection checks for
// the dialog's default button and a file list activation.
func (p *filePicker) accept() {
    if p.name == nil {
        return
    }

    name := strings.TrimSpace(p.titles[p.name.Handle])
    file := p.path(name)

    if file == "" || p.Drive.dirs[file] {
        p.showNotice(p.dialogLabel("Enter a file name.", "Dateinamen eingeben."))

        return
    }

    paths, valid := p.selectedFiles()

    if !valid || len(paths) == 0 && !p.save && !slices.Contains(p.Documents(), file) {
        p.showNotice(p.dialogLabel("File not found.", "Datei nicht gefunden."))

        return
    }

    if len(paths) != 0 {
        for _, path := range paths {
            if !p.fileRequest(fdmValidate, path, fdsLBSelection) {
                return
            }
        }
    } else if !p.fileRequest(fdmValidate, file, fdsEFSelection) {
        return
    }

    p.result = file
    p.selected = paths
    p.modal.result = didOK
    p.modal.done = true
}

// SelectImportedFile selects a newly imported virtual document in the open
// file dialog. Importing alone never confirms a selection for the guest.
func (m *Machine) SelectImportedFile(name string) bool {
    if m.modal == nil || m.modal.files == nil || m.modal.files.save ||
        !m.modal.files.initialized || m.modal.files.name == nil || m.Busy() {
        return false
    }

    name = m.Drive.resolve(name)

    if name == "" || !m.selectablePath(name) || !slices.Contains(m.Documents(), name) {
        return false
    }

    picker := m.modal.files
    picker.imported = name

    return m.Run() == nil && picker.imported == ""
}

// selectImport refreshes the directory on the active guest queue. Filtering
// and owner-drawn list callbacks must run under the ordinary guest budget.
func (p *filePicker) selectImport() {
    name := p.imported
    p.imported = ""

    p.visit(parentDir(name))

    if !p.modal.done && p.controls[p.name.Handle] == p.name {
        p.titles[p.name.Handle] = p.pathLabel(fileLeaf(name))

        p.scrollToName(fileLeaf(name))
    }
}
