package main

import (
    "os"

    "golang.org/x/sys/windows"
)

// attachParentConsole connects an explicit console invocation of the Windows
// GUI host to its caller. Keep redirected files and pipes, and never create
// another console when the caller has none.
func attachParentConsole() {
    const (
        parent = ^uint32(0) // ATTACH_PARENT_PROCESS in WinCon.h.
        failed = 0          // AttachConsole returns FALSE on failure.
    )

    attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")

    if ok, _, _ := attach.Call(uintptr(parent)); ok == failed {
        return
    }

    os.Stdin = consoleStream(os.Stdin, windows.STD_INPUT_HANDLE, "stdin")
    os.Stdout = consoleStream(os.Stdout, windows.STD_OUTPUT_HANDLE, "stdout")
    os.Stderr = consoleStream(os.Stderr, windows.STD_ERROR_HANDLE, "stderr")
}

// consoleStream fills only a missing stream after AttachConsole supplies
// standard handles. Go captures these handles before main starts.
func consoleStream(stream *os.File, id uint32, name string) *os.File {
    const noHandle windows.Handle = 0 // GetStdHandle returns NULL without a standard device.

    if _, err := windows.GetFileType(windows.Handle(stream.Fd())); err == nil {
        return stream
    }

    handle, err := windows.GetStdHandle(id)

    if err != nil || handle == windows.InvalidHandle || handle == noHandle {
        return stream
    }

    return os.NewFile(uintptr(handle), name)
}
