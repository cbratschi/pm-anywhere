'use strict';

// Binary encodings from the WebAssembly core specification, sections
// "Instructions" and "Modules". Only these fixed operations are emitted.
// An x86 operand supplies an integer constant, never a Wasm instruction.
const pmWasm = {
    header: [0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00],
    types: 1,
    imports: 2,
    functions: 3,
    exports: 7,
    code: 10,
    functionKind: 0,
    memoryKind: 2,
    minimum: 0,
    functionType: 0x60,
    i32: 0x7f,
    i64: 0x7e,
    empty: 0x40,
    block: 0x02,
    loop: 0x03,
    if: 0x04,
    otherwise: 0x05,
    end: 0x0b,
    branch: 0x0c,
    branchIf: 0x0d,
    call: 0x10,
    get: 0x20,
    set: 0x21,
    tee: 0x22,
    load: 0x28,
    byte: 0x2d,
    word: 0x2f,
    store: 0x36,
    storeByte: 0x3a,
    storeWord: 0x3b,
    literal: 0x41,
    wideLiteral: 0x42,
    zero: 0x45,
    eq: 0x46,
    ne: 0x47,
    below: 0x49,
    above: 0x4b,
    population: 0x69,
    add: 0x6a,
    sub: 0x6b,
    mul: 0x6c,
    and: 0x71,
    or: 0x72,
    xor: 0x73,
    shl: 0x74,
    sar: 0x75,
    shr: 0x76,
    rol: 0x77,
    ror: 0x78,
    wideNE: 0x52,
    wideMul: 0x7e,
    wideDiv: 0x7f,
    wideDivUnsigned: 0x80,
    wideOr: 0x84,
    wideShiftLeft: 0x86,
    wideShr: 0x88,
    wrap: 0xa7,
    extendSigned: 0xac,
    extendUnsigned: 0xad,
    extendByte: 0xc0,
    extendWord: 0xc1,
};

// Both tables hold private offsets relative to the start of the data
// area. Only the CPU's page copier can add entries. A read never adds
// a write translation. Reserve the unused first page for register exchange.
const pmWasmPage = 64 * 1024; // Wasm linear memory page in bytes.
const pmWasmSlot = Int32Array.BYTES_PER_ELEMENT;
const pmWasmRead = 0;
const pmWasmWrite = pmX86PageCount * pmWasmSlot;
const pmWasmData = pmWasmWrite + pmWasmWrite;
const pmWasmFlags = pmX86Reg.zero + 1;
const pmWasmPC = pmWasmFlags + 1;
const pmWasmSlots = pmWasmPC + 1;
const pmWasmMemoryPages = Math.ceil(
    (pmWasmData + (pmX86CachePages + 1) * pmX86PageSize) / pmWasmPage,
);

// Invocation layout. GPR locals follow the block budget in ModR/M order.
const pmWasmLocal = {
    budget: 0,
    first: 1,
    flags: 9,
    pc: 10,
    address: 11,
    left: 12,
    right: 13,
    value: 14,
    extra: 15,
    page: 16,
    wide: 17, // Full-width product or quotient of a dword operation.
};
const pmWasmLookup = 0; // The sole function import checks cold pages with the owner.
const pmWasmRestart = 0; // Continue the innermost loop.
const pmWasmFinish = 1; // Exit the loop to save registers.
const pmWasmBlockCost = 1; // One unit per started translation block.
const pmWasmUnaligned = 0; // Conservative alignment hint for x86 loads and stores.
const pmWasmNoOffset = 0; // The address already includes the complete slot offset.
const pmWasmInvert = ~0; // XOR mask for the complement of a 32-bit word.

// Signed and unsigned LEB128 share seven payload bits and a high continuation bit.
const pmWasmLEBBits = 7;
const pmWasmLEBMore = 0x80;
const pmWasmLEBMask = pmWasmLEBMore - 1;

/**
 * Encodes a nonnegative section length or memory offset in unsigned LEB128.
 * @param {number} value Unsigned integer.
 */
function pmWasmLength(value) {
    const result = [];

    while (value >= pmWasmLEBMore) {
        result.push((value & pmWasmLEBMask) | pmWasmLEBMore);

        value >>>= pmWasmLEBBits;
    }

    result.push(value);

    return result;
}

/**
 * Emits a signed LEB128 constant, including all 32 bits of indirect
 * branch addresses or guest immediates.
 * @param {number[]} code Instruction stream.
 * @param {number} value Signed or unsigned dword.
 */
