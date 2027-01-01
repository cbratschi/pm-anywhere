// Command vpc compiles a single UTF-8 source with the OS/2 VP toolchain.
// Compilation and execution are separate explicit operations.
package main

import (
    "fmt"
    "os"
    "runtime"

    "pmanywhere/internal/vpcli"
)

// main keeps the Unix command-line entry point on Tk's startup thread.
func main() {
    runtime.LockOSThread()

    if err := vpcli.Run(os.Args[1:]); err != nil {
        const failure = 1 // Host process status for a failed VP operation.

        fmt.Fprintln(os.Stderr, "vpc:", err)
        os.Exit(failure)
    }
}
