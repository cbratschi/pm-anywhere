'use strict';

// EFLAGS positions in the IA-32 architecture. Arithmetic leaves the
// direction, interrupt and other control bits exactly as the guest set them.
const pmX86Carry = 0x0001;
const pmX86Parity = 0x0004;
const pmX86Auxiliary = 0x0010;
const pmX86Zero = 0x0040;
const pmX86Sign = 0x0080;
const pmX86Trap = 0x0100;
const pmX86Direction = 0x0400;
const pmX86Overflow = 0x0800;
const pmX86Virtual = 0x20000;
const pmX86Arithmetic =
    pmX86Carry | pmX86Parity | pmX86Auxiliary | pmX86Zero | pmX86Sign | pmX86Overflow;
const pmX86SignBit = 0x80000000;
const pmX86ShiftMask = 0x1f; // IA-32 masks dword shift counts to the low five bits.
const pmX86SignShift = pmX86Long - 1; // Position of the sign in a dword.
const pmX86LowRegisters = 4; // AH through BH refer to the first four general registers.

// Unicorn 2 register identifiers, in the same order as ModR/M.reg.
const pmX86Registers = [19, 22, 24, 21, 30, 20, 29, 23];
const pmX86DescriptorTable = 243; // UC_X86_REG_GDTR.
const pmX86FlagsID = 25;
const pmX86PC = 26;
const pmX86CS = 11;
const pmX86DS = 17;
const pmX86ES = 28;
const pmX86SS = 49;
const pmX86CodeSelector = 8; // First descriptor after the null GDT entry.
const pmX86DataSelector = 16; // Flat DS, ES and SS in runtime/cpu.go.
const pmX86OK = 0;
const pmX86NoTimeout = 0n;
const pmX86Breakpoint = 0xcc; // INT3 in an immutable OS/2 import stub.
const pmX86NoEnd = 0n;

// Keep all copies in private JavaScript storage. No guest operand can
// index the Wasm heaps containing Unicorn internals or Go objects.
const pmX86PageShift = 12;
const pmX86PageSize = 1 << pmX86PageShift;
const pmX86PageMask = pmX86PageSize - 1;
const pmX86Read = 1;
const pmX86Write = 2;
const pmX86Execute = 4;
const pmX86CodePage = pmX86Read | pmX86Execute;
const pmX86RAM = pmX86Read | pmX86Write;
const pmX86MiB = 1024 * 1024; // Bytes per binary megabyte.
const pmX86PrivateBytes = 512 * pmX86MiB; // OS/2 private address arena.
const pmX86PageCount = pmX86PrivateBytes / pmX86PageSize;
const pmX86Clean = 0; // An unmodified page needs no write-back.
const pmX86Dirty = 1; // At least one write was permitted on this page.
const pmX86CachePages = 512; // At most 2 MiB of mutable data in one turn.
const pmX86CodePages = 128; // Bound the retained decode cache for one application.
const pmX86BlockLimit = 16; // Same guest instruction cap per block as cmd/packweb.
const pmX86Missing = -1; // No safe translation for this memory operand.
const pmX86ColdPage = 0; // Offset zero is never assigned to a mapped page.

/** Constructs the even parity bit for every possible result byte. */
function pmX86ParityBits() {
    const bits = new Uint8Array(pmX86ByteMask + 1);

    bits[0] = pmX86Parity;

    for (let i = 1; i < bits.length; i++) {
        bits[i] = bits[i & (i - 1)] ^ pmX86Parity;
    }

    return bits;
}

const pmX86ParityTable = pmX86ParityBits();

/**
 * Returns the common sign, parity and zero bits for a narrowed result.
 * @param {number} value Low bits of the arithmetic result.
 * @param {number} sign Most significant bit for this operand size.
 */
function pmX86Status(value, sign) {
    return (
        pmX86ParityTable[value & pmX86ByteMask] |
        (value === 0 ? pmX86Zero : 0) |
        (value & sign ? pmX86Sign : 0)
    );
}

/**
 * Tests the sixteen Intel Jcc and SETcc conditions. Adjacent codes invert
 * one another.
 * @param {number} cc Four-bit condition.
 * @param {number} flags Current EFLAGS.
 */
function pmX86Condition(cc, flags) {
    const invert = 1;
    const condition = cc & ~invert;
    const overflow = 0;
    const below = 2;
    const equal = 4;
    const belowEqual = 6;
    const negative = 8;
    const parity = 10;
    const less = 12;
    const lessEqual = 14;

    let take;

    switch (condition) {
        case overflow:
            take = flags & pmX86Overflow;

            break;

        case below:
            take = flags & pmX86Carry;

            break;

        case equal:
            take = flags & pmX86Zero;

            break;

        case belowEqual:
            take = flags & (pmX86Carry | pmX86Zero);

            break;

        case negative:
            take = flags & pmX86Sign;

            break;

        case parity:
            take = flags & pmX86Parity;

            break;

        case less:
            take = !!(flags & pmX86Sign) !== !!(flags & pmX86Overflow);

            break;

        case lessEqual:
            take = flags & pmX86Zero || !!(flags & pmX86Sign) !== !!(flags & pmX86Overflow);

            break;
    }

    return !!take !== !!(cc & invert);
}

