package program

import (
    "archive/zip"
    "bytes"
    "fmt"
    "io"
    "strings"
)

// FileBrowserExamples stages two short text sources from the original archive
// under their original paths. Only the local sample launchers opt into this.
// Neither archive names nor guest paths are ever resolved on the host.
func FileBrowserExamples(dst Destination, archive []byte) error {
    reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))

    if err != nil {
        return err
    }

    for _, name := range []string{"SDK/FORMLET.PAS", "SDK/FBCENTER/FBCDEF.PAS"} {
        for _, member := range reader.File {
            if !strings.EqualFold(strings.ReplaceAll(member.Name, "\\", "/"), name) {
                continue
            }

            const limit = 64 << 10

            if member.UncompressedSize64 > limit {
                return fmt.Errorf("oversized sample %s", name)
            }

            f, err := member.Open()

            if err != nil {
                return err
            }

            data, err := io.ReadAll(io.LimitReader(f, limit + 1))

            f.Close()

            if err != nil {
                return err
            }

            if len(data) > limit {
                return fmt.Errorf("oversized sample %s", name)
            }

            if _, err = putDated(dst, name, data, member.Modified); err != nil {
                return err
            }

            break
        }
    }

    return nil
}
