package pm

import (
    "slices"
    "testing"
)

// TestWorkplaceFindSetup dispatches the actual PMWP ordinals with no
// DosStartSession import. A failed setup cannot change a property, launch
// anything, consume a reservation or write to a read-only folder.
func TestWorkplaceFindSetup(t *testing.T) {
    const (
        setup    = rasterPage
        find     = "MENUITEMSELECTED=8" // WPMENUID_FIND in WPOBJECT.H.
        folder   = "D:\\DOCS"
        document = folder + "\\NOTE.TXT"
    )

    m := newAPIMachine(t)

    if err := m.Drive.Mount("D", map[string][]byte{"DOCS/NOTE.TXT": []byte("private")}); err != nil {
        t.Fatal(err)
    }

    m.putText(setup, "<WP_DESKTOP>", guestPathBytes)

    desktop := callOrdinal(t, m, "PMWP.252", setup)
    docs := m.queryObject(folder)
    note := m.queryObject(document)
    set := func(handle int, value string) int {
        m.putText(setup, value, guestPathBytes)

        return callOrdinal(t, m, "PMWP.250", handle, setup)
    }

    if set(desktop, find) != pmFalse {
        t.Fatal("opened Find without a host reservation")
    }

    action := func(handle int) error {
        for _, invalid := range []string{
            "MENUITEMSELECTED=9", "MENUITEMSELECTED=8x", find + ";" + find,
            "TITLE=Lost;" + find + ";OPEN=DEFAULT",
        } {
            if set(desktop, invalid) != pmFalse || len(m.workplace[desktop].properties) != 0 {
                t.Fatalf("applied an invalid setup string %q", invalid)
            }
        }

        if set(note, find) != pmFalse || set(docs, "TITLE=Lost;" + find) != pmFalse ||
            len(m.workplace[docs].properties) != 0 {
            t.Fatal("used a file as a search root or changed a read-only folder")
        }

        if set(handle, "menuitemselected=8;") != pmTrue || set(desktop, find) != pmFalse ||
            len(m.workplace[handle].properties) != 0 {
            t.Fatal("Find must consume one slot without becoming a saved property")
        }

        return nil
    }

    starts, err := m.startFromControl(action, docs, firstChildSession, singleSession)

    if err != nil || len(starts) != singleSession || starts[0].Find == nil ||
        starts[0].Find.Folder != folder || !slices.Equal(starts[0].Find.Files, []string{document}) ||
        m.process.sessionID != noSessionID || m.process.sessionSlots != noSessionSlots {
        t.Fatal("missing or unbounded Find request", starts, err)
    }

    child, err := starts[0].Open()

    if err != nil {
        t.Fatal(err)
    }

    defer child.Close()

    if child.titles[child.find.folder.Handle] != folder || child.Drive.HasPath(document) ||
        child.Drive.Letters() != "C" {
        t.Fatal("folder selection granted access to a mounted file")
    }
}

// TestObjectSearchMasks covers whole-name matching, literal punctuation,
// extensionless names, virtual drive roots and similarly prefixed folders.
func TestObjectSearchMasks(t *testing.T) {
    scope := ObjectSearch{
        Folders: []string{"C:\\", "C:\\DOC", "C:\\DOCS", "C:\\DOCS\\SUB", "D:\\"},
        Files: []string{
            "C:\\DOCS\\NOTE.TXT", "C:\\DOCS\\SUB\\NOTE.TXT", "C:\\DOCS\\[A]", "C:\\DOCS\\ÉTÉ",
            "C:\\DOC\\NOTE.TXT", "C:\\README", "D:\\NOTE.TXT",
        },
    }
    cases := []struct {
        mask, folder string
        recursive    bool
        want         []string
    }{
        {"n?te.txT", "C:\\DOCS", true, []string{"C:\\DOCS\\NOTE.TXT", "C:\\DOCS\\SUB\\NOTE.TXT"}},
        {"*.TXT", "C:\\DOC", true, []string{"C:\\DOC\\NOTE.TXT"}},
        {"*.txt", "C:\\DOCS", false, []string{"C:\\DOCS\\NOTE.TXT"}},
        {"*.*", "", false, []string{"C:\\DOCS\\", "C:\\DOC\\", "C:\\README", "D:\\NOTE.TXT"}},
        {"s?b", "C:\\DOCS", true, []string{"C:\\DOCS\\SUB\\"}},
        {"[a]", "", true, []string{"C:\\DOCS\\[A]"}},
        {"é?é", "", true, []string{"C:\\DOCS\\ÉTÉ"}},
        {"NOTE", "", true, nil},
        {"..\\*", "", true, nil},
    }

    for _, tc := range cases {
        if got := scope.matches(tc.mask, tc.folder, tc.recursive); !slices.Equal(got, tc.want) {
            t.Errorf("mask %q in %q returned %q, want %q", tc.mask, tc.folder, got, tc.want)
        }
    }
}

