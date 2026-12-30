package pm

import (
    "bytes"
    "os"
    "path/filepath"
    "strings"
    "testing"

    "pmanywhere/program"
)

// redirectTestInput reproduces an OS/2 shell's input redirection. Duplicate
// a private disk file onto standard input, then close the original handle.
func redirectTestInput(t *testing.T, m *Machine, input []byte) {
    t.Helper()

    const (
        name  = "INPUT.DAT"
        stdin = 0 // OS/2 standard input HFILE.
    )

    if _, err := m.Drive.Put(name, input); err != nil {
        t.Fatal(err)
    }

    rc, source, _ := m.Drive.open(name, openActionOpenIfExists, openAccessReadOnly)

    if rc != rcOK {
        t.Fatal("open redirected input", rc)
    }

    //borrow the unused word below the initial stack pointer for PHFILE
    slot := m.reg(sp) - dwordBytes
    previous := m.word(slot)

    defer m.words(slot, previous)

    m.words(slot, stdin)

    if rc := m.dosDupHandle(params{source, slot}); rc != rcOK {
        t.Fatal("duplicate standard input", rc)
    }

    if rc := m.dosClose(params{source}); rc != rcOK {
        t.Fatal("close input source", rc)
    }
}

// emxVersion and the other EMX test stems identify the original programs
// and their corresponding input and reference files.
const (
    emxVersion = "version"
    emxDup     = "dup"
    emxPrintf  = "printf"
    emxInet    = "inet"
)

// emxMachine loads one original LX image with its private runtime DLLs.
// The caller closes the machine after the test.
func emxMachine(t *testing.T, dir, name, args string, data []byte) *Machine {
    t.Helper()

    libs, err := program.SharedLibraries(filepath.Join(dir, "lib"), data, nil, LibraryImports)

    if err != nil {
        t.Fatal(err)
    }

    m, err := NewWithLibraries(strings.ToUpper(name), data, args, libs)

    if err != nil {
        t.Fatal(err)
    }

    return m
}

// checkEMXProgram runs a test with the original arguments and input.
// Compare raw output to the distributed files before console conversion.
func checkEMXProgram(t *testing.T, dir, name string, data []byte) {
    t.Helper()

    args := ""

    if name == emxVersion {
        args = "-e -m -s"
    }

    m := emxMachine(t, dir, name + ".exe", args, data)

    defer m.Close()

    if name == emxInet {
        redirectTestInput(t, m, privateGuestFile(t, dir, "inet.inp"))
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatalf("incomplete execution or failure, exit code %d", m.ExitCode)
    }

    switch name {
        case emxVersion:
            //EMX 0.9d for OS/2 returns zero from __memavail
            fields := []string{
                "emx version 0.9d",
                "emx revision",
                "Operating system: OS/2",
                "Available memory: 0 KByte",
                "80 x 25",
                "VERSION.EXE",
            }

            for _, text := range fields {
                if !strings.Contains(m.Console(), text) {
                    t.Fatalf("missing %q in %q", text, m.Console())
                }
            }

        case emxDup:
            //the program prints an expected line and an independently generated line
            const want = "Expected output: 123456 -- done.\nActual output:   123456 -- done.\n"

            if m.Console() != want {
                t.Fatalf("duplicate output %q", m.Console())
            }

        case emxPrintf, emxInet:
            want := privateGuestFile(t, dir, name + ".ok")

            if !bytes.Equal(m.outputBytes, want) {
                t.Fatalf("output differs from %s.ok, got %d bytes, want %d", name, len(m.outputBytes), len(want))
            }
    }
}

// TestEMXPrograms runs four locally built EMX 0.9d tests offline with
// their original reference files and a private lib directory.
func TestEMXPrograms(t *testing.T) {
    const variable = "PMANYWHERE_TEST_EMX"

    dir := os.Getenv(variable)

    if dir == "" {
        t.Skip("set " + variable + " to the private EMX tests directory")
    }

    for _, name := range []string{emxVersion, emxDup, emxPrintf, emxInet} {
        t.Run(name, func(t *testing.T) {
            checkEMXProgram(t, dir, name, privateGuestFile(t, dir, name + ".exe"))
        })
    }
}

// emxCompiler prepares an isolated OS/2 C compiler with four executable
// grants. Only the linker may invoke the binder. The DOS stub is data.
func emxCompiler(t *testing.T, dir, name string) *Machine {
    t.Helper()

    mount := filepath.Join(dir, "mount")
    bin := filepath.Join(mount, "emx", "bin")
    src := filepath.Join(mount, "emx", "test")
    args := "-g -Wall " + name + ".c -o " + name + ".exe"

    if name == emxInet {
        args += " -lsocket"
    }

    m := emxMachine(t, dir, "gcc.exe", args, privateGuestFile(t, bin, "gcc.exe"))

    t.Cleanup(m.Close)

    entries, err := program.Snapshot(mount)

    if err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.Mount("D", entries); err != nil {
        t.Fatal(err)
    }

    variables := []string{
        "PATH=C:\\",
        "EMXPATH=C:/",
        "GCC_EXEC_PREFIX=C:/",
        "C_INCLUDE_PATH=D:/emx/include",
        "LIBRARY_PATH=D:/emx/lib",
    }

    if err := m.SetEnvironment(variables); err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put(name + ".c", privateGuestFile(t, src, name + ".c")); err != nil {
        t.Fatal(err)
    }

    m.Tools = make(map[string][]byte)
    m.ToolLibraries = map[string][]byte{"EMX.DLL": privateGuestFile(t, filepath.Join(dir, "lib"), "emx.dll")}

    for _, file := range []string{"cpp.exe", "cc1.exe", "as.exe", "ld.exe", "emxbind.exe", "emxl.exe"} {
        image := privateGuestFile(t, bin, file)
        path, err := m.Drive.Put(file, image)

        if err != nil {
            t.Fatal(err)
        }

        switch file {
            case "emxl.exe":
                //the binder reads the DOS stub without executing it
                continue

            case "emxbind.exe":
                m.ToolChildren = map[string]map[string][]byte{
                    "C:\\LD.EXE": {path: image},
                }

            default:
                m.Tools[path] = image
        }
    }

    return m
}

// TestEMXCompiler exercises one GCC driver invocation per source. Launch
// each resulting image on a fresh machine without compiler access.
func TestEMXCompiler(t *testing.T) {
    const variable = "PMANYWHERE_TEST_EMX_GCC"

    dir := os.Getenv(variable)

    if dir == "" {
        t.Skip("set " + variable + " to the private EMX compiler fixture")
    }

    for _, name := range []string{emxVersion, emxDup, emxPrintf, emxInet} {
        t.Run(name, func(t *testing.T) {
            m := emxCompiler(t, dir, name)

            if err := m.RunBatch(); err != nil || !m.Stopped() || m.ExitCode != rcOK {
                t.Fatalf("compiler exit %d, error %v, output %s", m.ExitCode, err, m.Console())
            }

            data, err := m.Drive.CopyFile(name + ".exe")

            if err != nil {
                t.Fatal(err)
            }

            checkEMXProgram(t, dir, name, data)
        })
    }

    t.Run("binder denied", func(t *testing.T) {
        m := emxCompiler(t, dir, emxVersion)
        m.ToolChildren = nil

        if err := m.RunBatch(); err != nil || !m.Stopped() || m.ExitCode == rcOK {
            t.Fatalf("compiler without binder grant returned %d, error %v", m.ExitCode, err)
        }

        if m.Drive.HasPath("VERSION.EXE") {
            t.Fatal("a visible binder ran without a grant")
        }
    })
}