function pmWasmNumber(code, value) {
    const sign = 0x40; // Highest payload bit of the final signed byte.
    const negative = -1; // Sign-extended remainder.
    const positive = 0; // No high bits left.

    code.push(pmWasm.literal);

    for (;;) {
        const low = value & pmWasmLEBMask;

        value >>= pmWasmLEBBits;

        if (value === (low & sign ? negative : positive)) {
            code.push(low);

            return;
        }

        code.push(low | pmWasmLEBMore);
    }
}

/**
 * Wraps one bounded x86 trace in a fixed Wasm module. There is no start
 * section, mutable global, host heap, indirect call or guest-selected import.
 * @param {number[]} body Wasm function with its locals and final end.
 * @returns {WebAssembly.Module} Validated private module.
 */
function pmWasmModule(body) {
    const w = pmWasm;
    const i = w.i32;
    const lookupType = 0;
    const runType = 1;
    const runFunction = pmWasmLookup + 1;
    //fixed Wasm section payloads use one-byte vector and ASCII name lengths
    //two signatures describe lookup (i32, i32, i32) -> i32 and run (i32) -> i32
    //imports p.a and p.m supply lookup and memory, export r has one local body
    const types = [2, w.functionType, 3, i, i, i, 1, i, w.functionType, 1, i, 1, i];
    const imports = [
        2,
        1,
        'p'.charCodeAt(0),
        1,
        'a'.charCodeAt(0),
        w.functionKind,
        lookupType,
        1,
        'p'.charCodeAt(0),
        1,
        'm'.charCodeAt(0),
        w.memoryKind,
        w.minimum,
        ...pmWasmLength(pmWasmMemoryPages),
    ];
    const functions = [1, runType];
    const exports = [1, 1, 'r'.charCodeAt(0), w.functionKind, runFunction];
    const bodies = [1, ...pmWasmLength(body.length), ...body];

    return new WebAssembly.Module(
        new Uint8Array([
            ...w.header,
            w.types,
            ...pmWasmLength(types.length),
            ...types,
            w.imports,
            ...pmWasmLength(imports.length),
            ...imports,
            w.functions,
            ...pmWasmLength(functions.length),
            ...functions,
            w.exports,
            ...pmWasmLength(exports.length),
            ...exports,
            w.code,
            ...pmWasmLength(bodies.length),
            ...bodies,
        ]),
    );
}

/**
 * Translates small, repeatedly visited flat integer paths. Each operation
 * is selected from decoded forms. No string evaluation is used.
 */
class PMWasmTrace {
    code = [];

    /**
     * Loads scalar locals and opens the common exit block and back edge.
     * @param {number} entry First linear instruction address of this path.
     */
    constructor(entry) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const groups = 2; // A group per local type.
        const wideLocals = 1;
        const localCount = t.page - t.first + 1;

        this.entry = entry;

        this.code.push(groups, localCount, w.i32, wideLocals, w.i64);

        for (let i = 0; i < pmX86Registers.length; i++) {
            this.loadSlot(i, t.first + i);
        }

