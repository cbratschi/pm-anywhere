package pm

import (
    "bytes"
    "strings"
    "testing"
)

// TestSystemCatalog compares the loader's names with DOS file, directory,
// module and Workplace queries. Raw service binaries must never be invented.
func TestSystemCatalog(t *testing.T) {
    const (
        name       = rasterPage
        output     = name + guestPathBytes
        search     = output + guestPathBytes
        count      = search + dwordBytes
        oneEntry   = 1 // One FILEFINDBUF3 for an exact name.
        attributes = fileReadOnly
        nameLength = 1 // The cchName byte precedes each directory name.
        fileName   = findStatus + statusBytes + nameLength

        //compare PM Cmd's default DIR search with DIR /A:S, which requires FILE_SYSTEM
        ordinary   = fileDirectory | fileReadOnly
        systemOnly = fileSystem | fileSystem << mustHaveShift
    )

    m := newAPIMachine(t)

    if err := m.prepareGuestDirectories(); err != nil {
        t.Fatal(err)
    }

    for _, unavailable := range []string{
        systemViewer,
        systemCommand,
        "C:\\OS2\\DLL\\REXX.DLL",
        "C:\\OS2\\DLL\\UNKNOWN.DLL",
    } {
        if m.searchableFile(unavailable) {
            t.Fatal("unavailable service exposed", unavailable)
        }
    }

    m.term = &terminal{windowed: true}

    for _, path := range []string{"C:\\OS2\\DLL\\PMWIN.DLL", "C:\\OS2\\DLL\\SOM.DLL", "C:\\OS2\\VIEW.EXE"} {
        m.putText(name, strings.ToLower(path), guestPathBytes)

        if !m.searchableFile(path) || m.queryObject(path) == nullHandle ||
            m.pathInfo(params{name, filStandard, output, statusBytes}) != rcOK ||
            m.word(output + statusAttributes) != attributes || m.word(output + statusSize) != 0 {
            t.Fatal("inconsistent service status", path)
        }

        m.words(count, oneEntry)

        if m.findFirst(params{name, search, ordinary, output, guestPathBytes, count, filStandard}) != rcOK ||
            m.word(count) != oneEntry || m.word(output + findStatus + statusAttributes) != attributes ||
            m.text(output + fileName) != path[strings.LastIndexByte(path, '\\') + 1:] {
            t.Fatal("inconsistent service listing", path)
        }

        m.words(count, oneEntry)

        if m.findFirst(params{name, search, systemOnly, output, guestPathBytes, count, filStandard}) != rcNoMoreFiles {
            t.Fatal("read-only service matched a system-only search", path)
        }

        if rc, _, _ := m.Drive.open(path, openActionOpenIfExists, openAccessReadOnly); rc != rcAccessDenied {
            t.Fatal("service unexpectedly returned raw bytes", path, rc)
        }

        if strings.HasSuffix(path, ".DLL") {
            handle := m.moduleHandle(path)

            if handle == nullHandle || m.dosQueryModuleName(params{handle, guestPathBytes, output}) != rcOK ||
                m.text(output) != path || m.dosQueryAppType(params{name, output}) != rcOK ||
                m.word(output) != app32Bit | appDLL {
                t.Fatal("loader name or type mismatch", path)
            }
        }
    }
}

// TestSystemProtection checks destructive DOS operations and imports against
// case and path aliases. A private sibling must still be installable.
func TestSystemProtection(t *testing.T) {
    const (
        sibling  = "C:\\OS2\\DLL\\LOCAL.DLL"
        outside  = "C:\\ALTERNATE.DLL"
        original = "independent guest library"
        update   = openActionReplaceIfExists | openActionCreateIfNew
    )

    m := newAPIMachine(t)
    d := m.Drive

    if err := m.prepareGuestDirectories(); err != nil {
        t.Fatal(err)
    }

    if _, err := d.Put(sibling, []byte(original)); err != nil {
        t.Fatal(err)
    }

    for _, name := range []string{
        "c:/os2/./dll/pmwin.dll",
        "C:\\OS2\\SYSTEM\\OSO001.MSG",
        "C:\\OS2\\VIEW.EXE",
        "C:\\OS2\\CMD.EXE",
    } {
        key := d.resolve(name)

        if rc, _, _ := d.open(name, update, openAccessReadWrite); rc != rcAccessDenied {
            t.Fatal("replace", name, rc)
        }

        if _, err := d.Put(name, []byte(original)); err == nil {
            t.Fatal("import", name)
        }

        if _, err := d.Put(name + "\\CHILD", []byte(original)); err == nil {
            t.Fatal("directory import", name)
        }

        if d.changeFile(name, "", false) != rcAccessDenied ||
            d.changeFile(name, outside, true) != rcAccessDenied ||
            d.changeFile(sibling, name, true) != rcAccessDenied ||
            d.copyPath(sibling, name, copyExisting) != rcAccessDenied ||
            m.setFileInfo(key, params{nullPointer, filStandard, rasterPage, statusBytes}) != rcAccessDenied ||
            m.createDirectory(name, nullPointer) != rcAccessDenied ||
            d.SavePath(name) != "" || d.HasPath(key) {
            t.Fatal("protected path accepted a mutation", key)
        }
    }

    if string(d.files[sibling]) != original || d.changeFile(sibling, outside, true) != rcOK ||
        d.changeFile(outside, "", false) != rcOK {
        t.Fatal("unrelated library could not be installed and removed")
    }

    if _, err := d.Put("C:/OS2/DLL/../VIEW.EXE", []byte(original)); err == nil {
        t.Fatal("accepted a parent traversal")
    }

    for _, dir := range []string{systemLibraries, systemMessages, systemRoot} {
        if rc := d.removeDirectory(dir); rc != rcAccessDenied {
            t.Fatal("removed a system directory", dir, rc)
        }
    }
}

