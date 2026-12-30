package pm

// FILEDLG is packed for the flat OS/2 API in PMSTDDLG.H. Only the extended
// header supplies the custom dialog ID, after the optional multiple-file list.
const (
    fileProcOffset     = fileButtonOffset + dwordBytes
    fileModuleOffset   = filePathOffset - dwordBytes
    fileTemplateOffset = fileListEnd
    fileTemplateEnd    = fileTemplateOffset + wordBytes

    fdsCustom       = 0x0002 // FDS_CUSTOM.
    fdsModeless     = 0x0040 // FDS_MODELESS.
    fdsOpenDialog   = 0x0100 // FDS_OPEN_DIALOG.
    fdsEnableFileLB = 0x0800 // FDS_ENABLEFILELB.
    fdsEFSelection  = 0      // FDS_EFSELECTION.
    fdsLBSelection  = 1      // FDS_LBSELECTION.

    fdsErrInvalidDialog       = 3
    fdsErrInvalidVersion      = 10
    fdsErrInvalidCustomHandle = 11
    fdsErrDialogLoadError     = 12

    wmUser      = 0x1000      // WM_USER in PMWIN.H.
    fdmFilter   = wmUser + 40 // FDM_FILTER.
    fdmValidate = wmUser + 41 // FDM_VALIDATE.
    qwlUser     = 0           // QWL_USER, the application field of the dialog.
)

// fileDialogError records a failed invocation without returning a file or
// allowing an incomplete custom template to fall back to a different dialog.
func (m *Machine) fileDialogError(address, code int) int {
    const noResult = 0 // No button was pressed when dialog creation failed.

    m.words(address + fileResultOffset, noResult, code)

    return nullHandle
}

// chooseDocument creates a stock or guest-supplied modal file picker. Give
// the original procedure first access to each message, including WM_INITDLG.
// The guest owns FILEDLG, which stays available through WM_DESTROY.
func (m *Machine) chooseDocument(args params) int {
    const (
        width  = 448 // PM client size of the stock template in logical pixels.
        height = 316
    )

    address := args[2]
    flags := m.word(address + fileFlagsOffset)
    save := flags & fdsSaveAsDialog != 0
    multiple := flags & fdsMultipleSel != 0
    procedure := m.word(address + fileProcOffset)
    custom := flags & fdsCustom != 0
    picker := filePicker{Machine: m, save: save, multiple: multiple, address: address, flags: flags}

    if m.word(address) < fileListOffset {
        return m.fileDialogError(address, fdsErrInvalidVersion)
    }

    //this chooser owns a modal loop and cannot return a live modeless handle
    kind := flags & (fdsOpenDialog | fdsSaveAsDialog)

    if kind != fdsOpenDialog && kind != fdsSaveAsDialog || flags & fdsModeless != 0 {
        return m.fileDialogError(address, fdsErrInvalidDialog)
    }

    if !m.validDialogProcedure(procedure) {
        return m.fileDialogError(address, fdsErrInvalidCustomHandle)
    }

    for _, offset := range []int{fileTitleOffset, fileButtonOffset} {
        if pointer := m.word(address + offset); pointer != nullPointer {
            if _, valid := m.pmStringAt(pointer, m.queueEncoding()); !valid {
                return m.fileDialogError(address, fdsErrInvalidCustomHandle)
            }
        }
    }

    if custom {
        if m.word(address) < fileTemplateEnd || !m.guestBuffer(address, fileTemplateEnd, readAccess) {
            return m.fileDialogError(address, fdsErrInvalidVersion)
        }

        handle := m.word(address + fileModuleOffset)
        module := m.dialogModule(handle)

        if module == nil {
            return m.fileDialogError(address, fdsErrInvalidCustomHandle)
        }

        id := int(le.Uint16(m.read(address + fileTemplateOffset, wordBytes)))
        template := params{args[0], args[1], procedure, handle, id, address}

        m.pushFrame()

        m.modal = &modalDialog{result: didCancel, files: &picker}

        picker.attach()

        if m.loadDialogTemplate(template, module, module.Resource(rtDialog, id), nil) == nullHandle {
            m.Presentation = m.previous

            return m.fileDialogError(address, fdsErrDialogLoadError)
        }
    } else {
        title := m.queueText(m.word(address + fileTitleOffset))
        ok := m.queueText(m.word(address + fileButtonOffset))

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

        m.startSystemDialog(title, width, height, didCancel, nil)

        m.modal.files = &picker
        m.procs[m.clientHWND] = procedure
        m.owners[m.clientHWND] = args[1]

        picker.attach()
        picker.create(ok)

        if procedure != nullPointer {
            m.send(m.clientHWND, wmInitDlg, unusedParam, address)
        }
    }

    if procedure == nullPointer {
        m.modal.system = picker.message

        picker.initialize()
    }

    result := m.processDialog(m.clientHWND, m.modal)

    //a procedure may set szFullFile itself and call WinDismissDlg
    if procedure != nullPointer && result == didOK && picker.result == "" {
        picker.result = m.pathTextLimit(address + filePathOffset, guestPathBytes)
    }

    if !m.finishFileDialog(address, result, multiple, picker.result, picker.selected) {
        return nullHandle
    }

    return pmTrue
}

