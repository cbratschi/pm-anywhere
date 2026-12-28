/**
 * @file Exercises the Wasm CPU imports and per-desktop trial cache without loading a guest.
 */
'use strict';

const assert = require('node:assert/strict');
const { webcrypto } = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

/**
 * Runs the browser adapter in a fresh global scope with explicit host capabilities.
 * @param {string} name Script in the web directory.
 * @param {object} globals Mock browser or CPU functions.
 * @returns {object} Script globals available to this test.
 */
function script(name, globals) {
    const source = fs.readFileSync(path.join(__dirname, '../web', name), 'utf8');
    const context = vm.createContext({ Uint8Array, ...globals });

    vm.runInContext(source, context, { filename: name });

    return context;
}

/** Verifies heap growth, fault handling, register width and engine replacement. */
async function typedImports() {
    const success = 0; // UC_ERR_OK.
    const readFault = 6; // UC_ERR_READ_UNMAPPED.
    const writeFault = 7; // UC_ERR_WRITE_UNMAPPED.
    const initialPages = 1;
    const additionalPages = 1;
    const handle = 7;
    const register = 19; // UC_X86_REG_EAX.
    const address = 0xe0000000n; // High unsigned x86 address passed as an i64.
    const pointer = 32; // Scratch slice in the mock Go heap.
    const highBit = 0x80000000;
    const instructionCount = 4096;
    const until = 0n; // Stop at the next import or instruction limit.
    const timeout = 0n; // Instruction count bounds this CPU turn.
    const data = Uint8Array.of(0x80, 0x42, 0xfe);
    const writes = [];
    const videoTurns = [];
    const memory = new WebAssembly.Memory({ initial: initialPages });
    const engine = new WebAssembly.Memory({ initial: initialPages });
    const instance = { exports: { mem: memory } };

    let bridge;
    let status = success;

    const host = script('wasm.js', {
        WebAssembly: {
            /** Supplies both forms of WebAssembly.instantiate's result. */
            instantiate(source, imports) {
                bridge = imports.pmcpu;

                return source instanceof Uint8Array ? { instance } : instance;
            },
        },
        pmCPU: {
            pmTransfer: () => new Uint8Array(engine.buffer),
            pmRead: () => status,
            pmWrite: () => status,
            pmChangeX86: (...args) => writes.push(args),
            /** Records each direct video turn and returns a distinct status. */
            pmRunX86(...args) {
                videoTurns.push(args);

                return readFault;
            },
            pmReadRegister: () => highBit,
            /** Checks that register writes preserve every input bit. */
            pmWriteRegister(cpu, id, word) {
                assert.deepEqual([cpu, id, word], [handle, register, highBit]);

                return success;
            },
        },
        /** Checks argument widths across the emulator entry point. */
        pmEmulate(...args) {
            assert.deepEqual(args, [handle, address, until, timeout, instructionCount]);

            return success;
        },
    });

    for (const source of [{}, new Uint8Array()]) {
        const loaded = await host.instantiatePM({ importObject: {} }, source);

        assert.equal(loaded, instance);
    }

    const bytes = () => new Uint8Array(memory.buffer, pointer, data.length);

    bytes().set(data);

    assert.equal(bridge.writeMemory(handle, address, pointer, data.length), success);
    assert.deepEqual(host.pmCPU.pmTransfer().slice(0, data.length), data);

    memory.grow(additionalPages);
    engine.grow(additionalPages);

    status = writeFault;

    assert.equal(bridge.writeMemory(handle, address, pointer, data.length), writeFault);
    assert.deepEqual(writes, [[handle, Number(address), data.length]]);

    status = readFault;

    host.pmCPU.pmTransfer().set(data.slice().reverse());

    assert.equal(bridge.readMemory(handle, address, pointer, data.length), readFault);
    assert.deepEqual(bytes(), data);

    status = success;

    assert.equal(bridge.readMemory(handle, address, pointer, data.length), success);
    assert.deepEqual(bytes(), data.slice().reverse());
    assert.equal(bridge.readRegister(handle, register), highBit);
    assert.equal(bridge.writeRegister(handle, register, highBit), success);
    assert.equal(bridge.run(handle, address, until, timeout, instructionCount), success);
    assert.equal(bridge.run(handle, address, until, timeout, instructionCount, true), readFault);
    assert.deepEqual(videoTurns, [[handle, Number(address), instructionCount]]);

    const replacementWord = 0xabcdef01;

    host.pmCPU = { pmReadRegister: () => replacementWord };

    assert.equal(bridge.readRegister(handle, register), replacementWord);
    assert.equal(bridge.run(handle, address, until, timeout, instructionCount, true), success);
}

