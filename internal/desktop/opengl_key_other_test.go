//go:build !darwin || !cgo

package desktop

import "fmt"

// nativeGLTestKey uses the focused Tk widget on non-Aqua test hosts.
func nativeGLTestKey(key int) error {
    target := call("focus")

    if target == "" {
        return fmt.Errorf("native viewer has no keyboard focus")
    }

    names := map[int]string{glTestOrbit: "Right", glTestZoomIn: "c", glTestZoomOut: "v"}

    call("event", "generate", target, "<KeyPress-" + names[key] + ">")

    return nil
}

// nativeGLTestClick uses the actual canvas bindings outside Aqua.
func nativeGLTestClick(x, y int) error {
    call("event", "generate", ".paper.view", "<ButtonPress-1>", "-x", num(x), "-y", num(y))
    call("event", "generate", ".paper.view", "<ButtonRelease-1>", "-x", num(x), "-y", num(y))

    return nil
}
