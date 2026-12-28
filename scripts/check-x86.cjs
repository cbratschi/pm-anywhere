/**
 * @file Compares the bounded browser CPU against the staged Unicorn module.
 * Every byte sequence is a synthetic IA-32 fixture, independent of any guest.
 */
'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// Synthetic flat memory map. The code region includes a second page so
// a relocation can change an instruction starting in the preceding page.
const page = 4096;
const code = 0x10000;
const extent = 2 * page;
const ram = 0x40000;
const descriptors = 0x2000000;
const singleBlock = 1;
const noTimeout = 0n;
const untilTrap = 0n;
const breakpoint = 0xcc;
const encodedSlot = 32; // Fixture stride exceeds the longest IA-32 instruction.
const codeSelector = 8;
const dataSelector = 16;

/** Loads the same classic scripts and global bindings as session.html. */
function adapter() {
    const context = vm.createContext({ WebAssembly });

    for (const name of ['x86-decode.js', 'x86.js', 'x86-wasm.js']) {
        const source = fs.readFileSync(path.join(__dirname, '../web', name), 'utf8');

        vm.runInContext(source, context, { filename: name });
    }

    return vm.runInContext('({ PMX86, pmWasmCompile, pmWasmSupports, pmTrackX86 })', context);
}

/**
 * Creates an engine with the flat descriptor table used by the runtime.
 * @param {object} cpu Staged Unicorn module.
 * @param {Uint8Array} bytes Synthetic read-only code.
 */
function createMachine(cpu, bytes) {
    const engine = new cpu.Unicorn(cpu.ARCH_X86, cpu.MODE_32);
    const handle = cpu.getValue(engine.handle_ptr, '*');
    const executable = cpu.PROT_READ | cpu.PROT_EXEC;
    const writable = cpu.PROT_READ | cpu.PROT_WRITE;
    const table = new Uint32Array([0, 0, 0xffff, 0xcf9b00, 0xffff, 0xcf9300]);
    const gdtr = new BigUint64Array([0n, BigInt(descriptors), BigInt(page - 1)]);

    engine.mem_map(code, extent, executable);
    engine.mem_map(ram, page, writable);
    engine.mem_map(descriptors, page, writable);
    engine.mem_write(code, bytes);
    engine.mem_write(descriptors, new Uint8Array(table.buffer));
    engine.reg_write(cpu.X86_REG_GDTR, new Uint8Array(gdtr.buffer));

    for (const id of [cpu.X86_REG_CS, cpu.X86_REG_DS, cpu.X86_REG_ES, cpu.X86_REG_SS]) {
        const selector = id === cpu.X86_REG_CS ? codeSelector : dataSelector;

        assert.equal(cpu.pmWriteRegister(handle, id, selector), cpu.ERR_OK);
    }

    return { engine, handle, executable, writable };
}

/** Returns the stable register order shared by the two test machines. */
function registerIDs(cpu) {
    return [
        cpu.X86_REG_EAX,
        cpu.X86_REG_ECX,
        cpu.X86_REG_EDX,
        cpu.X86_REG_EBX,
        cpu.X86_REG_ESP,
        cpu.X86_REG_EBP,
        cpu.X86_REG_ESI,
        cpu.X86_REG_EDI,
        cpu.X86_REG_EFLAGS,
        cpu.X86_REG_EIP,
    ];
}

/** Snapshots all general registers, EFLAGS, EIP and the complete data page. */
function result(cpu, machine, status) {
    const { handle } = machine;
    const registers = registerIDs(cpu).map((id) => cpu.pmReadRegister(handle, id));

    assert.equal(cpu.pmRead(handle, ram, page), cpu.ERR_OK);

    return { status, registers, data: cpu.pmTransfer().slice(0, page) };
}

/**
 * Seeds the same register and memory image before each independent path.
 * @param {object} cpu Staged module.
 * @param {object} machine Engine to reset.
 * @param {number[]} input Scalar registers and flags in fixture order.
 * @param {Uint8Array} data Pristine guest bytes.
 */
function initialize(cpu, machine, input, data) {
    const ids = registerIDs(cpu);

    for (let i = 0; i < input.length; i++) {
        assert.equal(cpu.pmWriteRegister(machine.handle, ids[i], input[i]), cpu.ERR_OK);
    }

    machine.engine.mem_write(ram, data);
}