// TestObjectSearchSnapshot refuses malformed browser transfers, including
// orphan paths, directory aliases, invalid roots and oversized file lists.
func TestObjectSearchSnapshot(t *testing.T) {
    root := []string{"C:\\"}
    cases := []ObjectSearch{
        {Folders: root, Folder: "D:\\"},
        {Folders: root, Files: []string{"C:\\..\\A"}},
        {Folders: root, Files: []string{"C:\\SUB\\A"}},
        {Folders: root, Files: []string{"C:\\A", "C:\\A"}},
        {Folders: root, Files: []string{"/etc/file"}},
        {Folders: root, Files: []string{"C:\\"}},
        {Folders: root, Files: []string{"C:\\a"}},
        {Folders: root, Files: make([]string, maxDriveFiles + 1)},
        {Folders: []string{"C:\\", "C:\\A"}, Files: []string{"C:\\A"}},
    }

    for _, scope := range cases {
        if child, err := scope.Open(); err == nil || child != nil {
            t.Errorf("accepted invalid snapshot %+v", scope)
        }
    }
}

// TestWorkplaceFindPopup follows the original Search > Files command into
// a separate PM window. Exercise both keyboard and pointer input and verify
// that returning to the search preserves the mask and current folder.
func TestWorkplaceFindPopup(t *testing.T) {
    const (
        folder       = "C:\\TOOLS"
        direct       = folder + "\\RC.EXE"
        nested       = folder + "\\BIN\\RC.EXE"
        mask         = "r?.exe"
        formFields   = 2 // Name entry and Start Folder drop-down.
        resultFields = 1 // List of matching paths.
    )

    m, handle, item := centerSubmenuItem(t, "Search", "Files...")

    for _, name := range []string{direct, nested, "NOTES.TXT"} {
        if _, err := m.Drive.Put(name, []byte("private")); err != nil {
            t.Fatal(err)
        }
    }

    starts, err := m.PopupClickStarts(handle, item[0], item[1], firstChildSession, singleSession)

    if err != nil || len(starts) != singleSession || m.popupWindow() != nullHandle || m.Modal() {
        t.Fatal("original Files command did not open an independent window", err)
    }

    start := starts[0]

    if start.Find == nil || start.Find.Folder != "" || start.Files != nil || start.Status != nil ||
        start.Image != nil || start.Libraries != nil {
        t.Fatal("the shell inherited executable code or document contents")
    }

    if _, err := m.Drive.Put("LATER.TXT", []byte("later")); err != nil {
        t.Fatal(err)
    }

    if slices.Contains(start.Find.Files, "C:\\LATER.TXT") {
        t.Fatal("later parent changes reached the name snapshot")
    }

    child, err := start.Open()

    if err != nil {
        t.Fatal(err)
    }

    defer child.Close()

    if err := child.RunBatch(); err != nil || child.handle != nullHandle || child.Modal() ||
        child.Title() != "Find Objects" || len(child.Canvas().Fields) != formFields {
        t.Fatal("unexpected Find window", child.Title(), err)
    }

    w := child.find
    at := slices.Index(w.folder.items, folder)

    if at == litNone || w.folder.selection != findAllDrives || w.focus != w.name {
        t.Fatal("missing virtual folder or initial focus")
    }

    if err := child.SetField(w.folder.Handle, "", at); err != nil {
        t.Fatal(err)
    }

    if _, err := child.FocusField(w.name); err != nil {
        t.Fatal(err)
    }

    ran, err := child.EntryKey(w.name, mask, vkEnter, noModifiers)

    if err != nil || !ran || child.Title() != "Find Results - " + mask ||
        len(child.Canvas().Fields) != resultFields ||
        !slices.Equal(child.Canvas().Fields[0].Choices, []string{nested, direct}) {
        t.Fatal("Return did not show both matches", child.Title(), w.list.items, err)
    }

    pressDialogButton(t, child, findReturn)

    if child.Title() != "Find Objects" || w.titles[w.name] != mask || w.folder.selection != at {
        t.Fatal("returning lost the previous search")
    }

    child.SystemLanguage = "de"

    child.SetControlTheme("warp3")
    pressDialogButton(t, child, findSubfolders)
    pressDialogButton(t, child, didOK)

    if child.Title() != "Suchergebnisse - " + mask || !slices.Equal(w.list.items, []string{direct}) {
        t.Fatal("subfolder or language change lost the direct match", child.Title(), w.list.items)
    }

    pressDialogButton(t, child, didCancel)

    if !child.Stopped() || child.ExitCode != rcOK || m.Stopped() || m.Title() != "FBCenter" {
        t.Fatal("closing Find affected the caller")
    }

    centerStart(t, m)
}

