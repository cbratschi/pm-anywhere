'use strict';

// Intel 32-bit programming model. Register numbers in ModR/M order differ
// from Unicorn API register IDs. Internal operands follow the eight GPRs.
const pmX86Reg = {
    ax: 0,
    cx: 1,
    dx: 2,
    bx: 3,
    sp: 4,
    bp: 5,
    si: 6,
    di: 7,
    memory: 8,
    immediate: 9,
    zero: 10,
};

// Widths are in bits. A width also determines which byte of a legacy
// register an encoded value selects.
const pmX86Byte = 8;
const pmX86Word = 16;
const pmX86Long = 32;
const pmX86InstructionLimit = 15; // IA-32 architectural instruction limit in bytes.
const pmX86RegisterMask = 7;
const pmX86ByteMask = 0xff;
const pmX86SingleShift = 1; // D0 and D1 use an implicit one-bit shift.
const pmX86WordMask = 0xffff;
const pmX86Unsigned = 0; // Unsigned right shift retaining every bit.

// The first eight operations follow the Intel group 1 encoding. The rest
// are private decoded operations, never read directly from guest memory.
const pmX86Op = {
    add: 0,
    or: 1,
    adc: 2,
    sbb: 3,
    and: 4,
    sub: 5,
    xor: 6,
    cmp: 7,
    test: 8,
    move: 9,
    extend: 10,
    address: 11,
    inc: 12,
    dec: 13,
    neg: 14,
    not: 15,
    multiply: 16,
    shiftLeft: 17,
    shiftRight: 18,
    shiftSigned: 19,
    rotateLeft: 20,
    rotateRight: 21,
    push: 22,
    pop: 23,
    call: 24,
    jump: 25,
    branch: 26,
    ret: 27,
    set: 28,
    nop: 29,
    exchange: 30,
    native: 31,
    signHigh: 32,
    multiplyWide: 33,
    divide: 34,
    divideSigned: 35,
    moveString: 36,
    shiftDouble: 37,
    shiftDoubleLeft: 38,
    restoreExtra: 39,
    setExtra: 40,
};

// Opcode catalog for the supported IA-32 operand forms. Unknown prefixes,
// x87, I/O, system instructions and other unsupported forms stay in Unicorn.
// No x86 instruction bytes are executed by the browser.
const pmX86Code = {
    pushExtra: 0x06,
    popExtra: 0x07,
    groupEnd: 0x40,
    inc: 0x40,
    dec: 0x48,
    push: 0x50,
    pop: 0x58,
    pushConstant: 0x68,
    multiply: 0x69,
    pushByte: 0x6a,
    multiplyByte: 0x6b,
    word: 0x66,
    branch: 0x70,
    groupByte: 0x80,
    groupLong: 0x81,
    groupShort: 0x83,
    testByte: 0x84,
    test: 0x85,
    exchangeByte: 0x86,
    exchange: 0x87,
    storeByte: 0x88,
    store: 0x89,
    loadByte: 0x8a,
    load: 0x8b,
    readSegment: 0x8c,
    address: 0x8d,
    loadSegment: 0x8e,
    nop: 0x90,
    signHigh: 0x99,
    stringByte: 0xa4,
    stringLong: 0xa5,
    repeatEqual: 0xf3,
    repeatNotEqual: 0xf2,
    loadDirectByte: 0xa0,
    loadDirect: 0xa1,
    storeDirectByte: 0xa2,
    storeDirect: 0xa3,
    testAL: 0xa8,
    testAX: 0xa9,
    byteConstant: 0xb0,
    constant: 0xb8,
    shiftByte: 0xc0,
    shift: 0xc1,
    returnBytes: 0xc2,
    ret: 0xc3,
    storeConstantByte: 0xc6,
    storeConstant: 0xc7,
    shiftOneByte: 0xd0,
    shiftOne: 0xd1,
    shiftCLByte: 0xd2,
    shiftCL: 0xd3,
    call: 0xe8,
    jump: 0xe9,
    jumpShort: 0xeb,
    groupThreeByte: 0xf6,
    groupThree: 0xf7,
    groupFour: 0xfe,
    groupFive: 0xff,
    escape: 0x0f,
};

// Secondary opcodes after the 0F escape.
const pmX86Extended = {
    branch: 0x80,
    set: 0x90,
    multiply: 0xaf,
    shiftDouble: 0xac,
    shiftDoubleLeft: 0xa4,
    unsignedByte: 0xb6,
    unsignedWord: 0xb7,
    signedByte: 0xbe,
    signedWord: 0xbf,
};

