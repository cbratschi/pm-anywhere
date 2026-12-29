//go:build !darwin || !cgo

package desktop

import "fmt"

// nativeGLTestArrow uses the focused Tk widget on non-Aqua test hosts.
func nativeGLTestArrow() error {
    target := call("focus")

    if target == "" {
        return fmt.Errorf("native viewer has no keyboard focus")
    }

    call("event", "generate", target, "<KeyPress-Right>")

    return nil
}
