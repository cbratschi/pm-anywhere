package pm

import (
    "slices"
    "strings"
)

// findNameLabel and the following private IDs are local to the two Find
// clients. The standard action and dismissal buttons use DID_OK and DID_CANCEL.
const (
    findNameLabel = didCancel + 1 + iota
    findName
    findFolderFrame
    findFolderLabel
    findFolder
    findLocate
    findOptions
    findSubfolders
    findSave
    findMore
    findHelp
    findResults
    findReturn
)

// findAllDrives is the first combo row, before any canonical folder name.
const findAllDrives = 0

// findWindow owns two fixed PM clients in one independent shell frame.
// Returning to the form preserves the mask, folder and subfolder selection.
type findWindow struct {
    *Machine
    scope         ObjectSearch
    form, results *Presentation
    name, recurse int
    folder, list  *standardControl
    query         string
}

// prepare lays out the Find Objects and Find Results clients in logical
// PM pels after IBM SG24-4719-00, figures 37 and 39. Keep unsupported
// commands disabled. The list presents full paths to distinguish namesakes.
func (w *findWindow) prepare() {
    const (
        formWidth     = 412
        formHeight    = 218
        resultWidth   = 500
        resultHeight  = 300
        edge          = 14
        inset         = 8
        left          = edge + inset
        buttonWidth   = 88
        buttonHeight  = 26
        buttonGap     = 12
        buttonRight   = formWidth - left - buttonWidth
        buttonCenter  = (formWidth - buttonWidth) / 2
        fieldX        = 108
        fieldHeight   = 22
        captionWidth  = fieldX - left
        fieldWidth    = formWidth - left - fieldX
        nameY         = formHeight - edge - fieldHeight
        folderY       = nameY - fieldHeight - 2 * inset
        comboWidth    = buttonRight - inset - fieldX
        frameWidth    = formWidth - 2 * edge
        frameHeight   = fieldHeight + 3 * inset // Allow for the empty group box's title line.
        optionsY      = edge + buttonHeight + inset
        optionsWidth  = buttonRight - left - buttonGap
        optionsHeight = folderY - 2 * inset - optionsY
        optionWidth   = optionsWidth - 2 * inset
        optionX       = left + inset
        saveY         = optionsY + inset
        recurseY      = saveY + fieldHeight
        moreY         = optionsY + (optionsHeight - buttonHeight) / 2
        listY         = edge + buttonHeight + buttonGap
        listWidth     = resultWidth - 2 * edge
        listHeight    = resultHeight - edge - listY
        returnX       = (resultWidth - buttonWidth) / 2
        resultPitch   = buttonWidth + buttonGap
        text          = ssText | dtVCenter
        unavailable   = bsPushButton | wsDisabled
    )

    field := func(id, class, style, x, y, width int) int {
        return w.addSystemControl(id, class, style, "", x, y, width, fieldHeight)
    }
    button := func(p *Presentation, id, style, x int) {
        p.addSystemControl(id, wcButton, style, "", x, edge, buttonWidth, buttonHeight)
    }
    w.form = w.Presentation

    w.prepareClient(w.form, formWidth, formHeight)
    field(findNameLabel, wcStatic, text, left, nameY, captionWidth)

    w.name = field(findName, wcEntryField, entryMargin, fieldX, nameY, fieldWidth)
    w.controls[w.name].limit = guestPathBytes - 1
    w.focus = w.name

    w.addSystemControl(findFolderFrame, wcStatic, ssGroupBox, "", edge, folderY - inset, frameWidth, frameHeight)
    field(findFolderLabel, wcStatic, text, left, folderY, captionWidth)

    combo := field(findFolder, wcComboBox, cbsDropdownList, fieldX, folderY, comboWidth)
    w.folder = w.controls[combo]
    w.folder.items = append([]string{""}, w.scope.Folders...)
    w.folder.handles = make([]int, len(w.folder.items))
    w.folder.selection = slices.Index(w.folder.items, w.scope.Folder)

    field(findLocate, wcButton, unavailable, buttonRight, folderY, buttonWidth)
    w.addSystemControl(findOptions, wcStatic, ssGroupBox, "", left, optionsY, optionsWidth, optionsHeight)

    w.recurse = field(findSubfolders, wcButton, bsAutoCheckbox, optionX, recurseY, optionWidth)

    w.setButtonCheck(w.controls[w.recurse].dialogItem, checked)
    field(findSave, wcButton, bsAutoCheckbox | wsDisabled, optionX, saveY, optionWidth)
    w.addSystemControl(findMore, wcButton, unavailable, "", buttonRight, moreY, buttonWidth, buttonHeight)
    button(w.form, didOK, bsDefault, left)
    button(w.form, didCancel, bsPushButton, buttonCenter)
    button(w.form, findHelp, bsPushButton, buttonRight)

    //separate handles prevent a delayed edit from reaching the results list
    p := newPresentation()
    p.serial = w.serial
    p.clientHWND = p.next()
    w.results = p

    w.prepareClient(p, resultWidth, resultHeight)

    list := p.addSystemControl(findResults, wcListBox, lsHorzScroll, "", edge, listY, listWidth, listHeight)
    w.list = p.controls[list]

    button(p, didCancel, bsPushButton, returnX - resultPitch)
    button(p, findReturn, bsPushButton, returnX)
    button(p, findHelp, bsPushButton, returnX + resultPitch)

    w.serial = p.serial

    w.translate()
}

