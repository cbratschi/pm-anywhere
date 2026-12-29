package vp

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "fmt"
    "maps"
    "slices"
    "strings"
    "sync"
)

// These inputs define the shared VP Make pass and the optional IDE components.
const (
    frameworkFiles = "PMAPP.PAS PMAOBJ.PAS FORMAT.PAS WARP4.PAS PMAPP.RES"
    ideFiles       = "VP2.EXE VPDBGDLL.DLL"
    unitProgram    = "program Build;\r\n{$PMTYPE PM}\r\nuses PMApp;\r\nbegin end.\r\n"
    unitOptions    = "/M MAIN.PAS"

    // An explicit source override or extracted compiler is a developer installation.
    privateKit = "PM Anywhere private VP inputs"
)

// kitRecipe identifies the verified distribution, Make command, selected
// components and exact PMApp inputs. Frame each variable-length field so
// different source layouts cannot share an ambiguous byte sequence.
func kitRecipe(files map[string][]byte) string {
    digest := sha256.New()

    fmt.Fprintf(digest, "%q %q %q %q\n", distributionHash, ideFiles, unitProgram, unitOptions)

    for _, part := range slices.Sorted(maps.Keys(installationFiles)) {
        fmt.Fprintf(digest, "%q %q\n", part, installationFiles[part])
    }

    for _, name := range slices.Sorted(maps.Keys(components)) {
        fmt.Fprintf(digest, "%q\n", name)
    }

    for _, name := range strings.Fields(frameworkFiles) {
        data := files[name]

        fmt.Fprintf(digest, "%q %d\n", name, len(data))
        digest.Write(data)
    }

    return fmt.Sprintf("PM Anywhere VP %x", digest.Sum(nil))
}

// bundledRecipe reads the embedded PMApp units and resource once per runtime.
var bundledRecipe = sync.OnceValues(func() (string, error) {
    files := make(map[string][]byte)

    if err := addFramework(files, nil); err != nil {
        return "", err
    }

    return kitRecipe(files), nil
})

// CacheStatus reports whether an automatically discovered private kit can be
// reused and whether it includes VP2. Local launchers may honor explicit
// developer installations. Browser caches must match the bundled recipe.
// The recipe in the ZIP comment is independent of archive integrity checks.
func CacheStatus(pack []byte, allowPrivate bool) (usable, ide bool) {
    if len(pack) == 0 || len(pack) > maxPack {
        return false, false
    }

    archive, err := zip.NewReader(bytes.NewReader(pack), int64(len(pack)))

    if err != nil {
        return false, false
    }

    if !allowPrivate || archive.Comment != privateKit {
        current, err := bundledRecipe()

        if err != nil || current != archive.Comment {
            return false, false
        }
    }

    files, err := unpack(pack)

    return err == nil, err == nil && files["VP2.EXE"] != nil
}
