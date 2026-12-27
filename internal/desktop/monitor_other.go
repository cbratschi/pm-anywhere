//go:build !windows && (!darwin || !cgo)

package desktop

// updateMacMonitor leaves non-Aqua display bounds to Tk.
func updateMacMonitor() {}
