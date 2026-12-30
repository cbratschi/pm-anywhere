//go:build windows

package workspace

import (
    "fmt"
    "os"

    "golang.org/x/sys/windows"
)

// hostFileIdentity uses the native Windows volume serial and file index,
// not a guest name, so host Explorer renames retain OS/2 EAs.
func hostFileIdentity(file *os.File, _ os.FileInfo) string {
    var info windows.ByHandleFileInformation

    if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil {
        return ""
    }

    return fmt.Sprintf("%d:%d:%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}
