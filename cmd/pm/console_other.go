//go:build !windows

package main

// attachParentConsole leaves the inherited Unix standard streams intact.
func attachParentConsole() {}
