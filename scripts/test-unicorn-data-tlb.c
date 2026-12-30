/* Isolated validation for the native x86 writable-data TLB study.
 * All test instructions and byte values are synthetic. */
#include <limits.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <unicorn/unicorn.h>

/* Two adjacent 4 KiB x86 data pages allow a store to cross a protection
 * boundary. The bounded hook covers just the second 32-bit word. */
enum {
    CODE = 0x10000,
    DATA = 0x20000,
    PAGE = 4096,
    DATA_PAGES = 2,
    NEXT_PAGE = DATA + PAGE,
    SECOND_WORD = DATA + sizeof(uint32_t),
    SECOND_WORD_END = SECOND_WORD + sizeof(uint32_t) - 1
};

/* Distinct values identify the original store, the observed store, and
 * the later changes to translated code and snapshotted data. */
enum { INITIAL_VALUE = 41, OBSERVED_VALUE = 42, CHANGED_VALUE = 43 };

/* C7 05 takes an absolute address followed by an immediate. B8 takes
 * just the immediate. Both operands are little-endian x86 dwords. */
enum {
    STORE_ADDRESS_OFFSET = 2,
    STORE_VALUE_OFFSET = STORE_ADDRESS_OFFSET + sizeof(uint32_t),
    IMM_STORE_BYTES = STORE_VALUE_OFFSET + sizeof(uint32_t),
    STORE_PAIR_BYTES = IMM_STORE_BYTES * 2,
    MOV_EAX_VALUE_OFFSET = 1,
    MOV_EAX_BYTES = MOV_EAX_VALUE_OFFSET + sizeof(uint32_t)
};

static void check(uc_err rc, const char *what) {
    if (rc != UC_ERR_OK) {
        fprintf(stderr, "%s: %s\n", what, uc_strerror(rc));
        exit(EXIT_FAILURE);
    }
}

static void require(int truth, const char *what) {
    if (!truth) {
        fprintf(stderr, "failed: %s\n", what);
        exit(EXIT_FAILURE);
    }
}

static void put32(uint8_t *p, uint32_t n) {
    for (size_t i = 0; i < sizeof n; ++i) {
        p[i] = (uint8_t)(n >> (i * CHAR_BIT));
    }
}

static void store_code(uc_engine *u, uint32_t addr, uint32_t val, uint64_t pc) {
    /* MOV dword ptr [absolute], immediate. */
    uint8_t bytes[IMM_STORE_BYTES] = {0xc7, 0x05};

    put32(bytes + STORE_ADDRESS_OFFSET, addr);
    put32(bytes + STORE_VALUE_OFFSET, val);
    check(uc_mem_write(u, pc, bytes, sizeof bytes), "install synthetic store");
}

/* Stop at the byte immediately following the fixture or at its fault. */
static uc_err run(uc_engine *u, uint64_t pc, size_t bytes) {
    enum { no_timeout = 0, unlimited_count = 0 };

    return uc_emu_start(u, pc, pc + bytes, no_timeout, unlimited_count);
}

static void value(uc_engine *u, uint64_t address, uint32_t expected) {
    uint32_t actual = 0;

    check(uc_mem_read(u, address, &actual, sizeof actual), "read guest word");
    require(actual == expected, "guest word differs");
}

static int calls;

static void observe_write(uc_engine *u, uc_mem_type type, uint64_t addr,
                          int size, int64_t val, void *arg) {
    (void)u;
    (void)arg;

    require(type == UC_MEM_WRITE && addr == SECOND_WORD &&
            size == sizeof(uint32_t) && val == OBSERVED_VALUE, "wrong bounded hook");
    calls++;
}