/** Shares verification across launches and retries failed or incomplete responses. */
async function trialCache() {
    const original = Uint8Array.of(0x4d, 0x5a);
    const files = {
        program: original.slice(),
        tips: Uint8Array.of(0x54),
        help: Uint8Array.of(0x48),
    };
    const responses = [{ error: 'failed' }, { program: files.program }, files, files];
    const issued = [];
    const stopped = [];

    /** Provides a worker that reports one response and records cleanup. */
    function pmUnpacker() {
        return {
            /** Records the installer without detaching the shared source. */
            postMessage({ archive }) {
                issued.push(archive);
                this.onmessage({ data: responses.shift() });
            },
            /** Records worker disposal on both success and failure. */
            terminate() {
                stopped.push(this);
            },
        };
    }

    const host = script('downloads.js', {
        byId: () => ({}),
        compiledModule: async () => ({}),
        clearTimeout,
        setTimeout,
        pmUnpacker,
    });
    const { prepareTrial } = host.createDownloads();

    assert.equal(await prepareTrial(original), null);
    assert.equal(await prepareTrial(original), null);

    const first = prepareTrial(original);

    assert.equal(prepareTrial(original), first);
    assert.equal(await first, files);
    assert.equal(prepareTrial(original), first);
    assert.equal(await prepareTrial(original.slice()), files);
    assert.equal(responses.length, 0);
    assert.equal(stopped.length, issued.length);
    assert.equal(new Set(stopped).size, issued.length);
}

/**
 * Checks launch consent and the offline cache with a tiny synthetic archive.
 * A pasted URL cannot choose a server, bypass verification or trigger a
 * third-party request before the visitor clicks the host's start button.
 */
async function sharedLaunch() {
    const key = 'doom';
    const valid = 'abc';
    const digest = 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad';
    const dialog = {
        open: false,

        /** Records when a visitor must confirm a transfer. */
        showModal() {
            this.open = true;
        },

        /** Simulates leaving the host prompt. */
        close() {
            this.open = false;
        },
    };
    const nodes = new Map([['launchDialog', dialog]]);
    const requests = [];
    const launches = [];
    const location = new URL('file:///test/index.html?launch=doom');

    let saved = 'bad';

    /** Returns a persistent fake element for each host ID. */
    function element(id) {
        if (!nodes.has(id)) {
            nodes.set(id, {});
        }

        return nodes.get(id);
    }

    /** Captures the only transfer allowed in the test. */
    async function fetchArchive(url, options) {
        requests.push({ url, options });

        return new Response(valid);
    }

    /** Stores a copy that survives replacing the desktop's in-memory cache. */
    async function saveArchive(name, url, bytes) {
        assert.equal(url, 'file:///pm-anywhere/' + digest);

        saved = new TextDecoder().decode(bytes);
    }

    /** The fixture needs to exercise both progress and completion paths. */
    class Progress {
        /** Accepts transfer events without painting a progress bar. */
        update() {}

        /** Ends the mock progress indicator. */
        finish() {}
    }

    const host = script('downloads.js', {
        AbortSignal,
        URL,
        byId: element,
        catalog: { doom: 'Test program' },

        /** There are no desktop menus in this fixture. */
        closeMenus() {},
        crypto: webcrypto,
        document: { querySelectorAll: () => [] },
        fetch: fetchArchive,
        launch: (name, options) => launches.push([name, new TextDecoder().decode(options.kit)]),
        LaunchProgress: Progress,
        local: (english) => english,
        location,
        navigator: { onLine: true },
        storeArchive: saveArchive,
        storedArchive: async () => new Response(saved),
    });
    const program = vm.runInContext('optionalPrograms.doom', host);

    program.bytes = valid.length;
    program.sha256 = digest;

    const downloads = host.createDownloads();
    const link = { fromLink: true };

    await downloads.open('https://example.org/injected.zip', link);
    await downloads.open('__proto__', link);

    assert.equal(dialog.open, false);

    await downloads.open(key, link);

    assert.equal(dialog.open, true);
    assert.deepEqual(requests, []);
    assert.deepEqual(launches, []);

    element('cancelLaunch').onclick();

    assert.equal(dialog.open, false);
    assert.deepEqual(requests, []);

    await downloads.open(key, link);
    await element('confirmLaunch').onclick();

    const [request] = requests;
    const expectedTransfers = 1; // Reopening a verified copy works offline.

    assert.equal(request.url, program.mirror);
    assert.equal(request.options.credentials, 'omit');
    assert.equal(request.options.referrerPolicy, 'no-referrer');
    assert.equal(request.options.redirect, 'error');
    assert.deepEqual(launches, [[key, valid]]);
    assert.equal(saved, valid);

    host.navigator.onLine = false;

    await host.createDownloads().open(key, link);

    assert.deepEqual(launches, [
        [key, valid],
        [key, valid],
    ]);
    assert.equal(requests.length, expectedTransfers);
    assert.equal(dialog.open, false);
}