/**
 * Checks one instruction in isolation in scalar and compiled execution.
 * Stop before the adjacent INT3 so it cannot obscure an unexpected status.
 */
function compareInstruction(pair, address, bytes, input) {
    const addressRadix = 16; // Guest diagnostics print EIP in hexadecimal.
    const { cpu, original, fast, adapter, data } = pair;
    const cached = fast.fetch(Math.floor(address / page));
    const ins = fast.decode(cached, address);
    const end = address + bytes.length;

    assert.equal(ins.next, end);

    initialize(cpu, original, input, data);

    const status = cpu._uc_emu_start(
        original.handle,
        BigInt(address),
        BigInt(end),
        noTimeout,
        singleBlock,
    );
    const expected = result(cpu, original, status);

    assert.equal(status, cpu.ERR_OK);
    assert.equal(expected.registers.at(-1), end);

    const paths = [null];

    if (adapter.pmWasmSupports(ins)) {
        const trace = adapter.pmWasmCompile(fast, cached, address);

        assert.equal(typeof trace, 'function');

        paths.push(trace);
    }

    for (const trace of paths) {
        ins.trace = trace;

        initialize(cpu, pair.candidate, input, data);

        const actual = result(cpu, fast, fast.run(address, singleBlock));

        assert.deepEqual(actual, expected, 'CPU result at ' + address.toString(addressRadix));
    }
}

/**
 * Exercises arithmetic boundaries, high byte registers, signed immediates,
 * multiply, division, shift counts, segment saves, and address generation.
 */
function scalarCases() {
    const setOverflow = 0x90; // First SETcc secondary opcode.
    const setGreater = 0x9f; // Last SETcc secondary opcode.
    const cases = [
        [0x06],
        [0x07],
        [0x8c, 0xd8],
        [0x8e, 0xc0],
        [0x66, 0x83, 0xd8, 0xff],
        [0x80, 0xec, 0xff],
        [0x83, 0xc0, 0xff],
        [0x84, 0xf8],
        [0x86, 0xe0],
        [0x89, 0x47, 0x04],
        [0x8d, 0x54, 0x8e, 0xf8],
        [0x0f, 0xbe, 0xc4],
        [0x0f, 0xb7, 0x06],
        [0x0f, 0xaf, 0xd8],
        [0x69, 0xc8, 0xff, 0xff, 0xff, 0x7f],
        [0x6b, 0xd8, 0x80],
        [0xf7, 0x2e],
        [0x0f, 0xaf, 0x0e],
        [0x0f, 0xac, 0x0e, 0x10],
        [0xf7, 0xd8],
        [0xf7, 0xd0],
        [0xf7, 0xe9],
        [0xf7, 0xf1],
        [0xf7, 0xf9],
        [0xc1, 0xe0, 0x1f],
        [0xc1, 0xe8, 0x05],
        [0xc1, 0xf8, 0x01],
        [0xd3, 0xc0],
        [0xd3, 0xc8],
        [0x0f, 0xac, 0xc8, 0x02],
        [0x0f, 0xa4, 0xc8, 0x0f],
        [0xff, 0x06],
        [0xfe, 0x0e],
        [0x40],
        [0x48],
        [0x99],
    ];

    //vary operand size and direction for all eight Intel group 1 operations
    //include high byte registers AH, CH, DH and BH
    for (const group of [0x00, 0x08, 0x10, 0x18, 0x20, 0x28, 0x30, 0x38]) {
        cases.push([group, 0xcc], [group + 1, 0xc8], [group + 2, 0xc7], [0x66, group + 3, 0xc1]);
    }

    for (let opcode = setOverflow; opcode <= setGreater; opcode++) {
        cases.push([0x0f, opcode, 0xc4]);
    }

    return cases;
}

/**
 * A failed dword division must leave EDX:EAX and the full budget intact.
 * In particular, INT64_MIN divided by -1 must never trap inside Wasm.
 */
