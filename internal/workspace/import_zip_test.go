package workspace

import (
    "archive/zip"
    "bytes"
    "testing"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestWorkspaceImportZIP verifies the real C: tree and SQLite EA rows
// together after closing and reopening the same disposable workspace.
func TestWorkspaceImportZIP(t *testing.T) {
    const (
        identity = "zip-fixture"
        name     = "Folder/Data.bin"
        archive  = "Saved.zip"
        target   = "C:\\SAVED\\FOLDER\\DATA.BIN"
        data     = "A\x00B"
        list     = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff" // FEA2LIST with a binary A value.
    )

    var output bytes.Buffer

    writer := zip.NewWriter(&output)

    requireStep(t, program.WriteZIPFile(writer, name, []byte(data), []byte(list)))
    requireStep(t, writer.Close())

    root := t.TempDir()
    profile, err := Open(root, identity)

    requireStep(t, err)
    requireStep(t, profile.Checkpoint(pm.NewDrive(), true))
    requireStep(t, profile.ImportZIP(archive, output.Bytes()))

    if profile.ImportZIP(archive, output.Bytes()) == nil {
        t.Fatal("import merged an existing tree")
    }

    profile.Close()

    reopened, err := Open(root, identity)

    requireStep(t, err)

    defer reopened.Close()

    drive := pm.NewDrive()

    requireStep(t, reopened.Restore(drive))

    saved, err := drive.CopyFile(target)

    if err != nil || string(saved) != data || string(drive.ExtendedAttributes(target)) != list {
        t.Fatalf("missing document or EA after reopening: %v", err)
    }
}
