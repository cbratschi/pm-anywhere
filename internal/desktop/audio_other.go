//go:build !windows && (!cgo || (!darwin && !linux))

package desktop

// openPCM leaves headless builds and unsupported desktops silent.
func openPCM(_, _ int) pcmSink {
    return nil
}