/**
 * Isolates a bounded integer slice for a flat MMPM/2 client. The CPU that
 * owns the virtual mappings handles unfamiliar instructions and all faults.
 * No decoded instruction persists after the host changes its source page.
 */
class PMX86 {
    permissions = new Uint8Array(pmX86PageCount);
    code = new Map();
    arena = new WebAssembly.Memory({ initial: pmWasmMemoryPages, maximum: pmWasmMemoryPages });
    offsets = new Int32Array(this.arena.buffer, pmWasmRead, pmX86PageCount);
    writes = new Int32Array(this.arena.buffer, pmWasmWrite, pmX86PageCount);
    pages = new Uint32Array(pmX86CachePages + 1);
    dirty = new Uint8Array(pmX86CachePages + 1);
    bytes = new Uint8Array(this.arena.buffer, pmWasmData);
    data = new DataView(this.arena.buffer, pmWasmData);
    registers = new Int32Array(this.arena.buffer, pmWasmData, pmWasmSlots);
    compiled = 0;
    allowance = 0;
    flags = 0;
    used = 0;
    pc = 0;

    /**
     * Binds one set of scalar registers and page snapshots to a single CPU.
     * @param {object} cpu Session-local Unicorn.js module.
     * @param {number} handle Engine owning all virtual addresses.
     */
    constructor(cpu, handle) {
        this.cpu = cpu;
        this.handle = handle;
        this.imports = { p: { a: this.lookup.bind(this), m: this.arena } };
    }

    /**
     * Resolves a trace's first access to a page. A missing offset tells the
     * trace to return the unspent budget for a retry on the original CPU.
     */
    lookup(address, width, table) {
        return this.memory(address >>> pmX86Unsigned, width, table === pmWasmWrite);
    }

    /**
     * Records page-aligned maps or unmaps only after Unicorn accepted them.
     * @param {number} address Guest base.
     * @param {number} length Byte extent.
     * @param {number} flags Unicorn permissions, zero for removal.
     */
    map(address, length, flags) {
        const first = address >>> pmX86PageShift;
        const end = first + length / pmX86PageSize;

        this.permissions.fill(flags, first, end);

        if (this.code.size) {
            for (const page of this.code.keys()) {
                if (page >= first - 1 && page < end) {
                    this.code.delete(page);
                }
            }
        }
    }

    /**
     * Invalidates decoded pages after a runtime write, including an LX
     * relocation crossing a page boundary.
     * @param {number} address First written guest byte.
     * @param {number} length Number of written bytes.
     */
    changed(address, length) {
        if (!this.code.size) {
            return;
        }

        const first = address >>> pmX86PageShift;
        const last = (address + length - 1) >>> pmX86PageShift;

        //an instruction near a page end can include bytes from its successor
        for (let page = first - 1; page <= last; page++) {
            this.code.delete(page);
        }
    }

    /**
     * Validates access and copies each referenced page at most once per
     * turn. Cross-page operands restart on the authoritative engine.
     * @param {number} address Unsigned linear guest address.
     * @param {number} width Operand size in bits.
     * @param {boolean} write Whether stores will follow.
     * @returns {number} Offset into private storage or the fallback marker.
     */
    memory(address, width, write) {
        const page = address >>> pmX86PageShift;
        const offset = address & pmX86PageMask;
        const flags = this.permissions[page];

        if (
            !(flags & pmX86Read) ||
            (write && flags !== pmX86RAM) ||
            offset > pmX86PageSize - width / pmX86Byte
        ) {
            return pmX86Missing;
        }

        let target = this.offsets[page];

        if (target === pmX86ColdPage) {
            const base = page * pmX86PageSize;

            if (
                this.used >= pmX86CachePages ||
                this.cpu.pmRead(this.handle, base, pmX86PageSize) !== pmX86OK
            ) {
                return pmX86Missing;
            }

            this.used++;

            target = this.used * pmX86PageSize;
            this.pages[this.used] = base;
            this.offsets[page] = target;

            this.bytes.set(this.cpu.pmTransfer().subarray(0, pmX86PageSize), target);
        }

        if (write) {
            this.writes[page] = target;
            this.dirty[target >>> pmX86PageShift] = pmX86Dirty;
        }

        return target + offset;
    }