// TestWorkplaceTextPopup keeps the separate PMSEEK.EXE request independent
// of the desktop's Find Objects command when the program is unavailable.
func TestWorkplaceTextPopup(t *testing.T) {
    m, handle, item := centerSubmenuItem(t, "Search", "Text...")
    starts, err := m.PopupClickStarts(handle, item[0], item[1], firstChildSession, singleSession)

    if err != nil || len(starts) != noSessionSlots || m.Stopped() {
        t.Fatal("unavailable text search started a session or interrupted the caller", err)
    }
}

// TestObjectSearchControls exercises the independent dialog even without
// any application fixture. Editing the mask and showing help must leave
// Find idle until the user submits the query.
func TestObjectSearchControls(t *testing.T) {
    const (
        document   = "C:\\NOTES.TXT"
        noMatch    = "missing"
        oneMessage = 1 // One PM message box for each Help or unsuccessful Find.
    )

    scope := ObjectSearch{Folders: []string{"C:\\"}, Files: []string{document}}
    m, err := scope.Open()

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    w := m.find

    if err := m.Key(noCharacter, vkF1, noModifiers); err != nil || len(m.TakeDialogs()) != oneMessage {
        t.Fatal("F1 did not show Find help", err)
    }

    if ran, err := m.EntryKey(w.name, "", vkEnter, noModifiers); err != nil || !ran || m.Presentation != w.form {
        t.Fatal("empty query submitted a search", err)
    }

    if err := m.SetField(w.name, noMatch, litNone); err != nil || len(m.TakeDialogs()) != 0 {
        t.Fatal("editing the mask submitted a search", err)
    }

    pressDialogButton(t, m, didOK)

    if m.Presentation != w.form || len(m.TakeDialogs()) != oneMessage || w.focus != w.name {
        t.Fatal("an unsuccessful search lost its original input")
    }

    //a caller's later slice mutation must not replace the displayed paths
    scope.Files[0] = "C:\\UPDATED.TXT"

    if ran, err := m.EntryKey(w.name, "*", vkNewline, noModifiers); err != nil || !ran ||
        !slices.Equal(w.list.items, []string{document}) {
        t.Fatal("the dialog failed to retry with its own copy of the file names", err)
    }

    if err := m.Key(noCharacter, vkEsc, noModifiers); err != nil || !m.Stopped() {
        t.Fatal("Escape did not close the results", err)
    }
}
