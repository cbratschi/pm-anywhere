package workspace

import (
    "os"
    "path/filepath"
    "testing"
    "testing/synctest"
    "time"
)

// TestReplacementAlternateStream checks that an NTFS stream prevents
// publication and remains intact alongside the original file.
func TestReplacementAlternateStream(t *testing.T) {
    const ownerOnly = 0600 // Use no additional Unix access flags on Windows.

    root, name := replacementFixture(t)
    stream := name + ":fixture"

    if err := os.WriteFile(stream, []byte("metadata"), ownerOnly); err != nil {
        t.Skipf("temporary filesystem does not support alternate streams: %v", err)
    }

    if err := fixtureGuards(t, root).replaceFile(root, "DOC", []byte("guest"), []byte("original"), true); err == nil {
        t.Fatal("accepted a file containing an alternate stream")
    }

    if data, err := os.ReadFile(stream); err != nil || string(data) != "metadata" {
        t.Fatalf("lost the alternate stream: %v", err)
    }

    if data, err := os.ReadFile(name); err != nil || string(data) != "original" {
        t.Fatalf("changed the host file: %v", err)
    }
}

// TestFolderAlternateStream keeps an NTFS directory stream and every child
// when the guest requests deletion of an apparently ordinary directory.
func TestFolderAlternateStream(t *testing.T) {
    folder := t.TempDir()
    node := filepath.Join(folder, "Node")
    child := filepath.Join(node, "Note")
    stream := node + ":fixture"

    requireStep(t, os.Mkdir(node, fixtureFolderMode))
    requireStep(t, os.WriteFile(child, []byte("original"), fixtureFileMode))

    if err := os.WriteFile(stream, []byte("metadata"), fixtureFileMode); err != nil {
        t.Skipf("directory streams unavailable on the test volume: %v", err)
    }

    pending := &Pending{
        Base:    map[string][]byte{"NODE/": nil, "NODE/NOTE": []byte("original")},
        Desired: map[string][]byte{},
        Guards:  savedSources(t, folder),
    }

    if err := syncTree(folder, pending); err == nil {
        t.Fatal("removed a folder containing a Windows stream")
    }

    checkHostDocument(t, child, "original")
    checkHostDocument(t, stream, "metadata")
}

// TestReplacementSharing holds a Windows reader without delete sharing.
// A short lock must allow a safe save. A persistent lock or a changed
// destination must preserve the host document and report failure.
func TestReplacementSharing(t *testing.T) {
    for _, variant := range []string{"release", "busy", "edit", "substitute", "staged"} {
        t.Run(variant, func(t *testing.T) {
            root, name := replacementFixture(t)
            guards := fixtureGuards(t, root)
            reader, err := os.Open(name)

            requireStep(t, err)
            t.Cleanup(func() {
                reader.Close()
            })

            checkSharing := func(t *testing.T) {
                const (
                    resultSlots = 1               // Let the saver return even while the reader is open.
                    slowReader  = time.Second     // Windows on ARM can keep a file busy for a second.
                    maxWait     = 3 * time.Second // Permanent denials must yield a recovery error promptly.
                )

                start := time.Now()
                result := make(chan error, resultSlots)

                go func() {
                    result <- guards.replaceFile(root, "DOC", []byte("guest"), []byte("original"), true)
                }()

                //wait for the first denied rename without a wall-clock race
                synctest.Wait()

                select {
                case err := <-result:
                    t.Fatalf("returned before waiting for the reader: %v", err)

                default:
                }

                checkHostDocument(t, name, "original")

                if variant == "release" {
                    time.Sleep(slowReader)
                }

                if variant != "busy" {
                    requireStep(t, reader.Close())
                }

                want := "original"

                switch variant {
                    case "release":
                        want = "guest"

                    case "edit":
                        want = "external"

                        requireStep(t, os.WriteFile(name, []byte(want), fixtureFileMode))

                    case "substitute":
                        requireStep(t, root.Rename("DOC", "OLD"))
                        requireStep(t, root.WriteFile("DOC", []byte(want), fixtureFileMode))

                    case "staged":
                        entries, err := os.ReadDir(filepath.Dir(name))

                        requireStep(t, err)

                        var staged string

                        for _, entry := range entries {
                            if entry.IsDir() {
                                staged = filepath.Join(entry.Name(), "content")
                            }
                        }

                        if staged == "" {
                            t.Fatal("missing staging directory")
                        }

                        requireStep(t, root.WriteFile(staged, []byte("alien"), fixtureFileMode))
                }

                err := <-result

                if elapsed := time.Since(start); elapsed > maxWait {
                    t.Fatalf("reader blocked saving for %v", elapsed)
                }

                if variant == "release" {
                    requireStep(t, err)
                } else if err == nil {
                    t.Fatal("overwrote a locked or changed host file")
                }

                checkHostDocument(t, name, want)
            }

            synctest.Test(t, checkSharing)
        })
    }
}