    /**
     * Writes back modified data before Unicorn, another thread or a PM API
     * may observe this turn. No code page can appear in the dirty list.
     */
    flush() {
        for (let index = 1; index <= this.used; index++) {
            const base = this.pages[index];

            if (this.dirty[index]) {
                const at = index * pmX86PageSize;

                this.cpu.pmTransfer().set(this.bytes.subarray(at, at + pmX86PageSize));

                if (this.cpu.pmWrite(this.handle, base, pmX86PageSize) !== pmX86OK) {
                    throw Error('Could not commit a guest data page');
                }

                this.writes[base >>> pmX86PageShift] = pmX86ColdPage;
                this.dirty[index] = pmX86Clean;
            }

            this.offsets[base >>> pmX86PageShift] = pmX86ColdPage;
        }

        this.used = 0;
    }

    /**
     * Caches read-only executable pages lazily. The CPU handles writable
     * executable pages and missing mappings directly.
     * @param {number} page Guest page number.
     */
    fetch(page) {
        if (this.permissions[page] !== pmX86CodePage) {
            return null;
        }

        const cached = this.code.get(page);

        if (cached) {
            return cached;
        }

        if (this.cpu.pmRead(this.handle, page * pmX86PageSize, pmX86PageSize) !== pmX86OK) {
            return null;
        }

        const source = this.cpu.pmTransfer().slice(0, pmX86PageSize);
        const value = { source: new DataView(source.buffer), instructions: [] };

        if (this.code.size >= pmX86CodePages) {
            this.code.clear();
        }

        this.code.set(page, value);

        return value;
    }

    /**
     * Decodes one instruction. At a page boundary, consult both pages only
     * if both are immutable and executable. Changes to either invalidate it.
     * @param {object} cached Read-only instruction page.
     * @param {number} pc Linear guest instruction address.
     */
    decode(cached, pc) {
        const offset = pc & pmX86PageMask;

        let instruction;

        try {
            instruction = new PMX86Instruction(cached.source, offset, pc);
        } catch (error) {
            if (!(error instanceof RangeError)) {
                throw error;
            }

            const next = (pc >>> pmX86PageShift) + 1;

            if (
                this.permissions[next] === pmX86CodePage &&
                this.cpu.pmRead(this.handle, pc, pmX86InstructionLimit) === pmX86OK
            ) {
                const bytes = this.cpu.pmTransfer();
                const view = new DataView(bytes.buffer, bytes.byteOffset, pmX86InstructionLimit);

                instruction = new PMX86Instruction(view, 0, pc);
            } else {
                instruction = { op: pmX86Op.native };
            }
        }

        cached.instructions[offset] = instruction;

        return instruction;
    }

    /**
     * Reads a scalar register or a previously validated memory operand.
     * @param {number} operand Register, private memory or immediate.
     * @param {number} width Requested width in bits.
     * @param {number} at Private data offset.
     * @param {number} immediate Decoded immediate.
     */
    read(operand, width, at, immediate) {
        if (operand === pmX86Reg.memory) {
            if (width === pmX86Long) {
                return this.data.getInt32(at, true);
            }

            return width === pmX86Word ? this.data.getUint16(at, true) : this.bytes[at];
        }

        if (operand === pmX86Reg.immediate) {
            return immediate;
        }

        if (width === pmX86Long) {
            return this.registers[operand];
        }

        if (width === pmX86Word) {
            return this.registers[operand] & pmX86WordMask;
        }

        if (operand >= pmX86LowRegisters) {
            return (this.registers[operand - pmX86LowRegisters] >>> pmX86Byte) & pmX86ByteMask;
        }

        return this.registers[operand] & pmX86ByteMask;
    }

    /**
     * Commits a scalar value, preserving all bits outside a partial register.
     * @param {number} operand Register or private memory destination.
     * @param {number} width Destination width in bits.
     * @param {number} at Private data offset.
     * @param {number} value Narrowed by the destination.
     */
    write(operand, width, at, value) {
        if (operand === pmX86Reg.memory) {
            if (width === pmX86Long) {
                this.data.setInt32(at, value, true);
            } else if (width === pmX86Word) {
                this.data.setUint16(at, value, true);
            } else {
                this.bytes[at] = value;
            }

            return;
        }

        const registers = this.registers;

        if (width === pmX86Long) {
            registers[operand] = value;
        } else if (width === pmX86Word) {
            registers[operand] = (registers[operand] & ~pmX86WordMask) | (value & pmX86WordMask);
        } else if (operand >= pmX86LowRegisters) {
            const low = operand - pmX86LowRegisters;

            registers[low] =
                (registers[low] & ~(pmX86ByteMask << pmX86Byte)) |
                ((value & pmX86ByteMask) << pmX86Byte);
        } else {
            registers[operand] = (registers[operand] & ~pmX86ByteMask) | (value & pmX86ByteMask);
        }
    }

