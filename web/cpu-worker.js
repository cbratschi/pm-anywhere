'use strict';

// A packaged file worker already contains both scripts in its own blob.
if (typeof MUnicorn === 'undefined') {
    const build = self.location.search;

    importScripts('vendor/cpu.js' + build, 'processors.js' + build);
}

/** Runs one isolated, bounded x86 calculation at a time. */
class PMWorkerCPU {
    /**
     * Allocates an independent engine, one context and permanent I/O hooks.
     * @param {object} module Private Unicorn.js instance.
     */
    constructor(module) {
        this.cpu = module;
        this.engine = new module.Unicorn(module.ARCH_X86, module.MODE_32);
        this.handle = module.getValue(this.engine.handle_ptr, '*');
        this.context = this.engine.context_alloc();

        this.engine.context_save(this.context);
        this.hooks();
    }

    /**
     * Records the first absent address for a fresh owner snapshot. Reject
     * port accesses before their results can escape this worker. The callback
     * table belongs to the private module and dies with the worker.
     */
    hooks() {
        const pointerBytes = Uint32Array.BYTES_PER_ELEMENT;
        const argumentOffset = 2 * pointerBytes; // Align the Emscripten variadic argument.
        const bytes = 2 * argumentOffset;
        const noOpcode = 0; // Only instruction hooks consume the optional opcode.
        const noUserData = 0; // The closures own their state.
        const discardedInput = 0; // Port I/O forces replay on the process CPU.
        const allFrom = 1n; // Reversed bounds select all instruction addresses.
        const allTo = 0n;
        const cpu = this.cpu;
        const buffer = cpu._malloc(bytes);

        if (!buffer) {
            throw Error('Cannot allocate worker hook arguments');
        }

        /**
         * Installs a typed hook for the pinned Wasm32 ABI.
         * @param {number} kind Unicorn hook mask.
         * @param {string} signature Emscripten callback signature.
         * @param {Function} callback Private hook.
         * @param {number} instruction Optional IN or OUT opcode ID.
         */
        const add = (kind, signature, callback, instruction = noOpcode) => {
            const slot = cpu.addFunction(callback, signature);
            const argument = buffer + argumentOffset;

            cpu.setValue(argument, instruction, 'i32');

            const rc = cpu._uc_hook_add(
                this.handle,
                buffer,
                kind,
                slot,
                noUserData,
                allFrom,
                allTo,
                argument,
            );

            if (rc !== cpu.ERR_OK) {
                throw Error(cpu.strerror(rc));
            }
        };
        /** Records the first missing page and stops this replica. */
        const missing = (_, type, address) => {
            this.missing ??= Number(address);

            return false;
        };
        /** Marks an input for replay without consulting a device. */
        const input = () => {
            this.device = true;

            return discardedInput;
        };
        /** Leaves the output effect for the process CPU to perform once. */
        const output = () => {
            this.device = true;
        };

        try {
            add(cpu.HOOK_MEM_UNMAPPED, 'iiijiji', missing);
            add(cpu.HOOK_INSN, 'iiiii', input, cpu.X86_INS_IN);
            add(cpu.HOOK_INSN, 'viiiii', output, cpu.X86_INS_OUT);
        } finally {
            cpu._free(buffer);
        }
    }

    /**
     * Maps exactly the snapshot supplied by the owner, then discards it.
     * Even a page fault retries from the beginning of the same CPU turn.
     * @param {object} job Saved x86 state, CPU allowance and page list.
     * @returns {object} Uncommitted result or a request for serial replay.
     */
    run(job) {
        const mapped = [];

        try {
            for (const page of job.pages) {
                const { base, bytes, permissions } = page;

                this.engine.mem_map(base, bytes.length, permissions);
                mapped.push(page);
                this.cpu.pmTransfer().set(bytes);

                if (this.cpu.pmWrite(this.handle, base, bytes.length) !== this.cpu.ERR_OK) {
                    return { ok: false };
                }
            }

            return this.execute(job);
        } finally {
            for (const page of mapped) {
                this.engine.mem_unmap(page.base, page.bytes.length);
            }
        }
    }

    /**
     * Stops before dispatching any host import. Timing covers just the x86
     * engine call, expressed relative to the browser's common time origin.
     * @param {object} job Owner-validated CPU request.
     * @returns {object} Candidate x86 context and writable pages in input order.
     */
    execute(job) {
        const codeSelector = 8; // First non-null entry in PM Anywhere's GDT.
        const untilTrap = 0n;
        const noTimeout = 0n; // The owner supplies a bounded CPU allowance.
        const breakpointBytes = 1; // INT3.
        const { cpu, engine, handle, context } = this;

        this.missing = null;
        this.device = false;

        pmCPUState(cpu, context).set(job.state);
        engine.context_restore(context);

        if (cpu.pmReadRegister(handle, cpu.X86_REG_CS) !== codeSelector) {
            return { ok: false };
        }

        const entry = cpu.pmReadRegister(handle, cpu.X86_REG_EIP);
        const start = performance.timeOrigin + performance.now();
        const emulate = cpu.pmRunInstructions ?? cpu._uc_emu_start;
        const status = emulate(handle, BigInt(entry), untilTrap, noTimeout, job.count);
        const end = performance.timeOrigin + performance.now();

        if (this.device) {
            return { ok: false };
        }

        if (this.missing !== null) {
            return { missing: this.missing };
        }

        const trap = status === cpu.ERR_EXCEPTION;

        if (status !== cpu.ERR_OK && !trap) {
            return { ok: false };
        }

        let pc = cpu.pmReadRegister(handle, cpu.X86_REG_EIP);

        if (trap) {
            pc -= breakpointBytes;

            if (cpu.pmWriteRegister(handle, cpu.X86_REG_EIP, pc) !== cpu.ERR_OK) {
                return { ok: false };
            }
        }

        const stack = cpu.pmReadRegister(handle, cpu.X86_REG_ESP);
        const pages = [];

        for (const { base, permissions, bytes } of job.pages) {
            if (permissions & cpu.PROT_WRITE) {
                if (cpu.pmRead(handle, base, bytes.length) !== cpu.ERR_OK) {
                    return { ok: false };
                }

                bytes.set(cpu.pmTransfer().subarray(0, bytes.length));

                pages.push(bytes);
            } else {
                pages.push(null);
            }
        }

        engine.context_save(context);

        const state = pmCPUState(cpu, context).slice();

        return { ok: true, pc, stack, trap, pages, state, start, end };
    }
}

let processor;

/**
 * Initializes the worker from compiled code, then returns only disposable
 * buffers. If a Wasm call throws, never reuse that engine.
 * @param {MessageEvent} event Bounded CPU job from this worker's owner.
 */
async function runProcessor(event) {
    try {
        if (!processor) {
            const { module } = event.data;
            const cpu = await MUnicorn({
                /** Instantiates a private heap from the shared compiled module. */
                instantiateWasm(imports, receive) {
                    receive(new WebAssembly.Instance(module, imports), module);
                },
            });

            processor = new PMWorkerCPU(cpu);
        }

        const result = processor.run(event.data);
        const transfer = result.ok
            ? [result.state.buffer, ...result.pages.filter(Boolean).map((page) => page.buffer)]
            : [];

        postMessage(result, transfer);
    } catch {
        processor = null;

        postMessage({ ok: false });
    }
}

self.onmessage = runProcessor;
