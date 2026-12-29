package pm

import "testing"

// registryDialogID identifies the synthetic DLGTEMPLATE. All of its children
// use one rectangle, measured in logical pels outside the template.
const (
    registryDialogID = 0x1291
    registryWidth    = 96
    registryHeight   = 32
    registryHidden   = 0 // No WS_VISIBLE during initialization.
)

// registryDialog builds a DLGTEMPLATE with a caller-supplied root style
// and no text or presentation parameters.
// Its root owns the entire array of following DLGTITEM records.
func registryDialog(items []dialogItem, style int) []byte {
    const (
        header = 7 * wordBytes // DLGTEMPLATE up to the first DLGTITEM.
        width  = registryWidth / pixelsPerDialogUnit
        height = registryHeight / pixelsPerDialogUnit
        absent = wordMask // No offPresParams or offCtlData.
    )

    words := []uint16{0, 0, guestCodePage, header, 0, 0, 0}
    root := dialogItem{ID: registryDialogID, Class: wcFrame, Style: style}
    children := uint16(len(items))

    for _, item := range append([]dialogItem{root}, items...) {
        //status, child count, class and text descriptors, style, rectangle, ID and offsets
        words = append(words,
            0, children, 0, uint16(item.Class), 0, 0,
            uint16(item.Style), uint16(item.Style >> wordBits),
            0, 0, width, height, uint16(item.ID), absent, absent,
        )

        children = 0
    }

    raw := make([]byte, len(words) * wordBytes)
    words[0] = uint16(len(raw))

    for i, word := range words {
        le.PutUint16(raw[i * wordBytes:], word)
    }

    return raw
}

// TestControlRegistry compares PM control metadata and BM_CLICK while the
// template's root is still hidden. The implicit entry belongs to its spin
// button and must never appear as an extra editor in the dialog.
func TestControlRegistry(t *testing.T) {
    const (
        idBase = 0x3971 // Arbitrary IDs unrelated to dialog commands.
        limit  = 5      // Maximum spin entry length in guest characters.
    )

    classes := []int{
        wcButton, wcComboBox, wcStatic, wcEntryField, wcListBox, wcScrollbar,
        wcMLE, wcSpinButton, wcContainer, wcSlider, wcValueSet, wcNotebook,
    }
    items := make([]dialogItem, len(classes))
    dynamic := &Machine{Presentation: newPresentation()}
    system := &Machine{Presentation: newPresentation()}

    for i, class := range classes {
        id := idBase + i
        style := wsVisible

        if class != wcStatic {
            style |= wsTabStop
        }

        if class == wcButton {
            style |= bsAutoCheckbox
        }

        if class == wcStatic {
            style |= wsDisabled | ssText
        }

        items[i] = dialogItem{ID: id, Class: class, Style: style}

        dynamic.winCreateWindow(params{
            dynamic.clientHWND,
            systemClassPrefix | class,
            nullPointer,
            style,
            0,
            0,
            registryWidth,
            registryHeight,
            nullHandle,
            nullHandle,
            id,
        })
        system.addSystemControl(id, class, style, "", 0, 0, registryWidth, registryHeight)
    }

    resource := &Machine{Presentation: newPresentation(), Image: &Image{}}
    resource.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog(items, registryHidden)}

    resource.loadDialog(params{hwndDesktop, hwndDesktop, nullPointer, nullHandle, registryDialogID})

    for _, m := range []*Machine{resource, dynamic, system} {
        if got := len(m.clientItems()); got != len(items) {
            t.Fatalf("got %d visible controls, want %d", got, len(items))
        }

        for _, item := range items {
            h := m.winWindowFromID(params{m.clientHWND, item.ID})
            c := m.controls[h]

            if c == nil || c.Class != item.Class || c.Handle != h || c.ID != item.ID ||
                c.Style != item.Style || c.owner != m.clientHWND || m.owners[h] != c.owner ||
                m.systemClasses[h] != item.Class || m.Disabled[h] != (item.Style & wsDisabled != 0) ||
                m.values[pair{h, qwlStyle}] != item.Style {
                t.Fatalf("inconsistent registration for class %d, handle %d", item.Class, h)
            }

            switch item.Class {
                case wcButton:
                    if m.send(h, bmClick, pmFalse, unusedParam) != unhandledMessage ||
                        m.send(h, bmQueryCheck, nullPointer, nullPointer) != checked ||
                        m.winDefWindowProc(params{h, bmSetCheck, unchecked}) != checked ||
                        m.winDefWindowProc(params{h, bmQueryCheck}) != unchecked {
                        t.Fatal("button state differed between send and default processing")
                    }

                    m.winEnableWindow(params{h, pmFalse})

                    if m.send(h, bmClick, pmFalse, unusedParam) != unhandledMessage || m.checks[h] != unchecked {
                        t.Fatal("disabled button was activated")
                    }

                case wcScrollbar:
                    if _, ok := m.scrollbars[h]; !ok {
                        t.Fatal("scrollbar has no message state")
                    }

                case wcListBox:
                    other := dynamic.winWindowFromID(params{dynamic.clientHWND, item.ID})

                    if m.sizes[h] != dynamic.sizes[other] {
                        t.Fatal("list height changed with the creation path")
                    }

                case wcNotebook:
                    if book := m.books[h]; book == nil || book.id != item.ID {
                        t.Fatal("notebook has no page state")
                    }

                case wcSpinButton:
                    entry := m.winWindowFromID(params{h, spinEntryID})

                    if m.send(h, spbmSetTextLimit, limit, nullPointer) != pmTrue ||
                        m.systemClasses[entry] != wcEntryField || m.parents[entry] != h ||
                        m.controls[entry] == nil || m.controls[entry].limit != limit {
                        t.Fatal("spin button did not initialize its entry field")
                    }

                    m.destroyWindow(h)

                    if m.winWindowFromID(params{h, spinEntryID}) != nullHandle ||
                        m.controls[entry] != nil || m.liveWindow(entry) {
                        t.Fatal("destroyed spin button left its entry field behind")
                    }
            }
        }
    }
}

