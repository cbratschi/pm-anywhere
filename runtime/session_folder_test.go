package pm

import (
    "bytes"
    "testing"
)

// TestFolderSessionPaths exercises an explicit package folder without
// granting execution of similarly named files at the drive root or a path
// alias. The parent can alter its files but cannot replace executable code.
func TestFolderSessionPaths(t *testing.T) {
    const (
        launcher   = "PANEL.EXE"
        companion  = "VIEW.EXE"
        folder     = "C:\\PANEL\\"
        absolute   = folder + companion
        appMode    = windowAPI << byteBits // LX application type at bits eight and nine.
        startBytes = 60                    // STARTDATA.Length for the flat request.
        programAt  = 12                    // STARTDATA.PgmName.
        inheritAt  = 28                    // STARTDATA.InheritOpt followed by SessionType.
        data       = rasterPage
        sid        = data + startBytes
        pid        = sid + dwordBytes
        name       = pid + dwordBytes
        untouched  = 0x12345678 // Both output parameters must survive a rejected launch.
    )

    m := newAPIMachine(t)
    parent := addressTestLX("PANEL", false)
    helper := addressTestLX("VIEW", false)

    le.PutUint32(helper[lxModuleFlags:], appMode)
    le.PutUint32(parent[lxModuleFlags:], appMode)

    if err := m.Drive.installApplication(launcher, map[string][]byte{companion: helper}); err != nil {
        t.Fatal(err)
    }

    m.Name = folder + launcher

    if err := m.setSessionSource(m.Name, parent, nil); err != nil {
        t.Fatal(err)
    }

    m.SetSessionPrograms(func() map[string][]byte {
        return map[string][]byte{companion: helper}
    })

    if _, err := m.Drive.Put(absolute, []byte("guest replacement")); err != nil {
        t.Fatal(err)
    }

    m.write(env, []byte(initialEnvironment))
    m.words(data, startBytes)
    m.words(data + programAt, name)

    request := params{data, sid, pid}
    cases := []struct {
        input  string
        mode   int
        target string
    }{
        {"C:\\VIEW.EXE", ssfInheritShell, ""},
        {"C:/PANEL/PANEL.EXE", ssfInheritShell, ""},
        {"C:\\PANEL\\\\PANEL.EXE", ssfInheritShell, ""},
        {"C:\\PANEL\\..\\PANEL\\VIEW.EXE", ssfInheritShell, ""},
        {".\\PANEL.EXE", ssfInheritShell, ""},
        {"C:PANEL.EXE", ssfInheritShell, ""},
        {"PANEL.EXE\\.", ssfInheritShell, ""},
        {"C:\\PANEL\\.\\VIEW.EXE", ssfInheritShell, ""},
        {"PANEL.EXE", ssfInheritParent, m.Name},
        {folder + launcher, ssfInheritShell, m.Name},
        {"view.exe", ssfInheritShell, absolute},
        {absolute, ssfInheritParent, absolute},
    }

    for _, tc := range cases {
        m.words(data + inheritAt, tc.mode)
        m.words(sid, untouched, untouched)
        m.putText(name, tc.input, maxGuestText)

        m.process.sessionID = firstChildSession
        m.process.sessionSlots = singleSession
        m.process.starts = nil
        rc := m.dosStartSession(request)

        if tc.target == "" {
            if rc != rcAccessDenied || m.word(sid) != untouched || m.word(pid) != untouched ||
                m.process.sessionID != firstChildSession || len(m.process.starts) != 0 {
                t.Errorf("invalid name %q consumed a launch (%d)", tc.input, rc)
            }

            continue
        }

        if rc != rcOK || len(m.process.starts) != singleSession {
            t.Errorf("launching %q returned %d", tc.input, rc)

            continue
        }

        start := m.process.starts[0]

        if start.Name != tc.target || tc.target == absolute && !bytes.Equal(start.Image, helper) {
            t.Errorf("%q used another program or guest-written data", tc.input)
        }
    }

    //a bare leaf at the root cannot target a registered sibling in another directory
    m.Drive.cwd['C'] = ""

    if m.packagedProgram(companion, m.Drive.resolve(companion)) || m.sessionInheritance(ssfInheritParent) {
        t.Fatal("accepted an executable shortcut or inherited a changed working directory")
    }
}

// TestFolderSessionOpen checks the selected directory, relative file access
// and module names in a fresh independent process before its first Run.
func TestFolderSessionOpen(t *testing.T) {
    const (
        folder   = "C:\\PANEL\\"
        exe      = "VIEW.EXE"
        library  = "MODULE.DLL"
        document = "VIEW.INI"
    )

    useTestEngine(t)

    start := &SessionStart{
        ChildProgram: ChildProgram{
            Name:      folder + exe,
            Image:     addressTestLX("VIEW", false),
            Libraries: map[string][]byte{library: addressTestLX("MODULE", true)},
        },
        Files: map[string][]byte{folder + document: []byte("configuration")},
    }
    child, err := start.Open()

    if err != nil {
        t.Fatal(err)
    }

    defer child.Close()

    for _, file := range []string{exe, library, document} {
        if _, err := child.Drive.CopyFile(file); err != nil {
            t.Errorf("relative read of %s: %v", file, err)
        }

        if _, err := child.Drive.CopyFile("C:\\" + file); err == nil {
            t.Errorf("unexpected root copy of %s", file)
        }
    }

    if child.Name != start.Name || child.Image.libraries[0].name != folder + library {
        t.Errorf("independent paths %q and %q", child.Name, child.Image.libraries[0].name)
    }

    for _, invalid := range []string{"D:\\VIEW.EXE", "PANEL/VIEW.EXE", "\\VIEW.EXE", "PANEL\\..\\VIEW.EXE"} {
        rejected, err := NewSessionImage(invalid, start.Image, "", nil)

        if rejected != nil {
            rejected.Close()
        }

        if err == nil || rejected != nil {
            t.Errorf("accepted an invalid session handoff path %q", invalid)
        }
    }
}