    /**
     * Computes an Intel group 1 result, with unsigned carry or borrow
     * independent of JavaScript's signed bitwise representation.
     * @param {number} kind Decoded group or TEST.
     * @param {number} a Left operand.
     * @param {number} b Right operand.
     * @param {number} width Result size in bits.
     */
    arithmetic(kind, a, b, width) {
        const op = pmX86Op;
        const shift = pmX86Long - width;
        const sign = 1 << (width - 1);
        const carry = kind === op.adc || kind === op.sbb ? this.flags & pmX86Carry : 0;
        const mask = ~0 >>> shift;

        let flags = this.flags & ~pmX86Arithmetic;
        let result;

        switch (kind) {
            case op.or:
                result = a | b;

                break;

            case op.xor:
                result = a ^ b;

                break;

            case op.test:

            case op.and:
                result = a & b;

                break;

            case op.add:

            case op.adc:
                result = a + b + carry;
                flags |= (a ^ b ^ result) & pmX86Auxiliary;

                if ((a >>> pmX86Unsigned) + ((b & mask) >>> pmX86Unsigned) + carry > mask) {
                    flags |= pmX86Carry;
                }

                if (~(a ^ b) & (a ^ result) & sign) {
                    flags |= pmX86Overflow;
                }

                break;

            default:
                result = a - b - carry;
                flags |= (a ^ b ^ result) & pmX86Auxiliary;

                if (a >>> pmX86Unsigned < ((b & mask) >>> pmX86Unsigned) + carry) {
                    flags |= pmX86Carry;
                }

                if ((a ^ b) & (a ^ result) & sign) {
                    flags |= pmX86Overflow;
                }

                break;
        }

        result = (result << shift) >>> shift;
        this.flags = flags | pmX86Status(result, sign);

        return result;
    }

    /**
     * Applies a dword shift or rotate. A masked count of zero leaves
     * both flags and destination intact.
     * @param {number} kind Shift operation.
     * @param {number} value Original low dword.
     * @param {number} high High source for SHRD.
     * @param {number} count Effective shift count.
     */
    shift(kind, value, high, count) {
        const op = pmX86Op;

        count &= pmX86ShiftMask;

        if (!count) {
            return value;
        }

        let result;
        let carry;
        let overflow;

        if (kind === op.rotateLeft || kind === op.rotateRight) {
            if (kind === op.rotateLeft) {
                result = (value << count) | (value >>> (pmX86Long - count));
                carry = result & pmX86Carry;
                overflow = (result >>> pmX86SignShift) ^ carry;
            } else {
                result = (value >>> count) | (value << (pmX86Long - count));
                carry = result >>> pmX86SignShift;
                overflow = ((result << pmX86SingleShift) ^ result) >>> pmX86SignShift;
            }

            this.flags &= ~(pmX86Carry | pmX86Overflow);
        } else {
            if (kind === op.shiftLeft || kind === op.shiftDoubleLeft) {
                result = value << count;

                if (kind === op.shiftDoubleLeft) {
                    result |= high >>> (pmX86Long - count);
                }

                carry = (value >>> (pmX86Long - count)) & pmX86Carry;
                overflow = (result >>> pmX86SignShift) ^ carry;
            } else {
                result = kind === op.shiftSigned ? value >> count : value >>> count;
                carry = (value >>> (count - 1)) & pmX86Carry;

                if (kind === op.shiftDouble) {
                    result |= high << (pmX86Long - count);
                }

                //match Unicorn's previous-to-final sign transition for multi-bit shifts
                const previous =
                    count === pmX86SingleShift || kind === op.shiftSigned
                        ? value
                        : (result << pmX86SingleShift) | carry;

                overflow = (previous ^ result) >>> pmX86SignShift;
            }

            this.flags = (this.flags & ~pmX86Arithmetic) | pmX86Status(result, pmX86SignBit);
        }

        this.flags |= carry | (overflow ? pmX86Overflow : 0);

        return result;
    }

    /**
     * Multiplies two signed dwords. Splitting the high half into 16-bit
     * products retains every integer bit even above Number's precision.
     * @param {number} left First signed dword.
     * @param {number} right Second signed dword.
     * @param {boolean} wide Whether EDX receives the high half.
     */
    multiply(left, right, wide) {
        const a = left & pmX86WordMask;
        const b = right & pmX86WordMask;
        const c = left >> pmX86Word;
        const d = right >> pmX86Word;
        const radix = 1 << pmX86Word;
        const low = Math.imul(left, right);
        const middle = a * d + b * c + ((a * b) >>> pmX86Word);
        const high = c * d + Math.floor(middle / radix);

        this.flags = (this.flags & ~pmX86Arithmetic) | pmX86Status(low, pmX86SignBit);

        if (high !== low >> pmX86SignShift) {
            this.flags |= pmX86Carry | pmX86Overflow;
        }

        if (wide) {
            this.registers[pmX86Reg.dx] = high;
        }

        return low;
    }

