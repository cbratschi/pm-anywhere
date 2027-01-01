// Package drivequota defines the limits shared by the guest file system
// and the archive reader that prepares its initial working directory.
package drivequota

// Files and Directories limit session entries, including startup files
// and implicit parents. FileBytes bounds each portable file or expanded
// input. VolumeBytes covers the portable drive before optional scratch space.
const (
    Files       = 128
    Directories = 256
    FileBytes   = 16 << 20 // 16 MiB.
    VolumeBytes = 2 * FileBytes
)
