package pm

import (
    "syscall/js"
    "unsafe"
)

// transferSize matches the reusable CPU scratch space in cmd/packweb/transfers.js.
const transferSize = 64 << 10

// engines stores one isolated CPU per handle. Bulk data crosses as typed arrays.
var engines = map[uintptr]js.Value{}

// bindCPU checks that the host bootstrapped the embedded x86 module.
func bindCPU() {
    check(js.Global().Get("pmCPU").Truthy(), "missing WebAssembly CPU")
}

// openCPU stores the instance under its native Wasm engine handle.
func openCPU(arch, mode int32, out *uintptr) int32 {
    module := js.Global().Get("pmCPU")
    engine := module.Get("Unicorn").New(arch, mode)
    *out = uintptr(module.Call("getValue", engine.Get("handle_ptr"), "*").Int())
    engines[*out] = engine

    return 0
}

// ctl is handled by the fixed-size Wasm build at module initialization.
func ctl(handle uintptr, option, value uint32) int32 {
    return 0
}

// closeCPU releases guest memory and references held in the JS bridge.
func closeCPU(handle uintptr) int32 {
    defer delete(engines, handle)

    engines[handle].Call("close")

    return 0
}

// memMap creates a virtual guest mapping with the original LX permissions.
func memMap(handle uintptr, addr uint64, length uintptr, flags uint32) int32 {
    engines[handle].Call("mem_map", addr, length, flags)

    return int32(js.Global().Get("pmCPU").Call("pmClear", handle, addr, length).Int())
}

// memUnmap releases a virtual address range.
func memUnmap(handle uintptr, addr uint64, length uintptr) int32 {
    engines[handle].Call("mem_unmap", addr, length)

    return 0
}

// toJS copies bytes rather than exposing Go pointers to Javascript.
func toJS(data []byte) js.Value {
    b := js.Global().Get("Uint8Array").New(len(data))

    js.CopyBytesToJS(b, data)

    return b
}

// memRead fills the caller's buffer in bounded chunks and returns the first
// Unicorn error. The shared view is valid only until the next CPU operation.
func memRead(handle uintptr, addr uint64, out *byte, n uintptr) int32 {
    buffer := unsafe.Slice(out, n)
    module := js.Global().Get("pmCPU")

    for len(buffer) > 0 {
        size := min(len(buffer), transferSize)
        result := module.Call("pmRead", handle, addr, size).Int()

        if result != 0 {
            return int32(result)
        }

        js.CopyBytesToGo(buffer[:size], module.Call("pmTransfer"))

        buffer = buffer[size:]
        addr += uint64(size)
    }

    return 0
}

// memWrite copies a Go buffer into mapped guest memory through the reusable
// CPU transfer buffer. It stops on the first Unicorn error.
func memWrite(handle uintptr, addr uint64, data *byte, n uintptr) int32 {
    buffer := unsafe.Slice(data, n)
    module := js.Global().Get("pmCPU")

    for len(buffer) > 0 {
        size := min(len(buffer), transferSize)

        js.CopyBytesToJS(module.Call("pmTransfer"), buffer[:size])

        result := module.Call("pmWrite", handle, addr, size).Int()

        if result != 0 {
            return int32(result)
        }

        buffer = buffer[size:]
        addr += uint64(size)
    }

    return 0
}

// regRead transfers one little-endian general or segment register.
func regRead(handle uintptr, id int32, out unsafe.Pointer) int32 {
    *(*uint32)(out) = uint32(js.Global().Get("pmCPU").Call("pmReadRegister", handle, id).Int())

    return 0
}

// regWrite handles both scalar registers and the packed descriptor table.
func regWrite(handle uintptr, id int32, data unsafe.Pointer) int32 {
    if id != gdtr {
        return int32(js.Global().Get("pmCPU").Call("pmWriteRegister", handle, id, *(*uint32)(data)).Int())
    }

    engines[handle].Call("reg_write", id, toJS(unsafe.Slice((*byte)(data), 24)))

    return 0
}

// cpuSlice charges the maximum 16 instructions for each translated block.
// The pinned packweb engine counts blocks. A zero count would disable the
// limit, so reject requests smaller than a single block.
func cpuSlice(instructions uintptr, _ bool) (uint64, uintptr) {
    const blockSize = 16

    check(instructions >= blockSize, "instruction budget smaller than a CPU block")

    return 0, instructions / blockSize
}

// emuStart uses the low-level entry point so the INT3 yield returns an error
// code without constructing a JavaScript exception for every OS/2 import.
func emuStart(handle uintptr, start, end, timeout uint64, count uintptr) int32 {
    return int32(js.Global().Call("pmEmulate", handle, start, end, timeout, count).Int())
}

// ctxAlloc reserves an x86 register snapshot for a nested PM callback.
func ctxAlloc(handle uintptr, context *uintptr) int32 {
    *context = uintptr(engines[handle].Call("context_alloc").Int())

    return 0
}

// ctxSave captures the calling thread before entering a guest window procedure.
func ctxSave(handle, ctx uintptr) int32 {
    return int32(js.Global().Get("pmCPU").Call("_uc_context_save", handle, ctx).Int())
}

// ctxRestore resumes the suspended caller.
func ctxRestore(handle, ctx uintptr) int32 {
    return int32(js.Global().Get("pmCPU").Call("_uc_context_restore", handle, ctx).Int())
}

// freeContext frees a snapshot in the CPU module's linear memory.
func freeContext(ctx uintptr) int32 {
    return int32(js.Global().Get("pmCPU").Call("_uc_context_free", ctx).Int())
}

// errorString looks up the CPU engine's description for a guest failure.
func errorString(rc int32) string {
    return js.Global().Get("pmCPU").Call("strerror", rc).String()
}

// attachPorts registers typed callbacks in the emulator's Wasm table. The
// general JS instruction wrapper omits the port, width and OUT value, so
// call the Emscripten variadic ABI directly and release both table slots.
func attachPorts(handle uintptr, s *soundBlaster) (closePorts func()) {
    module := js.Global().Get("pmCPU")
    buf := module.Call("_malloc", 16).Int()

    check(buf != 0, "cannot allocate I/O hook arguments")

    defer module.Call("_free", buf)

    var slots []js.Value
    var funcs []js.Func

    release := func() {
        for _, slot := range slots {
            module.Call("removeFunction", slot)
        }

        for _, fn := range funcs {
            fn.Release()
        }
    }

    defer func() {
        if closePorts == nil {
            release()
        }
    }()

    add := func(insn int, sig string, fn js.Func) {
        funcs = append(funcs, fn)
        slot := module.Call("addFunction", fn, sig)
        slots = append(slots, slot)

        module.Call("setValue", buf + 8, insn, "i32")

        one, zero := js.Global().Call("BigInt", 1), js.Global().Call("BigInt", 0)

        uc(int32(module.Call("_uc_hook_add", handle, buf, hookInsn, slot, 0, one, zero, buf + 8).Int()))
    }

    add(insnIn, "iiiii", js.FuncOf(func(_ js.Value, a []js.Value) any {
        return s.input(a[1].Int(), a[2].Int())
    }))
    add(insnOut, "viiiii", js.FuncOf(func(_ js.Value, a []js.Value) any {
        s.output(a[1].Int(), a[2].Int(), byte(a[3].Int()))

        return nil
    }))

    return release
}
