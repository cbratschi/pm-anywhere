package pm

import (
    "fmt"
    "slices"
    "strings"
)

// ExtendedAttributes snapshots the full binary OS/2 FEA2LIST without
// exposing mutable volume metadata. A missing list is returned as nil.
func (d *Drive) ExtendedAttributes(name string) []byte {
    return slices.Clone(d.ea[d.resolve(name)])
}

// archiveLists validates paths and complete FEA2LISTs before changing any
// files. A new folder can attach metadata only to its own explicit entries.
// Program startup can attach metadata only to installed, writable C: files.
func (d *Drive) archiveLists(entries, attributes map[string][]byte) (map[string][]byte, error) {
    lists := make(map[string][]byte, len(attributes))

    for relative, data := range attributes {
        name, err := volumeName(relative, maxRelativePathUnits)

        if err != nil {
            return nil, err
        }

        if entries == nil {
            name = d.resolve(name)

            if !strings.HasPrefix(name, "C:\\") || !d.HasPath(name) || !d.writablePath(name) {
                return nil, fmt.Errorf("missing ZIP member %q", relative)
            }
        } else {
            _, file := entries[relative]
            _, folder := entries[relative + "/"]

            if !file && !folder {
                return nil, fmt.Errorf("unknown ZIP member %q", relative)
            }
        }

        _, invalid := unpackAttributes(data, false)

        if invalid != eaValid || len(data) == 0 || lists[name] != nil {
            return nil, fmt.Errorf("invalid or duplicate OS/2 attributes for %q", relative)
        }

        lists[name] = slices.Clone(data)
    }

    return lists, nil
}

// installArchiveLists attaches validated lists, preserving alignment bytes,
// binary values and guest names without converting them to host metadata.
func (d *Drive) installArchiveLists(prefix string, lists map[string][]byte) {
    if len(lists) == 0 {
        return
    }

    if d.ea == nil {
        d.ea = make(map[string][]byte)
    }

    for name, data := range lists {
        d.ea[prefix + strings.ReplaceAll(name, "/", "\\")] = data
    }
}

// ApplyArchiveAttributes installs guest attributes during startup after
// staging the selected files and before restoring any saved workspace.
func (d *Drive) ApplyArchiveAttributes(attributes map[string][]byte) error {
    lists, err := d.archiveLists(nil, attributes)

    if err != nil {
        return err
    }

    d.installArchiveLists("", lists)

    return nil
}

// AddArchiveFolder validates EAs and entries before adding a new folder.
// As with AddFolder, existing trees are never merged or overwritten.
func (d *Drive) AddArchiveFolder(name string, entries, attributes map[string][]byte) (string, error) {
    if entries == nil {
        return "", fmt.Errorf("missing archive directory")
    }

    lists, err := d.archiveLists(entries, attributes)

    if err != nil {
        return "", err
    }

    root, err := d.AddFolder(name, entries)

    if err != nil || root == "" {
        return root, err
    }

    d.installArchiveLists(root + "\\", lists)

    return root, nil
}
