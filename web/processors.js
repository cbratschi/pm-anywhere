'use strict';

/**
 * Returns just the CPU payload of a saved context in the pinned Unicorn.js
 * Wasm32 ABI. The engine owns the metadata, including its memory pointers.
 * This view is valid only until the next call into that engine.
 * @param {object} module Unicorn.js instance.
 * @param {number} address Context allocated in this engine's heap.
 * @returns {Uint8Array} X86 architectural state without the context header.
 */
function pmCPUState(module, address) {
    //Unicorn 2.1.4 uc_priv.h uses one Wasm32 word per field in uc_context
    //for size, mode, arch, snapshot level, padded bool and two pointers
    const headerWords = 7;
    const sizeIndex = 0;
    const modeIndex = 1;
    const archIndex = 2;
    const snapshotIndex = 3;
    const noSnapshot = 0;
    const x86Bytes = 5548; // CPU-only context in the packaged x86 engine.
    const buffer = module.pmTransfer().buffer;
    const header = new Uint32Array(buffer, address, headerWords);

    if (
        header[sizeIndex] !== x86Bytes ||
        header[modeIndex] !== module.MODE_32 ||
        header[archIndex] !== module.ARCH_X86 ||
        header[snapshotIndex] !== noSnapshot
    ) {
        throw Error('Unsupported Unicorn.js context');
    }

    return new Uint8Array(buffer, address + header.byteLength, x86Bytes);
}

/**
 * Creates isolated x86 workers lazily. Each owns a separate Wasm memory.
 * The desktop works with ordinary HTTP headers and offline blob workers.
 */
class PMProcessorPool {
    slots = [];
    closed = false;
    pending = 0;
    resume = null;

    /**
     * Retains the compiled code and a host factory for per-worker heaps.
     * @param {WebAssembly.Module} module Compiled Unicorn module.
     * @param {Function} create Creates the appropriate worker for this host.
     */
    constructor(module, create) {
        this.module = module;
        this.create = create;
    }

    /**
     * Starts one worker. A failed load is a serial replay, including when
     * a browser or content policy restricts nested workers.
     * @returns {object} Slot with at most one outstanding turn.
     */
    open() {
        const worker = this.create();
        const slot = { worker, reply: null, busy: false };

        worker.onmessage = ({ data }) => this.finish(slot, data);

        /** Handles a failed load locally so the owner can replay the turn. */
        worker.onerror = (event) => {
            event.preventDefault();

            this.fail(slot);
        };

        worker.onmessageerror = () => this.fail(slot);

        return slot;
    }

    /**
     * Transfers a disposable x86 context and page copies to a free worker.
     * @param {number} index Stable worker slot for this turn.
     * @param {number} context Saved process CPU context.
     * @param {number} count Maximum whole units of 16 guest instructions.
     * @param {object[]} pages Validated input snapshots.
     * @returns {boolean} Whether the worker accepted the job.
     */
    run(index, context, count, pages) {
        if (this.closed) {
            return false;
        }

        try {
            const slot = (this.slots[index] ??= this.open());

            if (!slot.worker || slot.busy) {
                return false;
            }

            const state = pmCPUState(globalThis.pmCPU, context).slice();

            slot.worker.postMessage({ module: this.module, state, count, pages }, [state.buffer]);

            slot.reply = null;
            slot.busy = true;

            this.pending++;

            globalThis.pmActivePool = this;

            return true;
        } catch {
            this.close();

            return false;
        }
    }

    /**
     * Completes one outstanding turn and wakes the owner on the final reply.
     * @param {object} slot Slot waiting for this worker.
     * @param {object} result Uncommitted data or a replay request.
     */
    finish(slot, result) {
        if (!slot.busy || this.closed) {
            return;
        }

        slot.reply = result;
        slot.busy = false;

        this.pending--;

        if (!this.pending) {
            this.wake();
        }
    }

    /**
     * Defers the next owner turn until all replicas answer. A lost worker
     * still lets Go recheck its deadline instead of freezing the session.
     * @param {Function} resume Queues one owner event.
     */
    whenReady(resume) {
        const deadlinePoll = 250; // Milliseconds between lost-worker checks.
        const timer = setTimeout(() => this.wake(), deadlinePoll);

        /** Cancels the other wake source before scheduling the owner. */
        this.resume = () => {
            clearTimeout(timer);
            resume();
        };
    }

    /** Resumes the owner once. A deadline check keeps unfinished work attached. */
    wake() {
        if (!this.pending && globalThis.pmActivePool === this) {
            globalThis.pmActivePool = null;
        }

        const resume = this.resume;

        this.resume = null;

        resume?.();
    }

    /**
     * Discards a broken worker. Its result can never be published.
     * @param {object} slot Failed slot.
     */
    fail(slot) {
        slot.worker?.terminate();

        slot.worker = null;

        this.finish(slot, { ok: false });
    }

    /**
     * Reads a completed reply without waiting on the browser UI thread.
     * @param {number} index Worker slot.
     * @returns {object|null} Null while the engine is running.
     */
    take(index) {
        if (this.closed) {
            return { ok: false };
        }

        const slot = this.slots[index];
        const result = slot.reply;

        slot.reply = null;

        return result;
    }

    /**
     * Saves accepted registers only after the owner validated every page.
     * @param {number} context Owner's suspended thread context.
     * @param {object} result Completed, validated CPU turn.
     */
    commit(context, result) {
        pmCPUState(globalThis.pmCPU, context).set(result.state);
    }

    /** Terminates all replicas and drops references to the old guest. */
    close() {
        this.closed = true;

        for (const slot of this.slots) {
            slot?.worker?.terminate();
        }

        this.slots = [];
        this.pending = 0;

        this.wake();
    }
}

/**
 * Enables parallel execution on multi-core browsers. A replica's Wasm heap
 * starts near 40 MiB. Bound memory to four replicas per active application.
 * @param {WebAssembly.Module} module Compiled x86 module, without guest data.
 * @param {Function} create Creates an isolated worker in the current host.
 */
function pmEnableProcessors(module, create) {
    const single = 1;
    const maximum = 4;
    const available = globalThis.navigator?.hardwareConcurrency || single;

    globalThis.pmProcessors = typeof Worker === 'function' ? Math.min(available, maximum) : single;
    globalThis.pmCreateProcessorPool = () => new PMProcessorPool(module, create);
}
