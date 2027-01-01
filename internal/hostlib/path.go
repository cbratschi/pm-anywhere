// Package hostlib locates private Unix libraries relative to the installed host.
package hostlib

import (
    "fmt"
    "os"
    "path/filepath"
    "strings"
)

// BundleContents returns the enclosing macOS application contents directory
// for a bundled tool. Flat releases and development builds return an empty path.
func BundleContents(exe string) string {
    tools := filepath.Dir(exe)
    contents := filepath.Dir(tools)

    if filepath.Base(tools) != "MacOS" || filepath.Base(contents) != "Contents" ||
        !strings.EqualFold(filepath.Ext(filepath.Dir(contents)), ".app") {
        return ""
    }

    return contents
}

// ScriptDirectory locates Tcl and Tk data for the library directory.
// Signed apps keep scripts in Resources and only code in Frameworks.
func ScriptDirectory(dir string) string {
    contents := filepath.Dir(dir)

    if filepath.Base(dir) == "Frameworks" && filepath.Base(contents) == "Contents" {
        return filepath.Join(contents, "Resources", "lib", "pm-anywhere")
    }

    return dir
}

// Directory returns the executable's private Unix library directory. A source
// build without this directory uses the system search path. An invalid bundle
// or an unreadable directory returns an error instead of mixing installations.
func Directory(exe string) (string, error) {
    real, err := filepath.EvalSymlinks(exe)

    if err != nil {
        return "", err
    }

    contents := BundleContents(real)
    dir := filepath.Join(filepath.Dir(real), "lib", "pm-anywhere")

    if contents != "" {
        dir = filepath.Join(contents, "Frameworks")
    }

    info, err := os.Stat(dir)

    if os.IsNotExist(err) && contents == "" {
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
