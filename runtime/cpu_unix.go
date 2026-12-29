//go:build !windows && !js && cgo

package pm

/*
#cgo linux LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>

// Resolve the Unicorn 2 ABI at runtime so loading an LX for inspection
// does not require an installed emulator or a specific SDK header path.
typedef struct uc_struct engine;
typedef struct uc_context context;
static int (*p_open)(int, int, engine **);
static int (*p_close)(engine *);
static int (*p_ctl)(engine *, int, ...);
static int (*p_mem_map)(engine *, uint64_t, uint64_t, uint32_t);
static int (*p_mem_unmap)(engine *, uint64_t, uint64_t);
static int (*p_mem_read)(engine *, uint64_t, void *, uint64_t);
static int (*p_mem_write)(engine *, uint64_t, const void *, uint64_t);
static int (*p_reg_read)(engine *, int, void *);
static int (*p_reg_write)(engine *, int, const void *);
extern unsigned int guestIN(uintptr_t, unsigned int, int);
extern void guestOUT(uintptr_t, unsigned int, int, unsigned int);
static uint32_t input_port(engine *h, uint32_t port, int size, void *data) {
    return guestIN((uintptr_t)h, port, size);
}
static void output_port(engine *h, uint32_t port, int size, uint32_t value, void *data) {
    guestOUT((uintptr_t)h, port, size, value);
}
static int (*p_hook_add)(engine *, size_t *, int, void *, void *, uint64_t, uint64_t, ...);
extern int guestMapPage(uintptr_t, uint64_t);
// missing_page asks the current CPU for one authorized page and retries the access.
static bool missing_page(engine *h, int type, uint64_t addr, int size, int64_t value, void *data) {
    return guestMapPage((uintptr_t)h, addr) != 0;
}
// Unicorn treats a start above the end as an unrestricted hook range.
static const uint64_t all_start = 1;
static const uint64_t all_end = 0;

// install_missing registers one callback for all unmapped access types.
static int install_missing(uintptr_t h, int kind) {
    size_t hook;
    return p_hook_add((engine *)h, &hook, kind, (void *)missing_page, NULL, all_start, all_end);
}
static int install_ports(uintptr_t h, int kind, int in, int out) {
    size_t hook;
    int rc = p_hook_add((engine *)h, &hook, kind, (void *)input_port, NULL, all_start, all_end, in);
    return rc ? rc : p_hook_add((engine *)h, &hook, kind, (void *)output_port, NULL, all_start, all_end, out);
}
static int (*p_emu_start)(engine *, uint64_t, uint64_t, uint64_t, size_t);
static int (*p_emu_stop)(engine *);
static int (*p_hook_del)(engine *, size_t);
static int (*p_context_alloc)(engine *, context **);
static int (*p_context_save)(engine *, context *);
static int (*p_context_restore)(engine *, context *);
static int (*p_context_free)(context *);
static const char *(*p_strerror)(int);

// dlerror is thread-local. Copy it before returning to the Go scheduler.
static int load_unicorn(const char *path, char *message, size_t n) {
    void *lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
    if (lib == NULL) goto failure;
#define BIND(name) do { \
    p_##name = dlsym(lib, "uc_" #name); \
    if (!p_##name) goto failure; \
} while (0)
    BIND(open);
    BIND(close);
    BIND(ctl);
    BIND(mem_map);
    BIND(mem_unmap);
    BIND(mem_read);
    BIND(mem_write);
    BIND(reg_read);
    BIND(reg_write);
    BIND(emu_start);
    BIND(emu_stop);
    BIND(hook_add);
    BIND(hook_del);
    BIND(context_alloc);
    BIND(context_save);
    BIND(context_restore);
    BIND(context_free);
    BIND(strerror);
#undef BIND
    return 1;
failure: {
    const char *detail = dlerror();
    snprintf(message, n, "%s", detail ? detail : "missing Unicorn entry point");
    if (lib) dlclose(lib);
    return 0;
}
}

// cgo cannot directly call a C function pointer or variadic function.
// Opaque pointers cross the Go boundary as integer handles.
static int open_engine(int arch, int mode, uintptr_t *out) {
    engine *cpu = NULL;
    int rc = p_open(arch, mode, &cpu);
    *out = (uintptr_t)cpu;
    return rc;
}
static int alloc_context(uintptr_t h, uintptr_t *out) {
    context *ctx = NULL;
    int rc = p_context_alloc((engine *)h, &ctx);
    *out = (uintptr_t)ctx;
    return rc;
}
static int close_engine(uintptr_t h) { return p_close((engine *)h); }
static int control(uintptr_t h, uint32_t op, uint32_t value) { return p_ctl((engine *)h, op, value); }
static int map_pages(uintptr_t h, uint64_t a, uint64_t n, uint32_t perms) { return p_mem_map((engine *)h, a, n, perms); }
static int unmap_pages(uintptr_t h, uint64_t a, uint64_t n) { return p_mem_unmap((engine *)h, a, n); }
static int read_mem(uintptr_t h, uint64_t a, void *p, uint64_t n) { return p_mem_read((engine *)h, a, p, n); }
static int write_mem(uintptr_t h, uint64_t a, const void *p, uint64_t n) { return p_mem_write((engine *)h, a, p, n); }
static int read_reg(uintptr_t h, int reg, void *p) { return p_reg_read((engine *)h, reg, p); }
static int write_reg(uintptr_t h, int reg, const void *p) { return p_reg_write((engine *)h, reg, p); }
static int start_engine(uintptr_t h, uint64_t start, uint64_t end, uint64_t timeout, size_t count) {
    return p_emu_start((engine *)h, start, end, timeout, count);
}

// Capture the stop PC at the same native halt/exception/budget boundary;
// only a genuine flat import receives a
// prefetched stack snapshot. Invalid reads leave the old error path intact.
typedef struct {
    uint32_t pc, valid;
    uint32_t args[12]; // OS/2 maximum flat argument words.
} pm_api_frame;

static int read_api_frame(engine *cpu, int rc, uint32_t trap_base, unsigned slots,
    uint32_t stack_top, int pc_reg, int sp_reg, int cs_reg,
    uint32_t flat_selector, pm_api_frame *frame) {
    frame->valid = 0;
    if (p_reg_read(cpu, pc_reg, &frame->pc)) {
        return -2;
    }

    enum { exception = 21, stub_bytes = 2, breakpoint_bytes = 1 };
    if (rc != exception || frame->pc <= trap_base) {
        return rc;
    }

    const uint32_t offset = frame->pc - breakpoint_bytes - trap_base;
    if (offset % stub_bytes || offset / stub_bytes == 0 ||
        offset / stub_bytes - 1 >= slots) {
        return rc;
    }

    uint32_t sp = 0, selector = 0;
    if (p_reg_read(cpu, cs_reg, &selector) || (selector & 0xffff) != flat_selector ||
        p_reg_read(cpu, sp_reg, &sp)) {
        return rc;
    }

    uint64_t start = (uint64_t)sp + sizeof(uint32_t);
    size_t bytes = sizeof(frame->args);
    if (start <= stack_top && bytes > stack_top - start) {
        bytes = stack_top - start;
    }

    if (!bytes || !p_mem_read(cpu, start, frame->args, bytes)) {
        // Mirror Go arguments(), decoding only complete words at a partial tail.
        size_t full = bytes / sizeof(uint32_t);
        for (size_t i = full; i < sizeof(frame->args) / sizeof(frame->args[0]); ++i) {
            frame->args[i] = 0;
        }
        frame->valid = 1;
    }
    return rc;
}

static int start_engine_frame(uintptr_t handle, uint64_t start, uint64_t timeout,
    size_t count, uint32_t trap_base, unsigned slots, uint32_t stack_top,
    int pc_reg, int sp_reg, int cs_reg, uint32_t flat_selector, pm_api_frame *frame) {
    engine *cpu = (engine *)handle;
    int rc = p_emu_start(cpu, start, 0, timeout, count);
    return read_api_frame(cpu, rc, trap_base, slots, stack_top, pc_reg, sp_reg, cs_reg, flat_selector, frame);
}

// The GL fast path only handles known void calls over the flat import ABI.
// Capture the raw array elements at the actual guest interrupt, before guest
// instructions can change their storage. All other interrupts stop normally.
enum {
    PM_GL_MAX_ARGS = 6,
    PM_GL_FLAT_ARGUMENTS = 12, // Ordinary maximum flat OS/2 argument words.
    PM_GL_STUB_BYTES = 2,
    PM_GL_BREAKPOINT_BYTES = 1,
    PM_GL_ARRAYS = 4,
    PM_GL_ARRAY_BYTES = 32,
    PM_GL_ARRAY_FLAG = 128,
    PM_GL_ARG_MASK = 127,
    PM_GL_INT3 = 3,
    PM_GL_EXCEPTION = 21,
    PM_GL_INTR_HOOK = 1
};

typedef struct {
    uint32_t address, stride, size;
} pm_gl_array;

typedef struct {
    uint32_t slot, args[PM_GL_MAX_ARGS], read_mask;
    uint8_t arrays[PM_GL_ARRAYS][PM_GL_ARRAY_BYTES];
} pm_gl_call;

typedef struct {
    const uint8_t *whitelist;
    unsigned slots;
    const pm_gl_array *arrays;
    pm_gl_call *calls;
    unsigned capacity, used;
    uint32_t trap_base, stack_top, address_limit;
    int pc_reg, sp_reg, ax_reg, cs_reg;
    uint32_t flat_selector;
    int stopped_on_trap, stopped_on_limit;
} pm_gl_batch;

static void gl_batch_interrupt(engine *cpu, uint32_t interrupt, void *userdata) {
    pm_gl_batch *batch = userdata;
    uint32_t pc = 0;
    if (interrupt != PM_GL_INT3 || p_reg_read(cpu, batch->pc_reg, &pc) ||
        pc <= batch->trap_base || ((pc - PM_GL_BREAKPOINT_BYTES - batch->trap_base) % PM_GL_STUB_BYTES)) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }

    const uint32_t slot = (pc - PM_GL_BREAKPOINT_BYTES - batch->trap_base) / PM_GL_STUB_BYTES - 1;
    const unsigned flag = slot < batch->slots ? batch->whitelist[slot] : 0;
    const unsigned argc = (flag & PM_GL_ARG_MASK);
    if (!flag || !argc || argc - 1 > PM_GL_MAX_ARGS || batch->used >= batch->capacity) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }

    uint32_t selector = 0;
    if (p_reg_read(cpu, batch->cs_reg, &selector) || (selector & 0xffff) != batch->flat_selector) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }

    pm_gl_call *call = &batch->calls[batch->used];
    call->slot = slot;
    call->read_mask = 0;
    uint32_t sp = 0;
    if (p_reg_read(cpu, batch->sp_reg, &sp)) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }
    uint64_t start = (uint64_t)sp + sizeof(uint32_t);
    uint32_t raw[PM_GL_FLAT_ARGUMENTS] = {0};
    size_t bytes = sizeof(raw);
    if (start <= batch->stack_top && bytes > batch->stack_top - start) {
        bytes = batch->stack_top - start;
    }
    size_t wanted = (argc - 1) * sizeof(uint32_t);
    if (wanted > bytes || (bytes && p_mem_read(cpu, start, raw, bytes))) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }

    for (unsigned i = 0; i < argc - 1; ++i) {
        call->args[i] = raw[i];
    }

    if (flag & PM_GL_ARRAY_FLAG) {
        const int32_t index = (int32_t)call->args[0];
        for (unsigned i = 0; i < PM_GL_ARRAYS; ++i) {
            const pm_gl_array array = batch->arrays[i];
            if (index < 0 || !array.address || !array.stride || !array.size ||
                array.size > PM_GL_ARRAY_BYTES) {
                continue;
            }
            const uint64_t address = (uint64_t)array.address + (uint64_t)index * array.stride;
            if (address >= batch->address_limit || array.size > batch->address_limit - address) {
                continue;
            }
            if (!p_mem_read(cpu, address, call->arrays[i], array.size)) {
                call->read_mask |= 1u << i;
            }
        }
    }

    // Every whitelisted API is void and returns the runtime's unused zero.
    uint32_t unused = 0;
    if (p_reg_write(cpu, batch->ax_reg, &unused)) {
        batch->stopped_on_trap = 1;
        p_emu_stop(cpu);
        return;
    }
    if (++batch->used == batch->capacity) {
        batch->stopped_on_limit = 1;
        p_emu_stop(cpu);
    }
}

static int start_gl_batch(uintptr_t handle, uint64_t start, size_t count,
    const uint8_t *whitelist, unsigned slots, const pm_gl_array *arrays,
    pm_gl_call *calls, unsigned capacity, uint32_t trap_base, uint32_t stack_top,
    uint32_t address_limit, int pc_reg, int sp_reg, int ax_reg, int cs_reg, uint32_t flat_selector,
    uint32_t *pc, unsigned *used, int *limit) {
    engine *cpu = (engine *)handle;
    pm_gl_batch batch = {whitelist, slots, arrays, calls, capacity, 0,
        trap_base, stack_top, address_limit, pc_reg, sp_reg, ax_reg, cs_reg, flat_selector, 0, 0};
    size_t hook;
    if (p_hook_add(cpu, &hook, PM_GL_INTR_HOOK, (void *)gl_batch_interrupt, &batch, all_start, all_end)) {
        return -1;
    }

    int rc = p_emu_start(cpu, start, 0, 0, count);
    int removed = p_hook_del(cpu, hook);
    if (removed || p_reg_read(cpu, pc_reg, pc)) {
        return -2;
    }
    *used = batch.used;
    *limit = batch.stopped_on_limit;
    if (batch.stopped_on_trap && !rc) {
        return PM_GL_EXCEPTION;
    }
    return rc;
}

static int save_context(uintptr_t h, uintptr_t c) { return p_context_save((engine *)h, (context *)c); }
static int restore_context(uintptr_t h, uintptr_t c) { return p_context_restore((engine *)h, (context *)c); }
static int free_context(uintptr_t c) { return p_context_free((context *)c); }
static const char *describe_error(int rc) { return p_strerror(rc); }
*/
import "C"