    /**
     * Divides EDX:EAX exactly, declining divide-by-zero or overflow before
     * any register update so Unicorn can deliver the original exception.
     * @param {number} divisor Guest dword.
     * @param {boolean} signed Whether to apply IDIV semantics.
     */
    divide(divisor, signed) {
        if (!divisor) {
            return false;
        }

        const ax = this.registers[pmX86Reg.ax];
        const dx = this.registers[pmX86Reg.dx];
        const high = BigInt(signed ? dx : dx >>> pmX86Unsigned);
        const input = (high << BigInt(pmX86Long)) | BigInt(ax >>> pmX86Unsigned);
        const denominator = BigInt(signed ? divisor : divisor >>> pmX86Unsigned);
        const quotient = input / denominator;
        const narrowed = signed
            ? BigInt.asIntN(pmX86Long, quotient)
            : BigInt.asUintN(pmX86Long, quotient);

        if (narrowed !== quotient) {
            return false;
        }

        this.registers[pmX86Reg.ax] = Number(quotient);
        this.registers[pmX86Reg.dx] = Number(input % denominator);

        return true;
    }

    /**
     * Copies a run of forward REP MOVS elements within two checked pages.
     * Stop at either page edge or at the remaining block budget. An overlap
     * that would reuse newly written bytes needs the scalar copy order.
     * @param {PMX86Instruction} ins Decoded repeated MOVS.
     * @param {number} limit Available translation blocks.
     * @returns {number} Blocks copied, or zero to try a single element.
     */
    copyString(ins, limit) {
        const scalar = 0; // Retry using normal instruction dispatch.
        const singleElement = 1;
        const reg = pmX86Reg;
        const registers = this.registers;
        const source = registers[reg.si] >>> pmX86Unsigned;
        const target = registers[reg.di] >>> pmX86Unsigned;
        const width = ins.width / pmX86Byte;
        const count = Math.min(
            registers[reg.cx] >>> pmX86Unsigned,
            limit,
            Math.floor((pmX86PageSize - (source & pmX86PageMask)) / width),
            Math.floor((pmX86PageSize - (target & pmX86PageMask)) / width),
        );
        const size = count * width;

        if (
            count <= singleElement ||
            this.flags & pmX86Direction ||
            (target > source && target < source + size)
        ) {
            return scalar;
        }

        const from = this.memory(source, ins.width, false);
        const to = this.memory(target, ins.width, true);

        if (from === pmX86Missing || to === pmX86Missing) {
            return scalar;
        }

        this.bytes.copyWithin(to, from, from + size);

        registers[reg.si] += size;
        registers[reg.di] += size;
        registers[reg.cx] -= count;

        //the pinned engine checks ECX once more before advancing EIP
        return count;
    }

    /**
     * Performs one MOVS element. Bounding REP by the same block counter
     * as a guest loop permits interrupts and faults between elements.
     * @param {PMX86Instruction} ins Decoded MOVS.
     */
    moveString(ins) {
        const reg = pmX86Reg;
        const registers = this.registers;

        if (ins.repeat && !registers[reg.cx]) {
            this.pc = ins.next;

            return true;
        }

        const source = this.memory(registers[reg.si] >>> pmX86Unsigned, ins.width, false);
        const target = this.memory(registers[reg.di] >>> pmX86Unsigned, ins.width, true);

        if (source === pmX86Missing || target === pmX86Missing) {
            return false;
        }

        const step = ins.width / pmX86Byte;
        const delta = this.flags & pmX86Direction ? -step : step;

        this.write(reg.memory, ins.width, target, this.read(reg.memory, ins.width, source));

        registers[reg.si] += delta;
        registers[reg.di] += delta;

        if (ins.repeat) {
            registers[reg.cx]--;
        } else {
            this.pc = ins.next;
        }

        return true;
    }

    /**
     * Accepts an ES reload only when both the live selector and the
     * descriptor still denote PM Anywhere's flat, writable data segment.
     * Delegate every change of segment or descriptor to Unicorn.
     */
    sameExtra(selector) {
        const baseOffset = 8; // uc_x86_mmr.base is a padded 64-bit field.
        const limitOffset = 16; // uc_x86_mmr.limit is a 32-bit inclusive limit.
        const descriptorSize = 8;
        const flatLow = 0x0000ffff; // Base zero and full low limit.
        const flatHigh = 0x00cf9300; // Present, accessed, 32-bit RW, page granularity.

        if (selector !== pmX86DataSelector) {
            return false;
        }

        const scratch = this.cpu.pmTransfer();

        if (
            this.cpu._uc_reg_read(this.handle, pmX86DescriptorTable, scratch.byteOffset) !== pmX86OK
        ) {
            return false;
        }

        const record = new DataView(scratch.buffer, scratch.byteOffset, scratch.byteLength);
        const base = Number(record.getBigUint64(baseOffset, true));
        const limit = record.getUint32(limitOffset, true);

        if (selector + descriptorSize > limit + 1 || base >= pmX86PageCount * pmX86PageSize) {
            return false;
        }

        const at = this.memory(base + selector, descriptorSize * pmX86Byte, false);

        return (
            at !== pmX86Missing &&
            this.data.getUint32(at, true) === flatLow &&
            this.data.getUint32(at + Uint32Array.BYTES_PER_ELEMENT, true) === flatHigh
        );
    }