function checkDivision(pair, address) {
    const { fast, adapter } = pair;
    const cached = fast.fetch(Math.floor(address / page));
    const encodedBytes = 2; // F7 /6 followed by F7 /7, both with a register operand.
    const faults = [
        { offset: 0, registers: [1, 0, 0] },
        { offset: 0, registers: [0, 3, 3] },
        { offset: encodedBytes, registers: [1, 0, 0] },
        { offset: encodedBytes, registers: [0, -1, -2147483648] },
        { offset: encodedBytes, registers: [0, 1, 1] },
    ];

    for (const { offset, registers } of faults) {
        const trace = adapter.pmWasmCompile(fast, cached, address + offset);

        fast.registers.set(registers);

        const remaining = trace(singleBlock);

        assert.equal(remaining, ~singleBlock);
        assert.deepEqual(Array.from(fast.registers.slice(0, registers.length)), registers);
    }
}

/**
 * Exercises partial loop budgets, indexed memory, read-after-write behavior,
 * conditional exits, and a branch into a native INT3 import stub.
 */
function compareLoop(pair, address) {
    const { cpu, original, candidate, fast, adapter, data } = pair;
    const turns = 47; // Several loop iterations remain after the first turn.
    const firstTurn = 13;
    const destination = ram + page / 2;
    const input = [0, turns, 0, 0, ram + page, 0, ram, destination, 2];
    const cached = fast.fetch(Math.floor(address / page));
    const first = fast.decode(cached, address);

    first.trace = adapter.pmWasmCompile(fast, cached, address);

    assert.equal(typeof first.trace, 'function');

    initialize(cpu, original, input, data);
    initialize(cpu, candidate, input, data);

    let pc = address;

    for (const count of [firstTurn, turns - firstTurn, singleBlock]) {
        const status = cpu._uc_emu_start(original.handle, BigInt(pc), untilTrap, noTimeout, count);
        const expected = result(cpu, original, status);
        const actual = result(cpu, candidate, fast.run(pc, count));

        assert.deepEqual(actual, expected);

        pc = expected.registers.at(-1);
    }

    assert.equal(cpu.pmReadRegister(candidate.handle, cpu.X86_REG_ECX), 0);
    assert.notEqual(cpu.pmReadRegister(candidate.handle, cpu.X86_REG_EAX), 0);
}

/**
 * A second dword store must not reuse a warm translation for a high
 * address that aliases the same table slot, a straddling operand, or code.
 * Unicorn must report the original fault at the second instruction.
 */
function compareFaults(pair, address) {
    const { cpu, original, candidate, fast, adapter, data } = pair;
    const outside = 0x20000000 + ram;
    const lastByte = ram + page - 1;
    const cached = fast.fetch(Math.floor(address / page));
    const first = fast.decode(cached, address);
    const second = fast.decode(cached, first.next);
    const value = 0x76543210;

    first.trace = adapter.pmWasmCompile(fast, cached, address);
    second.trace = adapter.pmWasmCompile(fast, cached, first.next);

    assert.equal(typeof first.trace, 'function');
    assert.equal(typeof second.trace, 'function');

    for (const target of [outside, lastByte, code]) {
        const input = [value, 0, 0, 0, ram + page, 0, ram, target, 2];
        const blocks = 3; // Partial store block, retry and trap allowance.

        initialize(cpu, original, input, data);
        initialize(cpu, candidate, input, data);

        const status = cpu._uc_emu_start(
            original.handle,
            BigInt(address),
            untilTrap,
            noTimeout,
            blocks,
        );
        const expected = result(cpu, original, status);
        const actual = result(cpu, candidate, fast.run(address, blocks));

        assert.equal(status, target === code ? cpu.ERR_WRITE_PROT : cpu.ERR_WRITE_UNMAPPED);

        //Unicorn reports a failed translation block's entry. The retry
        //starts at the second store because the first has already committed
        const blockEntry = expected.registers.pop();
        const retryAddress = actual.registers.pop();

        assert.equal(blockEntry, address);
        assert.equal(retryAddress, first.next);
        assert.deepEqual(actual, expected);

        //an invalid first access must leave one block for the real CPU
        initialize(cpu, original, input, data);
        initialize(cpu, candidate, input, data);

        const retry = cpu._uc_emu_start(
            original.handle,
            BigInt(first.next),
            untilTrap,
            noTimeout,
            singleBlock,
        );
        const observed = fast.run(first.next, singleBlock);

        assert.equal(retry, status);
        assert.deepEqual(result(cpu, candidate, observed), result(cpu, original, retry));
    }
}

