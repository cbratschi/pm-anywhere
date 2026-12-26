//go:build !windows && !js && !cgo

package desktop

import "errors"

// initTk explains why a tools-only build cannot show a native window.
func initTk() error {
    return errors.New("native Tk on Unix needs a build with CGO_ENABLED=1")
}

// activeInterpreter returns zero because no Tcl interpreter is available.
func activeInterpreter() uintptr {
    return 0
}

// selectInterpreter is unreachable after initTk fails.
func selectInterpreter(uintptr) {
}

// deleteInterpreter has no native resources to release.
func deleteInterpreter(uintptr) {
}

// waitTkEvent is unreachable without native Tk support.
func waitTkEvent() {
    panic(initTk())
}

// newWindowInterpreter reports the missing native toolkit.
func newWindowInterpreter() (uintptr, error) {
    return 0, initTk()
}

// evalScript reports that Tcl evaluation requires a native Tk build.
func evalScript(string) (string, error) {
    return "", initTk()
}

// evalWords reports that argument-based Tcl calls require a native Tk build.
func evalWords(...string) (string, error) {
    return "", initTk()
}
