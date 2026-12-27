package pm

import (
    "bytes"
    "fmt"
    "syscall"
    "unsafe"
)

// missingPage accepts the six arguments of Unicorn's 64-bit memory hook.
// Permissions come from the guest mapping, independent of the fault type.
func missingPage(handle, _, address, _, _, _ uintptr) uintptr {
    return supplyPage(handle, address)
}

// loadCPU binds the 64-bit Windows ABI using the standard library. The DLL
// stays loaded while the process owns the function addresses. Unicorn
// returns uc_err directly, independently of the Windows last-error value.
func loadCPU(path string) {
    dll, err := syscall.LoadDLL(path)

    must(err)

    ready := false

    defer func() {
        if !ready {
            _ = dll.Release()
        }
    }()

    resolve := func(name string) uintptr {
        proc, err := dll.FindProc("uc_" + name)

        must(err)

        return proc.Addr()
    }

    open, closeEngine, control := resolve("open"), resolve("close"), resolve("ctl")
    mapPages, unmapPages := resolve("mem_map"), resolve("mem_unmap")
    readMem, writeMem := resolve("mem_read"), resolve("mem_write")
    readReg, writeReg := resolve("reg_read"), resolve("reg_write")
    start := resolve("emu_start")
    alloc, save, restore, free := resolve("context_alloc"), resolve("context_save"), resolve("context_restore"), resolve("context_free")
    describe := resolve("strerror")

    // Keep pointer conversions at the SyscallN boundary so Go keeps the
    // original memory live and stable for the duration of each foreign call.
    hook := resolve("hook_add")
    input, output := syscall.NewCallback(portIn), syscall.NewCallback(portOut)
    missing := syscall.NewCallback(missingPage)
    installPageHandler = func(handle uintptr) int32 {
        const (
            noUserData = 0 // Resolve the processor by its Unicorn handle.
            allStart   = 1 // Unicorn treats start > end as an unrestricted range.
            allEnd     = 0
        )

        var hookID uintptr

        rc, _, _ := syscall.SyscallN(
            hook,
            handle,
            uintptr(unsafe.Pointer(&hookID)),
            hookMissingPages,
            missing,
            noUserData,
            allStart,
            allEnd,
        )

        return int32(rc)
    }

    installPorts = func(h uintptr) int32 {
        var id uintptr

        rc, _, _ := syscall.SyscallN(
            hook,
            h,
            uintptr(unsafe.Pointer(&id)),
            hookInsn,
            input,
            0,
            1,
            0,
            insnIn,
        )

        if rc == 0 {
            rc, _, _ = syscall.SyscallN(
                hook,
                h,
                uintptr(unsafe.Pointer(&id)),
                hookInsn,
                output,
                0,
                1,
                0,
                insnOut,
            )
        }

        return int32(rc)
    }

    openCPU = func(arch, mode int32, out *uintptr) int32 {
        r, _, _ := syscall.SyscallN(open, uintptr(arch), uintptr(mode), uintptr(unsafe.Pointer(out)))

        return int32(r)
    }

    closeCPU = func(h uintptr) int32 {
        r, _, _ := syscall.SyscallN(closeEngine, h)

        return int32(r)
    }

    ctl = func(h uintptr, op, value uint32) int32 {
        r, _, _ := syscall.SyscallN(control, h, uintptr(op), uintptr(value))

        return int32(r)
    }

    memMap = func(h uintptr, addr uint64, n uintptr, perms uint32) int32 {
        r, _, _ := syscall.SyscallN(mapPages, h, uintptr(addr), n, uintptr(perms))

        return int32(r)
    }

    memUnmap = func(h uintptr, addr uint64, n uintptr) int32 {
        r, _, _ := syscall.SyscallN(unmapPages, h, uintptr(addr), n)

        return int32(r)
    }

    transfer := func(proc uintptr) func(uintptr, uint64, *byte, uintptr) int32 {
        return func(h uintptr, addr uint64, p *byte, n uintptr) int32 {
            r, _, _ := syscall.SyscallN(proc, h, uintptr(addr), uintptr(unsafe.Pointer(p)), n)

            return int32(r)
        }
    }

    memRead, memWrite = transfer(readMem), transfer(writeMem)
    register := func(proc uintptr) func(uintptr, int32, unsafe.Pointer) int32 {
        return func(h uintptr, reg int32, p unsafe.Pointer) int32 {
            r, _, _ := syscall.SyscallN(proc, h, uintptr(reg), uintptr(p))

            return int32(r)
        }
    }

    regRead, regWrite = register(readReg), register(writeReg)
    emuStart = func(h uintptr, begin, end, timeout uint64, count uintptr) int32 {
        r, _, _ := syscall.SyscallN(start, h, uintptr(begin), uintptr(end), uintptr(timeout), count)

        return int32(r)
    }

    ctxAlloc = func(h uintptr, out *uintptr) int32 {
        r, _, _ := syscall.SyscallN(alloc, h, uintptr(unsafe.Pointer(out)))

        return int32(r)
    }

    context := func(proc uintptr) func(uintptr, uintptr) int32 {
        return func(h, c uintptr) int32 {
            r, _, _ := syscall.SyscallN(proc, h, c)

            return int32(r)
        }
    }

    ctxSave, ctxRestore = context(save), context(restore)
    freeContext = func(c uintptr) int32 {
        r, _, _ := syscall.SyscallN(free, c)

        return int32(r)
    }

    // uc_strerror returns a library-owned ASCII string. Copy it with a
    // fixed upper bound without turning an arbitrary address into a Go slice.
    copyASCII := syscall.NewLazyDLL("kernel32.dll").NewProc("lstrcpynA")
    errorString = func(code int32) string {
        address, _, _ := syscall.SyscallN(describe, uintptr(code))

        var text [512]byte

        if address != 0 {
            r, _, _ := copyASCII.Call(uintptr(unsafe.Pointer(&text[0])), address, uintptr(len(text)))

            if i := bytes.IndexByte(text[:], 0); r != 0 && i > 0 {
                return string(text[:i])
            }
        }

        return fmt.Sprintf("error %d", code)
    }

    ready = true
}