import (
    "fmt"
    "unsafe"
)

// loadCPU publishes the typed calls only after all symbols resolve.
func loadCPU(path string) {
    name := C.CString(path)

    defer C.free(unsafe.Pointer(name))

    var message [1024]C.char

    if C.load_unicorn(name, &message[0], C.size_t(len(message))) == 0 {
        panic(fmt.Errorf("load Unicorn %q: %s", path, C.GoString(&message[0])))
    }

    installPageHandler = func(handle uintptr) int32 {
        return int32(C.install_missing(C.uintptr_t(handle), hookMissingPages))
    }

    installPorts = func(h uintptr) int32 { return int32(C.install_ports(C.uintptr_t(h), hookInsn, insnIn, insnOut)) }
    openCPU = func(arch, mode int32, out *uintptr) int32 {
        return int32(C.open_engine(C.int(arch), C.int(mode), (*C.uintptr_t)(unsafe.Pointer(out))))
    }

    closeCPU = func(h uintptr) int32 { return int32(C.close_engine(C.uintptr_t(h))) }
    ctl = func(h uintptr, op, value uint32) int32 {
        return int32(C.control(C.uintptr_t(h), C.uint32_t(op), C.uint32_t(value)))
    }

    memMap = func(h uintptr, a uint64, n uintptr, perms uint32) int32 {
        return int32(C.map_pages(C.uintptr_t(h), C.uint64_t(a), C.uint64_t(n), C.uint32_t(perms)))
    }

    memUnmap = func(h uintptr, a uint64, n uintptr) int32 {
        return int32(C.unmap_pages(C.uintptr_t(h), C.uint64_t(a), C.uint64_t(n)))
    }

    memRead = func(h uintptr, a uint64, p *byte, n uintptr) int32 {
        return int32(C.read_mem(C.uintptr_t(h), C.uint64_t(a), unsafe.Pointer(p), C.uint64_t(n)))
    }

    memWrite = func(h uintptr, a uint64, p *byte, n uintptr) int32 {
        return int32(C.write_mem(C.uintptr_t(h), C.uint64_t(a), unsafe.Pointer(p), C.uint64_t(n)))
    }

    regRead = func(h uintptr, id int32, p unsafe.Pointer) int32 {
        return int32(C.read_reg(C.uintptr_t(h), C.int(id), p))
    }

    regWrite = func(h uintptr, id int32, p unsafe.Pointer) int32 {
        return int32(C.write_reg(C.uintptr_t(h), C.int(id), p))
    }

    emuStart = func(h uintptr, begin, end, timeout uint64, count uintptr) int32 {
        return int32(C.start_engine(
            C.uintptr_t(h),
            C.uint64_t(begin),
            C.uint64_t(end),
            C.uint64_t(timeout),
            C.size_t(count),
        ))
    }

    nativeAPITurn = func(m *Machine, pc int, timeout uint64, count uintptr) (int32, nativeAPIFrame) {
        var frame nativeAPIFrame

        rc := C.start_engine_frame(C.uintptr_t(m.handle), C.uint64_t(pc), C.uint64_t(timeout), C.size_t(count),
            C.uint32_t(traps), C.uint(len(m.imports)), C.uint32_t(m.Image.stack),
            C.int(ip), C.int(sp), C.int(cs), C.uint32_t(flatCodeSelector), (*C.pm_api_frame)(unsafe.Pointer(&frame)))

        check(rc >= 0, "native API bridge could not read EIP")

        return int32(rc), frame
    }

    nativeGLBatch = func(m *Machine, pc int, count uintptr, whitelist []byte, arrays *[glFastArrays]glFastArray, calls []glFastCall) (int32, int, int, bool) {
        var after C.uint32_t
        var used C.uint
        var limit C.int

        rc := C.start_gl_batch(
            C.uintptr_t(m.handle), C.uint64_t(pc), C.size_t(count),
            (*C.uint8_t)(unsafe.Pointer(&whitelist[0])), C.uint(len(whitelist)),
            (*C.pm_gl_array)(unsafe.Pointer(&arrays[0])),
            (*C.pm_gl_call)(unsafe.Pointer(&calls[0])), C.uint(len(calls)),
            C.uint32_t(traps), C.uint32_t(m.Image.stack), C.uint32_t(virtualAddressLimit),
            C.int(ip), C.int(sp), C.int(ax), C.int(cs), C.uint32_t(flatCodeSelector), &after, &used, &limit,
        )

        return int32(rc), int(after), int(used), limit != 0
    }

    ctxAlloc = func(h uintptr, out *uintptr) int32 {
        return int32(C.alloc_context(C.uintptr_t(h), (*C.uintptr_t)(unsafe.Pointer(out))))
    }

    ctxSave = func(h, c uintptr) int32 { return int32(C.save_context(C.uintptr_t(h), C.uintptr_t(c))) }
    ctxRestore = func(h, c uintptr) int32 { return int32(C.restore_context(C.uintptr_t(h), C.uintptr_t(c))) }
    freeContext = func(c uintptr) int32 { return int32(C.free_context(C.uintptr_t(c))) }
    errorString = func(rc int32) string { return C.GoString(C.describe_error(C.int(rc))) }
}
