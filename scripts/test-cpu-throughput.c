/* Synthetic, independent x86 vs optimized native ARM64 throughput baseline.
 * No application or operating-system binary and no host services are used.
 * Each emulated instruction loop has a fixed count and independent C checksum.
 */
#include <inttypes.h>
#include <limits.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>
#include <unicorn/unicorn.h>

/* The guest uses 4 KiB x86 pages. The ESI mask in memory_code wraps a
 * 64 KiB table of little-endian words. Keep these loops and sample counts
 * fixed for comparison with the measurements in docs/performance.md. */
enum {
    page_bytes = 4096,
    code_base = 0x10000,
    data_base = 0x20000,
    entries = 16384,
    table_bytes = entries * sizeof(uint32_t),
    iterations = 2000000,
    warmup_round = 0,
    repetitions = 5,
    arithmetic_insns = 6,
    memory_insns = 9
};

/* Unicorn stops at the instruction budget. Page zero is unmapped. */
enum { stop_pc = 0, no_timeout = 0 };
enum workload { arithmetic_loop, indexed_memory_loop };

/* Preserve the probe's distinct failure statuses for scripted comparisons. */
enum { checksum_failure = 2, allocation_failure = 3, boundary_failure = 4 };

/* The C reference mirrors the guest rotates and ADD immediate. ESI starts
 * at the first table entry. Both loops stop when DEC ECX sets the zero flag. */
enum { arithmetic_rotate = 5, memory_rotate = 3 };
enum { first_entry = 0, exhausted_count = 0 };
static const uint32_t seed_a = 0x12345678, seed_d = 0x9e3779b9;

static const uint8_t arithmetic_code[] = {
    0x01, 0xd0,                         /* add eax,edx */
    0xc1, 0xc0, 0x05,                   /* rol eax,5 */
    0x31, 0xc2,                         /* xor edx,eax */
    0x81, 0xc2, 0xb9, 0x79, 0x37, 0x9e, /* add edx,0x9e3779b9 */
    0x49,                               /* dec ecx */
    0x75, 0xf0                          /* jnz start, -16 */
};
static const uint8_t memory_code[] = {
    0x8b, 0x04, 0xb7,             /* mov eax,[edi+esi*4] */
    0x01, 0xd0,                   /* add eax,edx */
    0xc1, 0xc0, 0x03,             /* rol eax,3 */
    0x89, 0x04, 0xb7,             /* mov [edi+esi*4],eax */
    0x01, 0xc2,                   /* add edx,eax */
    0x46,                         /* inc esi */
    0x81, 0xe6, 0xff, 0x3f, 0, 0, /* and esi,16383 */
    0x49,                         /* dec ecx */
    0x75, 0xe9                    /* jnz start, -23 */
};

typedef struct {
    uint32_t a, d, index;
    uint64_t sum;
} result;

static void check(uc_err rc, const char *what) {
    if (rc != UC_ERR_OK) {
        fprintf(stderr, "%s: %s\n", what, uc_strerror(rc));
        exit(EXIT_FAILURE);
    }
}

static uint64_t now_ns(void) {
    const uint64_t ns_per_second = 1000000000ull;

    struct timespec t;

    clock_gettime(CLOCK_MONOTONIC, &t);

    return (uint64_t)t.tv_sec * ns_per_second + (uint64_t)t.tv_nsec;
}

static uint32_t rol(uint32_t x, unsigned n) {
    return (x << n) | (x >> (sizeof x * CHAR_BIT - n));
}

static uint64_t fingerprint(const uint32_t *p) {
    /* Historical word-wise checksum. Preserve its original seed and
     * multiplier to keep the published fingerprints comparable. */
    const uint64_t checksum_seed = 1469598103934665603ull;
    const uint64_t checksum_multiplier = 1099511628211ull;

    uint64_t h = checksum_seed;

    for (size_t i = 0; i < entries; i++) {
        h ^= p[i];
        h *= checksum_multiplier;
    }

    return h;
}

static void seed(uint32_t *p) {
    for (size_t i = 0; i < entries; i++) {
        p[i] = (uint32_t)i * seed_d + seed_a;
    }
}

__attribute__((noinline)) static result host_arithmetic(unsigned count) {
    uint32_t a = seed_a, d = seed_d;

    for (unsigned i = 0; i < count; ++i) {
        a = rol(a + d, arithmetic_rotate);
        d = (d ^ a) + seed_d;
    }

    return (result){.a = a, .d = d};
}

