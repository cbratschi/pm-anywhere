package vp

import (
    "archive/zip"
    "bytes"
    "maps"
    "strings"
    "testing"
)

// TestCacheRecipe changes a single framework input at a time. Keep the VP
// release, selected unit names and compression unchanged across these probes.
func TestCacheRecipe(t *testing.T) {
    files := make(map[string][]byte)

    if err := addFramework(files, nil); err != nil {
        t.Fatal(err)
    }

    current, err := bundledRecipe()

    if err != nil || current == "" || current != kitRecipe(files) {
        t.Fatalf("inconsistent bundled recipe %q, %v", current, err)
    }

    for _, name := range strings.Fields(frameworkFiles) {
        changed := maps.Clone(files)

        changed[name] = append(bytes.Clone(files[name]), '\n')

        if kitRecipe(changed) == current {
            t.Fatalf("missed change to %s", name)
        }
    }
}

// packedFixture writes a private, uncompressed kit from synthetic components.
func packedFixture(t *testing.T, files map[string][]byte, ide, private bool) []byte {
    t.Helper()

    pack, err := packUnits(files, ide, zip.Store, private)

    if err != nil {
        t.Fatal(err)
    }

    return pack
}

// TestCacheStatus distinguishes an automatically refreshed kit from an
// explicit local installation. Only the ZIP layout matters to this test.
func TestCacheStatus(t *testing.T) {
    files := make(map[string][]byte)

    if err := addFramework(files, nil); err != nil {
        t.Fatal(err)
    }

    for name := range components {
        if files[name] == nil {
            files[name] = []byte(name)
        }
    }

    for _, name := range strings.Fields(ideFiles) {
        files[name] = []byte(name)
    }

    compiler := packedFixture(t, files, false, false)
    editor := packedFixture(t, files, true, false)
    custom := packedFixture(t, files, true, true)

    files["WARP4.PAS"] = []byte("earlier unit declarations")
    stale := packedFixture(t, files, true, false)

    if usable, ide := CacheStatus(compiler, false); !usable || ide {
        t.Fatal("compiler-only kit must not start the IDE")
    }

    if usable, ide := CacheStatus(editor, false); !usable || !ide {
        t.Fatal("current IDE kit not recognized")
    }

    if usable, ide := CacheStatus(custom, false); usable || ide {
        t.Fatal("private development inputs must not enter the browser cache")
    }

    if usable, ide := CacheStatus(custom, true); !usable || !ide {
        t.Fatal("explicit local installation skipped")
    }

    if usable, ide := CacheStatus(stale, true); usable || ide {
        t.Fatal("stale framework accepted by native discovery")
    }

    if usable, ide := CacheStatus(stale, false); usable || ide {
        t.Fatal("stale framework accepted by the browser")
    }

    if _, err := unpack(stale); err != nil {
        t.Fatalf("explicit kit selection should remain available: %v", err)
    }
}
