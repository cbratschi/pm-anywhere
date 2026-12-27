//go:build js

package pm

// processorPool keeps the Wasm scheduler on its one existing guest engine.
type processorPool struct{}

// advance always returns false because the browser cannot lend native CPUs.
func (*processorPool) advance(*Machine) bool {
    return false
}

// close has no native engine to release.
func (*processorPool) close() {}
