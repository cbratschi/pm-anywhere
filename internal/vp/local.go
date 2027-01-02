//go:build !js

package vp

import (
    "io/fs"
    "os"
    "path/filepath"
    "strings"

    "pmanywhere/program"
)

// LocalCommandProcessor builds the shared boot command from the same
// packaged VP archive used by the Pascal demos.
func LocalCommandProcessor(root string) ([]byte, error) {
    archive, err := program.ReadFile(filepath.Join(root, "web", "pascal", "vp21b279.zip"))

    if err != nil {
        return nil, err
    }

    return CommandProcessor(archive)
}

// LocalKit loads an explicit private kit or builds one from the original
// distribution. A source override selects a development checkout of PMApp.
// The caller decides whether to save the result or keep it in memory.
func LocalKit(path, framework string, ide bool) ([]byte, error) {
    return localTools(path, framework, ide, false)
}

// LocalIDEKit returns a kit or the bundled distribution for OpenIDE. The
// distribution defers unit setup until the IDE can display compiler status.
// Loading errors are returned before the editor starts.
func LocalIDEKit(path, framework string) ([]byte, error) {
    return localTools(path, framework, true, true)
}

// localTools reads the requested kit or builds it from local media. Only
// OpenIDE can verify and use an original distribution with deferred setup.
func localTools(path, framework string, ide, deferUnits bool) ([]byte, error) {
    var source fs.FS

    if framework != "" {
        source = os.DirFS(framework)
    }

    info, err := os.Stat(path)

    if err != nil {
        return nil, err
    }

    if info.IsDir() {
        return extractedKit(path, source, ide)
    }

    data, err := program.ReadFile(path)

    if err != nil {
        return nil, err
    }

    if deferUnits && source == nil && len(data) == DistributionSize {
        return data, nil
    }

    if source != nil ||
        len(data) > maxPack ||
        strings.EqualFold(filepath.Base(path), "vp21b279.zip") {
        return Prepare(data, source, ide)
    }

    if _, err := unpack(data); err != nil {
        return nil, err
    }

    return data, nil
}

// extractedKit supports the former -prepare directory layout for developers
// who already extracted the original tools and system units.
func extractedKit(path string, source fs.FS, ide bool) ([]byte, error) {
    names := "LICENCE.TXT"

    for _, list := range installationFiles {
        names += " " + list
    }

    if ide {
        names += " " + ideFiles
    }

    files := make(map[string][]byte)

    for _, name := range strings.Fields(names) {
        data, err := program.ReadFile(filepath.Join(path, name))

        if err != nil {
            return nil, err
        }

        files[name] = data
    }

    return buildUnits(files, source, ide, nil, true)
}