/**
 * Checks the saved flags at both a failed move and the instruction that
 * would have overwritten them. The successful path must reach INT3 with
 * the replacement flags. Test carry preservation separately with DEC.
 */
function compareDeferredFlags(pair, address) {
    const { cpu, original, candidate, fast, adapter, data } = pair;
    const blocks = 3; // A partial block, fault retry or INT3 and spare capacity.
    const missing = ram + page;
    const flags = 3; // Reserved EFLAGS bit and incoming carry.
    const trapBytes = 1; // INT3 advances EIP by a single opcode byte.
    const cached = fast.fetch(Math.floor(address / page));
    const first = fast.decode(cached, address);
    const move = fast.decode(cached, first.next);
    const subtract = fast.decode(cached, move.next);

    first.trace = adapter.pmWasmCompile(fast, cached, address);

    assert.equal(typeof first.trace, 'function');

    //cover a valid pair, a fault on the move and one after it replaced a register
    for (const [source, target, retry] of [
        [ram, ram, null],
        [missing, ram, first.next],
        [ram, missing, move.next],
    ]) {
        for (const eax of [0, 0x7fffffff, 0x80000000, 0xffffffff]) {
            const input = [eax, 0, 0, 0, ram + page, 0, source, target, flags];

            initialize(cpu, original, input, data);
            initialize(cpu, candidate, input, data);

            const status = cpu._uc_emu_start(
                original.handle,
                BigInt(address),
                untilTrap,
                noTimeout,
                blocks,
            );
            const expected = result(cpu, original, status);
            const actual = result(cpu, candidate, fast.run(address, blocks));

            if (retry === null) {
                assert.equal(status, cpu.ERR_EXCEPTION);
                assert.equal(expected.registers.at(-1), subtract.next + trapBytes);
            } else {
                assert.equal(status, cpu.ERR_READ_UNMAPPED);
                assert.equal(expected.registers.at(-1), retry);
            }

            assert.deepEqual(actual, expected);
        }
    }
}

/**
 * Compares a forward bulk copy, a propagating overlap, backward traversal,
 * a partial mapping and the final zero-count turn of REP MOVSD.
 */
function compareString(pair, address) {
    const { cpu, original, candidate, fast, data } = pair;
    const dwordBytes = Uint32Array.BYTES_PER_ELEMENT;
    const count = 8; // Enough elements to split the transfer between CPU turns.
    const mid = ram + page / 2;
    const forward = 2; // Only the reserved EFLAGS bit is set.
    const directionFlag = 0x400; // DF reverses both pointers.
    const backward = forward | directionFlag;
    const last = count - 1;
    const zeroCheck = count + singleBlock;
    const trap = zeroCheck + singleBlock;

    for (const [source, target, flags] of [
        [ram, mid, forward],
        [ram, ram + dwordBytes, forward],
        [ram + last * dwordBytes, mid, backward],
        [ram, ram + page - last * dwordBytes, forward],
    ]) {
        const input = [0, count, 0, 0, ram + page, 0, source, target, flags];

        for (const blocks of [singleBlock, last, count, zeroCheck, trap]) {
            initialize(cpu, original, input, data);
            initialize(cpu, candidate, input, data);

            const status = cpu._uc_emu_start(
                original.handle,
                BigInt(address),
                untilTrap,
                noTimeout,
                blocks,
            );
            const expected = result(cpu, original, status);
            const actual = result(cpu, candidate, fast.run(address, blocks));

            assert.deepEqual(actual, expected);
        }
    }
}

/**
 * Changing only the upper page invalidates the decoded immediate in the
 * preceding page. Removing that upper page must prevent a repeated fetch.
 */