// TestControlMessageClass checks that an open dialog cannot turn other
// windows into buttons or lists. Combo children share a single list but
// expose the messages of their respective classes.
func TestControlMessageClass(t *testing.T) {
    const (
        buttonID  = 45
        comboID   = 56
        listID    = 67
        unchanged = "Caption"
        row       = "First"
        first     = 0 // Zero-based list index.
        rowCount  = 1
        noRows    = 0
    )

    m := newAPIMachine(t)
    button := m.addSystemControl(buttonID, wcButton, bsPushButton, unchanged, 0, 0, registryWidth, registryHeight)
    combo := m.addSystemControl(comboID, wcComboBox, cbsDropdown, "", 0, 0, registryWidth, registryHeight)
    list := m.addSystemControl(listID, wcListBox, lsNoAdjustPos, "", 0, 0, registryWidth, registryHeight)
    edit := m.winWindowFromID(params{combo, comboEditID})
    child := m.winWindowFromID(params{combo, comboListID})
    m.titles[m.clientHWND] = unchanged

    m.write(rasterPage, []byte(row + "\x00"))

    for _, h := range []int{m.clientHWND, edit, list, combo} {
        if m.send(h, bmSetCheck, checked, nullPointer) != unhandledMessage || m.checks[h] != unchecked {
            t.Fatalf("BM_SETCHECK changed unrelated handle %d", h)
        }
    }

    for _, h := range []int{m.clientHWND, button} {
        m.send(h, lmInsertItem, first, rasterPage)

        if m.titles[h] != unchanged || m.send(h, lmDeleteAll, nullPointer, nullPointer) != unhandledMessage ||
            m.titles[h] != unchanged {
            t.Fatalf("list message changed the caption of handle %d", h)
        }
    }

    m.send(edit, lmInsertItem, first, rasterPage)

    if m.send(combo, lmQueryItemCount, nullPointer, nullPointer) != noRows {
        t.Fatal("combo entry field accepted list messages")
    }

    for _, h := range []int{child, list} {
        if m.send(h, lmInsertItem, first, rasterPage) != first ||
            m.winDefWindowProc(params{h, lmQueryItemCount}) != rowCount ||
            m.send(h, lmQueryItemTextLength, first, nullPointer) != len(row) ||
            m.winDefWindowProc(params{h, lmDeleteAll}) != pmTrue ||
            m.send(h, lmQueryItemCount, nullPointer, nullPointer) != noRows {
            t.Fatalf("list state lost for handle %d", h)
        }
    }
}

