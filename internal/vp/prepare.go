package vp

import (
    "archive/zip"
    "bytes"
    "crypto/sha256"
    "embed"
    "fmt"
    "io"
    "io/fs"
    "maps"
    "slices"
    "sort"
    "strings"

    pm "pmanywhere/runtime"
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
    return PrepareWithProgress(archive, override, ide, nil)
}

// PrepareWithProgress builds the same private kit as Prepare. When supplied,
// unitBuilt receives the uppercase unit name and cumulative count as VPC
// finishes each new interface. Failed extraction or compilation returns an error.
func PrepareWithProgress(
    archive []byte,
    override fs.FS,
    ide bool,
    unitBuilt func(string, int),
) ([]byte, error) {
    if files, err := extract(archive, ide, nil); err != nil {
        return nil, err
    } else {
        return buildUnits(files, override, ide, unitBuilt, override != nil)
    }
}

// extract verifies the original installer before decoding the selected VP
// components. With a pending map, only the IDE and its message catalog are
// decoded up front. The remaining verified streams are private copies.
func extract(archive []byte, ide bool, pending map[string][]byte) (map[string][]byte, error) {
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

    for part := range installationFiles {
        data, err := fs.ReadFile(z, part)

        if err != nil {
            return nil, err
        }

        if pending != nil && part != "ovpbase.rar" && part != "aidevph.rar" {
            pending[part] = data

            continue
        }

        if err := extractPart(part, data, files, ide); err != nil {
            return nil, err
        }
    }

    return files, nil
}

// extractPart reads only the required members of a verified solid stream.
// Files required only for the IDE stay out of compiler-only installations.
func extractPart(part string, data []byte, files map[string][]byte, ide bool) error {
    list := installationFiles[part]

    if part == "ovpbase.rar" && ide {
        list += " " + ideFiles
    }

    wanted := make(map[string]bool)

    for _, name := range strings.Fields(list) {
        wanted[name] = true
    }

    if err := readSolid(data, wanted, files); err != nil {
        return fmt.Errorf("%s: %w", part, err)
    }

    return nil
}

// addFramework loads the four Pascal units and their matching resource.
// A flat source tree remains supported for existing local development copies.
func addFramework(files map[string][]byte, source fs.FS) error {
    prefix := ""

    if source == nil {
        source = pmApp
        prefix = "pmapp/"
    }

    _, err := fs.Stat(source, prefix + "src/PMAPP.PAS")
    flat := err != nil

    for _, name := range strings.Fields(frameworkFiles) {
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

        b, err := io.ReadAll(io.LimitReader(f, 1 << 20 + 1))

        f.Close()

        if err != nil || len(b) == 0 || len(b) > 1 << 20 {
            return fmt.Errorf("invalid PMApp input %s", path)
        }

        files[name] = b
    }

    return nil
}

// placeCompilerMessages puts the original catalog in VPC's relative COMMON
// directory. Both full framework builds and standalone Make passes need it.
func placeCompilerMessages(files map[string][]byte) {
    files["COMMON/VP.STR"] = files["VP.STR"]

    delete(files, "VP.STR")
}

// buildUnits compiles the framework inside an isolated OS/2 guest and packs
// only the selected libraries, units and tools for a private installation.
func buildUnits(
    files map[string][]byte,
    source fs.FS,
    ide bool,
    unitBuilt func(string, int),
    private bool,
) ([]byte, error) {
    if err := compileUnits(files, source, unitBuilt, nil); err != nil {
        return nil, err
    }

    return packUnits(files, ide, zip.Deflate, private)
}

// compileUnits runs the original VPC Make pass on private inputs. It adds
// generated libraries and interfaces to files, excluding the build program.
// An optional observer receives completed unit names from this compiler only.
// A native IDE can process host window events between compiler slices.
func compileUnits(
    files map[string][]byte,
    source fs.FS,
    unitBuilt func(string, int),
    poll func(),
) error {
    if err := addFramework(files, source); err != nil {
        return err
    }

    placeCompilerMessages(files)

    m, err := compile(files, []byte(unitProgram), unitOptions)

    if err != nil {
        return err
    }

    defer m.Close()

    if unitBuilt != nil {
        progress := &unitProgress{
            files:     files,
            completed: make(map[string]bool),
            notify:    unitBuilt,
        }
        m.Drive.OutputClosed = progress.outputClosed
    }

    if err = m.RunBatchWithEvents(poll); err != nil {
        return err
    }

    if m.ExitCode != 0 {
        return fmt.Errorf("building PMApp units: %s", m.Console())
    }

    for name := range components {
        if files[name] != nil {
            continue
        }

        if data, err := m.Drive.CopyFile(name); err != nil {
            return err
        } else {
            files[name] = data
        }
    }

    return nil
}