        this.loadSlot(pmWasmFlags, t.flags);
        this.code.push(w.block, w.empty, w.loop, w.empty);
    }

    /** Emits one bounded integer literal. */
    number(value) {
        pmWasmNumber(this.code, value);
    }

    /** Reads one scalar register from the private exchange area. */
    loadSlot(slot, local) {
        const w = pmWasm;

        this.number(pmWasmData + slot * pmWasmSlot);
        this.code.push(w.load, pmWasmUnaligned, pmWasmNoOffset, w.set, local);
    }

    /** Saves one scalar register at the common exit. */
    storeSlot(slot, local) {
        const w = pmWasm;

        this.number(pmWasmData + slot * pmWasmSlot);
        this.code.push(w.get, local, w.store, pmWasmUnaligned, pmWasmNoOffset);
    }

    /** Closes a trace and returns the validated module. */
    finish() {
        const w = pmWasm;
        const t = pmWasmLocal;

        this.code.push(w.end, w.end);

        for (let i = 0; i < pmX86Registers.length; i++) {
            this.storeSlot(i, t.first + i);
        }

        this.storeSlot(pmWasmFlags, t.flags);
        this.storeSlot(pmWasmPC, t.pc);
        this.code.push(w.get, t.budget, w.end);

        return pmWasmModule(this.code);
    }

    /** Records the precise fault or side exit address. */
    resume(pc) {
        this.number(pc);
        this.code.push(pmWasm.set, pmWasmLocal.pc);
    }

    /** Charges a block before entering it, including any partial block. */
    charge(pc) {
        const w = pmWasm;
        const budget = pmWasmLocal.budget;

        this.resume(pc);
        this.code.push(w.get, budget, w.zero, w.branchIf, pmWasmFinish, w.get, budget);
        this.number(pmWasmBlockCost);
        this.code.push(w.sub, w.set, budget);
    }

    /** Computes the linear address in 32 bits with no host pointer access. */
    address(ins) {
        const w = pmWasm;
        const reg = pmX86Reg;

        this.number(ins.displacement);

        if (ins.base !== reg.zero) {
            this.code.push(w.get, pmWasmLocal.first + ins.base, w.add);
        }

        if (ins.index !== reg.zero) {
            this.code.push(w.get, pmWasmLocal.first + ins.index);
            this.number(ins.scale);
            this.code.push(w.shl, w.add);
        }
    }

    /**
     * Exits on an invalid operand before updating visible state. A negative
     * result encodes the complement of the unused block budget so the host
     * can resume in Unicorn even when the very first instruction faults.
     */
    retry(step, depth) {
        const w = pmWasm;
        const budget = pmWasmLocal.budget;

        this.code.push(w.if, w.empty);

        if (step.restoreFlags) {
            this.code.push(w.get, pmWasmLocal.extra, w.set, pmWasmLocal.value);
            this.arithmeticFlags(step.restoreFlags);
        }

        this.code.push(w.get, budget);

        if (step.first) {
            this.number(pmWasmBlockCost);
            this.code.push(w.add);
        }

        this.number(pmWasmInvert);
        this.code.push(w.xor, w.set, budget);
        this.resume(step.pc);
        this.code.push(w.branch, pmWasmFinish + depth, w.end);
    }

    /** Validates the full operand before updating guest state. */
    translate(step, width, write) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const pageToSlot = pmX86PageShift - Math.log2(pmWasmSlot);
        const slotMask = (pmX86PageCount - 1) * pmWasmSlot;
        const limit = pmX86PageCount * pmX86PageSize - 1;
        const table = write ? pmWasmWrite : pmWasmRead;
        const failure = 2; // Exit both the cold-page and lookup error conditions.

        //mask the index before any table access, even for an invalid address
        this.code.push(w.tee, t.address);
        this.number(pageToSlot);
        this.code.push(w.shr);
        this.number(slotMask);
        this.code.push(
            w.and,
            w.load,
            pmWasmUnaligned,
            ...pmWasmLength(table),
            w.tee,
            t.page,
            w.zero,
        );
        this.code.push(w.get, t.address);
        this.number(limit);
        this.code.push(w.above, w.or);

        if (width !== pmX86Byte) {
            this.code.push(w.get, t.address);
            this.number(pmX86PageMask);
            this.code.push(w.and);
            this.number(pmX86PageSize - width / pmX86Byte);
            this.code.push(w.above, w.or);
        }

        this.code.push(w.if, w.empty, w.get, t.address);
        this.number(width);
        this.number(table);
        this.code.push(w.call, pmWasmLookup, w.tee, t.address);
        this.number(pmX86Missing);
        this.code.push(w.eq);
        this.retry(step, failure);
        this.code.push(w.otherwise, w.get, t.page, w.get, t.address);
        this.number(pmX86PageMask);
        this.code.push(w.and, w.or, w.set, t.address, w.end);
    }

    /** Narrows a byte or word, preserving the dword representation. */
    narrow(width) {
        if (width !== pmX86Long) {
            this.number(width === pmX86Word ? pmX86WordMask : pmX86ByteMask);
            this.code.push(pmWasm.and);
        }
    }

    /** Reads a register, immediate or previously translated data operand. */
    read(operand, width, immediate) {
        const w = pmWasm;
        const t = pmWasmLocal;

        if (operand === pmX86Reg.memory) {
            const op = width === pmX86Long ? w.load : width === pmX86Word ? w.word : w.byte;

            this.code.push(w.get, t.address, op, pmWasmUnaligned, ...pmWasmLength(pmWasmData));

            return;
        }

        if (operand === pmX86Reg.immediate) {
            this.number(immediate);
        } else if (width === pmX86Byte && operand >= pmX86LowRegisters) {
            this.code.push(w.get, t.first + operand - pmX86LowRegisters);
            this.number(pmX86Byte);
            this.code.push(w.shr);
        } else {
            this.code.push(w.get, t.first + operand);
        }

        this.narrow(width);
    }

    /** Stores a result, preserving the untouched parts of a legacy GPR. */
    write(operand, width) {
        const w = pmWasm;
        const t = pmWasmLocal;

        if (operand === pmX86Reg.memory) {
            const op =
                width === pmX86Long ? w.store : width === pmX86Word ? w.storeWord : w.storeByte;

            this.code.push(
                w.get,
                t.address,
                w.get,
                t.value,
                op,
                pmWasmUnaligned,
                ...pmWasmLength(pmWasmData),
            );

            return;
        }

        if (width === pmX86Long) {
            this.code.push(w.get, t.value, w.set, t.first + operand);

            return;
        }

        const high = width === pmX86Byte && operand >= pmX86LowRegisters;
        const slot = t.first + (high ? operand - pmX86LowRegisters : operand);
        const mask = width === pmX86Byte ? pmX86ByteMask : pmX86WordMask;

        this.code.push(w.get, slot);
        this.number(~(high ? mask << pmX86Byte : mask));
        this.code.push(w.and, w.get, t.value);
        this.narrow(width);

        if (high) {
            this.number(pmX86Byte);
            this.code.push(w.shl);
        }

        this.code.push(w.or, w.set, slot);
    }

    /** Combines a boolean with the flag word under construction. */
    appendBit(flag) {
        this.number(flag);
        this.code.push(pmWasm.mul, pmWasm.or);
    }

    /** Starts a new flag word with ZF, SF and low-byte even parity. */
    status(width, preserveCarry) {
        const oddPopulation = 1; // Low bit of the byte's population count.
        const w = pmWasm;
        const t = pmWasmLocal;

        this.code.push(w.get, t.flags);
        this.number(~pmX86Arithmetic | (preserveCarry ? pmX86Carry : 0));
        this.code.push(w.and, w.get, t.value, w.zero);
        this.appendBit(pmX86Zero);

        this.code.push(w.get, t.value);
        this.number(width - 1);
        this.code.push(w.shr);
        this.appendBit(pmX86Sign);

        this.code.push(w.get, t.value);
        this.number(pmX86ByteMask);
        this.code.push(w.and, w.population);
        this.number(oddPopulation);
        this.code.push(w.and, w.zero);
        this.appendBit(pmX86Parity);
    }

    /** Emits carry, half carry and signed overflow for a sum or difference. */
    carry(width, subtract, preserveCarry) {
        const w = pmWasm;
        const t = pmWasmLocal;

        if (!preserveCarry) {
            this.code.push(
                w.get,
                subtract ? t.left : t.value,
                w.get,
                subtract ? t.right : t.left,
                w.below,
                w.or,
            );
        }

        this.code.push(w.get, t.left, w.get, t.right, w.xor, w.get, t.value, w.xor);
        this.number(pmX86Auxiliary);
        this.code.push(w.and, w.or);

        this.code.push(w.get, t.left, w.get, t.right, w.xor);

        if (!subtract) {
            this.number(pmWasmInvert);
            this.code.push(w.xor);
        }

        this.code.push(w.get, t.left, w.get, t.value, w.xor, w.and);
        this.number(width - 1);
        this.code.push(w.shr);
        this.appendBit(pmX86Overflow);
    }

    /**
     * Builds EFLAGS from the saved ALU operands and result. INC and DEC
     * preserve the incoming carry, including on an early memory fault.
     * @param {PMX86Instruction} ins Arithmetic or bitwise instruction.
     */
    arithmeticFlags(ins) {
        const kind = ins.op;
        const op = pmX86Op;
        const step = kind === op.inc || kind === op.dec;
        const logic = kind === op.test || kind === op.and || kind === op.xor || kind === op.or;

        this.status(ins.width, step);

        if (!logic) {
            const subtract =
                kind === op.sub || kind === op.cmp || kind === op.dec || kind === op.neg;

            this.carry(ins.width, subtract, step);
        }

        this.code.push(pmWasm.set, pmWasmLocal.flags);
    }

    /** Emits common logic and binary arithmetic. ADC and SBB use the scalar engine. */
    arithmetic(ins, flags) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const op = pmX86Op;
        const kind = ins.op;
        const step = kind === op.inc || kind === op.dec;
        const logic = kind === op.test || kind === op.and || kind === op.xor || kind === op.or;
        const subtract = kind === op.sub || kind === op.cmp || kind === op.dec || kind === op.neg;

        if (kind === op.neg) {
            this.number(0);
            this.code.push(w.tee, t.left);
            this.read(ins.dst, ins.width);
        } else {
            this.read(ins.dst, ins.width);
            this.code.push(w.tee, t.left);

            if (step) {
                this.number(1);
            } else {
                this.read(ins.src, ins.width, ins.immediate);
            }
        }

        const operation = logic
            ? kind === op.xor
                ? w.xor
                : kind === op.or
                  ? w.or
                  : w.and
            : subtract
              ? w.sub
              : w.add;

        this.code.push(w.tee, t.right, operation);
        this.narrow(ins.width);
        this.code.push(w.set, t.value);

        if (flags) {
            this.arithmeticFlags(ins);
        }

        if (kind !== op.cmp && kind !== op.test) {
            this.write(ins.dst, ins.width);
        }
    }

    /** Tests a direct or inverted x86 condition using the saved flags. */
    condition(cc) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const invert = 1;
        const simple = [
            pmX86Overflow,
            pmX86Carry,
            pmX86Zero,
            pmX86Carry | pmX86Zero,
            pmX86Sign,
            pmX86Parity,
        ];
        const conditionShift = 1; // Skip the inversion bit shared by each Jcc pair.
        const index = cc >>> conditionShift;
        const lessEqual = 7; // Signed comparison including zero.
        const alignment = Math.log2(pmX86Overflow / pmX86Sign);

        this.code.push(w.get, t.flags);

        if (index < simple.length) {
            this.number(simple[index]);
            this.code.push(w.and);
        } else {
            this.number(alignment);
            this.code.push(w.shr, w.get, t.flags, w.xor);
            this.number(pmX86Sign);
            this.code.push(w.and);

            if (index === lessEqual) {
                this.code.push(w.get, t.flags);
                this.number(pmX86Zero);
                this.code.push(w.and, w.or);
            }
        }

        this.code.push(w.zero);

        if (!(cc & invert)) {
            this.code.push(w.zero);
        }
    }

    /**
     * Emits signed dword IMUL, retaining the entire product for EDX:EAX
     * and for checking whether the low half fits without overflow.
     */
    multiply(ins, flags) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const reg = pmX86Reg;
        const wide = ins.op === pmX86Op.multiplyWide;
        const dst = wide ? reg.ax : ins.dst;

        this.read(wide ? ins.dst : ins.src, pmX86Long);
        this.code.push(w.extendSigned);
        this.read(ins.factor ? reg.immediate : dst, pmX86Long, ins.immediate);
        this.code.push(w.extendSigned, w.wideMul, w.tee, t.wide, w.wrap, w.set, t.value);
        this.write(dst, pmX86Long);

        if (flags || wide) {
            this.code.push(
                w.get,
                t.wide,
                w.wideLiteral,
                pmX86Long,
                w.wideShr,
                w.wrap,
                w.set,
                t.extra,
            );
        }

        if (wide) {
            this.code.push(w.get, t.extra, w.set, t.first + reg.dx);
        }

        if (flags) {
            this.status(pmX86Long, false);
            this.code.push(w.get, t.value);
            this.number(pmX86SignShift);
            this.code.push(w.sar, w.get, t.extra, w.ne);
            this.appendBit(pmX86Carry | pmX86Overflow);
            this.code.push(w.set, t.flags);
        }
    }

    /**
     * Emits 64-bit division with the x86 dword result limit. A zero divisor
     * or an overflowing quotient must reach Unicorn, never a Wasm trap.
     */
    divide(step) {
        const { ins } = step;
        const w = pmWasm;
        const t = pmWasmLocal;
        const signed = ins.op === pmX86Op.divideSigned;
        const ax = t.first + pmX86Reg.ax;
        const dx = t.first + pmX86Reg.dx;
        const failure = 1; // Only the division guard is open.
        const overflowDivisor = -1; // INT64_MIN would trap before the dword range check.

        this.read(ins.dst, pmX86Long);
        this.code.push(w.tee, t.right);

        if (signed) {
            //delegate division by -1 as well, including INT64_MIN / -1
            this.code.push(w.zero, w.get, t.right);
            this.number(overflowDivisor);
            this.code.push(w.eq, w.or);
        } else {
            //a divisor no larger than EDX guarantees overflow or division by zero
            this.code.push(w.get, dx, w.above, w.zero);
        }

        this.retry(step, failure);
        this.code.push(w.get, dx, w.extendUnsigned, w.wideLiteral, pmX86Long, w.wideShiftLeft);
        this.code.push(w.get, ax, w.extendUnsigned, w.wideOr, w.get, t.right);
        this.code.push(
            signed ? w.extendSigned : w.extendUnsigned,
            signed ? w.wideDiv : w.wideDivUnsigned,
        );
        this.code.push(w.tee, t.wide, w.wrap, w.set, t.value);

        if (signed) {
            this.code.push(w.get, t.wide, w.get, t.value, w.extendSigned, w.wideNE);
            this.retry(step, failure);
        }

        //the remainder fits in a dword, so the low half of the product suffices
        this.code.push(w.get, ax, w.get, t.value, w.get, t.right, w.mul, w.sub, w.set, dx);
        this.code.push(w.get, t.value, w.set, ax);
    }

    /** Shifts one or two dwords by a known nonzero count, including last-bit flags. */
    shift(ins, flags) {
        const w = pmWasm;
        const t = pmWasmLocal;
        const op = pmX86Op;
        const count = ins.immediate & pmX86ShiftMask;
        const pair = ins.op === op.shiftDouble || ins.op === op.shiftDoubleLeft;
        const left = ins.op === op.shiftLeft || ins.op === op.shiftDoubleLeft;
        const signed = ins.op === op.shiftSigned;
        const operation = left ? w.shl : signed ? w.sar : w.shr;

        this.read(ins.dst, ins.width);
        this.code.push(w.tee, t.left);
        this.number(count);
        this.code.push(operation);

        if (pair) {
            this.read(ins.src, ins.width);
            this.number(pmX86Long - count);
            this.code.push(left ? w.shr : w.shl, w.or);
        }

        this.code.push(w.set, t.value);

        if (flags) {
            this.status(ins.width, false);
            this.code.push(w.get, t.left);
            this.number(left ? pmX86Long - count : count - 1);
            this.code.push(w.shr);
            this.number(pmX86Carry);
            this.code.push(w.and, w.tee, t.extra, w.or);

            if (left) {
                this.code.push(w.get, t.value);
                this.number(pmX86SignShift);
                this.code.push(w.shr, w.get, t.extra, w.xor);
                this.appendBit(pmX86Overflow);
            } else if (pair || (!signed && count === pmX86SingleShift)) {
                //Unicorn observes the sign change of the final bit shift
                if (count === pmX86SingleShift) {
                    this.code.push(w.get, t.left);
                } else {
                    this.code.push(w.get, t.value);
                    this.number(pmX86SingleShift);
                    this.code.push(w.shl);
                }

                this.code.push(w.get, t.value, w.xor);
                this.number(pmX86SignShift);
                this.code.push(w.shr);
                this.appendBit(pmX86Overflow);
            }

            this.code.push(w.set, t.flags);
        }

        this.write(ins.dst, ins.width);
    }

    /** Saves or restores a stack dword without changing ESP on a fault. */
    stack(step) {
        const { ins } = step;
        const w = pmWasm;
        const t = pmWasmLocal;
        const op = pmX86Op;
        const reg = pmX86Reg;
        const sp = t.first + reg.sp;
        const push = ins.op === op.push || ins.op === op.call;
        const stackBytes = Uint32Array.BYTES_PER_ELEMENT;

        if (push) {
            this.read(ins.dst, pmX86Long, ins.immediate);
            this.code.push(w.set, t.left, w.get, sp);
            this.number(stackBytes);
            this.code.push(w.sub, w.tee, t.extra);
        } else {
            this.code.push(w.get, sp);
        }

        this.translate(step, pmX86Long, push);

        if (push) {
            if (ins.op === op.call) {
                this.number(ins.next);
            } else {
                this.code.push(w.get, t.left);
            }

            this.code.push(w.set, t.value);
            this.write(reg.memory, pmX86Long);
            this.code.push(w.get, t.extra, w.set, sp);
        } else {
            this.read(reg.memory, pmX86Long);
            this.code.push(w.set, t.left, w.get, sp);
            this.number(stackBytes + ins.immediate);
            this.code.push(w.add, w.set, sp);

            if (ins.op === op.pop) {
                this.code.push(w.get, t.left, w.set, t.first + ins.dst);
            }
        }
    }

    /**
     * Emits an operation and any side exits. A conditional branch follows
     * the selected path only while the live flags still agree.
     * @param {object} step Instruction address, decoded form and expected successor.
     * @param {boolean} flags Whether this result's arithmetic flags can be observed.
     */
    instruction(step, flags) {
        const { ins, next } = step;
        const w = pmWasm;
        const t = pmWasmLocal;
        const op = pmX86Op;
        const reg = pmX86Reg;
        const kind = ins.op;

        if (kind === op.address) {
            this.address(ins);
            this.code.push(w.set, t.value);
            this.write(ins.dst, ins.width);

            return;
        }

        if (ins.dst === reg.memory || ins.src === reg.memory) {
            const write =
                ins.dst === reg.memory &&
                kind !== op.cmp &&
                kind !== op.test &&
                kind !== op.push &&
                kind !== op.call &&
                kind !== op.jump &&
                kind !== op.multiplyWide &&
                kind !== op.divide &&
                kind !== op.divideSigned;

            this.address(ins);
            this.translate(step, ins.sourceWidth, write);
        }

        switch (kind) {
            case op.move:

            case op.extend:
                this.read(ins.src, ins.sourceWidth, ins.immediate);

                if (ins.signed) {
                    this.code.push(ins.sourceWidth === pmX86Byte ? w.extendByte : w.extendWord);
                }

                this.code.push(w.set, t.value);
                this.write(ins.dst, ins.width);
                break;

            case op.not:
                this.read(ins.dst, ins.width);
                this.number(pmWasmInvert);
                this.code.push(w.xor, w.set, t.value);
                this.write(ins.dst, ins.width);
                break;

            case op.signHigh:
                this.code.push(w.get, t.first + reg.ax);
                this.number(pmX86SignShift);
                this.code.push(w.sar, w.set, t.first + reg.dx);
                break;

            case op.set:
                this.condition(ins.condition);
                this.code.push(w.set, t.value);
                this.write(ins.dst, ins.width);
                break;

            case op.divide:

            case op.divideSigned:
                this.divide(step);
                break;

            case op.multiply:

            case op.multiplyWide:
                this.multiply(ins, flags);
                break;

            case op.shiftDouble:

            case op.shiftDoubleLeft:

            case op.shiftLeft:

            case op.shiftRight:

            case op.shiftSigned:
                this.shift(ins, flags);
                break;

            case op.call:

            case op.ret:

            case op.push:

            case op.pop:
                this.stack(step);

                if (kind === op.ret || (kind === op.call && ins.dst !== reg.immediate)) {
                    this.code.push(w.get, t.left, w.set, t.pc, w.branch, pmWasmFinish);
                }

                break;

            case op.jump:
                if (ins.dst !== reg.immediate) {
                    this.read(ins.dst, pmX86Long, ins.immediate);
                    this.code.push(w.set, t.pc, w.branch, pmWasmFinish);
                }

                break;

            case op.branch: {
                const taken = next === ins.immediate;
                const alternate = taken ? ins.next : ins.immediate;

                this.resume(alternate);
                this.condition(ins.condition);

                if (taken) {
                    this.code.push(w.zero);
                }

                this.code.push(w.branchIf, alternate === this.entry ? pmWasmRestart : pmWasmFinish);
                break;
            }

            case op.nop:
                break;

            default:
                this.arithmetic(ins, flags);
                break;
        }
    }
}

