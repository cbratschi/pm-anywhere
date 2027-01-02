//go:build darwin && cgo

package main

// #include <libproc.h>
import "C"

import "unsafe"

// residentBytes reads the current resident set from the kernel. A short
// response means the process disappeared or its statistics are unavailable.
func residentBytes(pid int) int64 {
    const noFilter = 0 // PROC_PIDTASKINFO takes no flavor-specific argument.

    var info C.struct_proc_taskinfo

    size := C.int(C.sizeof_struct_proc_taskinfo)
    read := C.proc_pidinfo(C.int(pid), C.PROC_PIDTASKINFO, noFilter, unsafe.Pointer(&info), size)

    if read != size {
        return unavailableMemory
    }

    return int64(info.pti_resident_size)
}