// ModR/M extension numbers for Intel groups 2 through 5.
const pmX86Group = {
    rotateLeft: 0,
    rotateRight: 1,
    shiftLeft: 4,
    shiftRight: 5,
    shiftSigned: 7,
    test: 0,
    not: 2,
    neg: 3,
    multiplyWide: 5,
    divide: 6,
    divideSigned: 7,
    inc: 0,
    dec: 1,
    call: 2,
    jump: 4,
    push: 6,
    move: 0,
};

/**
 * Describes one decoded flat 32-bit operation. Each memory operand uses
 * base + index * scale + displacement. Unsupported forms restart at pc.
 */
class PMX86Instruction {
    op = pmX86Op.native;
    dst = pmX86Reg.zero;
    src = pmX86Reg.zero;
    width = pmX86Long;
    sourceWidth = pmX86Long;
    base = pmX86Reg.zero;
    index = pmX86Reg.zero;
    scale = 0;
    displacement = 0;
    immediate = 0;
    condition = 0;
    factor = false; // IMUL has an explicit third operand.
    signed = false; // Sign-extend a MOVSX source.
    repeat = false; // MOVS updates ECX and repeats while nonzero.
    next = 0;
    visits = 0; // Block entry count, capped once the path is hot.
    balance = 0; // Positive values favor the taken successor before compilation.
    trace = null; // Page-local bounded Wasm path.