// prepareClient sets up a dialog-border frame with no suspended LX owner.
func (w *findWindow) prepareClient(p *Presentation, width, height int) {
    p.find = w
    p.frameFlags = fcfTitleBar | fcfSysMenu | fcfDlgBorder
    p.parents[p.frameHWND] = hwndDesktop
    p.parents[p.clientHWND] = p.frameHWND

    p.setDialogSize(pair{width, height})
}

// translate refreshes system captions without replacing an editor draft,
// changing the start folder or translating virtual names.
func (w *findWindow) translate() {
    set := func(id int, english, german string) {
        handle := w.children[pair{w.clientHWND, id}]
        w.titles[handle] = w.dialogLabel(english, german)
    }

    title := w.dialogLabel("Find Objects", "Objekte suchen")

    if w.Presentation == w.form {
        set(findNameLabel, "Name:", "Name:")
        set(findFolderLabel, "Start Folder:", "Startordner:")
        set(findLocate, "~Locate...", "~Auswählen...")
        set(findOptions, "Options", "Optionen")
        set(findSubfolders, "Search All ~Subfolders", "Alle ~Unterordner durchsuchen")
        set(findSave, "Save ~Results", "~Ergebnisse speichern")
        set(findMore, "~More...", "~Mehr...")
        set(didOK, "~Find", "~Suchen")
        set(didCancel, "~Cancel", "~Abbrechen")

        w.folder.items[findAllDrives] = w.dialogLabel("<All Local Drives>", "<Alle lokalen Laufwerke>")

        w.listTitle(w.folder)
    } else {
        title = w.dialogLabel("Find Results - ", "Suchergebnisse - ") + w.query

        set(didCancel, "~Close", "~Schliessen")
        set(findReturn, "~Return", "~Zurück")
    }

    set(findHelp, "~Help", "~Hilfe")

    w.titles[w.frameHWND] = title
    w.titles[w.clientHWND] = title
}

// display switches the active client without creating a new task or
// letting an input event from the previous client operate on this one.
func (w *findWindow) display(p *Presentation, focus int) {
    p.warp3, p.ecs = w.warp3, w.ecs
    p.serial = w.serial
    w.queue = nil
    w.Presentation = p
    w.focus = focus

    w.translate()
}

// submit searches only on an explicit Find command. A directory change,
// EN_CHANGE notification or empty query must not submit the dialog.
func (w *findWindow) submit() {
    w.query = strings.TrimSpace(w.titles[w.name])
    w.focus = w.name

    if w.query == "" || w.folder.selection == litNone {
        return
    }

    folder := ""

    if w.folder.selection != findAllDrives {
        folder = w.folder.items[w.folder.selection]
    }

    rows := w.scope.matches(w.query, folder, w.checks[w.recurse] == checked)

    if len(rows) == 0 {
        w.dialogs = append(w.dialogs, Dialog{
            Title: w.Title(),
            Text:  w.dialogLabel("No matching objects were found.", "Keine passenden Objekte gefunden."),
        })

        return
    }

    w.display(w.results, w.list.Handle)
    w.controlMessage(w.list, lmDeleteAll, unusedParam, unusedParam)

    w.list.items = rows
    w.list.handles = make([]int, len(rows))
}

// help describes the supported search scope without launching a help file.
func (w *findWindow) help() {
    text := w.dialogLabel(
        "Enter a file or folder name. Use * for any number of characters and ? for one character. " +
            "Select a start folder or search all virtual drives as they were when Find opened.",
        "Geben Sie einen Datei- oder Ordnernamen ein. * steht für beliebig viele Zeichen, ? für ein Zeichen. " +
            "Wählen Sie einen Startordner oder durchsuchen Sie alle virtuellen Laufwerke. " +
            "Die Suche verwendet den Stand beim Öffnen des Fensters.",
    )

    if w.Presentation == w.results {
        text = w.dialogLabel(
            "The list shows virtual paths. Folder names end in a backslash. Choose Return to change the search.",
            "Die Liste zeigt virtuelle Pfade. Ordnernamen enden mit einem umgekehrten Schrägstrich. " +
                "Mit Zurück ändern Sie die Suche.",
        )
    }

    w.dialogs = append(w.dialogs, Dialog{Title: w.Title(), Text: text})
}

// dispatch processes PM focus, activation keys and button commands on
// the owning host thread. The calling application continues independently.
func (w *findWindow) dispatch() {
    if w.stopped {
        return
    }

    w.translate()
    w.deliverInputFocus()

    for len(w.queue) != 0 && !w.stopped {
        msg := w.retrieveMessage(true)

        if msg[1] == wmChar {
            if dialogActivation(msg[2], msg[3]) {
                w.defaultDialogKey(w.clientHWND, msg[2], msg[3], false)
            } else if msg[2] & (kcVirtualKey | kcKeyUp | keyModifiers) == kcVirtualKey &&
                msg[3] >> wordBits & wordMask == vkF1 {
                w.help()
            }

            continue
        }

        if msg[0] != w.clientHWND {
            continue
        }

        switch msg[1] {
            case closeMsg:
                w.Close()

            case command:
                switch msg[2] & wordMask {
                    case didOK:
                        if w.Presentation == w.form {
                            w.submit()
                        }

                    case findReturn:
                        if w.Presentation == w.results {
                            w.display(w.form, w.name)
                        }

                    case findHelp:
                        w.help()

                    case didCancel:
                        w.Close()
                }
        }
    }
}