// Compile only repeatedly visited paths. A per-process cap bounds module
// retention and the per-turn limit spreads compilation across frames.
const pmWasmHot = 2048;
const pmWasmPaths = 512;
const pmWasmCompilesPerTurn = 3;
const pmWasmTraceBlocks = 8; // Limit code size and synchronous compilation time.
const pmWasmTraceLimit = pmWasmTraceBlocks * pmX86BlockLimit;

/**
 * Returns true only for the emitter's explicitly supported forms.
 * @param {PMX86Instruction} ins Validated x86 instruction.
 */
function pmWasmSupports(ins) {
    const kind = ins.op;
    const op = pmX86Op;

    if (kind === op.shiftLeft || kind === op.shiftRight || kind === op.shiftSigned) {
        return ins.src === pmX86Reg.immediate && (ins.immediate & pmX86ShiftMask) !== 0;
    }

    if (kind === op.shiftDouble || kind === op.shiftDoubleLeft) {
        return (ins.immediate & pmX86ShiftMask) !== 0;
    }

    return (
        (kind <= op.multiply && kind !== op.adc && kind !== op.sbb) ||
        (kind >= op.push && kind <= op.nop) ||
        kind === op.signHigh ||
        kind === op.multiplyWide ||
        kind === op.divide ||
        kind === op.divideSigned
    );
}