    /**
     * Checks every memory access before changing registers or writing the
     * result. A failed instruction can be retried verbatim by Unicorn.
     * @param {PMX86Instruction} ins Validated flat instruction.
     * @returns {boolean} Whether this instruction completed.
     */
    execute(ins) {
        const op = pmX86Op;
        const reg = pmX86Reg;
        const registers = this.registers;
        const kind = ins.op;
        const dst = ins.dst;
        const src = ins.src;
        const width = ins.width;
        const stackBytes = Uint32Array.BYTES_PER_ELEMENT;

        let at = pmX86Missing;

        if (dst === reg.memory || src === reg.memory) {
            const address =
                (registers[ins.base] + (registers[ins.index] << ins.scale) + ins.displacement) >>>
                pmX86Unsigned;

            if (kind === op.address) {
                this.write(dst, width, at, address);

                this.pc = ins.next;

                return true;
            }

            const write =
                dst === reg.memory &&
                kind !== op.cmp &&
                kind !== op.test &&
                kind !== op.push &&
                kind !== op.call &&
                kind !== op.jump &&
                kind !== op.multiplyWide &&
                kind !== op.divide &&
                kind !== op.divideSigned;

            at = this.memory(address, ins.sourceWidth, write);

            if (at === pmX86Missing) {
                return false;
            }
        }

        let next = ins.next;

        if (kind === op.move) {
            this.write(dst, width, at, this.read(src, width, at, ins.immediate));
        } else if (kind <= op.test) {
            const a = this.read(dst, width, at);
            const b = this.read(src, width, at, ins.immediate);
            const result = this.arithmetic(kind, a, b, width);

            if (kind !== op.cmp && kind !== op.test) {
                this.write(dst, width, at, result);
            }
        } else {
            switch (kind) {
                case op.branch:
                    if (pmX86Condition(ins.condition, this.flags)) {
                        ins.balance++;

                        next = ins.immediate;
                    } else {
                        ins.balance--;
                    }

                    break;

                case op.jump:
                    next = this.read(dst, width, at, ins.immediate) >>> pmX86Unsigned;

                    break;

                case op.call:

                case op.push: {
                    const sp = (registers[reg.sp] - stackBytes) >>> pmX86Unsigned;
                    const offset = this.memory(sp, pmX86Long, true);

                    if (offset === pmX86Missing) {
                        return false;
                    }

                    const value = this.read(dst, width, at, ins.immediate);

                    this.data.setInt32(offset, kind === op.call ? next : value, true);

                    registers[reg.sp] = sp;

                    if (kind === op.call) {
                        next = value >>> pmX86Unsigned;
                    }

                    break;
                }

                case op.pop:

                case op.restoreExtra:

                case op.ret: {
                    const offset = this.memory(
                        registers[reg.sp] >>> pmX86Unsigned,
                        pmX86Long,
                        false,
                    );

                    if (offset === pmX86Missing) {
                        return false;
                    }

                    const value = this.data.getInt32(offset, true);

                    if (kind === op.restoreExtra && !this.sameExtra(value & pmX86WordMask)) {
                        return false;
                    }

                    registers[reg.sp] += stackBytes + ins.immediate;

                    if (kind === op.ret) {
                        next = value >>> pmX86Unsigned;
                    } else if (kind === op.pop) {
                        registers[dst] = value;
                    }

                    break;
                }

                case op.setExtra:
                    if (!this.sameExtra(this.read(src, pmX86Word, at))) {
                        return false;
                    }

                    break;

                case op.extend: {
                    const value = this.read(src, ins.sourceWidth, at);
                    const shift = pmX86Long - ins.sourceWidth;

                    this.write(dst, width, at, ins.signed ? (value << shift) >> shift : value);
                    break;
                }

                case op.inc:

                case op.dec: {
                    const carry = this.flags & pmX86Carry;
                    const change = kind === op.inc ? op.add : op.sub;
                    const result = this.arithmetic(change, this.read(dst, width, at), 1, width);

                    this.flags = (this.flags & ~pmX86Carry) | carry;

                    this.write(dst, width, at, result);
                    break;
                }

                case op.not:

                case op.neg: {
                    const value = this.read(dst, width, at);
                    const result =
                        kind === op.not ? ~value : this.arithmetic(op.sub, 0, value, width);

                    this.write(dst, width, at, result);
                    break;
                }

                case op.exchange: {
                    const value = this.read(dst, width, at);

                    this.write(dst, width, at, this.read(src, width, at));
                    this.write(src, width, at, value);
                    break;
                }

                case op.set:
                    this.write(dst, width, at, Number(pmX86Condition(ins.condition, this.flags)));
                    break;

                case op.signHigh:
                    registers[reg.dx] = registers[reg.ax] >> pmX86SignShift;

                    break;

                case op.multiply: {
                    const left = this.read(src, width, at);
                    const right = ins.factor ? ins.immediate : registers[dst];

                    registers[dst] = this.multiply(left, right, false);

                    break;
                }

                case op.multiplyWide:
                    registers[reg.ax] = this.multiply(
                        registers[reg.ax],
                        this.read(dst, width, at),
                        true,
                    );

                    break;

                case op.divide:

                case op.divideSigned:
                    if (!this.divide(this.read(dst, width, at), kind === op.divideSigned)) {
                        return false;
                    }

                    break;

                case op.shiftDoubleLeft:

                case op.shiftDouble:

                case op.rotateLeft:

                case op.rotateRight:

                case op.shiftLeft:

                case op.shiftRight:

                case op.shiftSigned: {
                    const value = this.read(dst, width, at);
                    const source = this.read(src, width, at, ins.immediate);
                    const pair = kind === op.shiftDouble || kind === op.shiftDoubleLeft;
                    const count = pair ? ins.immediate : source;

                    this.write(dst, width, at, this.shift(kind, value, source, count));
                    break;
                }

                case op.moveString:
                    return this.moveString(ins);

                case op.nop:
                    break;

                default:
                    return false;
            }
        }

        this.pc = next;

        return true;
    }

