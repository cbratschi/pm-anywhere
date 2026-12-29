package pm

import (
    "slices"
    "testing"
)

// TestWorkplaceViews exercises the virtual program's two registered view
// codes. A new wpOpen request, an unrelated object or a folder-specific
// view must not silently switch to the current window.
func TestWorkplaceViews(t *testing.T) {
    const (
        api          = "PMWP.286"
        program      = "TOOLS\\TEST.EXE"
        content      = "TOOLS\\NOTES.TXT"
        openContents = 1   // OPEN_CONTENTS
        openTree     = 101 // WPFolder OPEN_TREE
        invalidFlags = 2   // Neither TRUE nor FALSE in the final BOOL argument.
    )

    m := newAPIMachine(t)

    for _, path := range []string{program, content} {
        if _, err := m.Drive.Put(path, []byte("fixture")); err != nil {
            t.Fatal(err)
        }
    }

    m.Name = m.Drive.resolve(program)
    current := m.queryObject(program)
    folder := m.queryObject("C:\\TOOLS")
    document := m.queryObject(content)

    if current == nullHandle || folder == nullHandle || document == nullHandle {
        t.Fatal("missing session object")
    }

    for _, view := range []int{openDefault, openRunning} {
        m.activeWindow = nullHandle

        if callOrdinal(t, m, api, current, view, pmFalse) != pmFalse ||
            callOrdinal(t, m, api, document, view, pmTrue) != pmFalse ||
            callOrdinal(t, m, api, folder, view, pmTrue) != pmFalse ||
            m.activeWindow != nullHandle || len(m.queue) != 0 {
            t.Fatal("opened a new or unassociated object in the calling window")
        }

        if callOrdinal(t, m, api, current, view, pmTrue) != pmTrue || m.activeWindow != m.frameHWND {
            t.Fatalf("could not surface the running program view %d", view)
        }
    }

    for _, view := range []int{openContents, openTree} {
        if callOrdinal(t, m, api, current, view, pmTrue) != pmFalse ||
            callOrdinal(t, m, api, folder, view, pmTrue) != pmFalse {
            t.Fatalf("claimed an unregistered folder view %d", view)
        }
    }

    if callOrdinal(t, m, api, current, openDefault, invalidFlags) != pmFalse ||
        m.takePMError(false) & wordMask != wperrInvalidFlags ||
        callOrdinal(t, m, api, nullHandle, openDefault, pmTrue) != pmFalse ||
        m.takePMError(false) & wordMask != wperrObjectNotFound {
        t.Fatal("wrong error for invalid WinOpenObject parameters")
    }
}

// TestFrameTitleAndFolder ensures a live compound entry and owner-drawn
// pane neither override the frame caption nor become a WPFolder association.
func TestFrameTitleAndFolder(t *testing.T) {
    const (
        address     = "C:\\"
        folderName  = "<WP_DESKTOP>"
        parentTitle = "Parent document"
        dialogTitle = "Dialog"
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", address)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    title := m.Title()
    folder := m.queryObject(folderName)
    pending := slices.Clone(m.queue)

    if view := m.Browser(); view == nil || view.Address != address || title == address ||
        title == "" || folder == nullHandle {
        t.Fatal("expected a named frame with a separate address control")
    }

    if m.winOpenObject(params{folder, openDefault, pmTrue}) != pmFalse ||
        !slices.Equal(pending, m.queue) || m.Browser().Address != address {
        t.Fatal("an unsupported WPFolder request changed the caller")
    }

    parent := newPresentation()
    parent.frameHWND = m.next()
    parent.titles[parent.frameHWND] = parentTitle
    parent.modal = &modalDialog{frame: m.next()}
    parent.titles[parent.modal.frame] = dialogTitle
    m.previous = parent
    want := []FrameInfo{
        {Handle: m.frameHWND, Title: title},
        {Handle: parent.frameHWND, Title: parentTitle},
    }

    if got := m.Frames(); !slices.Equal(got, want) {
        t.Fatalf("frame captions %+v, want %+v", got, want)
    }
}
