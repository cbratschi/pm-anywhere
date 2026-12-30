//go:build !darwin || !cgo

package workspace

import "os"

// readOS2Status leaves metadata to the lossless per-path profile manifest
// on hosts without this native extended attribute implementation.
func readOS2Status(_ *os.File) ([]byte, error) { return nil, nil }

// writeOS2Status retains the record in the manifest on these hosts.
func writeOS2Status(_ *os.File, _ []byte) error { return nil }