// unitProgress identifies new VPI files in one isolated VPC Make pass.
type unitProgress struct {
    files     map[string][]byte // Original inputs, including existing interfaces.
    completed map[string]bool   // Interfaces already counted in this pass.
    notify    func(string, int)
}

// outputClosed counts each newly generated interface once. The fixed kit list
// excludes unrelated compiler output, and SYSTEM.VPI is supplied by the ZIP.
func (b *unitProgress) outputClosed(path string) {
    name := strings.TrimPrefix(path, "C:\\")

    if !strings.HasSuffix(name, ".VPI") ||
        !components[name] ||
        b.files[name] != nil ||
        b.completed[name] {
        return
    }

    b.completed[name] = true

    b.notify(strings.TrimSuffix(name, ".VPI"), len(b.completed))
}

// firstBuild keeps the original inputs isolated from the edited source
// until VP2 requests its first actual compiler process.
type firstBuild struct {
    files   map[string][]byte
    pending map[string][]byte // Original solid streams needed only to compile the units.
    events  IDEEvents
    tool    *pm.ChildProgram // The IDE host attaches the event pump after opening the editor.
}

// install prepares the PMApp and system units once, then returns a private
// reusable kit if requested. It never copies the IDE's work into the kit.
func (b firstBuild) install(drive *pm.Drive) error {
    //keep the verified inputs intact if the IDE retries a failed setup
    b.files = maps.Clone(b.files)

    for part, data := range b.pending {
        if err := extractPart(part, data, b.files, true); err != nil {
            return err
        }
    }

    var poll func()

    if b.tool != nil {
        poll = b.tool.Poll
    }

    if err := compileUnits(b.files, nil, b.events.UnitBuilt, poll); err != nil {
        return fmt.Errorf("preparing Virtual Pascal units: %w", err)
    }

    if err := b.installUnits(drive); err != nil {
        return err
    }

    if b.events.KitReady != nil {
        //avoid delaying the first interactive build for compression
        if kit, err := packUnits(b.files, true, zip.Store, false); err != nil {
            return err
        } else {
            b.events.KitReady(kit)
        }
    }

    return nil
}

// installUnits supplies the delayed libraries without overwriting files
// saved by the user between opening VP2 and pressing Make for the first time.
// The compiler sees the same overrides as it would in an existing installation.
func (b *firstBuild) installUnits(drive *pm.Drive) error {
    existing := drive.Names()

    for name, data := range b.files {
        if !components[name] ||
            name == "LICENCE.TXT" ||
            name == "VPC.EXE" ||
            name == "VPCOMP21.DLL" ||
            name == "COMMON/VP.STR" {
            continue
        }

        path := "C:\\" + name

        if _, found := slices.BinarySearch(existing, path); found {
            continue
        }

        if _, err := drive.Put(path, data); err != nil {
            return fmt.Errorf("installing %s: %w", name, err)
        }
    }

    return nil
}

// packUnits writes only the fixed toolchain allowlist to an in-memory ZIP.
// It validates the output before it can be reused by a later session.
func packUnits(files map[string][]byte, ide bool, method uint16, private bool) ([]byte, error) {
    var buf bytes.Buffer

    zipOut := zip.NewWriter(&buf)
    comment := privateKit

    if !private {
        comment = kitRecipe(files)
    }

    if err := zipOut.SetComment(comment); err != nil {
        return nil, err
    }

    names := make([]string, 0, len(components))

    for name := range components {
        names = append(names, name)
    }

    if ide {
        names = append(names, strings.Fields(ideFiles)...)
    }

    sort.Strings(names)

    for _, name := range names {
        b := files[name]
        header := &zip.FileHeader{
            Name:   name,
            Method: method,
        }

        if w, err := zipOut.CreateHeader(header); err != nil {
            return nil, err
        } else if _, err := w.Write(b); err != nil {
            return nil, err
        }
    }

    if err := zipOut.Close(); err != nil {
        return nil, err
    }

    if _, err := unpack(buf.Bytes()); err != nil {
        return nil, err
    }

    return buf.Bytes(), nil
}