__attribute__((noinline)) static result host_memory(unsigned count, uint32_t *p) {
    uint32_t a = 0, d = seed_d, index = first_entry;

    for (unsigned i = 0; i < count; ++i) {
        a = rol(p[index] + d, memory_rotate);
        p[index] = a;
        d += a;
        index = (index + 1) & (entries - 1);
    }

    return (result){.a = a, .d = d, .index = index};
}

static void regset(uc_engine *u, int id, uint32_t v) {
    check(uc_reg_write(u, id, &v), "write register");
}

static uint32_t regget(uc_engine *u, int id) {
    uint32_t v = 0;

    check(uc_reg_read(u, id, &v), "read register");

    return v;
}

static void equivalent(result a, result b) {
    if (a.a != b.a || a.d != b.d || a.index != b.index || a.sum != b.sum) {
        fprintf(stderr,
                "checksum mismatch: %08x %08x %u %" PRIx64 " versus %08x %08x %u %" PRIx64 "\n",
                a.a, a.d, a.index, a.sum, b.a, b.d, b.index, b.sum);
        exit(checksum_failure);
    }
}

int main(void) {
    /* One million instructions per second is one instruction per microsecond. */
    const double ns_per_millisecond = 1e6;
    const double ns_per_microsecond = 1000.0;

    uint32_t *p = malloc(table_bytes);

    if (!p) {
        return allocation_failure;
    }

    for (enum workload loop = arithmetic_loop; loop <= indexed_memory_loop; ++loop) {
        const bool memory = loop == indexed_memory_loop;
        const uint8_t *bytes = memory ? memory_code : arithmetic_code;
        const size_t len = memory ? sizeof memory_code : sizeof arithmetic_code;
        const unsigned insns = memory ? memory_insns : arithmetic_insns;
        const size_t budget = (size_t)iterations * insns;
        const char *name = memory ? "indexed-memory" : "integer-arithmetic";
        uc_engine *u = NULL;

        check(uc_open(UC_ARCH_X86, UC_MODE_32, &u), "open");
        check(uc_mem_map(u, code_base, page_bytes, UC_PROT_READ | UC_PROT_EXEC), "code map");
        check(uc_mem_write(u, code_base, bytes, len), "code write");

        if (memory) {
            check(uc_mem_map(u, data_base, table_bytes, UC_PROT_READ | UC_PROT_WRITE), "data map");
        }

        for (unsigned rep = warmup_round; rep <= repetitions; rep++) {
            seed(p);

            uint64_t t0 = now_ns();
            result expected = memory ? host_memory(iterations, p) : host_arithmetic(iterations);
            uint64_t native = now_ns() - t0;

            if (memory) {
                expected.sum = fingerprint(p);
                seed(p);
                check(uc_mem_write(u, data_base, p, table_bytes), "reset input");
            }

            regset(u, UC_X86_REG_EAX, seed_a);
            regset(u, UC_X86_REG_EDX, seed_d);
            regset(u, UC_X86_REG_ECX, iterations);
            regset(u, UC_X86_REG_ESI, first_entry);
            regset(u, UC_X86_REG_EDI, data_base);

            t0 = now_ns();
            check(uc_emu_start(u, code_base, stop_pc, no_timeout, budget), "exact x86 execution");
            uint64_t elapsed = now_ns() - t0;

            if (regget(u, UC_X86_REG_ECX) != exhausted_count ||
                regget(u, UC_X86_REG_EIP) != code_base + len) {
                fprintf(stderr, "instruction boundary: ECX=%u EIP=%x expected=%zx\n",
                        regget(u, UC_X86_REG_ECX), regget(u, UC_X86_REG_EIP), code_base + len);
                exit(boundary_failure);
            }

            result actual = {
                .a = regget(u, UC_X86_REG_EAX),
                .d = regget(u, UC_X86_REG_EDX)
            };

            if (memory) {
                actual.index = regget(u, UC_X86_REG_ESI);
                check(uc_mem_read(u, data_base, p, table_bytes), "read output");
                actual.sum = fingerprint(p);
            }

            equivalent(actual, expected);

            if (rep != warmup_round) {
                printf("%s round=%u x86_ms=%.3f native_ms=%.3f guest_MIPS=%.2f "
                       "checksum=%08x:%08x:%u:%016" PRIx64 "\n",
                       name, rep, (double)elapsed / ns_per_millisecond,
                       (double)native / ns_per_millisecond,
                       (double)budget * ns_per_microsecond / (double)elapsed,
                       actual.a, actual.d, actual.index, actual.sum);
            }
        }

        check(uc_close(u), "close CPU");
    }

    free(p);

    return EXIT_SUCCESS;
}
