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
    BIND(hook_add);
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

    ctxAlloc = func(h uintptr, out *uintptr) int32 {
        return int32(C.alloc_context(C.uintptr_t(h), (*C.uintptr_t)(unsafe.Pointer(out))))
    }

    ctxSave = func(h, c uintptr) int32 { return int32(C.save_context(C.uintptr_t(h), C.uintptr_t(c))) }
    ctxRestore = func(h, c uintptr) int32 { return int32(C.restore_context(C.uintptr_t(h), C.uintptr_t(c))) }
    freeContext = func(c uintptr) int32 { return int32(C.free_context(C.uintptr_t(c))) }
    errorString = func(rc int32) string { return C.GoString(C.describe_error(C.int(rc))) }
}
