package desktop

import (
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "syscall"
    "unsafe"

    "golang.org/x/sys/windows"
)

// tkAPI tracks the selected Tcl 9 interpreter on the UI thread. All addresses
// come from the two native libraries in the host's private toolkit directory.
type tkAPI struct {
    interp                 uintptr
    create, start, initGUI uintptr // Additional top levels use their own Tcl widget namespace.
    deleteInterp, doEvent  uintptr
    eval, evalv            uintptr
    newString, incr, decr  uintptr
    result, stringFromObj  uintptr
}

// tk stores the Tcl and Tk entry points resolved during startup.
var tk tkAPI

// activeInterpreter returns the interpreter selected on the UI thread.
func activeInterpreter() uintptr {
    return tk.interp
}

// selectInterpreter switches the widget namespace for one session event.
func selectInterpreter(interp uintptr) {
    tk.interp = interp
}

// deleteInterpreter releases the closed session and its Tk widgets.
func deleteInterpreter(interp uintptr) {
    syscall.SyscallN(tk.deleteInterp, interp)
}

// waitTkEvent blocks until Tcl processes a native event for any session.
func waitTkEvent() {
    syscall.SyscallN(tk.doEvent, 0)
}

// copyTkBytes copies a Tcl result into Go memory before its lifetime ends.
var copyTkBytes = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")

// initTk loads only explicitly located DLLs and their local or system
// dependencies. Leave the process working directory and PATH untouched.
func initTk() error {
    dir := os.Getenv("PMANYWHERE_TK_DIR")

    if dir == "" {
        exe, err := os.Executable()

        if err != nil {
            return err
        }

        dir = filepath.Join(filepath.Dir(exe), "tk")
    }

    if !filepath.IsAbs(dir) {
        return errors.New("PMANYWHERE_TK_DIR must be absolute")
    }

    load := func(file string) (windows.Handle, error) {
        path := filepath.Join(dir, file)
        h, err := windows.LoadLibraryEx(
            path,
            0,
            windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | windows.LOAD_LIBRARY_SEARCH_SYSTEM32,
        )

        if err != nil {
            return 0, fmt.Errorf("load %s (run scripts/build-tk.ps1): %w", path, err)
        }

        return h, nil
    }

    tcl, err := load("tcl90.dll")

    if err != nil {
        return err
    }

    gui, err := load("tcl9tk90.dll")

    if err != nil {
        return err
    }

    for name, dest := range map[string]*uintptr{
        "Tcl_CreateInterp":     &tk.create,
        "Tcl_DeleteInterp":     &tk.deleteInterp,
        "Tcl_DoOneEvent":       &tk.doEvent,
        "Tcl_Init":             &tk.start,
        "Tcl_EvalEx":           &tk.eval,
        "Tcl_EvalObjv":         &tk.evalv,
        "Tcl_NewStringObj":     &tk.newString,
        "Tcl_IncrRefCount":     &tk.incr,
        "Tcl_DecrRefCount":     &tk.decr,
        "Tcl_GetObjResult":     &tk.result,
        "Tcl_GetStringFromObj": &tk.stringFromObj,
    } {
        *dest, err = windows.GetProcAddress(tcl, name)

        if err != nil {
            return fmt.Errorf("missing %s: %w", name, err)
        }
    }

    tk.initGUI, err = windows.GetProcAddress(gui, "Tk_Init")

    if err != nil {
        return err
    }

    tk.interp, _, _ = syscall.SyscallN(tk.create)

    if tk.interp == 0 {
        return errors.New("cannot create Tcl interpreter")
    }

    // Tcl's own zip filesystem keeps both standard script libraries beside
    // their matching DLLs. No script is selected through a guest path.
    for _, lib := range []struct {
        file, mount, variable string
        init                  uintptr
    }{
        {"tcl_library.zip", "/tcl", "tcl_library", tk.start},
        {"libtk9.0.3.zip", "/app", "tk_library", tk.initGUI},
    } {
        path := filepath.ToSlash(filepath.Join(dir, lib.file))

        if _, err := evalWords("zipfs", "mount", path, lib.mount); err != nil {
            return fmt.Errorf("mount %s: %w", path, err)
        }

        if _, err := evalWords("set", lib.variable, "//zipfs:" + lib.mount + "/" + lib.variable); err != nil {
            return err
        }

        rc, _, _ := syscall.SyscallN(lib.init, tk.interp)

        if _, err := tkResult(rc); err != nil {
            return fmt.Errorf("initialize %s: %w", lib.variable, err)
        }
    }

    return nil
}

// tkResult copies the length-delimited interpreter result before another
// evaluation can invalidate the Tcl-owned bytes.
func tkResult(rc uintptr) (string, error) {
    obj, _, _ := syscall.SyscallN(tk.result, tk.interp)

    var length uintptr

    ptr, _, _ := syscall.SyscallN(tk.stringFromObj, obj, uintptr(unsafe.Pointer(&length)))

    if length > 16 << 20 {
        return "", errors.New("oversized Tk result")
    }

    var text string

    if length != 0 {
        b := make([]byte, length)

        copyTkBytes.Call(uintptr(unsafe.Pointer(&b[0])), ptr, length)

        text = string(b)
    }

    if int32(rc) != 0 {
        return "", errors.New(text)
    }

    return text, nil
}

// evalScript runs trusted host code and returns the Tcl result or error.
// An empty script succeeds without passing a null string pointer to Tcl.
func evalScript(script string) (string, error) {
    if script == "" {
        return "", nil
    }

    rc, _, _ := syscall.SyscallN(
        tk.eval,
        tk.interp,
        uintptr(unsafe.Pointer(unsafe.StringData(script))),
        uintptr(len(script)),
        0,
    )

    return tkResult(rc)
}

// evalWords uses Tcl objects for every argument, including guest text.
// The interpreter may retain an object after evaluation, so balance our
// own references without assuming ownership of interpreter storage.
func evalWords(words ...string) (string, error) {
    if len(words) == 0 {
        return "", errors.New("empty Tk command")
    }

    args := make([]uintptr, len(words))

    for i, word := range words {
        obj, _, _ := syscall.SyscallN(
            tk.newString,
            uintptr(unsafe.Pointer(unsafe.StringData(word))),
            uintptr(len(word)),
        )

        syscall.SyscallN(tk.incr, obj)

        args[i] = obj
    }

    rc, _, _ := syscall.SyscallN(tk.evalv, tk.interp, uintptr(len(args)), uintptr(unsafe.Pointer(&args[0])), 0)

    for _, obj := range args {
        syscall.SyscallN(tk.decr, obj)
    }

    return tkResult(rc)
}
