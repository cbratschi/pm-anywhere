package pm

import (
    "bytes"
    "strconv"
    "testing"
)

// TestFileOperations copies and appends through the guest entry points.
// It checks file contents, EA ownership, sharing violations and forced deletion.
func TestFileOperations(t *testing.T) {
    const (
        src    = rasterPage
        dst    = rasterPage + 256
        file   = "C:\\SOURCE.BMP"
        output = "C:\\COPY.BMP"
    )

    m := newAPIMachine(t)
    d := m.Drive
    d.files[file] = []byte("abc")
    d.ea = map[string][]byte{file: {4, 0, 0, 0}}

    m.putText(src, file, 256)
    m.putText(dst, output, 256)

    if callOrdinal(t, m, "DOSCALLS.258", src, dst, copyFailEAs) != 0 ||
        !bytes.Equal(d.files[file], d.files[output]) ||
        !bytes.Equal(d.ea[file], d.ea[output]) {
        t.Fatal("DosCopy lost file data or extended attributes")
    }

    d.files[output][0] = 'A'
    d.ea[output][0] = 7

    if callOrdinal(t, m, "DOSCALLS.258", src, dst, 0) != 5 ||
        callOrdinal(t, m, "DOSCALLS.258", src, dst, copyAppend) != 0 ||
        string(d.files[output]) != "Abcabc" || d.ea[output][0] != 7 ||
        d.ea[file][0] != 4 {
        t.Fatal("appending bytes changed the source or the destination attributes")
    }

    if callOrdinal(t, m, "DOSCALLS.258", src, dst, copyExisting) != 0 ||
        string(d.files[output]) != "abc" || d.ea[output][0] != 4 {
        t.Fatal("replacing the destination did not restore its attributes")
    }

    rc, handle, _ := d.open(output, 1, 0)

    if rc != 0 || callOrdinal(t, m, "DOSCALLS.258", src, dst, copyExisting) != 32 ||
        callOrdinal(t, m, "DOSCALLS.110", dst) != 32 {
        t.Fatal("an open destination was not protected")
    }

    delete(d.handles, handle)

    if callOrdinal(t, m, "DOSCALLS.110", dst) != 0 ||
        callOrdinal(t, m, "DOSCALLS.110", dst) != 2 ||
        d.ea[output] != nil || string(d.files[file]) != "abc" {
        t.Fatal("forced deletion left attributes behind or removed the source")
    }
}

// TestDirectoryOperations creates a folder with an EA list, copies an
// entire subtree and checks the restrictions on removing directories.
func TestDirectoryOperations(t *testing.T) {
    const (
        src      = rasterPage
        dst      = rasterPage + 256
        attrs    = rasterPage + 512
        folder   = "C:\\ALBUM"
        copyName = "C:\\BACKUP"
        child    = "\\2026\\IMAGE.BMP"
    )

    m := newAPIMachine(t)
    d := m.Drive

    m.putText(src, folder, 256)
    m.putText(dst, copyName, 256)
    m.words(attrs, 0, attrs + 12, 0, 3)

    if callOrdinal(t, m, "DOSCALLS.270", src, attrs) != 255 || d.dirs[folder] {
        t.Fatal("a malformed EA list left a new folder behind")
    }

    m.words(attrs + 12, 4)

    if callOrdinal(t, m, "DOSCALLS.270", src, attrs) != 0 ||
        callOrdinal(t, m, "DOSCALLS.270", src, 0) != 5 ||
        len(d.ea[folder]) != 4 {
        t.Fatal("directory creation did not check duplicates or retain EAs")
    }

    d.cwd['C'] = "ALBUM"

    if callOrdinal(t, m, "DOSCALLS.226", src) != 16 {
        t.Fatal("the current folder could be removed")
    }

    d.cwd['C'] = ""

    if _, err := d.Put(folder + child, []byte("pixels")); err != nil {
        t.Fatal(err)
    }

    if callOrdinal(t, m, "DOSCALLS.226", src) != 5 ||
        callOrdinal(t, m, "DOSCALLS.258", src, dst, 0) != 0 ||
        !d.dirs[copyName + "\\2026"] || string(d.files[copyName + child]) != "pixels" ||
        !bytes.Equal(d.ea[folder], d.ea[copyName]) {
        t.Fatal("the directory copy lost a child or its parent's EA list")
    }

    delete(d.files, copyName + child)

    if d.removeDirectory(copyName + "\\2026") != 0 ||
        callOrdinal(t, m, "DOSCALLS.226", dst) != 0 ||
        callOrdinal(t, m, "DOSCALLS.226", dst) != 3 || d.ea[copyName] != nil {
        t.Fatal("the empty copy or its attributes survived deletion")
    }
}

// TestCopyBoundaries checks path validation, read-only mounts and rollback
// when the guest cannot fit the whole tree into the virtual drive.
func TestCopyBoundaries(t *testing.T) {
    const source = "D:\\PHOTOS\\SOURCE.BMP"

    d := NewDrive()
    d.mask |= 8
    d.dirs["D:\\"] = true
    d.dirs["D:\\PHOTOS"] = true
    d.files[source] = []byte("original")
    d.files["D:\\PHOTOS\\OTHER.BMP"] = []byte("other")

    if d.copyPath(source, "C:\\", 0) != 0 ||
        string(d.files["C:\\SOURCE.BMP"]) != "original" ||
        d.copyPath("C:\\SOURCE.BMP", source, copyExisting) != 5 ||
        d.removeDirectory("D:\\PHOTOS") != 5 {
        t.Fatal("a read-only snapshot must be usable as a source only")
    }

    if d.copyPath(source, "..\\OUT.BMP", 0) != 123 ||
        d.copyPath(source, "C:\\*.BMP", 0) != 123 ||
        d.copyPath(source, "C:\\MISSING\\OUT.BMP", 0) != 3 ||
        d.copyPath(source, "C:\\OUT.BMP", 8) != 87 {
        t.Fatal("invalid copy request accepted")
    }

    for len(d.files) < 127 {
        d.files["C:\\" + strconv.Itoa(len(d.files))] = nil
    }

    if d.copyPath("D:\\PHOTOS", "C:\\OUT", 0) != 112 ||
        d.dirs["C:\\OUT"] || len(d.files) != 127 {
        t.Fatal("a failed copy partially modified the drive")
    }
}
