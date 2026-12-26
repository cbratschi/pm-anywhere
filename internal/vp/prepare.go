package vp

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "embed"
    "fmt"
    "io"
    "io/fs"
    "sort"
    "strings"
)

// DistributionSize is the exact byte count of the unmodified VP 2.1 build 279 ZIP.
const DistributionSize = 13285685

// distributionHash pins the only input accepted by the legacy solid decoder.
const distributionHash = "786b4f5da3863ea4cedc614aaf94c90004dc67b7e1ae09d8c829a84199262ac9"

// pmApp contains Christoph Bratschi's MIT-licensed PMApp core and resource.
// See pmapp/LICENSE. The original VP distribution stays a separate file.
//
//go:embed pmapp/src/*.PAS pmapp/res/PMAPP.RES pmapp/LICENSE
var pmApp embed.FS

// installationFiles limits each VP component to the files needed by VPC and VP2.
var installationFiles = map[string]string{
    "ovpbase.rar": "VPC.EXE VPCOMP21.DLL",
    "ortlbin.rar": "SYSTEM.LIB SYSTEM.VPI",
    "oapilib.rar": "OS2.LIB",
    "aidevph.rar": "VP.STR",
    "ortlsrc.rar": "OS2DEF.PAS OS2BASE.PAS OS2PMAPI.PAS",
    "artlsrc.rar": "STRINGS.PAS USE32.PAS WINDOS.PAS VPSYSLOW.PAS VPSYSOS2.PAS EXEHDR.PAS",
}

// Prepare builds a private kit from the complete original ZIP using PMApp
// sources from override, or the bundled core when override is nil.
func Prepare(archive []byte, override fs.FS, ide bool) ([]byte, error) {
    if len(archive) != DistributionSize ||
        fmt.Sprintf("%x", sha256.Sum256(archive)) != distributionHash {
        return nil, fmt.Errorf("expected the unchanged Virtual Pascal 2.1 build 279 archive (vp21b279.zip)")
    }

    z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        return nil, err
    }

    licence, err := fs.ReadFile(z, "licence.txt")

    if err != nil {
        return nil, err
    }

    files := map[string][]byte{"LICENCE.TXT": licence}

    for part, list := range installationFiles {
        data, err := fs.ReadFile(z, part)

        if err != nil {
            return nil, err
        }

        if part == "ovpbase.rar" && ide {
            list += " VP2.EXE VPDBGDLL.DLL"
        }

        wanted := make(map[string]bool)

        for _, name := range strings.Fields(list) {
            wanted[name] = true
        }

        if err = readSolid(data, wanted, files); err != nil {
            return nil, fmt.Errorf("%s: %w", part, err)
        }
    }

    return buildUnits(files, override, ide)
}

// addFramework loads the four Pascal units and their matching resource.
// A flat source tree remains supported for existing local development copies.
func addFramework(files map[string][]byte, source fs.FS) error {
    prefix := ""

    if source == nil {
        source = pmApp
        prefix = "pmapp/"
    }

    _, err := fs.Stat(source, prefix+"src/PMAPP.PAS")
    flat := err != nil

    for _, name := range strings.Fields("PMAPP.PAS PMAOBJ.PAS FORMAT.PAS WARP4.PAS PMAPP.RES") {
        path := prefix + "src/" + name

        if name == "PMAPP.RES" {
            path = prefix + "res/" + name
        }

        if flat {
            path = name
        }

        f, err := source.Open(path)

        if err != nil {
            return fmt.Errorf("PMApp: %w", err)
        }

        b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))

        f.Close()

        if err != nil || len(b) == 0 || len(b) > 1<<20 {
            return fmt.Errorf("invalid PMApp input %s", path)
        }

        files[name] = b
    }

    return nil
}

// buildUnits compiles the framework inside an isolated OS/2 guest, collecting
// only the selected libraries, units and tools into a private memory archive.
func buildUnits(files map[string][]byte, source fs.FS, ide bool) ([]byte, error) {
    if err := addFramework(files, source); err != nil {
        return nil, err
    }

    files["COMMON/VP.STR"] = files["VP.STR"]

    delete(files, "VP.STR")

    const entry = "program Build;\r\n{$PMTYPE PM}\r\nuses PMApp;\r\nbegin end.\r\n"

    m, err := compile(files, []byte(entry), "/M MAIN.PAS")

    if err != nil {
        return nil, err
    }

    defer m.Close()

    if err = m.RunBatch(); err != nil {
        return nil, err
    }

    if m.ExitCode != 0 {
        return nil, fmt.Errorf("building PMApp units: %s", m.Console())
    }

    var buf bytes.Buffer

    zipOut := zip.NewWriter(&buf)
    names := make([]string, 0, len(components))

    for name := range components {
        names = append(names, name)
    }

    if ide {
        names = append(names, "VP2.EXE", "VPDBGDLL.DLL")
    }

    sort.Strings(names)

    for _, name := range names {
        b := files[name]

        if b == nil {
            b, err = m.Drive.CopyFile(name)

            if err != nil {
                return nil, err
            }
        }

        w, err := zipOut.Create(name)

        if err != nil {
            return nil, err
        }

        if _, err = w.Write(b); err != nil {
            return nil, err
        }
    }

    if err = zipOut.Close(); err != nil {
        return nil, err
    }

    if _, err = unpack(buf.Bytes()); err != nil {
        return nil, err
    }

    return buf.Bytes(), nil
}
