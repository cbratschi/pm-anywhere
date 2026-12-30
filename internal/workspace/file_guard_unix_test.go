//go:build linux || (darwin && cgo)

package workspace

import (
    "bytes"
    "os"
    "path/filepath"
    "testing"

    "golang.org/x/sys/unix"

    pm "pmanywhere/runtime"
)

// exchangeDocument models a Finder replacement with matching data but unique host metadata.
func exchangeDocument(t *testing.T, target string, content []byte) {
    t.Helper()

    const attribute = "user.test.replacement"
    const setOrReplace = 0 // Normal host update mode.

    unique := []byte("present only in the replacement")
    source := filepath.Join(t.TempDir(), "new")
    old, err := os.Stat(target)

    requireStep(t, err)
    requireStep(t, os.WriteFile(source, content, fixtureFileMode))
    requireStep(t, unix.Setxattr(source, attribute, unique, setOrReplace))
    requireStep(t, os.Rename(source, target))

    current, err := os.Stat(target)

    requireStep(t, err)

    if os.SameFile(old, current) {
        t.Fatal("fixture did not change inode")
    }

    buffer := make([]byte, len(unique))
    size, err := unix.Getxattr(target, attribute, buffer)

    requireStep(t, err)

    if !bytes.Equal(buffer[:size], unique) {
        t.Fatal("fixture attribute missing before synchronization")
    }
}

// TestSafetyIdentitySwap checks that a delete based on an old snapshot
// cannot remove another inode with unique host content in its attributes.
func TestSafetyIdentitySwap(t *testing.T) {
    for _, volume := range []string{"C", "D"} {
        t.Run(volume, func(t *testing.T) {
            const leaf = "DOC"
            const content = "same"
            const writable = true

            p := guardFixture(t, t.TempDir())
            selected := t.TempDir()
            before, after := pm.NewDrive(), pm.NewDrive()

            if volume == "C" {
                _, err := before.Put("C:\\DOC", []byte(content))

                requireStep(t, err)
                requireStep(t, p.Checkpoint(before, true))

                selected, err = p.NativeDirectory()

                requireStep(t, err)
            } else {
                requireStep(t, os.WriteFile(filepath.Join(selected, leaf), []byte(content), fixtureFileMode))
                requireStep(t, p.MountFolder(before, volume, selected, writable))
                requireStep(t, after.MountMode(volume, map[string][]byte{}, writable))
            }

            file := filepath.Join(selected, leaf)

            exchangeDocument(t, file, []byte(content))

            err := p.Checkpoint(after, true)

            if _, stat := os.Stat(file); os.IsNotExist(stat) {
                t.Fatalf("host replacement and unique xattr deleted, checkpoint returned %v", err)
            }

            if err == nil {
                t.Fatal("conflict not reported")
            }
        })
    }
}

// TestSafetyResumeIdentity checks a stale native recovery with a matching
// file payload in an otherwise newer host entry.
func TestSafetyResumeIdentity(t *testing.T) {
    dir, drive, _ := pendingFixture(t)
    name := filepath.Join(drive, "A")

    exchangeDocument(t, name, []byte("original"))

    p := guardFixture(t, dir)
    err := p.Restore(pm.NewDrive())

    if err == nil {
        t.Fatal("completed pending write onto a replacement file")
    }

    checkHostDocument(t, name, "original")
}

// TestPendingHostMetadata preserves host-only changes on the same inode,
// even when the data fork, owner and permissions did not change.
func TestPendingHostMetadata(t *testing.T) {
    const (
        attribute    = "user.test.recovery"
        value        = "updated after the guest save"
        setOrReplace = 0 // Normal host update mode.
    )

    dir, volume, _ := pendingFixture(t)
    first, second := filepath.Join(volume, "A"), filepath.Join(volume, "B")

    requireStep(t, unix.Setxattr(second, attribute, []byte(value), setOrReplace))

    profile := guardFixture(t, dir)

    if err := profile.Restore(pm.NewDrive()); err == nil {
        t.Fatal("replayed a journal over a host attribute change")
    }

    checkHostDocument(t, first, "original")
    checkHostDocument(t, second, "original")

    buffer := make([]byte, len(value))
    count, err := unix.Getxattr(second, attribute, buffer)

    requireStep(t, err)

    if string(buffer[:count]) != value {
        t.Fatal("the host attribute changed during recovery")
    }
}

// TestPendingFolderMetadata changes just a directory attribute after the
// mount snapshot. Removing that folder must stop before deleting its files.
func TestPendingFolderMetadata(t *testing.T) {
    const (
        attribute    = "user.test.directory"
        value        = "added outside the emulator"
        setOrReplace = 0 // Normal host update mode.
    )

    folder := t.TempDir()
    node := filepath.Join(folder, "Node")
    child := filepath.Join(node, "Note")

    requireStep(t, os.Mkdir(node, fixtureFolderMode))
    requireStep(t, os.WriteFile(child, []byte("original"), fixtureFileMode))

    pending := &Pending{
        Base:    map[string][]byte{"NODE/": nil, "NODE/NOTE": []byte("original")},
        Desired: map[string][]byte{},
        Guards:  savedSources(t, folder),
    }

    requireStep(t, unix.Setxattr(node, attribute, []byte(value), setOrReplace))

    if err := syncTree(folder, pending); err == nil {
        t.Fatal("removed a folder with new host metadata")
    }

    checkHostDocument(t, child, "original")

    buf := make([]byte, len(value))
    n, err := unix.Getxattr(node, attribute, buf)

    requireStep(t, err)

    if string(buf[:n]) != value {
        t.Fatal("lost directory metadata", string(buf[:n]))
    }
}

// TestFolderMetadataAfterPreflight changes the folder after its children
// have passed verification. Check the handle again before unlinking it.
func TestFolderMetadataAfterPreflight(t *testing.T) {
    const (
        node         = "Node"
        attribute    = "user.test.afterpreflight"
        setOrReplace = 0 // Normal host update mode.
    )

    folder := t.TempDir()
    full := filepath.Join(folder, node)

    requireStep(t, os.Mkdir(full, fixtureFolderMode))

    root, err := os.OpenRoot(folder)

    requireStep(t, err)

    defer root.Close()

    proofs := savedSources(t, folder)
    info, err := safeEntry(root, node)

    requireStep(t, err)
    requireStep(t, proofs.checkRemovalChildren(root, node, info, nil))
    requireStep(t, unix.Setxattr(full, attribute, []byte("new"), setOrReplace))

    if err := proofs.removeTreeEntry(root, node, map[string]os.FileInfo{node: info}); err == nil {
        t.Fatal("removed a directory that changed after preflight")
    }

    current, err := root.Lstat(node)

    requireStep(t, err)

    if !os.SameFile(current, info) {
        t.Fatal("the original directory did not survive")
    }
}