int main(void) {
    /* Run the pair cold and three more times before attaching the hook.
     * Exactly one of the two stores targets its inclusive range. */
    enum { warmup_runs = 4, expected_calls = 1, untouched_word = 0 };

    uc_engine *u;
    uc_hook hook;

    check(uc_open(UC_ARCH_X86, UC_MODE_32, &u), "open CPU");
    check(uc_mem_map(u, CODE, PAGE, UC_PROT_ALL), "map test code");
    check(uc_mem_map(u, DATA, PAGE * DATA_PAGES, UC_PROT_READ | UC_PROT_WRITE), "map writable data");
    store_code(u, DATA, INITIAL_VALUE, CODE);
    store_code(u, SECOND_WORD, OBSERVED_VALUE, CODE + IMM_STORE_BYTES);

    for (int i = 0; i < warmup_runs; ++i) {
        check(run(u, CODE, STORE_PAIR_BYTES), "warm data page");
    }

    value(u, DATA, INITIAL_VALUE);
    value(u, SECOND_WORD, OBSERVED_VALUE);

    check(uc_hook_add(u, &hook, UC_HOOK_MEM_WRITE, observe_write, NULL,
                      SECOND_WORD, SECOND_WORD_END),
          "attach bounded hook after warming translation");
    check(run(u, CODE, STORE_PAIR_BYTES), "execute with new hook");
    require(calls == expected_calls, "bounded write hook must fire exactly once");
    check(uc_hook_del(u, hook), "remove hook");

    check(uc_mem_protect(u, DATA, PAGE, UC_PROT_READ), "make clean data read-only");
    require(run(u, CODE, STORE_PAIR_BYTES) == UC_ERR_WRITE_PROT, "read-only store must fault");
    value(u, DATA, INITIAL_VALUE);

    check(uc_mem_protect(u, DATA, PAGE, UC_PROT_READ | UC_PROT_WRITE), "restore write access");
    check(run(u, CODE, STORE_PAIR_BYTES), "warm again");

    /* Add EXEC without changing READ/WRITE, then modify translated code from guest code. */
    check(uc_mem_protect(u, DATA, PAGE, UC_PROT_ALL), "add execute to writable page");

    uint8_t instruction[MOV_EAX_BYTES] = {0xb8}; /* MOV EAX, immediate */

    put32(instruction + MOV_EAX_VALUE_OFFSET, OBSERVED_VALUE);
    check(uc_mem_write(u, DATA, instruction, sizeof instruction), "install on newly executable page");
    check(run(u, DATA, sizeof instruction), "translate data as code");

    uint32_t eax = 0;

    check(uc_reg_read(u, UC_X86_REG_EAX, &eax), "read EAX");
    require(eax == OBSERVED_VALUE, "newly executable page runs original instruction");

    store_code(u, DATA + MOV_EAX_VALUE_OFFSET, CHANGED_VALUE, CODE);
    check(run(u, CODE, IMM_STORE_BYTES), "guest modifies translated instruction");
    check(run(u, DATA, sizeof instruction), "execute modified instruction");
    check(uc_reg_read(u, UC_X86_REG_EAX, &eax), "read new EAX");
    require(eax == CHANGED_VALUE, "translated executable memory must invalidate");

    check(uc_mem_protect(u, DATA, PAGE, UC_PROT_READ | UC_PROT_WRITE), "remove execute");
    require(run(u, DATA, sizeof instruction) == UC_ERR_FETCH_PROT, "non-executable fetch must fault");

    /* Second page protection: a cross-page write must not bypass protection.
     * Split the store evenly across the two pages. */
    const uint32_t crossing = NEXT_PAGE - sizeof(uint32_t) / 2;

    check(uc_mem_protect(u, NEXT_PAGE, PAGE, UC_PROT_READ), "make adjacent page read-only");
    store_code(u, crossing, INITIAL_VALUE, CODE);
    require(run(u, CODE, IMM_STORE_BYTES) == UC_ERR_WRITE_PROT, "cross-page store must fault");
    value(u, NEXT_PAGE, untouched_word);

    /* The first payload has zero high bytes, just like the untouched page.
     * Repeat with both bytes set so a stray partial write is observable. */
    store_code(u, crossing, UINT32_MAX, CODE);
    require(run(u, CODE, IMM_STORE_BYTES) == UC_ERR_WRITE_PROT, "second split store must fault");
    value(u, NEXT_PAGE, untouched_word);

    check(uc_mem_protect(u, NEXT_PAGE, PAGE, UC_PROT_READ | UC_PROT_WRITE), "restore adjacent page");
    store_code(u, NEXT_PAGE, INITIAL_VALUE, CODE);
    check(run(u, CODE, IMM_STORE_BYTES), "warm second page");

    uc_context *snapshot;

    check(uc_ctl_context_mode(u, UC_CTL_CONTEXT_CPU | UC_CTL_CONTEXT_MEMORY), "enable memory snapshots");
    check(uc_context_alloc(u, &snapshot), "allocate context");
    check(uc_context_save(u, snapshot), "save memory snapshot");

    store_code(u, NEXT_PAGE, CHANGED_VALUE, CODE);
    check(run(u, CODE, IMM_STORE_BYTES), "write after snapshot");
    value(u, NEXT_PAGE, CHANGED_VALUE);

    check(uc_context_restore(u, snapshot), "restore memory snapshot");
    value(u, NEXT_PAGE, INITIAL_VALUE);

    check(uc_context_free(snapshot), "release context");
    check(uc_close(u), "close CPU");
    puts("PASS: warmed stores, new bounded hook, protection, "
         "executable invalidation, boundary and snapshot.");

    return EXIT_SUCCESS;
}