    /** Compiles a hot block if this browser permits bounded Wasm generation. */
    compile(cached, pc, ins) {
        this.allowance--;

        try {
            ins.trace = pmWasmCompile(this, cached, pc);

            if (ins.trace) {
                this.compiled++;
            }
        } catch (error) {
            if (!(error instanceof WebAssembly.CompileError)) {
                throw error;
            }

            this.compiled = pmWasmPaths;
        }
    }

    /**
     * Runs at most the requested number of bounded blocks. A partial
     * block also consumes one unit when an instruction needs Unicorn.
     * @param {number} budget Remaining Unicorn block allowance.
     * @returns {number} Number of blocks consumed including a partial one.
     */
    executeBlocks(budget) {
        const op = pmX86Op;

        let spent = 0;
        let page = pmX86Missing;
        let cached;
        let left = 0;

        while (left || spent < budget) {
            const pc = this.pc;
            const current = pc >>> pmX86PageShift;

            if (current !== page) {
                page = current;
                cached = this.fetch(page);

                if (!cached) {
                    break;
                }
            }

            const ins = cached.instructions[pc & pmX86PageMask] || this.decode(cached, pc);

            if (!left && ins.op === op.moveString && ins.repeat) {
                const copied = this.copyString(ins, budget - spent);

                if (copied) {
                    spent += copied;

                    continue;
                }
            }

            if (!left && ins.op !== op.native) {
                if (ins.trace) {
                    this.registers[pmWasmFlags] = this.flags;

                    const result = ins.trace(budget - spent);
                    const retry = result < 0;

                    spent = budget - (retry ? ~result : result);
                    this.pc = this.registers[pmWasmPC] >>> pmX86Unsigned;
                    this.flags = this.registers[pmWasmFlags];

                    if (retry || !this.pc) {
                        break;
                    }

                    continue;
                }

                if (this.allowance && this.compiled < pmWasmPaths && ins.visits < pmWasmHot) {
                    ins.visits++;

                    if (ins.visits === pmWasmHot) {
                        this.compile(cached, pc, ins);
                    }
                }
            }

            if (ins.op === op.native || !this.execute(ins)) {
                break;
            }

            if (!left) {
                spent++;

                left = pmX86BlockLimit;
            }

            if ((ins.op >= op.call && ins.op <= op.ret) || ins.repeat || !this.pc) {
                left = 0;

                if (!this.pc) {
                    break;
                }
            } else {
                left--;
            }
        }

        return spent;
    }

