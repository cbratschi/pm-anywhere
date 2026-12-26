//go:build !windows && !js && !cgo

package pm

import "errors"

// loadCPU preserves portable inspection and resource tools on Unix builds
// without a C compiler. Never claim that a guest ran on such a build.
func loadCPU(string) {
    panic(errors.New("native Unicorn execution on Unix needs a build with CGO_ENABLED=1"))
}
