package program

import (
    "testing"
    "time"
)

// TestFolderSessionImages verifies that a writable installation cannot
// replace its executable source or select a helper from another folder.
func TestFolderSessionImages(t *testing.T) {
    const (
        member   = "tools/PANEL.EXE"
        helper   = "VIEW.EXE"
        original = "original helper"
        count    = 1 // Only the helper beside PANEL.EXE is eligible.
    )

    archive := resourceArchive(t, time.Unix(0, 0),
        resourceFixture{name: member, data: []byte("launcher")},
        resourceFixture{name: helper, data: []byte("root")},
        resourceFixture{name: "TOOLS\\" + helper, data: []byte(original)},
        resourceFixture{name: "tools/docs/" + helper, data: []byte("nested")},
        resourceFixture{name: "elsewhere/" + helper, data: []byte("outside")},
    )
    inputs, err := ArchiveFolder(archive, member)

    if err != nil {
        t.Fatal(err)
    }

    if string(inputs.Directory[helper]) != original {
        t.Fatal("incorrect working copy")
    }

    inputs.Directory[helper][0] = 'X'
    images := inputs.SessionImages()

    if len(images) != count || string(images[helper]) != original {
        t.Fatal("executables must come from original same-folder ZIP members")
    }
}
