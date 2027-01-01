package pm

import (
    "bytes"
    "testing"
    "time"
)

// installedTestDrive builds an executable and two candidate DLLs on an
// isolated volume. Neither fixture needs an external program or SDK.
func installedTestDrive(t *testing.T) *Drive {
    t.Helper()
    useTestEngine(t)

    const config = "REM SET PATH=D:\\\r\n" +
        "SET PATH=C:\\MISSING\r\nset Path=C:\\BIN;\r\n" +
        "LIBPATH=C:\\LIB;C:\\OTHER;\r\nSET DPATH=C:\\DATA\r\n" +
        "SET USER_INI=C:\\CFG\\USER.INI\r\nSET SYSTEM_INI=C:\\CFG\\SYSTEM.INI\r\n" +
        "RUN=C:\\NEVER.EXE\r\n"

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    for name, data := range map[string][]byte{
        "C:\\CONFIG.SYS":      []byte(config),
        "C:\\BIN\\APP.EXE":    addressTestLX("PROGRAM", false),
        "C:\\LIB\\TOOL.DLL":   addressTestLX("INTERNAL", true),
        "C:\\OTHER\\TOOL.DLL": []byte("later invalid duplicate"),
        "C:\\LIB\\PMWIN.DLL":  []byte("system namespace"),
        "C:\\LIB\\BAD.DLL":    []byte("invalid payload"),
    } {
        if _, err := drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    return drive
}

// TestSystemDriveBoot checks precedence, case-insensitive names, separate
// guest profile paths, file sharing and isolation of process state.
func TestSystemDriveBoot(t *testing.T) {
    drive := installedTestDrive(t)
    first, err := drive.StartProgram("app", "")

    if err != nil {
        t.Fatal(err)
    }

    if first.Name != "C:\\BIN\\APP.EXE" || first.text(first.environmentValue("DPATH")) != "C:\\DATA" ||
        first.text(first.environmentValue("PATH")) != "C:\\BIN;" || first.environmentValue("LIBPATH") != nullPointer ||
        first.environmentValue("RUN") != nullPointer ||
        first.process.profiles.profilePath(hiniUserProfile) != "C:\\CFG\\USER.INI" ||
        first.process.profiles.profilePath(hiniSystemProfile) != "C:\\CFG\\SYSTEM.INI" {
        first.Close()
        t.Fatal("incorrect guest startup environment")
    }

    const note = "made by the first program"

    key := profileName{"Application", "Saved"}
    original := bytes.Clone(drive.files[userProfilePath])
    code := first.saveProfile("C:\\CFG\\USER.INI", profileValues{key: []byte(note)})
    first.Drive.cwd['C'] = "BIN"
    _, err = first.Drive.Put("DATA.TXT", []byte(note))

    first.Close()

    if code != rcOK || err != nil || !bytes.Equal(drive.files[userProfilePath], original) {
        t.Fatal("profile write or file creation", code, err)
    }

    second, err := drive.StartProgram("C:\\bin\\app.exe", "")

    if err != nil {
        t.Fatal(err)
    }

    defer second.Close()

    values, code := second.loadProfile(second.process.profiles.profilePath(hiniUserProfile))

    if code != rcOK || string(values[key]) != note || second.Drive.HasPath("DATA.TXT") ||
        !second.Drive.HasPath("C:\\BIN\\DATA.TXT") {
        t.Fatal("lost shared file, user profile or private working directory")
    }
}

// TestInstalledLibraryLookup checks lazy loading, ordering, absence of
// host lookup, isolation from mounted code and recovery from an invalid DLL.
func TestInstalledLibraryLookup(t *testing.T) {
    drive := installedTestDrive(t)

    if err := drive.Mount("D", map[string][]byte{
        "IMPORTED.EXE": addressTestLX("OUTSIDE", false),
        "IMPORTED.DLL": addressTestLX("OUTSIDE", true),
    }); err != nil {
        t.Fatal(err)
    }

    if outside, err := drive.StartProgram("D:\\IMPORTED.EXE", ""); err == nil {
        outside.Close()
        t.Fatal("installed program search followed a mount")
    }

    m, err := drive.StartProgram("app", "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    const (
        name    = 2 * tileBytes // Second LX object in addressTestLX is writable data.
        output  = name + guestPathBytes
        invalid = "C:\\LIB\\BAD.DLL"
    )

    load := func(file string) int {
        m.putText(name, file, guestPathBytes)

        return m.dosLoadModule(params{nullPointer, 0, name, output})
    }

    if m.moduleHandle("TOOL") != nullHandle || load("D:\\IMPORTED.DLL") != rcModuleNotFound ||
        load("C:\\LIB\\PMWIN.DLL") != rcModuleNotFound || load(invalid) != rcBadEXEFormat ||
        len(m.Image.libraries) != 0 || load("PMWIN") != rcOK || m.word(output) != pmwinModule {
        t.Fatal("invalid, unrelated or system modules changed the guest DLL map")
    }

    if rc := load("tool"); rc != rcOK || m.word(output) != firstDLLHandle ||
        m.Image.libraries[0].name != "C:\\LIB\\TOOL.DLL" || load("C:\\LIB\\TOOL.DLL") != rcOK ||
        len(m.Image.libraries) != 1 {
        t.Fatal("late LIBPATH lookup or module identity", rc)
    }
}

// TestInstalledLibraryInitialization exercises a real x86 initialization
// failure, immediate retry and a successful replacement in the same process.
func TestInstalledLibraryInitialization(t *testing.T) {
    const (
        name         = 2 * tileBytes // Writable second object of the application.
        output       = name + guestPathBytes
        failedName   = output + dwordBytes
        library      = "C:\\LIB\\RETRY.DLL"
        sentinel     = 0x11223344      // Unchanged HMODULE on failure.
        failure      = 0               // A zero _DLL_InitTerm result rejects the load.
        success      = 1               // A nonzero result accepts the load.
        loaderBudget = 5 * time.Second // Bound the entire synthetic guest operation.
        retryCount   = 2               // The first failure must not turn a later call into a lookup.
    )

    drive := installedTestDrive(t)

    defer drive.Close()

    m, err := drive.StartProgram("app", "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.budget = interactiveCallLimit
    m.instructions = interactiveInstructions
    m.deadline = time.Now().Add(loaderBudget)

    load := func(module string) int {
        m.putText(name, module, guestPathBytes)

        return m.dosLoadModule(params{failedName, guestPathBytes, name, output})
    }
    replace := func(result uint32) {
        t.Helper()

        header, code := returningLX("RETRY", true, page, result)
        data := make([]byte, page + len(code))

        copy(data, header)
        copy(data[page:], code)

        if _, err := drive.Put(library, data); err != nil {
            t.Fatal(err)
        }
    }

    if load("tool") != rcOK || m.word(output) != firstDLLHandle {
        t.Fatal("failed to prepare an independent library")
    }

    previous := len(m.Image.objects)

    replace(failure)
    m.words(output, sentinel)

    for range retryCount {
        if rc := load("retry"); rc != rcInitRoutineFailed {
            t.Fatalf("rejected initializer returned %d, want %d", rc, rcInitRoutineFailed)
        }

        if m.word(output) != sentinel || m.pathText(failedName) != library || m.moduleHandle("retry") != nullHandle ||
            m.moduleHandle("tool") != firstDLLHandle || len(m.Image.objects) != previous {
            t.Fatal("failed initialization changed the process module table")
        }
    }

    replace(success)

    if rc := load("retry"); rc != rcOK || m.word(output) != firstDLLHandle + 1 {
        t.Fatalf("replacement failed, status %d, module %d", rc, m.word(output))
    }
}
