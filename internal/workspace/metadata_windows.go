package workspace

import (
    "encoding/binary"
    "fmt"
    "os"
    "runtime"
    "unsafe"

    "golang.org/x/sys/windows"
)

// readEntryMetadata checks the owner's NT file or directory handle for
// streams, extended attributes and access policy. A replacement inherits
// the same owner, group and DACL before any payload bytes are written.
func readEntryMetadata(file *os.File, info os.FileInfo) (replacementMetadata, error) {
    const (
        singleLink    = 1 // Rename must not split a hard-linked file.
        ordinaryFlags = windows.FILE_ATTRIBUTE_NORMAL | windows.FILE_ATTRIBUTE_ARCHIVE
        access        = windows.OWNER_SECURITY_INFORMATION | windows.GROUP_SECURITY_INFORMATION |
            windows.DACL_SECURITY_INFORMATION
    )

    defer runtime.KeepAlive(file)

    handle := windows.Handle(file.Fd())

    var status windows.ByHandleFileInformation

    if err := windows.GetFileInformationByHandle(handle, &status); err != nil {
        return replacementMetadata{}, err
    }

    allowed := uint32(ordinaryFlags)

    if info.IsDir() {
        allowed |= windows.FILE_ATTRIBUTE_DIRECTORY
    } else if !info.Mode().IsRegular() || status.NumberOfLinks != singleLink {
        return replacementMetadata{}, fmt.Errorf("unsupported Windows entry type or hard link")
    }

    if status.FileAttributes &^ allowed != 0 {
        return replacementMetadata{}, fmt.Errorf("unsupported Windows file flags or hard link")
    }

    if err := checkWindowsStreams(handle, info.IsDir()); err != nil {
        return replacementMetadata{}, err
    }

    descriptor, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, access)

    if err != nil {
        return replacementMetadata{}, err
    }

    policy := descriptor.String()

    if policy == "" {
        return replacementMetadata{}, fmt.Errorf("cannot verify Windows file permissions")
    }

    return replacementMetadata{access: policy, mode: info.Mode().Perm()}, nil
}

// checkWindowsStreams refuses files with NT extended attributes or alternate
// data streams, which a fresh ordinary file would discard.
func checkWindowsStreams(handle windows.Handle, directory bool) error {
    const (
        eaSizeBytes   = 4 // FILE_EA_INFORMATION.EaSize is a Windows ULONG.
        defaultStream = "::$DATA"
        nameUnits     = len(defaultStream) // UTF-16 code units for this ASCII name.
        utf16Bytes    = 2
        noNextStream  = 0 // FILE_STREAM_INFO.NextEntryOffset terminator.
    )

    var ea [eaSizeBytes]byte
    var status windows.IO_STATUS_BLOCK

    if err := windows.NtQueryInformationFile(handle, &status, &ea[0], eaSizeBytes, windows.FileEaInformation); err != nil {
        return err
    }

    if binary.LittleEndian.Uint32(ea[:]) != 0 {
        return fmt.Errorf("cannot preserve Windows extended attributes")
    }

    //match FILE_STREAM_INFO with room for the one supported stream
    var stream struct {
        next       uint32
        nameBytes  uint32
        size       int64
        allocation int64
        name       [nameUnits]uint16
    }

    buffer := (*byte)(unsafe.Pointer(&stream))

    const fileStreamInformation = 22 // FILE_INFORMATION_CLASS.FileStreamInformation, ntifs.h.

    //directories have no default $DATA stream. Require a successful empty
    //enumeration for them and the ordinary unnamed stream for regular files
    status = windows.IO_STATUS_BLOCK{}
    size := uint32(unsafe.Sizeof(stream))

    if err := windows.NtQueryInformationFile(handle, &status, buffer, size, fileStreamInformation); err != nil {
        return err
    }

    if directory && status.Information == 0 {
        return nil
    }

    if directory || stream.next != noNextStream || stream.nameBytes != uint32(nameUnits * utf16Bytes) ||
        windows.UTF16ToString(stream.name[:]) != defaultStream {
        return fmt.Errorf("cannot preserve alternate Windows streams")
    }

    return nil
}

// restoreReplacementMetadata leaves Windows ACLs untouched. The inherited
// access policy must match before writing and again before publication.
func restoreReplacementMetadata(_ *os.File, _ replacementMetadata) error {
    return nil
}