/**
 * Checks whether this result's arithmetic flags can be observed. A branch,
 * a budget check or a flag reader ends the search. A move leaves the
 * arithmetic operands alone but can overwrite the result or fault.
 *
 * When an ALU replacement is certain, keep the original result in a spare
 * local only if a memory access could fail first. Mark those exits to
 * reconstruct the preceding flags before retrying the fault in Unicorn.
 * @param {object[]} steps Decoded path within one executable page.
 * @param {number} index Current operation in that path.
 * @returns {boolean} True when the normal path needs the full flag word.
 */
function pmWasmNeedsFlags(steps, index) {
    const op = pmX86Op;
    const current = steps[index];
    const kind = current.ins.op;
    const arithmetic = kind <= op.test || kind === op.inc || kind === op.dec || kind === op.neg;

    for (let i = index + 1; i < steps.length; i++) {
        const { ins, first } = steps[i];

        if (first) {
            break;
        }

        //only the nonzero immediate shifts accepted by pmWasmSupports reach this path
        const replaces =
            (ins.op <= op.test && ins.op !== op.adc && ins.op !== op.sbb) ||
            ins.op === op.neg ||
            ins.op === op.shiftLeft ||
            ins.op === op.shiftRight ||
            ins.op === op.shiftSigned;

        if (replaces) {
            for (let j = index + 1; j <= i; j++) {
                const next = steps[j];
                const operand = next.ins;

                if (operand.dst === pmX86Reg.memory || operand.src === pmX86Reg.memory) {
                    if (!arithmetic) {
                        return true;
                    }

                    current.saveResult = true;
                    next.restoreFlags = current.ins;
                }
            }

            return false;
        }

        //these instructions preserve flags and the left, right and extra locals
        if (
            !arithmetic ||
            (ins.op !== op.move &&
                ins.op !== op.extend &&
                ins.op !== op.address &&
                ins.op !== op.nop)
        ) {
            break;
        }
    }

    return true;
}

