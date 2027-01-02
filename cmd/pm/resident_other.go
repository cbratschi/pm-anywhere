//go:build !windows && !linux && (!darwin || !cgo)

package main

// residentBytes leaves the reading unavailable on hosts without an adapter.
func residentBytes(pid int) int64 {
    return unavailableMemory
}
