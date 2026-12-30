//go:build !darwin && !linux && !windows

package workspace

import "os"

// hostFileIdentity falls back to guest paths on platforms without a
// supported persistent native identity adapter.
func hostFileIdentity(_ *os.File, _ os.FileInfo) string { return "" }
