/* Compare exact guest state when a memory hook requests an emulator exit. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <unicorn/unicorn.h>

/* The x86 program reads one 32-bit word and writes its incremented value
 * to the next. The code hook targets INC EAX after the absolute load.
 * Each guest mapping holds one 4 KiB page. */
enum {
    code = 0x10000,
    data = 0x20000,
    page = 4096,
    original_value = 41,
    output_word = data + sizeof(uint32_t),
    load_bytes = 5, /* A1 and its 32-bit address */
    increment_pc = code + load_bytes,
    instruction_count = 5
};

/* The terminal INT3 traps before the unmapped stop PC. In Unicorn a zero
 * budget is unlimited. A hook range with begin > end covers all addresses. */
enum { stop_pc = 0, no_timeout = 0, unlimited_count = 0 };
enum { all_begin = 1, all_end = 0 };

/* MOV EAX,[data]; INC EAX; MOV [data+4],EAX; INC EBX; INT3 */
static const uint8_t program[] = {
    0xa1, 0, 0, 2, 0, 0x40, 0xa3, 4, 0, 2, 0, 0x43, 0xcc
};

/* Keep case numbers stable for byte comparisons with previous runs. */
enum case_id { ordinary, read_stop, write_stop, code_stop, missing_page, protect_write, count_cases };

typedef struct {
    unsigned calls;
    bool stop;
} hook_state;

static void check(uc_err rc, const char *what) {
    if (rc != UC_ERR_OK) {
        fprintf(stderr, "%s: %s\n", what, uc_strerror(rc));
        exit(EXIT_FAILURE);
    }
}

static void mem_stop(uc_engine *u, uc_mem_type type, uint64_t address,
                     int size, int64_t value, void *arg) {
    (void)type;
    (void)address;
    (void)size;
    (void)value;

    hook_state *state = arg;

    state->calls++;
    check(uc_emu_stop(u), "stop from memory hook");
}

static void code_stopper(uc_engine *u, uint64_t address, uint32_t size, void *arg) {
    (void)address;
    (void)size;

    hook_state *state = arg;

    state->calls++;
    check(uc_emu_stop(u), "stop from code hook");
}

static bool map_missing(uc_engine *u, uc_mem_type type, uint64_t address,
                        int size, int64_t value, void *arg) {
    (void)type;
    (void)address;
    (void)size;
    (void)value;

    hook_state *state = arg;
    uint32_t initial = original_value;

    state->calls++;
    check(uc_mem_map(u, data, page, UC_PROT_READ | UC_PROT_WRITE), "map missing test data");
    check(uc_mem_write(u, data, &initial, sizeof initial), "initialize mapped page");

    if (state->stop) {
        check(uc_emu_stop(u), "stop from missing-page hook");
    }

    return true;
}

static void run(enum case_id id, size_t count, bool missing_stop) {
    uc_engine *u;
    uc_hook hook;
    hook_state state = {.stop = missing_stop};

    check(uc_open(UC_ARCH_X86, UC_MODE_32, &u), "open x86 CPU");
    check(uc_mem_map(u, code, page, UC_PROT_READ | UC_PROT_EXEC), "map immutable test code");
    check(uc_mem_write(u, code, program, sizeof program), "install synthetic memory instructions");

    if (id != missing_page) {
        uint32_t initial = original_value;

        check(uc_mem_map(u, data, page, UC_PROT_READ | UC_PROT_WRITE), "map data");
        check(uc_mem_write(u, data, &initial, sizeof initial), "initialize data");
    }

    switch (id) {
        case read_stop:
            check(uc_hook_add(u, &hook, UC_HOOK_MEM_READ, mem_stop, &state, data, data), "read hook");
            break;

        case write_stop:
            check(uc_hook_add(u, &hook, UC_HOOK_MEM_WRITE, mem_stop, &state,
                              output_word, output_word), "write hook");
            break;

        case code_stop:
            check(uc_hook_add(u, &hook, UC_HOOK_CODE, code_stopper, &state,
                              increment_pc, increment_pc), "code hook");
            break;

        case missing_page:
            check(uc_hook_add(u, &hook, UC_HOOK_MEM_READ_UNMAPPED, map_missing, &state,
                              all_begin, all_end), "missing hook");
            break;

        case protect_write:
            check(uc_mem_protect(u, data, page, UC_PROT_READ), "protect data");
            break;

        case ordinary:
        case count_cases: /* loop sentinel */
            break;
    }

    uc_err rc = uc_emu_start(u, code, stop_pc, no_timeout, count);
    uint32_t pc = 0, ax = 0, bx = 0, flags = 0, word = 0;

    check(uc_reg_read(u, UC_X86_REG_EIP, &pc), "EIP");
    check(uc_reg_read(u, UC_X86_REG_EAX, &ax), "EAX");
    check(uc_reg_read(u, UC_X86_REG_EBX, &bx), "EBX");
    check(uc_reg_read(u, UC_X86_REG_EFLAGS, &flags), "EFLAGS");

    /* Record both error codes, including expected traps and faults. */
    uc_err read = uc_mem_read(u, output_word, &word, sizeof word);

    printf("case=%u count=%zu missing_stop=%d rc=%d pc=%x ax=%x bx=%x flags=%x calls=%u read=%d word=%x\n",
           (unsigned)id, count, missing_stop, (int)rc, pc, ax, bx, flags, state.calls, (int)read, word);
    check(uc_close(u), "close CPU");
}

int main(void) {
    for (enum case_id id = ordinary; id < count_cases; ++id) {
        for (size_t count = unlimited_count; count <= instruction_count; ++count) {
            run(id, count, false);

            if (id == missing_page) {
                run(id, count, true);
            }
        }
    }

    return EXIT_SUCCESS;
}
