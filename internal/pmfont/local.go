package pmfont

import (
    "encoding/binary"
    "errors"
    "flag"
    "fmt"
    "io"
    "os"
    "path/filepath"
)

// CachePath is per user and independent of the working and build directories.
func CachePath() (string, error) {
    dir, err := os.UserConfigDir()

    if err != nil {
        return "", err
    }

    return filepath.Join(dir, "PM Anywhere", "warpsans.bin"), nil
}

// LoadLocal selects the user's optional screen fonts before the first guest
// starts. The loopback host forwards the same validated data to its Wasm client.
func LoadLocal() ([]byte, error) {
    path, err := CachePath()

    if err != nil {
        return nil, err
    }

    f, err := os.Open(path)

    if errors.Is(err, os.ErrNotExist) {
        return nil, nil
    }

    if err != nil {
        return nil, err
    }

    defer f.Close()

    data, err := io.ReadAll(io.LimitReader(f, int64(CacheSize + 1)))

    if err != nil {
        return nil, err
    }

    if err := InstallWarpSans(data); err != nil {
        return nil, err
    }

    return data, nil
}

// Options binds the same explicit font selection in the two host launchers.
type Options struct {
    paths     []string
    workplace bool
}

// Flags registers repeatable font files and the portable fallback switch.
func (o *Options) Flags(fs *flag.FlagSet) {
    fs.BoolVar(&o.workplace, "workplace", false, "use the bundled Workplace Sans instead of user fonts")
    fs.Func("font", "select a TTF, OTF, TTC, OTC or supported OS/2 FNT file (repeatable)", func(path string) error {
        if path == "" || len(o.paths) >= maxFaces {
            return fmt.Errorf("expected one to %d font files", maxFaces)
        }

        o.paths = append(o.paths, path)

        return nil
    })
}

// Load reads only explicit host paths or the standard cache. A missing
// optional cache is normal. A bad user selection returns a diagnostic.
func (o Options) Load() ([]byte, error) {
    if o.workplace && len(o.paths) > 0 {
        return nil, fmt.Errorf("choose either -workplace or -font")
    }

    if o.workplace {
        return nil, Install(nil)
    }

    if len(o.paths) == 0 {
        return LoadLocal()
    }

    data := []byte(bundleMagic)

    for _, path := range o.paths {
        remaining := MaxFontBytes - len(data) - 4

        if remaining <= 0 {
            return nil, fmt.Errorf("font selection exceeds 16 MiB")
        }

        f, err := os.Open(path)

        if err != nil {
            return nil, err
        }

        info, err := f.Stat()

        if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > int64(remaining) {
            f.Close()

            return nil, fmt.Errorf("expected a regular font file within the 16 MiB limit: %s", path)
        }

        raw, err := io.ReadAll(io.LimitReader(f, int64(remaining + 1)))

        f.Close()

        if err != nil {
            return nil, err
        }

        if len(raw) > remaining {
            return nil, fmt.Errorf("font selection exceeds 16 MiB")
        }

        data = binary.LittleEndian.AppendUint32(data, uint32(len(raw)))
        data = append(data, raw...)
    }

    if err := Install(data); err != nil {
        return nil, err
    }

    return data, nil
}

// Explicit reports whether a failure came from a user-supplied font file.
func (o Options) Explicit() bool {
    return len(o.paths) > 0
}
