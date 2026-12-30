package program

import (
    "archive/zip"
    "bytes"
    "io/fs"
    "testing"
    "time"
)

// TestSessionImages keeps independently loadable programs separate from
// mutable data files and ignores unrelated directories and special files.
func TestSessionImages(t *testing.T) {
    const (
        member      = "app/main.exe"
        companion   = "app/Helper.Exe"
        onlySibling = 1 // Only regular executables in the same folder qualify.
    )

    stamp := time.Date(1997, time.April, 23, 12, 0, 0, 0, time.UTC)
    fixtures := []resourceFixture{
        {name: member, data: []byte("main")},
        {name: companion, data: []byte("helper")},
        {name: "app/nested/OTHER.EXE", data: []byte("nested")},
        {name: "APPS/OTHER.EXE", data: []byte("outside")},
        {name: "app/ALIAS.EXE", mode: fs.ModeSymlink, data: []byte(companion)},
        {name: "app/HELPER.TXT", data: []byte("note")},
    }

    inputs, err := ArchiveInputs(resourceArchive(t, stamp, fixtures...), member)

    if err != nil {
        t.Fatal(err)
    }

    images := inputs.SessionImages()

    if len(images) != onlySibling || string(images["HELPER.EXE"]) != "helper" || len(inputs.Directory) != 0 {
        t.Fatalf("unexpected program images %v and data %v", images, inputs.Directory)
    }

    images["HELPER.EXE"][0] = 'X'

    if string(inputs.SessionImages()["HELPER.EXE"]) != "helper" {
        t.Fatal("caller can overwrite the original executable")
    }

    fixtures = append(fixtures, resourceFixture{name: "APP\\HELPER.EXE", data: []byte("duplicate")})
    inputs, err = ArchiveInputs(resourceArchive(t, stamp, fixtures...), member)

    if err != nil || len(inputs.SessionImages()) != 0 {
        t.Fatalf("case-ambiguous members should disable sibling launches only: %v", err)
    }
}

// TestSessionImageBounds verifies the aggregate limit before decompression
// and a CRC failure during the actual read without allocating a large ZIP.
func TestSessionImageBounds(t *testing.T) {
    const (
        program   = "MAIN.EXE"
        sibling   = "HELPER.EXE"
        oversized = uint64(maxFile) + 1 // Exceeds the entire executable allowance.
    )

    archive := resourceArchive(t, time.Time{},
        resourceFixture{name: program, data: []byte("main")},
        resourceFixture{name: sibling, data: []byte("helper")},
    )
    z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        t.Fatal(err)
    }

    images := Companions{programs: siblingPrograms(z, "", program)}
    damaged := z.File[1]
    damaged.CRC32 = ^damaged.CRC32

    if len(images.programs) == 0 || len(images.SessionImages()) != 0 {
        t.Fatal("corrupt image accepted")
    }

    damaged.UncompressedSize64 = oversized

    if len(siblingPrograms(z, "", program)) != 0 {
        t.Fatal("retained oversized image")
    }
}