// registryDialogProc clicks the ID supplied to WM_INITDLG and records the
// synchronous owner notification and check state in guest memory. When
// installed as a subclass, it returns each unhandled message ID unchanged.
func registryDialogProc(m *Machine, p params) int {
    switch p[1] {
        case wmInitDlg:
            return m.winSendDlgItemMsg(params{p[0], p[3], bmClick})

        case wmControl:
            state := m.send(p[3], bmQueryCheck, unusedParam, unusedParam)

            m.words(rasterPage, p[2], p[3], state)

            return pmTrue
    }

    return p[1]
}

// TestControlSubclass checks that the stock procedure works during WM_INITDLG.
// A subsequent subclass must receive the message first and can explicitly
// delegate to WinDefWindowProc.
func TestControlSubclass(t *testing.T) {
    const (
        buttonID = 71 // Hidden check box selected before the dialog is shown.
        owner    = rasterPage
        button   = owner + dwordBytes
        state    = button + dwordBytes
    )

    m := newCallbackMachine(t, nil)
    proc := trapAddress(0)
    m.imports = []boundImport{{flatExport: &flatExport{name: "RegistryDialog", call: registryDialogProc}}}
    items := []dialogItem{{ID: buttonID, Class: wcButton, Style: bsAutoCheckbox}}
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog(items, registryHidden)}

    root := m.loadDialog(params{hwndDesktop, hwndDesktop, proc, nullHandle, registryDialogID, buttonID})
    h := m.winWindowFromID(params{root, buttonID})

    if h == nullHandle || m.word(owner) != buttonID | bnClicked << wordBits ||
        m.word(button) != h || m.word(state) != checked {
        t.Fatal("WM_INITDLG did not deliver BN_CLICKED with the new state")
    }

    m.winSubclassWindow(params{h, proc})

    if m.send(h, bmSetCheck, unchecked, unusedParam) != bmSetCheck || m.checks[h] != checked ||
        m.winDefWindowProc(params{h, bmSetCheck, unchecked}) != checked || m.checks[h] != unchecked {
        t.Fatal("stock button processing bypassed the subclass or failed when delegated")
    }
}

// TestControlFrameIDs checks that a frame can show and query two live
// labels sharing the same 16-bit ID, even after one is renamed.
func TestControlFrameIDs(t *testing.T) {
    const (
        labelID = wordMask // Resource compilers use -1 for anonymous static labels.
        nextID  = 82
        labels  = 2
    )

    m := &Machine{Presentation: newPresentation()}
    label := params{
        m.clientHWND,
        systemClassPrefix | wcStatic,
        nullPointer,
        wsVisible | ssText,
        0,
        0,
        registryWidth,
        registryHeight,
        nullHandle,
        nullHandle,
        labelID,
    }
    first := m.winCreateWindow(label)
    last := m.winCreateWindow(label)
    items := m.frameItems(m.clientHWND)

    if len(items) != labels || items[0].Handle != first || items[1].Handle != last ||
        m.windowID(first) != labelID || m.windowID(last) != labelID {
        t.Fatal("repeated static IDs lost one of the live labels")
    }

    m.setWindowID(first, nextID)

    if m.winWindowFromID(params{m.clientHWND, labelID}) != last ||
        m.winWindowFromID(params{m.clientHWND, nextID}) != first {
        t.Fatal("renaming one static removed its sibling")
    }

    label[0] = first
    nested := m.winCreateWindow(label)

    if m.enumDialogItem(m.clientHWND, nested, ediNextGroupItem) != last {
        t.Fatal("WinEnumDlgItem did not resolve a nested child to its immediate ancestor")
    }
}

