// Package installkit selects the next user-requested Workplace download.
// It has no network or installation privileges. The original guest owns
// setup, license screens, program objects and changes to the system drive.
package installkit

import (
    "bytes"
    "crypto/sha256"
    "fmt"
    "strings"

    "pmanywhere/program"
)

// Drive is the subset of Shared C: needed to choose and stage an installer.
type Drive interface {
    HasWorkplaceHandler(string) (bool, error)
    HasPath(string) bool
    FileSizes() map[string]int64
    CopyFile(string) ([]byte, error)
    Put(string, []byte) (string, error)
}

// Archive binds a download key to the original bytes and guest filename.
// Member is set only for a zipped setup program. Size is in archive bytes.
type Archive struct {
    Key, Title, File, Member string
    URL, SHA256              string
    Size                     int
}

// The installer and package are separate downloads. Keep the upstream
// revision, byte length and SHA-256 together when reviewing a new version.
var (
    bootstrap = Archive{
        Key:    "warpin-setup",
        Title:  "WarpIN 1.0.26",
        File:   "warpin-1-0-26.zip",
        Member: "warpin-1-0-26.exe",
        URL:    "https://ecsoft2.org/system/files/repository/warpin-1-0-26.zip",
        Size:   1255357,
        SHA256: "87f68e4cce4a8a6d87505b7f90ed1c5b7dddfdf72a8e2cc0f8a9378d0b9b2199",
    }
    packageFile = Archive{
        Key:    "4os2-wpi",
        Title:  "4OS/2 5.00.0",
        File:   "4os2_5.00.0.wpi",
        URL:    "https://www.hobbesarchive.com/Hobbes/pub/os2/util/shell/4os2_5.00.0.wpi",
        Size:   583641,
        SHA256: "5acb2ae5d456ae0f0cf5f680581493224d90094ccba4dac83d4daa1cd6599fc4",
    }
)

// Lookup resolves only fixed installer keys, independently of example programs.
func Lookup(key string) (Archive, bool) {
    switch key {
        case bootstrap.Key:
            return bootstrap, true

        case packageFile.Key:
            return packageFile, true

        default:
            return Archive{}, false
    }
}

// Next offers setup until an installed program can open the package by
// association. A canceled setup or a deleted handler leaves setup available.
func Next(d Drive) (Archive, error) {
    ready, err := d.HasWorkplaceHandler(packageFile.path())

    if err != nil {
        return Archive{}, err
    }

    if !ready {
        return bootstrap, nil
    }

    return packageFile, nil
}

// Setup reports whether the selected download contains the installer itself.
func (a Archive) Setup() bool {
    return a.Member != ""
}

// path returns the canonical guest path, never a user-supplied host name.
func (a Archive) path() string {
    name := a.File

    if a.Setup() {
        name = a.Member
    }

    return "C:\\" + strings.ToUpper(name)
}

// Stage checks both the current drive and the bytes again at the guest
// boundary. Only identical copies may be reused, preserving their metadata.
// The caller must checkpoint the drive before offering a normal Open action.
func Stage(d Drive, key string, data []byte) (string, error) {
    item, err := Next(d)

    if err != nil {
        return "", err
    }

    if key != item.Key || len(data) != item.Size || fmt.Sprintf("%x", sha256.Sum256(data)) != item.SHA256 {
        return "", fmt.Errorf("expected the verified %s download", item.Title)
    }

    if item.Setup() {
        _, data, err = program.Decode(item.File, data, item.Member)

        if err != nil {
            return "", err
        }
    }

    return stageFile(d, item.path(), data)
}

// stageFile leaves a conflicting file or directory untouched. Check its
// length before reading so a large native file cannot exhaust memory.
func stageFile(d Drive, path string, data []byte) (string, error) {
    if !d.HasPath(path) {
        return d.Put(path, data)
    }

    if size, exists := d.FileSizes()[path]; exists && size == int64(len(data)) {
        if existing, err := d.CopyFile(path); err == nil && bytes.Equal(existing, data) {
            return path, nil
        }
    }

    return "", fmt.Errorf("%s already exists with different contents, move it before retrying", path)
}
