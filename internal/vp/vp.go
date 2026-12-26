// Package vp runs Virtual Pascal's OS/2 compiler inside a private LX process.
// The complete VP archive stays separate from the MIT-licensed PMApp sources.
package vp

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io"
    "strings"

    "golang.org/x/text/encoding/charmap"
    pm "pmanywhere/runtime"
)

const (
    // MaxSource bounds a single editor buffer before conversion to CP850.
    MaxSource = 256 << 10
    maxPack   = 8 << 20
)

// Result preserves VPC's diagnostics even when there is no executable.
type Result struct {
    Output string
    Code   int
    EXE    []byte
}

// compile starts a fresh compiler with only the explicitly selected inputs.
// Unit and linker outputs stay in its virtual C: drive.
func compile(files map[string][]byte, src []byte, args string) (*pm.Machine, error) {
    m, err := pm.NewWithLibraries("VPC.EXE", files["VPC.EXE"], args, map[string][]byte{"VPCOMP21.DLL": files["VPCOMP21.DLL"]})

    if err != nil {
        return nil, err
    }

    for name, data := range files {
        if name == "VPC.EXE" ||
            name == "VPCOMP21.DLL" ||
            name == "LICENCE.TXT" ||
            name == "VP2.EXE" ||
            name == "VPDBGDLL.DLL" {
            continue
        }

        if _, err = m.Drive.Put(name, data); err != nil {
            m.Close()

            return nil, fmt.Errorf("%s: %w", name, err)
        }
    }

    if _, err = m.Drive.Put("MAIN.PAS", src); err != nil {
        m.Close()

        return nil, err
    }

    return m, nil
}

// Compile translates UTF-8 source to DOS text and invokes the real compiler
// and linker. Only a successful build can return a MAIN.EXE.
func Compile(pack []byte, source string) (Result, error) {
    files, src, err := inputs(pack, source)

    if err != nil {
        return Result{}, err
    }

    m, err := compile(files, src, "MAIN.PAS")

    if err != nil {
        return Result{}, err
    }

    defer m.Close()

    err = m.RunBatch()
    r := Result{Output: m.Console(), Code: m.ExitCode}

    if err != nil {
        return r, err
    }

    if r.Code < 0 {
        return r, fmt.Errorf("compiler suspended before exit")
    }

    if r.Code == 0 {
        r.EXE, err = m.Drive.CopyFile("MAIN.EXE")

        if err == nil {
            _, err = pm.Load(r.EXE)
        }
    }

    return r, err
}

// unpack reads only the fixed local toolchain layout, never host paths.
// Bound the expanded total as well as each entry's declared length.
func unpack(data []byte) (map[string][]byte, error) {
    if len(data) > maxPack {
        return nil, fmt.Errorf("VP archive too large")
    }

    z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

    if err != nil {
        return nil, err
    }

    if len(z.File) != len(components) && len(z.File) != len(components)+2 {
        return nil, fmt.Errorf("incomplete VP installation, use the bundled vp21b279.zip")
    }

    files := make(map[string][]byte, len(components))
    limit := int64(maxPack)

    for _, f := range z.File {
        optional := len(z.File) == len(components)+2 && (f.Name == "VP2.EXE" || f.Name == "VPDBGDLL.DLL")

        if (!components[f.Name] && !optional) ||
            files[f.Name] != nil ||
            f.UncompressedSize64 == 0 ||
            f.UncompressedSize64 > uint64(limit) {
            return nil, fmt.Errorf("invalid VP component %q", f.Name)
        }

        r, err := f.Open()

        if err != nil {
            return nil, err
        }

        b, err := io.ReadAll(io.LimitReader(r, limit+1))

        r.Close()
        if err != nil || int64(len(b)) > limit {
            return nil, fmt.Errorf("cannot read %s", f.Name)
        }

        files[f.Name] = b
        limit -= int64(len(b))
    }

    return files, nil
}

// components is the minimum set used by the PMApp demos, including the
// compiler message catalog needed for useful syntax errors.
var components = func() map[string]bool {
    names := strings.Fields("LICENCE.TXT VPC.EXE VPCOMP21.DLL COMMON/VP.STR OS2.LIB PMAPP.RES")
    files := make(map[string]bool)

    for _, name := range names {
        files[name] = true
    }

    for _, name := range strings.Fields("EXEHDR FORMAT OS2BASE OS2DEF OS2PMAPI PMAOBJ PMAPP STRINGS SYSTEM USE32 VPSYSLOW WARP4 WINDOS") {
        files[name+".VPI"] = true

        switch name {
            case "EXEHDR", "OS2DEF", "USE32", "WARP4":
                continue
        }

        files[name+".LIB"] = true
    }

    return files
}()

// inputs validates the source and prepares the OS/2 encoding for both tools.
func inputs(pack []byte, source string) (map[string][]byte, []byte, error) {
    if len(source) == 0 || len(source) > MaxSource || strings.IndexByte(source, 0) >= 0 {
        return nil, nil, fmt.Errorf("expected 1–%d bytes of Pascal source without NULs", MaxSource)
    }

    files, err := unpack(pack)

    if err != nil {
        return nil, nil, err
    }

    text := strings.ReplaceAll(strings.TrimPrefix(source, "\ufeff"), "\r\n", "\n")
    src, err := charmap.CodePage850.NewEncoder().String(strings.ReplaceAll(text, "\n", "\r\n"))

    if err != nil {
        return nil, nil, fmt.Errorf("source contains characters outside OS/2 code page 850")
    }

    return files, []byte(src), nil
}

// OpenIDE opens the original text-mode VP2 in a fresh private session.
// Its sole allowed child is the selected archive's command-line compiler.
func OpenIDE(pack []byte, source string) (*pm.Machine, error) {
    files, src, err := inputs(pack, source)

    if err != nil {
        return nil, err
    }

    if files["VP2.EXE"] == nil {
        return nil, fmt.Errorf("prepare the VP installation with -IDE")
    }

    dlls := map[string][]byte{"VPCOMP21.DLL": files["VPCOMP21.DLL"], "VPDBGDLL.DLL": files["VPDBGDLL.DLL"]}
    m, err := pm.NewWithLibraries("VP2.EXE", files["VP2.EXE"], "MAIN.PAS", dlls)

    if err != nil {
        return nil, err
    }

    m.Child = &pm.ChildProgram{
        Name:      "VPC.EXE",
        Image:     files["VPC.EXE"],
        Libraries: map[string][]byte{"VPCOMP21.DLL": files["VPCOMP21.DLL"]},
    }

    files["MAIN.PAS"] = src

    for n, data := range files {
        if n == "VP2.EXE" || dlls[n] != nil || n == "LICENCE.TXT" {
            continue
        }

        if _, err = m.Drive.Put(n, data); err != nil {
            m.Close()

            return nil, err
        }
    }

    if err = m.EnableTerminal(); err == nil {
        err = m.TerminalKey(0)
    }

    if err != nil {
        m.Close()

        return nil, err
    }

    return m, nil
}

// IncludesIDE reports whether the optional VP2 files were installed.
func IncludesIDE(pack []byte) bool {
    files, err := unpack(pack)

    return err == nil && files["VP2.EXE"] != nil
}

// DecodeSource converts a saved guest text file to a UTF-8 editor buffer.
func DecodeSource(b []byte) string {
    text, _ := charmap.CodePage850.NewDecoder().Bytes(b)

    return strings.ReplaceAll(string(text), "\r\n", "\n")
}
