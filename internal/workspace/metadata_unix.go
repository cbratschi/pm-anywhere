//go:build linux || (darwin && cgo)

package workspace

import (
    "fmt"
    "os"
    "runtime"
    "strings"
    "syscall"

    "golang.org/x/sys/unix"

    "pmanywhere/internal/drivequota"
)

// readEntryMetadata reads folder attributes and rejects special modes or linked files.
// An atomic rename would break aliases or transfer privileges to guest bytes.
func readEntryMetadata(file *os.File, info os.FileInfo) (replacementMetadata, error) {
    const (
        singleLink  = 1 // Exactly one directory entry must name this inode.
        specialMode = os.ModeSetuid | os.ModeSetgid | os.ModeSticky
    )

    stat, ok := info.Sys().(*syscall.Stat_t)

    if !ok || info.Mode() & specialMode != 0 ||
        !info.IsDir() && (!info.Mode().IsRegular() || stat.Nlink != singleLink) {
        return replacementMetadata{}, fmt.Errorf("unsupported file type, hard link or special mode")
    }

    defer runtime.KeepAlive(file)

    fd := int(file.Fd())

    if err := checkHostAccess(fd, stat); err != nil {
        return replacementMetadata{}, err
    }

    attributes, err := hostAttributes(fd)

    if err != nil {
        return replacementMetadata{}, err
    }

    return replacementMetadata{
        access:     fmt.Sprintf("%d:%d", stat.Uid, stat.Gid),
        mode:       info.Mode().Perm(),
        attributes: attributes,
    }, nil
}

// hostAttributes reads the descriptor's complete visible attribute set.
// Apply the drive's per-file limit to names and values together.
func hostAttributes(fd int) (map[string][]byte, error) {
    remaining := drivequota.FileBytes
    size, err := unix.Flistxattr(fd, nil)

    if err != nil {
        return nil, err
    }

    if size == 0 {
        return nil, nil
    }

    if size > remaining {
        return nil, fmt.Errorf("host attribute list too large")
    }

    names := make([]byte, size)
    count, err := unix.Flistxattr(fd, names)

    if err != nil {
        return nil, err
    }

    if count != size || names[count - 1] != 0 {
        return nil, fmt.Errorf("host attribute list changed")
    }

    remaining -= count
    result := make(map[string][]byte)

    for name := range strings.SplitSeq(string(names[:count - 1]), "\x00") {
        if !copyableAttribute(name) {
            return nil, fmt.Errorf("unsupported protected host attribute %q", name)
        }

        size, err := unix.Fgetxattr(fd, name, nil)

        if err != nil {
            return nil, err
        }

        if size > remaining {
            return nil, fmt.Errorf("host attributes too large")
        }

        value := make([]byte, size)
        count, err := unix.Fgetxattr(fd, name, value)

        if err != nil {
            return nil, err
        }

        if count != size {
            return nil, fmt.Errorf("host attribute changed")
        }

        remaining -= count
        result[name] = value
    }

    return result, nil
}

// restoreReplacementMetadata sets the final mode explicitly to avoid umask
// changes. The private staging directory keeps the file inaccessible.
func restoreReplacementMetadata(file *os.File, metadata replacementMetadata) error {
    const createOrReplace = 0 // The staging inode may inherit an attribute.

    defer runtime.KeepAlive(file)

    for name, value := range metadata.attributes {
        if err := unix.Fsetxattr(int(file.Fd()), name, value, createOrReplace); err != nil {
            return err
        }
    }

    return file.Chmod(metadata.mode)
}