// TestControlDataPaths compares the packed scales in the final DLGTITEM
// with those copied from SLDCDATA by WinCreateWindow.
func TestControlDataPaths(t *testing.T) {
    const (
        sliderID  = 91
        primary   = 19 | 5 << wordBits // Nineteen increments spaced five pels apart.
        secondary = 4 | 30 << wordBits // Four ticks on the opposite scale.
    )

    m := newAPIMachine(t)
    items := []dialogItem{{ID: sliderID, Class: wcSlider, Style: wsVisible}}
    raw := registryDialog(items, wsVisible)
    offset := len(raw)

    //offCtlData is the last USHORT before the appended SLDCDATA
    le.PutUint16(raw[offset - wordBytes:], uint16(offset))

    raw = le.AppendUint32(raw, sliderDataSize)
    raw = le.AppendUint32(raw, primary)
    raw = le.AppendUint32(raw, secondary)

    le.PutUint16(raw, uint16(len(raw)))

    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}
    root := m.loadDialog(params{hwndDesktop, hwndDesktop, nullPointer, nullHandle, registryDialogID})
    resource := m.winWindowFromID(params{root, sliderID})

    m.words(rasterPage, sliderDataSize, primary, secondary)

    dynamic := m.winCreateWindow(params{
        root,
        systemClassPrefix | wcSlider,
        nullPointer,
        wsVisible,
        0,
        0,
        registryWidth,
        registryHeight,
        root,
        nullHandle,
        sliderID,
        rasterPage,
    })

    for _, h := range []int{resource, dynamic} {
        if m.values[pair{h, sliderScale1}] != primary || m.values[pair{h, sliderScale2}] != secondary {
            t.Fatalf("control %d lost the packed SLDCDATA", h)
        }
    }
}

// TestActiveControlPage loads identical children into different notebook
// pages. Only the active handle should be found at the painted position.
func TestActiveControlPage(t *testing.T) {
    const (
        bookID  = 91
        childID = 92
        first   = 1 // BKM page IDs are one-based.
        second  = 2
        books   = 1 // The sole top-level item is the notebook.
        width   = 3 * registryWidth
        height  = 4 * registryHeight
    )

    for _, dynamic := range []bool{false, true} {
        m := &Machine{Presentation: newPresentation(), Image: &Image{}}
        items := []dialogItem{{ID: childID, Class: wcButton, Style: wsVisible | wsTabStop | bsPushButton}}
        m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog(items, wsVisible)}

        var h int

        if dynamic {
            h = m.winCreateWindow(params{
                m.clientHWND,
                systemClassPrefix | wcNotebook,
                nullPointer,
                wsVisible | wsTabStop | bksTabbedDialog,
                0,
                0,
                width,
                height,
                nullHandle,
                nullHandle,
                bookID,
            })
        } else {
            h = m.addSystemControl(bookID, wcNotebook, bksTabbedDialog, "", 0, 0, width, height)
        }

        book := m.books[h]
        load := params{h, h, nullPointer, nullHandle, registryDialogID}
        a := m.loadDialog(load)
        b := m.loadDialog(load)
        book.pages = []bookPage{{window: a, style: bkaMajor}, {window: b, style: bkaMajor}}

        for _, active := range []int{first, second} {
            book.active = active
            outer := m.clientItems()

            if len(outer) != books || outer[0].Handle != h {
                t.Fatal("notebook children appeared outside their page")
            }

            _, painted := m.bookLayout(outer[0], book)
            stops := m.dialogStops(outer)

            if len(painted) != len(items) || len(stops) != len(outer) + len(painted) ||
                stops[0].Handle != h || stops[1] != painted[0] {
                t.Fatal("notebook focus order differs from the active page")
            }

            target := painted[0]
            x := target.X + target.W / 2
            y := m.sizes[m.clientHWND][1] - 1 - target.Y - target.H / 2

            if button, _ := m.buttonAt(x, y); button != target.Handle {
                t.Fatal("notebook pointer target differs from the focused button")
            }

            for _, parent := range []int{a, b} {
                child := m.winWindowFromID(params{parent, childID})
                item, ok := m.activeDialogItem(child)
                visible := book.pages[active - 1].window == parent

                if ok != visible || ok && item != target {
                    t.Fatal("notebook lookup differs from the active page geometry")
                }
            }
        }
    }
}
