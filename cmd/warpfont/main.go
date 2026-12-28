// Command warpfont imports 9 point WarpSans from a user's OS/2 display
// resources. The input is data only. No part of the DLL is executed.
package main

import (
    "flag"
    "fmt"
    "io"
    "log"
    "os"
    "path/filepath"

    "pmanywhere/internal/pmfont"
    pm "pmanywhere/runtime"
)

// main extracts a private WarpSans cache from the supplied DSPRES.DLL.
func main() {
    out := flag.String("out", "", "cache destination (defaults to the per-user PM Anywhere directory)")

    flag.Parse()

    if flag.NArg() != 1 {
        log.Fatal("usage: warpfont [-out path] DSPRES.DLL")
    }

    if *out == "" {
        path, err := pmfont.CachePath()

        if err != nil {
            log.Fatal(err)
        }

        *out = path
    }

    if err := importFonts(flag.Arg(0), *out); err != nil {
        log.Fatal(err)
    }

    fmt.Println("WarpSans regular and bold (96 and 120 dpi) installed in", *out)
}

// importFonts validates the whole family before replacing an older cache.
func importFonts(path, dest string) error {
    f, err := os.Open(path)

    if err != nil {
        return err
    }

    defer f.Close()

    const limit = 16 << 20

    raw, err := io.ReadAll(io.LimitReader(f, limit + 1))

    if err != nil {
        return err
    }

    if len(raw) > limit {
        return fmt.Errorf("display resources exceed 16 MiB")
    }

    resources, err := pm.ScreenFonts(raw)

    if err != nil {
        return err
    }

    data, err := pmfont.EncodeWarpSans(resources)

    if err != nil {
        return err
    }

    if err := pmfont.InstallWarpSans(data); err != nil {
        return err
    }

    dir := filepath.Dir(dest)

    if err := os.MkdirAll(dir, 0700); err != nil {
        return err
    }

    temp, err := os.CreateTemp(dir, ".warp-*")

    if err != nil {
        return err
    }

    defer os.Remove(temp.Name())

    _, err = temp.Write(data)

    if closeErr := temp.Close(); err == nil {
        err = closeErr
    }

    if err != nil {
        return err
    }

    return os.Rename(temp.Name(), dest)
}