    /**
     * Decodes at most one instruction from a read-only executable page.
     * @param {DataView} page Snapshot with no executable data from other pages.
     * @param {number} offset Byte index in that page.
     * @param {number} pc Linear address in the guest.
     */
    constructor(page, offset, pc) {
        const op = pmX86Op;
        const code = pmX86Code;
        const reg = pmX86Reg;
        const ext = pmX86Extended;
        const group = pmX86Group;
        const formMask = 7; // Low three bits select the basic ALU operand layout.
        const groupShift = 3;
        const conditionMask = 15; // Four-bit condition codes shared by Jcc and SETcc.
        const conditionGroup = 0xf0;
        const fullWidth = 1; // Opcode bit 0 selects the non-byte variant.
        const reverse = 2; // Opcode bit 1 selects the register destination.
        const accumulator = 4; // ALU forms 4 and 5 have an immediate operand.
        const lastALUForm = 5;
        const scaleShift = 6;
        const addressRegister = 3; // ModR/M.mod = 11b.
        const addressDirect = 0; // No displacement, except the special EBP encoding.
        const addressByte = 1;
        const addressLong = 2;
        const noIndex = reg.sp; // SIB index 100b omits the scaled register.
        const directBase = reg.bp; // mod = 00b and base = 101b means disp32.
        const extra = 0; // ModR/M.reg segment selector codes.
        const data = 3;
        const compactGroup = 0xf8;
        const stackFormEnd = 0x60;
        const loadDirection = 0;

        let at = offset;

        /** Reads one opcode or unsigned operand byte. */
        function byte() {
            return page.getUint8(at++);
        }

        /** Reads the next signed byte for a relative or extended operand. */
        function signed() {
            return page.getInt8(at++);
        }

        /** Reads the next little-endian word. */
        function word() {
            const value = page.getUint16(at, true);

            at += Uint16Array.BYTES_PER_ELEMENT;

            return value;
        }

        /** Reads a signed 32-bit bit pattern from the guest. */
        function long() {
            const value = page.getInt32(at, true);

            at += Int32Array.BYTES_PER_ELEMENT;

            return value;
        }

        let opcode = byte();
        let size = pmX86Long;

        if (opcode === code.word) {
            size = pmX86Word;
            opcode = byte();
        }

        if (opcode === code.repeatEqual || opcode === code.repeatNotEqual) {
            opcode = byte();

            if (opcode !== code.stringByte && opcode !== code.stringLong) {
                return;
            }

            this.repeat = true;
        }

        const width = opcode & fullWidth ? size : pmX86Byte;
        const register = opcode & pmX86RegisterMask;
        const form = opcode & formMask;
        const instruction = this;

        /** Reads an immediate using the selected instruction width. */
        function literal() {
            if (instruction.width === pmX86Byte) {
                return byte();
            }

            return instruction.width === pmX86Word ? word() : long();
        }

        /**
         * Reads ModR/M, optional SIB and displacement. The returned pair
         * contains the opcode extension or register and the r/m operand.
         */
        function operands() {
            const value = byte();
            const mode = value >>> scaleShift;
            const field = (value >>> groupShift) & pmX86RegisterMask;

            let base = value & pmX86RegisterMask;

            if (mode === addressRegister) {
                return [field, base];
            }

            if (base === reg.sp) {
                const sib = byte();
                const index = (sib >>> groupShift) & pmX86RegisterMask;

                if (index !== noIndex) {
                    instruction.index = index;
                    instruction.scale = sib >>> scaleShift;
                }

                base = sib & pmX86RegisterMask;
            }

            if (mode === addressDirect && base === directBase) {
                instruction.displacement = long();
            } else {
                instruction.base = base;

                if (mode === addressByte) {
                    instruction.displacement = signed();
                } else if (mode === addressLong) {
                    instruction.displacement = long();
                }
            }

            return [field, reg.memory];
        }

        /** Assigns a register and an r/m operand in opcode direction. */
        function binary() {
            const [field, rm] = operands();

            instruction.dst = opcode & reverse ? field : rm;
            instruction.src = opcode & reverse ? rm : field;
        }

        this.width = size;

        if (opcode === code.escape) {
            const second = byte();

            if ((second & conditionGroup) === ext.branch && size === pmX86Long) {
                this.op = op.branch;
                this.condition = second & conditionMask;
                this.immediate = long();
            } else if ((second & conditionGroup) === ext.set) {
                this.op = op.set;
                this.condition = second & conditionMask;
                this.width = pmX86Byte;
                this.dst = operands()[1];
            } else if (second === ext.multiply && size === pmX86Long) {
                this.op = op.multiply;
                [this.dst, this.src] = operands();
            } else if (
                second === ext.unsignedByte ||
                second === ext.unsignedWord ||
                second === ext.signedByte ||
                second === ext.signedWord
            ) {
                this.op = op.extend;
                [this.dst, this.src] = operands();
                this.sourceWidth = second & fullWidth ? pmX86Word : pmX86Byte;
                this.signed = second >= ext.signedByte;
            } else if (
                (second === ext.shiftDouble || second === ext.shiftDoubleLeft) &&
                size === pmX86Long
            ) {
                this.op = second === ext.shiftDouble ? op.shiftDouble : op.shiftDoubleLeft;
                [this.src, this.dst] = operands();
                this.immediate = byte();
            }
        } else if (opcode < code.groupEnd && form <= lastALUForm) {
            this.op = opcode >>> groupShift;
            this.width = width;

            if (form < accumulator) {
                binary();
            } else {
                this.dst = reg.ax;
                this.src = reg.immediate;
                this.immediate = literal();
            }
        } else if (opcode >= code.inc && opcode < stackFormEnd && size === pmX86Long) {
            this.op = {
                [code.inc]: op.inc,
                [code.dec]: op.dec,
                [code.push]: op.push,
                [code.pop]: op.pop,
            }[opcode & compactGroup];
            this.dst = register;
        } else if ((opcode & conditionGroup) === code.branch && size === pmX86Long) {
            this.op = op.branch;
            this.condition = opcode & conditionMask;
            this.immediate = signed();
        } else if ((opcode & conditionGroup) === code.byteConstant) {
            this.op = op.move;
            this.width = opcode < code.constant ? pmX86Byte : size;
            this.dst = register;
            this.src = reg.immediate;
            this.immediate = literal();
        } else {
            switch (opcode) {
                case code.pushExtra:
                    if (size === pmX86Long) {
                        this.op = op.push;
                        this.dst = reg.immediate;
                        this.immediate = pmX86DataSelector;
                    }

                    break;

                case code.popExtra:
                    if (size === pmX86Long) {
                        this.op = op.restoreExtra;
                    }

                    break;

                case code.readSegment:

                case code.loadSegment: {
                    const [field, rm] = operands();

                    if (opcode === code.readSegment && (field === data || field === extra)) {
                        this.op = op.move;
                        this.width = rm === reg.memory ? pmX86Word : size;
                        this.dst = rm;
                        this.src = reg.immediate;
                        this.immediate = pmX86DataSelector;
                    } else if (opcode === code.loadSegment && field === extra) {
                        this.op = op.setExtra;
                        this.width = pmX86Word;
                        this.src = rm;
                    }

                    break;
                }

                case code.signHigh:
                    if (size === pmX86Long) {
                        this.op = op.signHigh;
                    }

                    break;

                case code.stringByte:

                case code.stringLong:
                    this.op = op.moveString;
                    this.width = width;

                    break;

                case code.nop:
                    this.op = op.nop;

                    break;

                case code.load:

                case code.loadByte:

                case code.store:

                case code.storeByte:
                    this.op = op.move;
                    this.width = width;

                    binary();
                    break;

                case code.loadDirect:

                case code.loadDirectByte:

                case code.storeDirect:

                case code.storeDirectByte:
                    this.op = op.move;
                    this.width = width;
                    this.displacement = long();
                    this.dst = (opcode & reverse) === loadDirection ? reg.ax : reg.memory;
                    this.src = this.dst === reg.ax ? reg.memory : reg.ax;

                    break;

                case code.storeConstant:

                case code.storeConstantByte: {
                    const [field, rm] = operands();

                    if (field === group.move) {
                        this.op = op.move;
                        this.width = width;
                        this.dst = rm;
                        this.src = reg.immediate;
                        this.immediate = literal();
                    }

                    break;
                }

                case code.address:
                    [this.dst, this.src] = operands();

                    if (this.src === reg.memory) {
                        this.op = op.address;
                    }

                    break;

                case code.test:

                case code.testByte:

                case code.exchange:

                case code.exchangeByte:
                    this.op =
                        opcode === code.test || opcode === code.testByte ? op.test : op.exchange;
                    this.width = width;
                    [this.src, this.dst] = operands();

                    break;

                case code.testAL:

                case code.testAX:
                    this.op = op.test;
                    this.width = width;
                    this.dst = reg.ax;
                    this.src = reg.immediate;
                    this.immediate = literal();

                    break;

                case code.groupByte:

                case code.groupLong:

                case code.groupShort: {
                    [this.op, this.dst] = operands();
                    this.width = width;
                    this.src = reg.immediate;
                    this.immediate = opcode === code.groupShort ? signed() : literal();

                    break;
                }

                case code.groupThree:

                case code.groupThreeByte: {
                    const [field, rm] = operands();

                    this.width = width;
                    this.dst = rm;

                    if (field === group.test) {
                        this.op = op.test;
                        this.src = reg.immediate;
                        this.immediate = literal();
                    } else if (field === group.not || field === group.neg) {
                        this.op = field === group.not ? op.not : op.neg;
                    } else if (width === pmX86Long) {
                        if (field === group.multiplyWide) {
                            this.op = op.multiplyWide;
                        } else if (field === group.divide || field === group.divideSigned) {
                            this.op = field === group.divide ? op.divide : op.divideSigned;
                        }
                    }

                    break;
                }

                case code.groupFour:

                case code.groupFive: {
                    const [field, rm] = operands();

                    this.dst = rm;
                    this.width = width;

                    if (field === group.inc || field === group.dec) {
                        this.op = field === group.inc ? op.inc : op.dec;
                    } else if (width === pmX86Long) {
                        if (field === group.call) {
                            this.op = op.call;
                        } else if (field === group.jump) {
                            this.op = op.jump;
                        } else if (field === group.push) {
                            this.op = op.push;
                        }
                    }

                    break;
                }

                case code.multiply:

                case code.multiplyByte:
                    if (size === pmX86Long) {
                        this.op = op.multiply;
                        this.factor = true;
                        [this.dst, this.src] = operands();
                        this.immediate = opcode === code.multiply ? long() : signed();
                    }

                    break;

                case code.shiftByte:

                case code.shift:

                case code.shiftOneByte:

                case code.shiftOne:

                case code.shiftCLByte:

                case code.shiftCL: {
                    const [field, rm] = operands();

                    if (width !== pmX86Long) {
                        break;
                    }

                    this.op =
                        {
                            [group.shiftLeft]: op.shiftLeft,
                            [group.shiftRight]: op.shiftRight,
                            [group.shiftSigned]: op.shiftSigned,
                            [group.rotateLeft]: op.rotateLeft,
                            [group.rotateRight]: op.rotateRight,
                        }[field] ?? op.native;
                    this.dst = rm;
                    this.src = reg.immediate;

                    if (opcode === code.shift) {
                        this.immediate = byte();
                    } else if (opcode === code.shiftOne) {
                        this.immediate = pmX86SingleShift;
                    } else {
                        this.src = reg.cx;
                    }

                    break;
                }

                case code.pushConstant:

                case code.pushByte:
                    if (size === pmX86Long) {
                        this.op = op.push;
                        this.dst = reg.immediate;
                        this.immediate = opcode === code.pushConstant ? long() : signed();
                    }

                    break;

                case code.call:

                case code.jump:

                case code.jumpShort:
                    if (size === pmX86Long) {
                        this.op = opcode === code.call ? op.call : op.jump;
                        this.dst = reg.immediate;
                        this.immediate = opcode === code.jumpShort ? signed() : long();
                    }

                    break;

                case code.ret:

                case code.returnBytes:
                    if (size === pmX86Long) {
                        this.op = op.ret;
                        this.immediate = opcode === code.ret ? 0 : word();
                    }

                    break;
            }
        }

        if (at - offset > pmX86InstructionLimit) {
            this.op = op.native;
        }

        if (this.op !== op.extend) {
            this.sourceWidth = this.width;
        }

        this.next = pc + at - offset;

        if (
            this.op === op.branch ||
            (this.dst === reg.immediate && (this.op === op.jump || this.op === op.call))
        ) {
            this.immediate = (this.immediate + this.next) >>> pmX86Unsigned;
        }
    }
}