test('Wasm transfers follow live memory and engine changes', typedImports);
test('A shared link waits for consent and reuses verified offline bytes', sharedLaunch);
test('A desktop reuses successful extractions and retries failures', trialCache);

/**
 * Models a pending replica taking longer than one host deadline check.
 * The next turn still has to wait for the reply without a busy poll.
 */
function slowProcessor() {
    const pending = 1;
    const idle = 0;
    const hostCores = 2; // Report a host with a spare logical processor.
    const timers = new Set();

    /** Advertises worker support without starting a thread. */
    class Worker {}

    const host = script('processors.js', {
        Worker,
        navigator: { hardwareConcurrency: hostCores },

        /** Registers the next deadline check without real time passing. */
        setTimeout(callback) {
            timers.add(callback);

            return callback;
        },

        /** Cancels a scheduled check when its replica replies first. */
        clearTimeout(timer) {
            timers.delete(timer);
        },
    });

    host.pmEnableProcessors({}, () => ({}));

    const pool = host.pmCreateProcessorPool();
    const slot = pool.open();

    let turns = 0;

    /** Records each turn requested by the pool. */
    function resume() {
        turns++;
    }

    host.pmActivePool = pool;
    pool.pending = pending;
    slot.busy = true;

    pool.whenReady(resume);

    const [checkDeadline] = timers;

    checkDeadline();

    assert.equal(turns, 1);
    assert.equal(timers.size, idle);
    assert.equal(host.pmActivePool, pool);

    pool.whenReady(resume);
    pool.finish(slot, { ok: true });

    assert.equal(turns, 2);
    assert.equal(timers.size, idle);
    assert.equal(pool.pending, idle);
    assert.equal(host.pmActivePool, null);

    pool.close();

    assert.equal(turns, 2);
}

test('A slow x86 replica sleeps between deadline checks', slowProcessor);

/** Verifies that a busy PM owner receives each menu command only once. */
function suspendedMenu() {
    const calculator = 601; // Editor+ Tools > Calc.
    const preferences = 701; // Editor+ Options > Preferences.
    const guest = { busy: true };
    const calls = [];
    const host = script('menus.js', {
        desktop: true,
        guest,
        running: true,

        /** Records the command and models another interrupted PM callback. */
        send(action, id) {
            calls.push([action, id]);

            guest.busy = true;
        },
    });

    host.command(calculator);
    host.command(preferences);
    host.dispatchMenuCommand();

    assert.deepEqual(calls, []);

    guest.busy = false;

    host.dispatchMenuCommand();
    host.dispatchMenuCommand();

    assert.deepEqual(calls, [['desktopCommand', calculator]]);

    guest.busy = false;

    host.dispatchMenuCommand();
    host.dispatchMenuCommand();

    assert.deepEqual(calls, [
        ['desktopCommand', calculator],
        ['desktopCommand', preferences],
    ]);

    host.command(calculator);
    host.discardMenuCommands();

    guest.busy = false;
    host.desktop = false;

    host.dispatchMenuCommand();
    host.command(preferences);

    assert.deepEqual(calls, [
        ['desktopCommand', calculator],
        ['desktopCommand', preferences],
        ['command', preferences],
    ]);
}

test('Guest menu commands survive a busy turn but never a window change', suspendedMenu);