    /**
     * Copies registers only for a flat, non-debugging context. Nested
     * callbacks and segmented code continue to use the original engine.
     */
    begin() {
        const cpu = this.cpu;
        const handle = this.handle;

        this.flags = cpu.pmReadRegister(handle, pmX86FlagsID);

        if (
            this.flags & (pmX86Trap | pmX86Virtual) ||
            cpu.pmReadRegister(handle, pmX86CS) !== pmX86CodeSelector ||
            cpu.pmReadRegister(handle, pmX86SS) !== pmX86DataSelector ||
            cpu.pmReadRegister(handle, pmX86DS) !== pmX86DataSelector ||
            cpu.pmReadRegister(handle, pmX86ES) !== pmX86DataSelector
        ) {
            return false;
        }

        for (let i = 0; i < pmX86Registers.length; i++) {
            this.registers[i] = cpu.pmReadRegister(handle, pmX86Registers[i]);
        }

        return true;
    }

    /** Commits the guest registers and data owned only within this turn. */
    commit() {
        const cpu = this.cpu;
        const handle = this.handle;

        this.flush();

        for (let i = 0; i < pmX86Registers.length; i++) {
            if (cpu.pmWriteRegister(handle, pmX86Registers[i], this.registers[i]) !== pmX86OK) {
                throw Error('Could not commit a guest register');
            }
        }

        if (
            cpu.pmWriteRegister(handle, pmX86FlagsID, this.flags) !== pmX86OK ||
            cpu.pmWriteRegister(handle, pmX86PC, this.pc) !== pmX86OK
        ) {
            throw Error('Could not commit guest status');
        }
    }

    /**
     * Executes a bounded CPU turn. A verified one-byte INT3 reports the same
     * exception and return address as Unicorn. Unrecognized instructions,
     * x87, I/O and faults resume on the owning engine. Consecutive misses
     * return the remaining budget to Unicorn to avoid bridge traffic.
     * @param {number} entry Guest EIP at the start of the turn.
     * @param {number} budget Number of bounded translation blocks.
     */
    run(entry, budget) {
        const cpu = this.cpu;
        const handle = this.handle;
        const retryBlocks = 1;
        const consecutiveMisses = 2;

        let misses = 0;

        this.pc = entry;
        this.allowance = pmWasmCompilesPerTurn;

        while (budget > 0) {
            if (this.begin()) {
                const spent = this.executeBlocks(budget);

                if (spent < budget && this.pc) {
                    const page = this.code.get(this.pc >>> pmX86PageShift);

                    if (page?.source.getUint8(this.pc & pmX86PageMask) === pmX86Breakpoint) {
                        this.pc++;

                        this.commit();

                        return cpu.ERR_EXCEPTION;
                    }
                }

                if (spent) {
                    this.commit();

                    misses = 0;

                    budget -= spent;

                    if (!budget || !this.pc) {
                        return pmX86OK;
                    }
                } else {
                    this.flush();
                    misses++;
                }
            } else {
                misses = consecutiveMisses;
            }

            const count = misses >= consecutiveMisses ? budget : retryBlocks;
            const status = cpu._uc_emu_start(
                handle,
                BigInt(this.pc),
                pmX86NoEnd,
                pmX86NoTimeout,
                count,
            );

            budget -= count;

            if (status !== pmX86OK || !budget) {
                return status;
            }

            this.pc = cpu.pmReadRegister(handle, pmX86PC);

            if (!this.pc) {
                break;
            }
        }

        return pmX86OK;
    }
}

/**
 * Tracks mappings for one Unicorn module. Create the page cache only
 * when the guest starts doing interactive software rendering.
 * @param {object} cpu A fresh CPU module for this session.
 */
function pmTrackX86(cpu) {
    const contexts = new Map();

    /**
     * Associates a successful map or unmap with its parent CPU.
     * @param {number} handle Engine in this module.
     * @param {number} address Guest base.
     * @param {number} length Mapping length.
     * @param {number} flags Access bits, or zero on removal.
     */
    cpu.pmMapX86 = (handle, address, length, flags) => {
        if (!contexts.has(handle)) {
            contexts.set(handle, { permissions: new Uint8Array(pmX86PageCount) });
        }

        const context = contexts.get(handle);

        if (context.engine) {
            context.engine.map(address, length, flags);
        } else {
            const first = address >>> pmX86PageShift;

            context.permissions.fill(flags, first, first + length / pmX86PageSize);
        }
    };

    /** Discards the decoded pages associated with a closed engine. */
    cpu.pmCloseX86 = (handle) => contexts.delete(handle);

    /** Invalidates instructions that overlap a successful host write. */
    cpu.pmChangeX86 = (handle, address, size) =>
        contexts.get(handle)?.engine?.changed(address, size);

    /**
     * Uses the same engine and page permissions throughout a single LX
     * process. No other PM session can observe this context.
     * @param {number} handle Owning engine.
     * @param {number} entry EIP of the first instruction.
     * @param {number} count Bounded blocks.
     */
    cpu.pmRunX86 = (handle, entry, count) => {
        const context = contexts.get(handle);

        if (!context.engine) {
            context.engine = new PMX86(cpu, handle);
            context.engine.permissions = context.permissions;
        }

        return context.engine.run(entry, count);
    };
}