/**
 * Follows a bounded path inside a single immutable page. Revisit the
 * entry on a real loop back edge only. All other exits return to the CPU.
 * @param {PMX86} cpu Parent CPU with its own private memory.
 * @param {object} cached Page validated for read and execute only.
 * @param {number} entry First guest instruction.
 * @returns {Function|null} Bounded Wasm entry or a scalar-only path.
 */
function pmWasmCompile(cpu, cached, entry) {
    const op = pmX86Op;
    const page = entry >>> pmX86PageShift;
    const steps = [];
    const seen = new Set();

    let pc = entry;
    let left = 0;

    while (steps.length < pmWasmTraceLimit && pc >>> pmX86PageShift === page && !seen.has(pc)) {
        const ins = cached.instructions[pc & pmX86PageMask] || cpu.decode(cached, pc);

        if (!pmWasmSupports(ins)) {
            break;
        }

        const first = !left;
        const transfer = ins.op >= op.call && ins.op <= op.ret;
        const direct = (ins.op === op.call || ins.op === op.jump) && ins.dst === pmX86Reg.immediate;
        const taken =
            ins.op === op.branch && (ins.balance > 0 || (!ins.balance && ins.immediate <= pc));
        const next = direct || taken ? ins.immediate : ins.next;

        seen.add(pc);
        steps.push({ pc, ins, next, first });

        left = transfer ? 0 : (left || pmX86BlockLimit) - 1;
        pc = next;

        if (!pc || (transfer && !direct && ins.op !== op.branch)) {
            break;
        }
    }

    if (!steps.length) {
        return null;
    }

    const trace = new PMWasmTrace(entry);

    for (let i = 0; i < steps.length; i++) {
        const step = steps[i];

        if (step.first) {
            trace.charge(step.pc);
        }

        trace.instruction(step, pmWasmNeedsFlags(steps, i));

        if (step.saveResult) {
            trace.code.push(pmWasm.get, pmWasmLocal.value, pmWasm.set, pmWasmLocal.extra);
        }
    }

    if (pc === entry) {
        trace.code.push(pmWasm.branch, pmWasmRestart);
    } else {
        trace.resume(pc);
    }

    return new WebAssembly.Instance(trace.finish(), cpu.imports).exports.r;
}
