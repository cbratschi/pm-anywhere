// Package hostlib locates private Unix libraries relative to the installed host.
package hostlib

import (
    "fmt"
    "os"
    "path/filepath"
)

// Directory returns the executable's private Unix library directory. A source
// build without this directory uses the system search path. An invalid bundle
// or an unreadable directory returns an error instead of mixing installations.
func Directory(exe string) (string, error) {
    real, err := filepath.EvalSymlinks(exe)

    if err != nil {
        return "", err
    }

    dir := filepath.Join(filepath.Dir(real), "lib", "pm-anywhere")
    info, err := os.Stat(dir)

    if os.IsNotExist(err) {
        return "", nil
    }

    if err != nil {
        return "", err
    }

    if !info.IsDir() {
        return "", fmt.Errorf("%s is not a library directory", dir)
    }

    return dir, nil
}
