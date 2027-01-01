'use strict';

/**
 * Instantiates the Go runtime with typed imports for its busiest CPU operations.
 * A desktop session or compiler worker can replace its CPU after a fault, so
 * resolve the current engine at the call site. Only the Go memory belongs to
 * this binding. Neither heap view survives a transfer or memory growth.
 * @param {Go} go Fresh Go runtime for one guest environment.
 * @param {WebAssembly.Module|BufferSource} source Compiled module or its bytes.
 * @returns {Promise<WebAssembly.Instance>} Instance ready to pass to go.run.
 */
async function instantiatePM(go, source) {
    const success = 0; // Unicorn UC_ERR_OK.

    let memory;

    /**
     * Resolves a Wasm i32 pointer as an unsigned offset in this instance.
     * @param {number} pointer Address of the live Go slice.
     * @param {number} size Requested bytes, bounded by the CPU scratch buffer.
     * @returns {Uint8Array} View valid only for this synchronous transfer.
     */
    function goBytes(pointer, size) {
        const unsignedShift = 0; // Preserve every address bit, including bit 31.

        return new Uint8Array(memory.buffer, pointer >>> unsignedShift, size);
    }

    /**
     * Reads mapped x86 memory without committing stale scratch bytes on error.
     * @param {number} handle Unicorn engine.
     * @param {bigint} address Guest virtual address.
     * @param {number} pointer Destination in the Go heap.
     * @param {number} size Bytes to copy.
     * @returns {number} Unicorn status.
     */
    function readMemory(handle, address, pointer, size) {
        const cpu = globalThis.pmCPU;
        const status = cpu.pmRead(handle, address, size);

        if (status === success) {
            goBytes(pointer, size).set(cpu.pmTransfer().subarray(0, size));
        }

        return status;
    }

    /**
     * Copies the current Go slice into the CPU scratch buffer before writing.
     * @param {number} handle Unicorn engine.
     * @param {bigint} address Guest virtual address.
     * @param {number} pointer Source in the Go heap.
     * @param {number} size Bytes to copy.
     * @returns {number} Unicorn status.
     */
    function writeMemory(handle, address, pointer, size) {
        const cpu = globalThis.pmCPU;

        cpu.pmTransfer().set(goBytes(pointer, size));

        const status = cpu.pmWrite(handle, address, size);

        if (status === success) {
            cpu.pmChangeX86?.(handle, Number(address), size);
        }

        return status;
    }

    const pmcpu = {
        readMemory,
        writeMemory,
        readRegister: (handle, id) => globalThis.pmCPU.pmReadRegister(handle, id),
        writeRegister: (handle, id, value) => globalThis.pmCPU.pmWriteRegister(handle, id, value),

        /** Keeps the video interpreter on its block budget, including Unicorn fallback. */
        run(handle, start, end, timeout, count, video) {
            const cpu = globalThis.pmCPU;

            if (video && cpu.pmRunX86 && !end && !timeout && count > 0) {
                return cpu.pmRunX86(handle, Number(start), count);
            }

            if (!video && cpu.pmRunInstructions) {
                return cpu.pmRunInstructions(handle, start, end, timeout, count);
            }

            return globalThis.pmEmulate(handle, start, end, timeout, count);
        },
    };
    const result = await WebAssembly.instantiate(source, { ...go.importObject, pmcpu });
    const instance = result.instance ?? result;

    memory = instance.exports.mem;

    return instance;
}

if (typeof module !== 'undefined') {
    module.exports = { instantiatePM };
}
