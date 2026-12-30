/* Independent synthetic acceptance probe for the current CPU engine. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unicorn/unicorn.h>

/* Adjacent 4 KiB x86 pages let the probe distinguish a write fault from
 * an unmapped access. The two 32-bit patterns reveal which value survived. */
enum {
    code = 0x10000,
    data = 0x20000,
    page_bytes = 4096,
    neighbor = data + page_bytes,
    unmapped = neighbor + page_bytes,
    marker = 0x11223344,
    replacement = 0x55667788
};

/* Unicorn stops at the end PC or an earlier trap unless a budget is set. */
enum { no_timeout = 0, unlimited_count = 0, single_step = 1 };
enum operation { load_eax, store_eax };

static void check(uc_err rc, const char *what) {
    if (rc != UC_ERR_OK) {
        fprintf(stderr, "%s: %s\n", what, uc_strerror(rc));
        exit(EXIT_FAILURE);
    }
}

static uint32_t get(uc_engine *u, int id) {
    uint32_t value = 0;

    check(uc_reg_read(u, id, &value), "get register");

    return value;
}

static void set(uc_engine *u, int id, uint32_t value) {
    check(uc_reg_write(u, id, &value), "set register");
}

static uc_engine *create(void) {
    uc_engine *u = NULL;

    check(uc_open(UC_ARCH_X86, UC_MODE_32, &u), "create CPU");
    check(uc_mem_map(u, code, page_bytes, UC_PROT_READ | UC_PROT_EXEC), "code");

    return u;
}

static void instructions(uc_engine *u, const uint8_t *bytes, size_t len) {
    check(uc_mem_write(u, code, bytes, len), "write code");
}

static uc_err run(uc_engine *u, uint32_t start, size_t len, size_t count) {
    return uc_emu_start(u, start, start + len, no_timeout, count);
}

/* Faults are observations for comparison with other engines. */
static void result(const char *name, uc_engine *u, uc_err rc) {
    printf("%s rc=%u pc=%08x eax=%08x ebx=%08x\n", name, (unsigned)rc,
           get(u, UC_X86_REG_EIP), get(u, UC_X86_REG_EAX), get(u, UC_X86_REG_EBX));
    fflush(stdout);
}

static void read_or_write(const char *name, uint32_t address, enum operation op, uint32_t rights) {
    /* A3 stores EAX, A1 loads EAX. Both take a 32-bit absolute address
     * after the opcode. These fixtures use little-endian host words. */
    enum { address_offset = 1, mov_bytes = address_offset + sizeof(uint32_t) };

    uc_engine *u = create();
    uint32_t initial = marker;

    check(uc_mem_map(u, data, page_bytes, UC_PROT_READ | UC_PROT_WRITE), "data");
    check(uc_mem_write(u, data, &initial, sizeof initial), "seed data");
    check(uc_mem_map(u, neighbor, page_bytes, rights), "neighbor");
    check(uc_mem_write(u, neighbor, &initial, sizeof initial), "seed neighbor");

    uint8_t bytes[mov_bytes] = {op == store_eax ? 0xa3 : 0xa1, 0, 0, 0, 0};

    memcpy(bytes + address_offset, &address, sizeof address);
    instructions(u, bytes, sizeof bytes);
    set(u, UC_X86_REG_EAX, replacement);
    result(name, u, run(u, code, sizeof bytes, unlimited_count));

    uint32_t v = 0;
    uc_err mem = uc_mem_read(u, neighbor, &v, sizeof v);

    printf("%s neighbor_rc=%u neighbor=%08x\n", name, (unsigned)mem, v);
    check(uc_close(u), "close");
}

int main(void) {
    /* Split one store evenly across the writable and read-only pages. */
    const uint32_t crossing = neighbor - sizeof(uint32_t) / 2;

    read_or_write("read-readonly", neighbor, load_eax, UC_PROT_READ);
    read_or_write("write-readonly", neighbor, store_eax, UC_PROT_READ);
    read_or_write("read-unmapped", unmapped, load_eax, UC_PROT_READ);
    read_or_write("write-unmapped", unmapped, store_eax, UC_PROT_READ);
    read_or_write("cross-write-protection", crossing, store_eax, UC_PROT_READ);

    {
        uc_engine *u = create();

        check(uc_mem_map(u, data, page_bytes, UC_PROT_READ | UC_PROT_WRITE), "nonexec page");

        const uint8_t nop = 0x90;

        check(uc_mem_write(u, data, &nop, sizeof nop), "write nonexec");
        result("fetch-nonexec", u, run(u, data, sizeof nop, unlimited_count));
        check(uc_close(u), "close");
    }

    /* EBX counts INC instructions that complete before the stop. */
    const uint32_t initial_ebx = 0;

    {
        uc_engine *u = create();
        const uint8_t increments[] = {0x43, 0x43, 0x43}; /* INC EBX three times */

        instructions(u, increments, sizeof increments);
        set(u, UC_X86_REG_EBX, initial_ebx);
        result("count-one", u, run(u, code, sizeof increments, single_step));
        check(uc_close(u), "close");
    }

    {
        uc_engine *u = create();
        const uint8_t trap[] = {0xcc, 0x43}; /* INT3 followed by INC EBX */

        instructions(u, trap, sizeof trap);
        set(u, UC_X86_REG_EBX, initial_ebx);
        result("int3", u, run(u, code, sizeof trap, unlimited_count));
        check(uc_close(u), "close");
    }

    return EXIT_SUCCESS;
}
