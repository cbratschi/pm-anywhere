//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework AppKit
void pmScreenBounds(int x, int y, int width, int height, int *bounds);
*/
import "C"

// updateMacMonitor keeps the PM caption below the menu bar and the lower
// frame clear of the Dock. Both AppKit and Aqua use points on Retina displays.
func updateMacMonitor() {
    call(macMonitorArea()...)
}

// macMonitorArea returns the setMonitorArea command for the active Tk
// interpreter. A dialog can apply it after switching away from its owner.
func macMonitorArea() []string {
    const (
        rectangle = 4 // Left, top, width and height in Tk screen coordinates.
        areas     = 2 // Usable work area followed by full monitor bounds.
    )

    var bounds [areas * rectangle]C.int

    C.pmScreenBounds(
        C.int(number(call("winfo", "rootx", "."))),
        C.int(number(call("winfo", "rooty", "."))),
        C.int(number(call("winfo", "width", "."))),
        C.int(number(call("winfo", "height", "."))),
        &bounds[0],
    )

    args := []string{"setMonitorArea"}

    for _, value := range bounds {
        args = append(args, num(int(value)))
    }

    return args
}
