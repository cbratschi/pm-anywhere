package program

import (
    "archive/zip"
    "bytes"
    "testing"
)

// TestZIPTreeAttributes verifies the executable-only, working folder,
// launcher snapshot and explicit data import paths select matching metadata.
func TestZIPTreeAttributes(t *testing.T) {
    const (
        exe       = "Tools/View.exe"
        doc       = "Tools/Folder/Info.txt"
        outside   = "Other/Info.txt"
        imageOnly = 1 // No sibling DLLs are present.
        inFolder  = 2 // Only the EXE and its document are inside Tools.
        total     = inFolder + 1
    )

    var output bytes.Buffer

    writer := zip.NewWriter(&output)

    for _, name := range []string{exe, doc, outside} {
        if err := WriteZIPFile(writer, name, []byte("LX"), []byte(zipListFixture)); err != nil {
            t.Fatal(err)
        }
    }

    if err := writer.Close(); err != nil {
        t.Fatal(err)
    }

    data := output.Bytes()
    plain, err := ArchiveInputs(data, exe)

    if err != nil || len(plain.Attributes) != imageOnly ||
        string(plain.Attributes["VIEW.EXE"]) != zipListFixture {
        t.Fatalf("selected image: %v, %v", plain.Attributes, err)
    }

    inputs, err := ArchiveFolder(data, exe)

    if err != nil || len(inputs.Attributes) != inFolder ||
        string(inputs.Attributes["FOLDER/INFO.TXT"]) != zipListFixture {
        t.Fatalf("working copy: %v, %v", inputs.Attributes, err)
    }

    tree, err := ApplicationTree(data, exe)

    if err != nil || len(tree.Attributes) != inFolder ||
        string(tree.Attributes["VIEW.EXE"]) != zipListFixture {
        t.Fatalf("launcher tree: %v, %v", tree.Attributes, err)
    }

    all, err := ReadZIPFolder(data)

    if err != nil || len(all.Attributes) != total ||
        string(all.Attributes["OTHER/INFO.TXT"]) != zipListFixture {
        t.Fatalf("whole ZIP: %v, %v", all.Attributes, err)
    }
}
