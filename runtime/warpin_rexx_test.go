package pm

import (
    "crypto/sha256"
    "fmt"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

// scriptedInstallDrive prepares a clean offline WarpIN drive. Only the guest
// interpreter, package archives and WIC tools are present before installation.
func scriptedInstallDrive(t *testing.T, tools, packages string) *Drive {
    t.Helper()

    const config = "REM Offline WarpIN test\r\n" +
        "SET PATH=C:\\;C:\\WIC;C:\\OS2;\r\n" +
        "SET ETC=C:\\MPTN\\ETC\r\n" +
        "SET LOGFILES=C:\\VAR\\LOG\r\n" +
        "SET TMP=C:\\TMP\r\n" +
        "SET DPATH=C:\\OS2\r\n" +
        "LIBPATH=.;C:\\WIC;C:\\OS2\\DLL;C:\\OS2\\APPS\\DLL;\r\n"

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(drive.Close)

    files := installerTools(t, tools)
    files["C:\\CONFIG.SYS"] = []byte(config)

    for _, name := range []string{"C:\\MPTN\\ETC\\hosts", "C:\\TMP\\EMPTY", "C:\\VAR\\LOG\\EMPTY"} {
        files[name] = []byte("# isolated guest\r\n")
    }

    //IBM Object REXX, May 1999, supplied privately by the tester
    interpreter := filepath.Join(packages, "engine")

    for name, hash := range map[string]string{
        "REXX.DLL":     "fc4f2607709a1524d2f7cc1150cf14661a58762bb80417eee5e9d57446c8c9cb",
        "REXXCRT.DLL":  "50461785a3929e636b937c2242b443f48fe2c3920e1646de898d1285320eaa4c",
        "REXXSOM.DLL":  "6af063d25fb815a0b1711e105e4f1332de5f068f21ec8d27ada084fc8edf2cfb",
        "REXXUTIL.DLL": "1272281e0369a4d0905e69a5925d7ed966f7eafc5bda53c6542f9ae4bd48d0cd",
        "REXX.IMG":     "6aa3c57b97606c58d305c16226224fc55a959596055b2e55ed3076d2e22da82d",
        "REX.MSG":      "251e19658f42db9e5a460f1cf990db6fe09bcfb28b38ea9a53632a95ec8a24ee",
        "REXH.MSG":     "f1d49ceede91b7cd0c675d5a9ea6535568ac95be30e2db48cf209f20916a7c4d",
    } {
        folder := "C:\\OS2\\"

        if strings.HasSuffix(name, ".DLL") {
            folder += "DLL\\"
        }

        files[folder + name] = checkedInstallerFile(t, interpreter, name, hash)
    }

    files["C:\\KLCKIT.EXE"] = checkedInstallerFile(
        t,
        packages,
        "klibccfg_1_0_2_1.exe",
        "eec4d8c1a9b5782f9eb80fb31c228ebd4bf099d19ee452d82f5cb013a52ff99c",
    )
    files["C:\\ANPMKIT.EXE"] = checkedInstallerFile(
        t,
        packages,
        "anpm_1_1_2.exe",
        "632f72ea4e49b7fb0dba78e0ccd0760ad90e9e567ac8ee0ee9a14962ea2663b7",
    )

    for name, data := range files {
        if _, err := drive.Put(name, data); err != nil {
            t.Fatal(err)
        }
    }

    return drive
}

// installerPlan reads WIC's generated response file from the virtual drive.
func installerPlan(t *testing.T, drive *Drive, path string) string {
    t.Helper()

    data, err := drive.CopyFile(path)

    if err != nil {
        t.Fatal(err)
    }

    return string(data)
}

// installPathRewriters selects the documented unattended installation
// options for a system without the custom kLIBC Workplace Shell class.
func installPathRewriters(t *testing.T, drive *Drive) {
    t.Helper()

    const response = "C:\\KLC.XCD"

    runInstaller(t, drive, "C:\\KLCKIT.EXE -g -R " + response)

    plan := installerPlan(t, drive, response)

    for _, option := range []string{"REGISTERWPSCLASSES", "CREATEWPSOBJECTS"} {
        prefix := "key=\"" + option + "\"\r\n    value="
        enabled := prefix + "\"YES\""

        if strings.Count(plan, enabled) != 1 {
            t.Fatalf("expected one %s in the generated response", option)
        }

        plan = strings.ReplaceAll(plan, enabled, prefix + "\"NO\"")
    }

    if _, err := drive.Put(response, []byte(plan)); err != nil {
        t.Fatal(err)
    }

    runInstaller(t, drive, "-i -R " + response)
}

// checkInstalledPackages verifies the original program, installed libraries
// and persistent object registrations without claiming successful UI startup.
func checkInstalledPackages(t *testing.T, drive *Drive) {
    t.Helper()

    const (
        programPath   = "C:\\TOOLS\\ANPM\\ANPM.EXE"
        libraryPath   = "C:\\OS2\\APPS\\DLL\\"
        objectLibrary = libraryPath + "VROBJ.DLL"
    )

    for path, hash := range map[string]string{
        "C:\\OS2\\DLL\\KLIBCCFG.DLL": "424f18c7f9d6a57f721ffe73c8f6157adef1d16ab0e491198833d7e88359de54",
        programPath:                  "b373d5a0a3fc894aaa6611feaaedfb521e633fd93d17d340ef151151dce763c4",
        objectLibrary:                "8f9082107b7d32427c3424c4af630eb274c3b84d02c4bf8bb60c24517603b842",
    } {
        data, err := drive.CopyFile(path)

        if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
            t.Fatalf("invalid installed file %s: %v", path, err)
        }
    }

    for _, stem := range []string{"RXULS", "RXUTILEX", "RWINI", "VROBJ", "VROBJEX", "SMBIOS", "VRSPLITB", "RXUNLOCK"} {
        name := stem + ".DLL"

        if !drive.HasPath(libraryPath + name) || drive.HasPath("C:\\" + name) {
            t.Fatalf("unexpected location for %s", name)
        }
    }

    m, err := drive.StartProgram(programPath, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    for _, id := range []string{"<WP_CONFIG>", "<WP_ANPM>", "<WP_ANPMFOLDER>", "<SHADOW_ANPM>"} {
        if m.queryObject(id) == nullHandle {
            t.Fatal("missing WPS registration", id)
        }
    }

    //the application loads VROBJ dynamically after startup
    if path := drive.installedFile("VROBJ.DLL", m.librarySearch()); path != objectLibrary {
        t.Fatalf("unexpected VX-REXX search result %q", path)
    }
}

// TestWarpINScriptedInstall executes two original packages through the guest
// REXX interpreter. A second plan after restart must detect the installed DLLs.
func TestWarpINScriptedInstall(t *testing.T) {
    tools := os.Getenv("PMANYWHERE_TEST_WARPIN")
    packages := os.Getenv("PMANYWHERE_TEST_ANPM")

    if tools == "" || packages == "" {
        t.Skip("set PMANYWHERE_TEST_WARPIN and PMANYWHERE_TEST_ANPM for the offline REXX installation test")
    }

    const (
        supportPackages = 8 // Shared DLLs selected by the ANPM 1.1.2 installer.
        application     = 1 // The primary package remains selected on reinstall.
        initial         = "C:\\ANPM.XCD"
        repeat          = "C:\\SECOND.XCD"
    )

    drive := scriptedInstallDrive(t, tools, packages)

    installPathRewriters(t, drive)
    runInstaller(t, drive, "C:\\ANPMKIT.EXE -g -R " + initial)

    first := installerPlan(t, drive, initial)

    if strings.Count(first, "action=\"install\"") != application + supportPackages {
        t.Fatal("missing packages in first installation plan")
    }

    runInstaller(t, drive, "-i -R " + initial)

    snapshot, err := drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    fresh := NewDrive()

    defer fresh.Close()

    if err := fresh.RestoreWorkspace(snapshot); err != nil {
        t.Fatal(err)
    }

    checkInstalledPackages(t, fresh)
    runInstaller(t, fresh, "C:\\ANPMKIT.EXE -g -R " + repeat)

    second := installerPlan(t, fresh, repeat)

    if strings.Count(second, "action=\"install\"") != application ||
        strings.Count(second, "action=\"none\"") != supportPackages {
        t.Fatal("repeat installation did not recognize the installed libraries")
    }
}
