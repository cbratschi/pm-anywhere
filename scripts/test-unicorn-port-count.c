/* Synthetic x86 test of precise block limits around trusted I/O callbacks. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unicorn/unicorn.h>

/* This probe requires PM Anywhere's native port-count extension. */
extern uc_err uc_pm_trust_port_hooks(uc_engine *, uc_hook, uc_hook);

/* A single x86 page holds eight instructions. The synthetic byte device
 * responds to the DX port encoded below. No host device is involved. */
enum {
    page = 4096,
    code = 0x10000,
    sound_port = 0x220,
    input_value = 0x42,
    instruction_count = 8
};

/* An inverted Unicorn hook range covers all addresses. Execution stops
 * at the instruction budget or a callback, before the unmapped stop PC. */
enum { all_begin = 1, all_end = 0 };
enum { stop_pc = 0, no_timeout = 0, single_step = 1 };

static const uint8_t program[] = {
    0xba, 0x20, 0x02, 0, 0,     /* MOV EDX, 0x220 */
    0xb8, 0x00, 0x56, 0x34, 0x12, /* MOV EAX, 0x12345600 */
    0xec,                        /* IN AL, DX */
    0x40,                        /* INC EAX */
    0xee,                        /* OUT DX, AL */
    0x43,                        /* INC EBX */
    0x90,                        /* NOP */
    0x90                         /* NOP */
};

enum counting_mode { reference, trusted, trusted_steps };
enum late_hook { no_late_hook, trace_code, stop_on_in, retry_trust_with_extra_in };

typedef struct {
    uint32_t in, out, last, code_hooks, stopped;
} counters;

typedef struct {
    uint32_t pc, ax, bx, flags;
    counters c;
    uc_err rc;
} result;

static void checked(uc_err rc, const char *what) {
    if (rc != UC_ERR_OK) {
        fprintf(stderr, "%s: %s\n", what, uc_strerror(rc));
        exit(EXIT_FAILURE);
    }
}

static void require(int value, const char *what) {
    if (!value) {
        fprintf(stderr, "failed: %s\n", what);
        exit(EXIT_FAILURE);
    }
}

static uint32_t port_in(uc_engine *u, uint32_t port, int size, void *data) {
    (void)u;

    require(port == sound_port && size == sizeof(uint8_t), "IN address/size");
    ((counters *)data)->in++;

    return input_value;
}

static void port_out(uc_engine *u, uint32_t port, int size, uint32_t value, void *data) {
    (void)u;

    counters *c = data;

    require(port == sound_port && size == sizeof(uint8_t), "OUT address/size");
    c->out++;
    c->last = value;
}

static void code_hook(uc_engine *u, uint64_t addr, uint32_t size, void *data) {
    (void)u;
    (void)addr;
    (void)size;

    ((counters *)data)->code_hooks++;
}

static uint32_t stop_in(uc_engine *u, uint32_t port, int size, void *data) {
    (void)port;
    (void)size;

    ((counters *)data)->stopped++;
    checked(uc_emu_stop(u), "stop from newly registered hook");

    return input_value;
}

