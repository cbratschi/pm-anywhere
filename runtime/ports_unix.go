//go:build !windows && !js && cgo

package pm

// #include <stdint.h>
import "C"

//export guestIN
func guestIN(h C.uintptr_t, port C.uint, size C.int) C.uint {
    return C.uint(portIn(uintptr(h), uintptr(port), uintptr(size), 0))
}

//export guestOUT
func guestOUT(h C.uintptr_t, port C.uint, size C.int, value C.uint) {
    portOut(uintptr(h), uintptr(port), uintptr(size), uintptr(value), 0)
}

// guestMapPage forwards a missing guest address without retaining a Go pointer.
//
//export guestMapPage
func guestMapPage(handle C.uintptr_t, address C.uint64_t) C.int {
    return C.int(supplyPage(uintptr(handle), uintptr(address)))
}
