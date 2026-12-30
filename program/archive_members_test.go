package program

import (
    "fmt"
    "io/fs"
    "slices"
    "testing"
    "time"
)

// TestArchivePrograms checks that the browser and native launcher can
// distinguish two programs with the same leaf name in different folders.
func TestArchivePrograms(t *testing.T) {
    first := resourceFixture{name: "one/View.exe"}
    second := resourceFixture{name: "Two\\VIEW.EXE"}
    other := resourceFixture{name: "preview.run"}
    archive := resourceArchive(t, time.Time{}, first, other, second)
    names, err := ArchivePrograms(archive)

    if err != nil || !slices.Equal(names, []string{first.name, second.name}) {
        t.Fatalf("program list %v, %v", names, err)
    }

    for _, invalid := range []resourceFixture{
        {name: "ONE\\VIEW.EXE"},
        {name: "one/link.exe", mode: fs.ModeSymlink},
        {name: "one/../test.exe"},
    } {
        data := resourceArchive(t, time.Time{}, first, invalid)

        if names, err := ArchivePrograms(data); err == nil || names != nil {
            t.Errorf("partial list %v for %q", names, invalid.name)
        }
    }

    if _, err := ArchivePrograms(resourceArchive(t, time.Time{}, other)); err == nil {
        t.Fatal("the automatic picker accepted a helper without an EXE")
    }

    files := make([]resourceFixture, maxArchivePrograms + 1)

    for i := range files {
        files[i].name = fmt.Sprintf("item%d.exe", i)
    }

    if _, err := ArchivePrograms(resourceArchive(t, time.Time{}, files[:maxArchivePrograms]...)); err != nil {
        t.Fatal(err)
    }

    if _, err := ArchivePrograms(resourceArchive(t, time.Time{}, files...)); err == nil {
        t.Fatal("oversized program list")
    }
}