// TestSystemInterpreter checks the protected command image, private ownership,
// environment overrides and the snapshot boundary of an installed session.
func TestSystemInterpreter(t *testing.T) {
    useTestEngine(t)

    const (
        caller      = "C:\\SETUP.EXE"
        interpreter = "C:\\OS2\\CMD.EXE"
        followup    = "C:\\ALTERNATE.EXE"
        signature   = "LX" // Bare linear executable header, without a DOS stub.
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    if _, err := drive.Put(caller, sessionImage("SETUP", true)); err != nil {
        t.Fatal(err)
    }

    m, err := drive.StartProgram(caller, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    image := sessionImage("INTERPRETER", false)
    original := bytes.Clone(image)

    if err := m.SetCommandProcessor(image); err == nil {
        t.Fatal("command image without a session grant")
    }

    if err := m.EnableCommandSession(); err != nil {
        t.Fatal(err)
    }

    if err := m.SetCommandProcessor(image); err != nil {
        t.Fatal(err)
    }

    clear(image)

    if !m.searchableFile(interpreter) || m.text(m.environmentValue("COMSPEC")) != interpreter ||
        m.text(m.environmentValue("OS2_SHELL")) != interpreter ||
        !bytes.Equal(m.Drive.fileData(interpreter), original) || drive.fileSize(interpreter) != 0 {
        t.Fatal("protected image is missing or shared with its caller")
    }

    if err := m.SetEnvironment([]string{"COMSPEC=" + followup}); err != nil ||
        m.text(m.environmentValue("COMSPEC")) != followup {
        t.Fatal("guest setting was not preserved", err)
    }

    program := m.relatedProgram("cmd.exe")

    if program == nil || program.Name != interpreter || !bytes.Equal(program.Image, original) {
        t.Fatal("bare command could not be resolved")
    }

    rc, handle, _ := m.Drive.open(interpreter, openActionOpenIfExists, openAccessReadOnly)

    if rc != rcOK {
        t.Fatal("read-only interpreter open", rc)
    }

    output := m.Image.stack - page
    count := output + dwordBytes

    if m.dosRead(params{handle, output, len(signature), count}) != rcOK || m.word(count) != len(signature) ||
        !bytes.Equal(m.read(output, len(signature)), original[:len(signature)]) ||
        m.dosWrite(params{handle, output, len(signature), count}) != rcAccessDenied ||
        m.dosClose(params{handle}) != rcOK {
        t.Fatal("interpreter file access")
    }

    snapshot, err := m.Drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    if _, persisted := snapshot.Entries["OS2/CMD.EXE"]; persisted {
        t.Fatal("interpreter copied into the persistent volume")
    }
}

// TestSystemMessages reads the installed MKMSGF file through a DOS handle.
// Localized text and missing IDs must match the direct guest service.
func TestSystemMessages(t *testing.T) {
    const (
        source   = "C:\\OS2\\SYSTEM\\OSO001.MSG"
        copyPath = "C:\\OTHER.MSG"
        chunk    = guestPathBytes // Repeated small DOS reads also exercise handle position.
        count    = rasterPage + chunk
        absent   = 7 // No SYS0007 in the built-in dictionary.
    )

    for _, locale := range []string{"de_CH", "en", "unknown"} {
        m := newAPIMachine(t)
        m.SystemLanguage = locale

        if err := m.prepareGuestDirectories(); err != nil {
            t.Fatal(err)
        }

        if m.fileInfo(source, params{nullPointer, filStandard, rasterPage, statusBytes}) != rcOK {
            t.Fatal("no guest status for", source)
        }

        size := m.word(rasterPage + statusSize)
        rc, handle, _ := m.Drive.open(source, openActionOpenIfExists, openAccessReadOnly)

        if rc != rcOK || size == 0 {
            t.Fatal("no system messages", rc, size)
        }

        var data []byte

        for len(data) < size {
            if m.dosRead(params{handle, rasterPage, chunk, count}) != rcOK || m.word(count) == 0 {
                t.Fatal("short catalog read", len(data), size)
            }

            data = append(data, m.read(rasterPage, m.word(count))...)
        }

        if m.dosClose(params{handle}) != rcOK || len(data) != size ||
            m.Drive.copyPath(source, copyPath, copyExisting) != rcOK ||
            !bytes.Equal(m.Drive.files[copyPath], data) {
            t.Fatal("unexpected message file size or copy")
        }

        for _, id := range []int{rcFileNotFound, rcAccessDenied, absent, rcMessageNotFound} {
            want, code := m.systemMessage(id)
            text, rc := catalogMessage(data, id)

            if rc != code || !bytes.Equal(want, text) {
                t.Fatalf("%s message %d = %q (%d), expected %q (%d)", locale, id, text, rc, want, code)
            }
        }
    }
}

// TestSystemRestoreProtection checks both the browser volume image and
// native file tree before the system directories have been initialized.
// A failed restore must leave unrelated files and metadata intact.
func TestSystemRestoreProtection(t *testing.T) {
    const (
        saved       = "C:\\SAVED.TXT"
        contents    = "keep this file"
        library     = "OS2/DLL/PMWIN.DLL"
        other       = "C:\\OS2\\DLL\\EXTRA.DLL"
        systemDrive = "C"
    )

    m := newAPIMachine(t)
    d := m.Drive

    if _, err := d.Put(saved, []byte(contents)); err != nil {
        t.Fatal(err)
    }

    for _, relative := range []string{"OS2", "OS2/DLL", "OS2/SYSTEM", library, library + "/DATA", "os2/cmd.exe"} {
        name := "C:\\" + strings.ReplaceAll(relative, "/", "\\")

        if _, err := d.Put(name, []byte(contents)); err == nil {
            t.Fatal("accepted a file over a protected directory or service", name)
        }

        candidate := map[string][]byte{relative: []byte(contents), "NEW.TXT": []byte(contents)}

        if err := d.RestoreWorkspaceFiles(candidate, nil, nil); err == nil ||
            d.HasPath("C:\\NEW.TXT") || string(d.files[saved]) != contents {
            t.Fatal("native restore published an invalid tree", name)
        }
    }

    if err := m.prepareGuestDirectories(); err != nil {
        t.Fatal(err)
    }

    if _, err := d.Put(other, []byte(contents)); err != nil {
        t.Fatal(err)
    }

    image, err := d.SnapshotVolume(systemDrive)

    if err != nil {
        t.Fatal(err)
    }

    for rel := range image.Entries {
        if systemReserved("C:\\" + strings.ReplaceAll(rel, "/", "\\")) {
            t.Fatal("serialized a service", rel)
        }
    }

    image.Entries[library] = []byte(contents)
    image.Status[library] = image.Status["OS2/DLL/EXTRA.DLL"]

    if err := d.RestoreWorkspace(image); err == nil || d.HasPath("C:\\OS2\\DLL\\PMWIN.DLL") ||
        string(d.files[other]) != contents {
        t.Fatal("a workspace replaced a protected DLL or damaged a neighboring file")
    }

    delete(image.Entries, library)
    delete(image.Status, library)

    if err := d.RestoreWorkspace(image); err != nil || !m.searchableFile(systemPath) {
        t.Fatal("a clean restore lost a service", err)
    }
}

// TestSystemServiceAliases rejects an imported tree or sibling executable
// that would hide an API-only entry. Other executables stay selectable.
func TestSystemServiceAliases(t *testing.T) {
    const (
        launcher = "C:\\OS2\\START.EXE"
        helper   = "C:\\OS2\\OTHER.EXE"
        tree     = "C:\\STAGING"
        service  = "C:\\OS2\\DLL\\PMWIN.DLL"
    )

    m := newAPIMachine(t)

    if err := m.prepareGuestDirectories(); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put(tree + "\\DLL\\PMWIN.DLL", []byte("candidate")); err != nil {
        t.Fatal(err)
    }

    if m.Drive.copyPath(tree, systemRoot, copyExisting) != rcAccessDenied ||
        m.Drive.HasPath(service) || !m.searchableFile(service) {
        t.Fatal("copied a whole tree into the service catalog")
    }

    if err := m.setSessionSource(launcher, addressTestLX("START", false), nil); err != nil {
        t.Fatal(err)
    }

    m.SetSessionPrograms(func() map[string][]byte {
        return map[string][]byte{
            "VIEW.EXE":  addressTestLX("VIEW", false),
            "CMD.EXE":   addressTestLX("CMD", false),
            "OTHER.EXE": addressTestLX("OTHER", false),
        }
    })

    if m.searchableFile(systemCommand) || m.searchableFile(systemViewer) || !m.searchableFile(helper) {
        t.Fatal("a sibling masked a service or prevented an unrelated program from loading")
    }
}
