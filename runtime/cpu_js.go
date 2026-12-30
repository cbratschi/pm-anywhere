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

    module := js.Global().Get("pmCPU")

    if module.Get("pmCloseX86").Truthy() {
        module.Call("pmCloseX86", handle)
    }

    engines[handle].Call("close")

    return 0
}

// memMap creates a virtual guest mapping with the original LX permissions.
func memMap(handle uintptr, addr uint64, length uintptr, flags uint32) int32 {
    engines[handle].Call("mem_map", addr, length, flags)

    module := js.Global().Get("pmCPU")
    status := int32(module.Call("pmClear", handle, addr, length).Int())

    if status == ucSuccess && module.Get("pmMapX86").Truthy() {
        module.Call("pmMapX86", handle, addr, length, flags)
    }

    return status
}

// memUnmap releases a virtual address range.
func memUnmap(handle uintptr, addr uint64, length uintptr) int32 {
    const noAccess = 0

    engines[handle].Call("mem_unmap", addr, length)

    module := js.Global().Get("pmCPU")

    if module.Get("pmMapX86").Truthy() {
        module.Call("pmMapX86", handle, addr, length, noAccess)
    }

    return 0
}

// toJS copies bytes rather than exposing Go pointers to Javascript.
func toJS(data []byte) js.Value {
    b := js.Global().Get("Uint8Array").New(len(data))

    js.CopyBytesToJS(b, data)

    return b
}

// readGuestMemory reads one bounded chunk into Go memory. The host uses the
// pointer only during this call and returns the first Unicorn status code.
//
//go:noescape
//go:wasmimport pmcpu readMemory
func readGuestMemory(handle uint32, addr uint64, out unsafe.Pointer, size uint32) int32

// writeGuestMemory copies a chunk to the CPU without retaining a Go pointer.
// The target is a guest virtual address checked by Unicorn.
//
//go:noescape
//go:wasmimport pmcpu writeMemory
func writeGuestMemory(handle uint32, addr uint64, data unsafe.Pointer, size uint32) int32

// readGuestRegister returns a scalar register. The bridge clears the unused
// high word of segment registers before reading the value.
//
//go:wasmimport pmcpu readRegister
func readGuestRegister(handle uint32, id int32) uint32

// writeGuestRegister sets a scalar register and returns the Unicorn status.
//
//go:wasmimport pmcpu writeRegister
func writeGuestRegister(handle uint32, id int32, value uint32) int32

// runGuest accepts count units of up to 16 x86 instructions. The video flag
// permits the fast path for a polling display client. Keep addresses and
// the timeout as i64 values across the Wasm boundary.
//
//go:wasmimport pmcpu run
func runGuest(handle uint32, start, end, timeout uint64, count uint32, video bool) int32

// memRead reads mapped guest bytes in chunks that fit the CPU scratch buffer.
// It stops at the first Unicorn error and never copies a failed read.
func memRead(handle uintptr, addr uint64, out *byte, n uintptr) int32 {
    buffer := unsafe.Slice(out, n)

    for len(buffer) > 0 {
        size := min(len(buffer), transferSize)
        status := readGuestMemory(uint32(handle), addr, unsafe.Pointer(&buffer[0]), uint32(size))

        if status != ucSuccess {
            return status
        }

        buffer = buffer[size:]
        addr += uint64(size)
    }

    return ucSuccess
}

// memWrite writes mapped guest bytes through the CPU scratch buffer.
// It stops at the first Unicorn error.
func memWrite(handle uintptr, addr uint64, data *byte, n uintptr) int32 {
    buffer := unsafe.Slice(data, n)

    for len(buffer) > 0 {
        size := min(len(buffer), transferSize)
        status := writeGuestMemory(uint32(handle), addr, unsafe.Pointer(&buffer[0]), uint32(size))

        if status != ucSuccess {
            return status
        }

        buffer = buffer[size:]
        addr += uint64(size)
    }

    return ucSuccess
}

// regRead stores one scalar CPU register in the caller's little-endian word.
func regRead(handle uintptr, id int32, out unsafe.Pointer) int32 {
    *(*uint32)(out) = readGuestRegister(uint32(handle), id)

    return ucSuccess
}

// regWrite writes a scalar or the packed Unicorn x86 memory management
// register used by GDTR and LDTR. Both include padding in the Unicorn ABI.
func regWrite(handle uintptr, id int32, data unsafe.Pointer) int32 {
    if id != gdtr && id != ldtr {
        return writeGuestRegister(uint32(handle), id, *(*uint32)(data))
    }

    const descriptorRegisterBytes = 24 // Size of uc_x86_mmr in the Wasm engine.

    engines[handle].Call("reg_write", id, toJS(unsafe.Slice((*byte)(data), descriptorRegisterBytes)))

    return ucSuccess
}

// hostProcessors reports the browser's worker capacity when the CPU bridge
// has been initialized. A host without workers keeps its serial engine.
func hostProcessors() int {
    if count := js.Global().Get("pmProcessors"); count.Type() == js.TypeNumber {
        return count.Int()
    }

    return SingleProcessor
}

// cpuSlice rounds down to whole units of 16 instructions. The browser
// charges each decoded block before running it. Video turns and older CPU
// modules charge a full unit for every block. Reject a zero unit count
// because it would disable the engine limit.
func cpuSlice(instructions uintptr, _ bool) (uint64, uintptr) {
    const blockSize = 16

    check(instructions >= blockSize, "instruction budget smaller than a CPU block")

    return 0, instructions / blockSize
}

// emulate selects the bounded integer path for the main DIVE loop only.
// Leave speculative turns and nested callbacks on the original engine.
func (m *Machine) emulate(start, timeout uint64, count uintptr) int32 {
    video := m.atMainRoot() && m.renderingVideo()

    return runGuest(uint32(m.handle), start, untilTrap, timeout, uint32(count), video)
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
