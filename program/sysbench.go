package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io"
    "strings"
)

// SysbenchFiles imports the benchmark helpers and hardware descriptions
// from the selected OS/2 archive. It returns only approved LX candidates,
// including the CPU counter helper, or a ZIP or virtual drive error.
// Keys are private drive paths. Guest files cannot extend this allowlist.
func SysbenchFiles(dst Destination, archive []byte) (map[string][]byte, error) {
    if !bytes.HasPrefix(archive, []byte("PK")) {
        return nil, nil
    }

    z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        return nil, err
    }

    tools := make(map[string][]byte)
    seen := make(map[string]bool)

    for _, member := range z.File {
        name := strings.ToUpper(member.Name)

        switch name {
            case "PMB_DHRY.EXE", "PMBHANOI.EXE", "PMBHEAPS.EXE", "PMBSIEVE.EXE",
                "PMBLINPK.EXE", "PMBFLOPS.EXE", "PMB_FFT.EXE", "DISKIT.EXE", "SBCPUSE.RUN",
                "CPUID.DAT", "PCIDEVS.TXT":

            default:
                continue
        }

        const limit = 2 << 20

        if member.UncompressedSize64 > limit || seen[name] {
            return nil, fmt.Errorf("oversized or duplicate Sysbench file %s", name)
        }

        seen[name] = true

        data, err := readSysbenchMember(member, limit)

        if err != nil {
            return nil, err
        }

        path, err := dst.Put(name, data)

        if err != nil {
            return nil, err
        }

        if strings.HasSuffix(name, ".EXE") || name == "SBCPUSE.RUN" {
            tools[path] = data
        }
    }

    return tools, nil
}

// readSysbenchMember checks the expanded byte limit and reports ZIP read errors.
func readSysbenchMember(member *zip.File, limit int64) ([]byte, error) {
    f, err := member.Open()

    if err != nil {
        return nil, err
    }

    defer f.Close()

    data, err := io.ReadAll(io.LimitReader(f, limit + 1))

    if err != nil {
        return nil, err
    }

    if int64(len(data)) > limit {
        return nil, fmt.Errorf("oversized Sysbench file %s", member.Name)
    }

    return data, nil
}
