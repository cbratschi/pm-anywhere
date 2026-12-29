// Embedded in the pinned loader, once per isolated CPU module.
// Unicorn still checks every address and register.
const transferSize = 65536;

let transferPointer = 0;
let transferView;

/**
 * Allocates a reusable 64 KiB transfer buffer in CPU memory.
 * @returns {number} Byte offset in the current CPU module.
 */
function transferBuffer() {
    if (!transferPointer) {
        transferPointer = Module._malloc(transferSize);

        if (!transferPointer) {
            throw Error('Could not allocate the CPU transfer buffer');
        }
    }

    return transferPointer;
}

/**
 * Returns a shared CPU heap view for one synchronous Go copy. Heap growth
 * detaches the previous view, so bind the replacement before the next copy.
 * @returns {Uint8Array} Scratch space owned by this CPU module.
 */
Module.pmTransfer = () => {
    const pointer = transferBuffer();

    if (transferView?.buffer !== HEAPU8.buffer) {
        transferView = HEAPU8.subarray(pointer, pointer + transferSize);
    }

    return transferView;
};

// The Wasm backend may recycle unmapped pages with their old contents.
// Initialize the guest mapping before any OS/2 code can read it.
/**
 * Zeroes a newly mapped range in bounded chunks.
 */
Module.pmClear = (handle, address, length) => {
    const pointer = transferBuffer();

    HEAPU8.fill(0, pointer, pointer + Math.min(length, transferSize));

    for (let offset = 0; offset < length; offset += transferSize) {
        const size = Math.min(length - offset, transferSize);
        const result = Module._uc_mem_write(
            handle,
            BigInt(address + offset),
            pointer,
            BigInt(size),
        );

        if (result) {
            return result;
        }
    }

    return 0;
};

/**
 * Checks each transfer before calling Unicorn with the shared scratch buffer.
 * @param {Function} operation Checked Unicorn memory read or write.
 * @param {number} handle Active CPU instance.
 * @param {number} address Guest byte address.
 * @param {number} size Bytes requested by Go.
 * @returns {number} Unicorn status code.
 */
function transferMemory(operation, handle, address, size) {
    if (!Number.isInteger(size) || size < 0 || size > transferSize) {
        throw RangeError('Invalid CPU transfer size');
    }

    return operation(handle, BigInt(address), transferBuffer(), BigInt(size));
}

/**
 * Copies guest memory into the shared buffer for the next synchronous Go read.
 */
Module.pmRead = (handle, address, size) =>
    transferMemory(Module._uc_mem_read, handle, address, size);

/**
 * Copies only the initialized prefix of the shared buffer into guest memory.
 */
Module.pmWrite = (handle, address, size) =>
    transferMemory(Module._uc_mem_write, handle, address, size);

/**
 * Reads a guest register through the shared transfer buffer.
 */
Module.pmReadRegister = (handle, id) => {
    const pointer = transferBuffer();

    // Segment registers only write the low 16 bits.
    HEAPU32[pointer >>> 2] = 0;

    const result = Module._uc_reg_read(handle, id, pointer);

    if (result) {
        throw Error(Module.strerror(result));
    }

    return HEAPU32[pointer >>> 2];
};

/**
 * Writes a guest register through the shared transfer buffer.
 */
Module.pmWriteRegister = (handle, id, value) => {
    const pointer = transferBuffer();

    HEAPU32[pointer >>> 2] = value;

    return Module._uc_reg_write(handle, id, pointer);
};

/**
 * Runs one turn with the original instruction allowance, expressed by Go in
 * units of 16 instructions. A cached module without the accounting export
 * keeps its conservative limit of one translated block per unit.
 * @param {number} handle Active Unicorn engine.
 * @param {bigint} start Initial x86 instruction pointer.
 * @param {bigint} end Stop address, or zero for the next trap.
 * @param {bigint} timeout Unicorn timeout in microseconds.
 * @param {number} units Whole 16-instruction units available to this call.
 * @returns {number} Unicorn status with EIP at the next unexecuted block.
 */
Module.pmRunInstructions = (handle, start, end, timeout, units) => {
    const instructionsPerUnit = 16; // Shared with limitBlocks and runtime.cpuSlice.
    const maxCounter = 0xffffffff; // Wasm32 size_t. Leave room to charge one rejected block.
    const countDecoded = 1; // Select the private block hook's instruction count.
    const mode = wasmExports.pmInstructions;
    const instructions = units * instructionsPerUnit;

    if (
        !Number.isSafeInteger(units) ||
        units <= 0 ||
        instructions > maxCounter - instructionsPerUnit
    ) {
        throw RangeError('Invalid CPU instruction allowance');
    }

    if (!mode) {
        return Module._uc_emu_start(handle, start, end, timeout, units);
    }

    const previous = mode.value;

    mode.value = countDecoded;

    try {
        return Module._uc_emu_start(handle, start, end, timeout, instructions);
    } finally {
        mode.value = previous;
    }
};
