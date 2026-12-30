package pm

import (
    "slices"
    "testing"
)

// TestActionBarOwner checks dynamic captions on a manually assembled frame.
// The original frame procedure forwards WM_INITMENU only for FID_MENU.
func TestActionBarOwner(t *testing.T) {
    const (
        heading  = 0x320 // Synthetic guest menu and command identifiers.
        item     = 0x321
        callback = 0 // First and only guest callback.
    )

    m := newCallbackMachine(t, nil)

    var delivered []event

    record := func(_ *Machine, p params) int {
        delivered = append(delivered, event{p[0], p[1], p[2], p[3]})

        return p[1]
    }
    m.imports = []boundImport{{flatExport: &flatExport{name: "MenuReceiver", call: record}}}

    m.words(rasterPage, fcfSysMenu)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})
    client := m.clientHWND
    bar := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible | msActionBar,
        0, 0, apiSurfaceExtent, systemValue(svCyMenu), frame, hwndTop, fidMenu,
    })
    proc := trapAddress(callback)

    if bar == nullHandle || m.winSubclassWindow(params{client, proc}) == nullPointer {
        t.Fatal("the frame needs an action bar and a receiving client")
    }

    m.manualFrame = true

    m.replaceMenuItems(bar, []Menu{{
        ID:       heading,
        Children: []Menu{{ID: item, Label: "\tCtrl+F"}},
    }})

    submenu := m.submenuHandle(bar, &m.Menu[0])
    init := event{client, wmInitMenu, heading, submenu}

    m.prepareMenuLabels()

    if !slices.Contains(delivered, init) {
        t.Fatal("the standard frame did not initialize its client menu", delivered)
    }

    original := m.winSubclassWindow(params{frame, proc})

    if original == nullPointer {
        t.Fatal("could not subclass the frame")
    }

    check := func(owner int) {
        t.Helper()

        var want []event

        if owner != nullHandle {
            want = []event{{owner, wmInitMenu, heading, submenu}, {owner, wmMenuEnd, heading, submenu}}
        }

        delivered = nil

        m.prepareMenuLabels()

        if !slices.Equal(delivered, want) {
            t.Fatalf("caption notifications %v, want %v", delivered, want)
        }
    }

    check(frame)

    for _, owner := range []int{client, nullHandle} {
        if m.winSetOwner(params{bar, owner}) != pmTrue {
            t.Fatal("could not reassign the action bar")
        }

        check(owner)
    }

    delivered = nil

    system := m.children[pair{frame, fidSysMenu}]

    if system == nullHandle {
        t.Fatal("the system menu was not created")
    }

    m.invoke(original, frame, wmInitMenu, fidSysMenu, system)

    if len(delivered) != 0 {
        t.Fatal("a system menu notification reached the client", delivered)
    }

    m.invoke(original, frame, wmInitMenu, heading, submenu)

    if !slices.Equal(delivered, []event{init}) {
        t.Fatal("the delegated action bar notification did not reach the client", delivered)
    }
}

// TestMDIEditorWindowMenu verifies that the original frame marks the active
// document while its Window menu is open and removes the mark on dismissal.
func TestMDIEditorWindowMenu(t *testing.T) {
    const (
        newFile       = 24331 // File > New and Window menu IDs in the original RT_MENU.
        windowMenu    = 800
        firstDocument = 24345 // PMApp cm_MDIWindow0 and cm_MDIWindow1.
        nextDocument  = firstDocument + 1
    )

    m := loadTest(t, "mdiedit.zip", "mdiedit.exe", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    for _, active := range []int{firstDocument, nextDocument} {
        if err := m.Command(newFile); err != nil {
            t.Fatal(err)
        }

        if _, err := m.TrackSubmenu(windowMenu, true); err != nil {
            t.Fatal(err)
        }

        if enabled, checked := m.MenuState(active); !enabled || !checked {
            t.Fatalf("the active document %d has no check mark", active)
        }

        if _, err := m.TrackSubmenu(windowMenu, false); err != nil {
            t.Fatal(err)
        }

        if _, checked := m.MenuState(active); checked {
            t.Fatalf("the dismissed menu kept the check mark on document %d", active)
        }
    }
}