function checkBoundary(pair) {
    const { cpu, candidate, fast } = pair;
    const next = code + page;
    const start = next - 1;
    const original = 0x12345678;
    const replacement = 0x44332211;

    assert.equal(fast.run(start, singleBlock), cpu.ERR_OK);
    assert.equal(cpu.pmReadRegister(candidate.handle, cpu.X86_REG_EAX), original);

    const change = new Uint8Array([0x11, 0x22, 0x33, 0x44]);

    candidate.engine.mem_write(next, change);
    fast.changed(next, change.length);

    assert.equal(fast.run(start, singleBlock), cpu.ERR_OK);
    assert.equal(cpu.pmReadRegister(candidate.handle, cpu.X86_REG_EAX), replacement);

    candidate.engine.mem_unmap(next, page);
    fast.map(next, page, cpu.PROT_NONE);

    assert.equal(fast.run(start, singleBlock), cpu.ERR_FETCH_UNMAPPED);
}

/**
 * Runs deterministic scalar and compiled comparisons on two independent
 * engines. No emulator state or guest fixture survives the call.
 * @param {object} cpu The module already used by the browser tests.
 */
function checkIntegerCPU(cpu) {
    const api = adapter();
    const cases = scalarCases();
    const bytes = new Uint8Array(extent).fill(breakpoint);
    const loop = cases.length * encodedSlot;
    const store = loop + encodedSlot;
    const division = store + encodedSlot;
    const add = division + encodedSlot;
    const decrement = add + encodedSlot;
    const repeat = decrement + encodedSlot;
    const stackOffset = page / 4;
    const data = new Uint8Array(page);

    //movzx edx, [esi+ecx-1], add eax, edx, mov [edi+ecx*4-4], eax, dec ecx, jnz loop
    //the adjacent INT3 terminates the loop
    bytes.set(
        [0x0f, 0xb6, 0x54, 0x0e, 0xff, 0x01, 0xd0, 0x89, 0x44, 0x8f, 0xfc, 0x49, 0x75, 0xf2],
        loop,
    );
    bytes.set([0x89, 0x06, 0x89, 0x07], store); // Store EAX through ESI, then EDI.
    bytes.set([0xf7, 0xf1, 0xf7, 0xf9], division); // DIV ECX, IDIV ECX.
    //ADD EAX, 1 or DEC EAX followed by MOV EBX, [ESI] and SUB EDX, [EDI]
    bytes.set([0x83, 0xc0, 0x01, 0x8b, 0x1e, 0x2b, 0x17], add);
    bytes.set([0x48, 0x8b, 0x1e, 0x2b, 0x17], decrement);
    bytes.set([0xf3, 0xa5], repeat); // REP MOVSD.
    bytes.set([0xb8, 0x78, 0x56, 0x34, 0x12], page - 1);

    for (let i = 0; i < cases.length; i++) {
        bytes.set(cases[i], i * encodedSlot);
    }

    for (let i = 0; i < data.length; i++) {
        data[i] = i;
    }

    data.set([dataSelector, 0, 0, 0], stackOffset);

    const original = createMachine(cpu, bytes);
    const candidate = createMachine(cpu, bytes);

    try {
        const fast = new api.PMX86(cpu, candidate.handle);
        const pair = { cpu, original, candidate, fast, adapter: api, data };

        fast.map(code, extent, candidate.executable);
        fast.map(ram, page, candidate.writable);
        fast.map(descriptors, page, candidate.writable);

        //exercise signed extrema and both carry states
        for (const [eax, flags] of [
            [0, 2],
            [0xffffffff, 0x8d7],
            [0x7fffffff, 3],
            [0x80000000, 0x46],
        ]) {
            for (let i = 0; i < cases.length; i++) {
                const bytes = cases[i];
                const loadExtra = 0x8e;
                const value = bytes[0] === loadExtra ? dataSelector : eax;
                const input = [
                    value,
                    3,
                    0,
                    0x3456,
                    ram + stackOffset,
                    1,
                    ram,
                    ram + page / 2,
                    flags,
                ];

                compareInstruction(pair, code + i * encodedSlot, bytes, input);
            }
        }

        compareLoop(pair, code + loop);
        compareFaults(pair, code + store);
        checkDivision(pair, code + division);
        compareDeferredFlags(pair, code + add);
        compareDeferredFlags(pair, code + decrement);
        compareString(pair, code + repeat);
        checkBoundary(pair);
    } finally {
        original.engine.close();
        candidate.engine.close();
    }
}

module.exports = { checkIntegerCPU };
