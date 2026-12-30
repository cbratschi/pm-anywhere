package program

import (
    "archive/zip"
    "bytes"
    "io/fs"
    "testing"
    "time"
)

// resourceFixture describes one synthetic member of a selected ZIP.
type resourceFixture struct {
    name string
    data []byte
    mode fs.FileMode
}

// resourceArchive builds a local ZIP without distributing any guest data.
func resourceArchive(t *testing.T, stamp time.Time, files ...resourceFixture) []byte {
    t.Helper()

    var buffer bytes.Buffer

    archive := zip.NewWriter(&buffer)

    for _, file := range files {
        header := &zip.FileHeader{
            Name:     file.name,
            Method:   zip.Deflate,
            Modified: stamp,
        }

        header.SetMode(file.mode)

        writer, err := archive.CreateHeader(header)

        if err != nil {
            t.Fatal(err)
        }

        if _, err := writer.Write(file.data); err != nil {
            t.Fatal(err)
        }
    }

    if err := archive.Close(); err != nil {
        t.Fatal(err)
    }

    return buffer.Bytes()
}

// TestArchiveFolder selects resources explicitly without recognizing an
// executable name or data format. Only the chosen folder may supply files.
func TestArchiveFolder(t *testing.T) {
    const (
        member = "Tools/View.exe"
        want   = 2 // One settings file and one image in a subdirectory.
    )

    stamp := time.Unix(0, 0)
    executable := resourceFixture{name: member, data: []byte("LX")}
    settings := resourceFixture{name: "tools/view.cfg", data: []byte("mode=1")}
    nested := resourceFixture{name: "TOOLS/Images/One.bmp", data: []byte("BM")}
    other := resourceFixture{name: "Other/Images/One.bmp", data: []byte("other")}
    archive := resourceArchive(t, stamp, executable, settings, nested, other)

    plain, err := ArchiveInputs(archive, member)

    if err != nil || plain.Directory != nil {
        t.Fatalf("ordinary ZIP layout changed: %v", err)
    }

    inputs, err := ArchiveFolder(archive, member)

    if err != nil || len(inputs.Directory) != want ||
        !bytes.Equal(inputs.Directory["VIEW.CFG"], settings.data) ||
        !bytes.Equal(inputs.Directory["IMAGES/ONE.BMP"], nested.data) ||
        inputs.DocumentArgument("picture.bmp") != "picture.bmp" {
        t.Fatalf("wrong program folder: %v %v", inputs.Directory, err)
    }

    for _, bad := range []resourceFixture{
        {name: "tools/../escape.bmp"},
        {name: "Tools/link", mode: fs.ModeSymlink},
        {name: "tools/VIEW.CFG"},
        {name: "tools/images/one.bmp"},
    } {
        invalid := resourceArchive(t, stamp, executable, settings, nested, bad)

        if partial, err := ArchiveFolder(invalid, member); err == nil || partial.Directory != nil {
            t.Fatalf("partial output for %q", bad.name)
        }
    }

    for _, name := range []string{"Tools/Missing.exe", settings.name} {
        if _, err := ArchiveFolder(archive, name); err == nil {
            t.Fatalf("accepted non-program %q", name)
        }
    }

    if _, err := ArchiveFolder(executable.data, member); err == nil {
        t.Fatal("accepted a raw executable as a folder")
    }
}

// TestArchiveDirectory checks a nested, mixed-case launch. The selected
// directory must retain all of its siblings and subdirectories, including
// data, documentation and empty directories, without unrelated files.
func TestArchiveDirectory(t *testing.T) {
    const (
        expectedFiles = 5 // Includes the empty directory, excludes the separately loaded EXE and DLL.
        expectedDates = 6 // Metadata for the EXE, DLL and four data files.
    )

    stamp := time.Date(1995, time.June, 12, 14, 30, 0, 0, time.UTC)
    payload := []byte{0, 42, 255, 0}
    settings := []byte("sound=on\r\n")
    archive := resourceArchive(
        t,
        stamp,
        resourceFixture{name: "other.exe"},
        resourceFixture{name: "other.wad"},
        resourceFixture{name: "bin/view.exe"},
        resourceFixture{name: "bin/extra.dll", data: []byte("module")},
        resourceFixture{name: "Bin\\Data.wad", data: payload},
        resourceFixture{name: "bin/View.cfg", data: settings},
        resourceFixture{name: "bin/next/data.wad", data: payload},
        resourceFixture{name: "bin/empty/", mode: fs.ModeDir},
        resourceFixture{name: "bin/info.txt", data: []byte("read me")},
    )

    inputs, err := ArchiveInputs(archive, "BIN/VIEW.EXE")

    if err != nil {
        t.Fatal(err)
    }

    clear(archive)

    files, dates := inputs.Directory, inputs.Times
    _, empty := files["EMPTY/"]
    _, selected := files["VIEW.EXE"]

    if !empty || selected || len(files) != expectedFiles || len(dates) != expectedDates ||
        string(inputs.Libraries["EXTRA.DLL"]) != "module" ||
        inputs.DocumentArgument("art.bmp") != "art.bmp" ||
        !bytes.Equal(files["DATA.WAD"], payload) || !bytes.Equal(files["VIEW.CFG"], settings) ||
        !bytes.Equal(files["NEXT/DATA.WAD"], payload) || string(files["INFO.TXT"]) != "read me" ||
        !dates["DATA.WAD"].Equal(stamp) || !dates["VIEW.CFG"].Equal(stamp) {
        t.Fatalf("wrong archive selection or metadata: %v %v", files, dates)
    }
}

// TestArchiveResourceLimits checks that unsafe selections yield no partial
// results. Programs without sibling WADs keep the explicit input policy.
func TestArchiveResourceLimits(t *testing.T) {
    const autoSelect = ""

    stamp := time.Unix(0, 0)
    executable := resourceFixture{name: "test.exe"}
    configuration := resourceFixture{name: "test.cfg", data: []byte("mode=1")}
    configOnly := resourceArchive(t, stamp, executable, configuration)

    inputs, err := ArchiveInputs(configOnly, autoSelect)

    if err != nil || inputs.Directory != nil || inputs.DocumentArgument("art.bmp") != "C:\\art.bmp" ||
        inputs.DocumentArgument("two notes.wav") != "\"C:\\two notes.wav\"" {
        t.Fatalf("settings alone changed the private drive: %v", err)
    }

    for _, file := range []resourceFixture{
        {name: "TEST.CFG"},
        {name: "test.cfg/"},
        {name: "c:data.wad"},
        {name: "../parent.txt"},
        {name: "art\\..\\hidden"},
        {name: "/absolute.txt"},
        {name: "sub//folder"},
        {name: "link", mode: fs.ModeSymlink},
        {name: "full.wad", data: make([]byte, maxFile)},
    } {
        archive := resourceArchive(
            t,
            stamp,
            executable,
            configuration,
            resourceFixture{name: "ok.wad"},
            file,
        )

        inputs, err := ArchiveInputs(archive, autoSelect)

        if err == nil || inputs.Directory != nil || inputs.Times != nil || inputs.Libraries != nil {
            t.Fatalf("invalid resource %q accepted or partially imported", file.name)
        }
    }
}