static result execute(size_t count, enum counting_mode mode, enum late_hook late) {
    uc_engine *u;
    uc_hook input, output, extra;
    result r = {0};

    checked(uc_open(UC_ARCH_X86, UC_MODE_32, &u), "open CPU");
    checked(uc_mem_map(u, code, page, UC_PROT_READ | UC_PROT_EXEC), "map immutable code");
    checked(uc_mem_write(u, code, program, sizeof program), "install synthetic program");
    checked(uc_hook_add(u, &input, UC_HOOK_INSN, port_in, &r.c,
                        all_begin, all_end, UC_X86_INS_IN), "IN hook");
    checked(uc_hook_add(u, &output, UC_HOOK_INSN, port_out, &r.c,
                        all_begin, all_end, UC_X86_INS_OUT), "OUT hook");

    if (mode != reference) {
        checked(uc_pm_trust_port_hooks(u, input, output), "trust exact hook pair");
    }

    /* Warm the exact translated sequence before introducing a later hook.
     * The subsequent run must honor it even if a block had been cached. */
    if (late != no_late_hook) {
        const uint32_t reset_value = 0;
        const uint32_t initial_flags = 2; /* Architecturally reserved EFLAGS bit. */

        checked(uc_emu_start(u, code, stop_pc, no_timeout, instruction_count), "warm translated port code");
        checked(uc_reg_write(u, UC_X86_REG_EAX, &reset_value), "reset EAX");
        checked(uc_reg_write(u, UC_X86_REG_EBX, &reset_value), "reset EBX");
        checked(uc_reg_write(u, UC_X86_REG_EDX, &reset_value), "reset EDX");
        checked(uc_reg_write(u, UC_X86_REG_EFLAGS, &initial_flags), "reset flags");
        memset(&r.c, 0, sizeof r.c);
    }

    if (late == trace_code) {
        checked(uc_hook_add(u, &extra, UC_HOOK_CODE, code_hook, &r.c,
                            all_begin, all_end), "add code hook");
    }

    if (late == stop_on_in || late == retry_trust_with_extra_in) {
        checked(uc_hook_add(u, &extra, UC_HOOK_INSN, stop_in, &r.c,
                            all_begin, all_end, UC_X86_INS_IN), "add untrusted IN hook");

        if (late == retry_trust_with_extra_in) {
            require(uc_pm_trust_port_hooks(u, input, output) == UC_ERR_ARG, "reject additional IN hook");
        }
    }

    /* The existing reference engine does not invalidate a warmed TB when
     * adding an ordinary hook. Explicitly refresh only the reference
     * translations to establish the intended callback behavior. The trusted
     * path must switch to the original counting hook and flush by itself. */
    if (mode == reference && late != no_late_hook) {
        /* UC_CTL_TB_REMOVE_CACHE reads two uint64_t variadic arguments. */
        const uint64_t begin = code;
        const uint64_t end = begin + sizeof program;

        checked(uc_ctl_remove_cache(u, begin, end), "refresh reference hook translations");
    }

    if (mode == trusted_steps) {
        uint32_t pc = code;

        for (size_t i = 0; i < count; ++i) {
            r.rc = uc_emu_start(u, pc, stop_pc, no_timeout, single_step);

            if (r.rc != UC_ERR_OK) {
                break;
            }

            checked(uc_reg_read(u, UC_X86_REG_EIP, &pc), "resume EIP");
        }
    } else {
        r.rc = uc_emu_start(u, code, stop_pc, no_timeout, count);
    }

    checked(uc_reg_read(u, UC_X86_REG_EIP, &r.pc), "read EIP");
    checked(uc_reg_read(u, UC_X86_REG_EAX, &r.ax), "read EAX");
    checked(uc_reg_read(u, UC_X86_REG_EBX, &r.bx), "read EBX");
    checked(uc_reg_read(u, UC_X86_REG_EFLAGS, &r.flags), "read flags");
    checked(uc_close(u), "close CPU");

    return r;
}

static void same(result a, result b, const char *what) {
    const bool same_state = a.pc == b.pc && a.ax == b.ax && a.bx == b.bx && a.flags == b.flags &&
                            a.c.code_hooks == b.c.code_hooks && a.c.stopped == b.c.stopped;

    if (!same_state) {
        fprintf(stderr, "%s: ref pc=%x ax=%x bx=%x flags=%x trace=%u stop=%u; "
                "test pc=%x ax=%x bx=%x flags=%x trace=%u stop=%u\n",
                what, a.pc, a.ax, a.bx, a.flags, a.c.code_hooks, a.c.stopped,
                b.pc, b.ax, b.bx, b.flags, b.c.code_hooks, b.c.stopped);
    }

    require(same_state && a.c.in == b.c.in && a.c.out == b.c.out &&
            a.c.last == b.c.last && a.rc == b.rc, what);
}

int main(void) {
    /* One IN, one OUT after INC EAX, and one INC EBX in the full program. */
    enum { expected_reads = 1, expected_writes = 1, expected_ebx = 1 };

    for (size_t count = single_step; count <= instruction_count; ++count) {
        result baseline = execute(count, reference, no_late_hook);

        same(baseline, execute(count, trusted, no_late_hook), "trusted exact count");
        same(baseline, execute(count, trusted_steps, no_late_hook), "trusted stop/resume count");
        same(execute(count, reference, trace_code), execute(count, trusted, trace_code),
             "late code tracing");
        same(execute(count, reference, stop_on_in), execute(count, trusted, stop_on_in),
             "late untrusted IN hook automatically revokes trust");
        same(execute(count, reference, retry_trust_with_extra_in),
             execute(count, trusted, retry_trust_with_extra_in),
             "reject explicit trust with extra IN hook");
    }

    result complete = execute(instruction_count, trusted, no_late_hook);

    require(complete.rc == UC_ERR_OK && complete.pc == code + sizeof program &&
            complete.c.in == expected_reads && complete.c.out == expected_writes &&
            complete.c.last == input_value + 1 && complete.bx == expected_ebx,
            "all synthetic device instructions ran exactly once");
    puts("PASS: all eight precise limits, repeated resume, device values, "
         "late tracing, rejection of additional port hook.");

    return EXIT_SUCCESS;
}