// attach exposes the same FILEDLG address on the guest dialog and its
// associated frame before the first application callback.
func (p *filePicker) attach() {
    p.winSetWindowULong(params{p.frameHWND, qwlUser, p.address})
    p.winSetWindowULong(params{p.clientHWND, qwlUser, p.address})
}

// field finds an existing template control of the requested class. Optional
// selectors can be absent, so no controls are synthesized for a custom layout.
func (p *filePicker) field(id, class int) *standardControl {
    c := p.controls[p.children[pair{p.clientHWND, id}]]

    if c == nil || c.Class != class {
        return nil
    }

    return c
}

// initialize binds stock control IDs only after the template has been loaded.
// A guest can supply additional controls and adjust them around this call.
func (p *filePicker) initialize() {
    if p.initialized {
        return
    }

    if p.flags & fdsCustom != 0 {
        p.name = p.field(didFilenameEd, wcEntryField)
        p.drive = p.field(didDriveCB, wcComboBox)
        p.filter = p.field(didFilterCB, wcComboBox)
        p.folders = p.field(didDirectoryLB, wcListBox)
        p.files = p.field(didFilesLB, wcListBox)

        if p.name != nil {
            p.name.limit = guestPathBytes - 1
        }

        if address := p.word(p.address + fileTitleOffset); address != nullPointer {
            if title, ok := p.pmStringAt(address, p.queueEncoding()); ok {
                p.titles[p.frameHWND], p.titles[p.clientHWND] = title, title
            }
        }

        if address := p.word(p.address + fileButtonOffset); address != nullPointer {
            if button := p.field(didOK, wcButton); button != nil {
                if caption, ok := p.pmStringAt(address, p.queueEncoding()); ok {
                    p.titles[button.Handle] = caption
                }
            }
        }

        if p.multiple && p.files != nil {
            p.setWindowStyle(p.files.Handle, lsMultipleSel | lsExtendedSel, lsMultipleSel | lsExtendedSel)
        }
    }

    if p.save && p.files != nil && p.flags & fdsEnableFileLB == 0 {
        p.winEnableWindow(params{p.files.Handle, pmFalse})
    }

    p.initialized = true

    p.populate(p.pathTextLimit(p.address + filePathOffset, guestPathBytes))
}

// dispatch implements WinDefFileDlgProc for the active dialog only. Invoke
// ordinary dialog processing for messages the file picker does not consume.
func (p *filePicker) dispatch(msg params) int {
    switch msg[1] {
        case wmInitDlg:
            p.initialize()

            return pmFalse

        case fdmFilter, fdmValidate:
            return pmTrue

        case wmChar:
            //PM4 topic 1505 also applies to templates without a BS_DEFAULT button
            if p.name != nil && p.focus == p.name.Handle && dialogActivation(msg[2], msg[3]) &&
                msg[3] >> wordBits & wordMask != vkEsc && p.activationButton(msg[0]) == nullHandle {
                if button := p.field(didOK, wcButton); button != nil {
                    p.sendWindowMessage(params{button.Handle, bmClick, pmFalse, unusedParam})

                    return pmTrue
                }
            }

        case wmControl:
            p.message(event{msg[0], msg[1], msg[2], msg[3]})

            return unhandledMessage

        case command:
            switch msg[2] & wordMask {
                case didCancel, didOK:
                    p.message(event{msg[0], msg[1], msg[2], msg[3]})

                    return pmTrue
            }
    }

    return p.winDefDlgProc(msg)
}

// fileRequest gives the guest procedure a temporary ASCIIZ name while it
// filters a row or validates a virtual path. Nested callbacks have separate
// stack frames and cannot see a host address.
func (p *filePicker) fileRequest(message int, name string, source int) bool {
    if p.modal == nil || p.modal.done || p.modal.files != p {
        return false
    }

    if p.procs[p.clientHWND] == nullPointer {
        return true
    }

    saved := p.reg(sp)
    address := saved - guestPathBytes

    if !p.guestBuffer(address, guestPathBytes, writeAccess) {
        return false
    }

    p.set(sp, address)

    defer p.set(sp, saved)

    if _, rc := p.writePath(address, guestPathBytes, name); rc != rcOK {
        return false
    }

    accepted := p.send(p.clientHWND, message, address, source) != pmFalse

    return accepted && p.modal != nil && !p.modal.done && p.modal.files == p
}
