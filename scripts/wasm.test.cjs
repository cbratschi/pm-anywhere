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

/** Verifies one hosted revision across dynamic requests, frames and workers. */
async function hostedBuild() {
    const origin = 'https://pm.example';
    const base = origin + '/site/';
    const query = '?build=d41f';
    const frame = {};

    /** Captures the URL that would have launched a real worker. */
    class Worker {
        /** Records the script address without executing it. */
        constructor(url) {
            this.url = url;
        }
    }

    const host = script('transport.js', {
        URL,
        Worker,
        window: {},
        document: { baseURI: base, currentScript: { src: base + 'transport.js' + query } },
        location: { origin, search: '?launch=doom&build=ignore' },
        fetch: async (path) => path,
    });

    host.pmSession(frame, 'session.html#desktop');

    assert.equal(frame.src, base + 'session.html' + query + '#desktop');
    assert.equal(await host.pmRead('vendor/pm.wasm'), base + 'vendor/pm.wasm' + query);
    assert.equal(await host.pmRead('local/fonts'), 'local/fonts');
    assert.equal(host.pmAsset('https://other.example/x'), 'https://other.example/x');
    assert.equal(
        host.pmCompiler('playground/compiler.js').url,
        base + 'playground/compiler.js' + query,
    );
    assert.equal(host.pmProcessor().url, base + 'cpu-worker.js' + query);
    assert.equal(host.pmUnpacker().url, base + 'unpack.js' + query);

    for (const name of ['cpu-worker.js', 'unpack.js', 'playground/compiler.js']) {
        const imports = [];

        script(name, {
            self: { location: { search: query } },
            importScripts: (...paths) => imports.push(...paths),
        });

        assert.ok(imports.length && imports.every((path) => path.endsWith(query)), name);
    }
}

test('hosted assets use the transport build and preserve the session mode', hostedBuild);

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

    const countedTurns = [];

    /** Records the untouched quota and distinguishes counted calls from video turns. */
    host.pmCPU.pmRunInstructions = (...args) => {
        countedTurns.push(args);

        return writeFault;
    };

    assert.equal(bridge.run(handle, address, until, timeout, instructionCount), writeFault);
    assert.equal(bridge.run(handle, address, until, timeout, instructionCount, true), readFault);
    assert.deepEqual(countedTurns, [[handle, address, until, timeout, instructionCount]]);

    const replacementWord = 0xabcdef01;

    host.pmCPU = { pmReadRegister: () => replacementWord };

    assert.equal(bridge.readRegister(handle, register), replacementWord);
    assert.equal(bridge.run(handle, address, until, timeout, instructionCount, true), success);
}

/** Verifies the counted engine restores block accounting even when a turn throws. */
function instructionUnits() {
    const blockMode = 0;
    const instructionMode = 1;
    const units = 3; // An ordinary turn of three 16-instruction units.
    const instructions = 48;
    const handle = 7; // Synthetic Unicorn handle.
    const start = 0x10000n;
    const end = 0n;
    const timeout = 0n;
    const mode = { value: blockMode };
    const wasmExports = { pmInstructions: mode };
    const calls = [];
    const Module = {
        /** Simulates a trap after recording the selected counter and its units. */
        _uc_emu_start(engine, pc, stop, micros, allowance) {
            calls.push([mode.value, engine, pc, stop, micros, allowance]);

            throw Error('CPU trap');
        },
    };

    script('../cmd/packweb/transfers.js', { Module, wasmExports });

    /** Tests the same call against a current module and an older cached one. */
    function run() {
        Module.pmRunInstructions(handle, start, end, timeout, units);
    }

    assert.throws(run, /CPU trap/);
    assert.equal(mode.value, blockMode);

    delete wasmExports.pmInstructions;

    assert.throws(run, /CPU trap/);
    assert.deepEqual(calls, [
        [instructionMode, handle, start, end, timeout, instructions],
        [blockMode, handle, start, end, timeout, units],
    ]);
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

/**
 * Checks a candidate against the running worker even when its saved digest
 * is correct. Explicit installations must never trigger a fallback download.
 */
async function compilerRecipe() {
    const origin = 'https://pm.example/';
    const distribution = 'pascal/vp21b279.zip';
    const cacheHeader = 'X-PM-Cached-Compiler';
    const kit = new TextEncoder().encode('previous units');
    const complete = 13285685; // Byte count of the verified vp21b279.zip.
    const original = new Uint8Array(complete);
    const requests = [];
    const checks = [];

    let record;
    let matches = true;

    /** Emulates the same origin used by the desktop and its worker. */
    async function request(path, options) {
        requests.push([new URL(path, origin).href, options.mode]);

        return new Response(original);
    }

    const host = script('transport.js', {
        window: {},
        Worker: class {},
        location: { href: origin },
        crypto: webcrypto,
        btoa,
        URL,
        Response,
        fetch: request,
    });
    const worker = script('playground/compiler.js', {
        self: { pmBinaries: {}, location: { search: '' } },
        fetch: request,
        /** Models Go's comparison with the active embedded recipe. */
        pmAction(action, bytes) {
            checks.push(matches);
            assert.equal(action, 'current-vp');
            assert.deepEqual(bytes, kit);

            return matches;
        },
    });

    /** Uses an in-memory record with the same binary input and metadata. */
    host.storeArchive = async (name, url, bytes, headers) => {
        record = { name, url, bytes, headers };
    };
    host.storedArchive = async (name, url) => {
        assert.equal(name, record.name);
        assert.equal(url, record.url);

        return new Response(record.bytes, { headers: record.headers });
    };

    await host.saveCompiler(distribution, kit);

    const saved = await host.readCompiler(distribution);
    const cached = saved.headers.has(cacheHeader);
    const bytes = new Uint8Array(await saved.arrayBuffer());

    assert.equal(cached, true);
    assert.equal(await worker.compilerInput(bytes, cached), bytes);
    assert.deepEqual(requests, []);

    matches = false;

    assert.equal(await worker.compilerInput(bytes, false), bytes);
    assert.deepEqual(requests, []);
    assert.deepEqual(await worker.compilerInput(bytes, cached), original);
    assert.deepEqual(requests, [[origin + distribution, 'same-origin']]);
    assert.deepEqual(checks, [true, false]);

    record.headers['X-PM-Checksum'] = 'bad checksum';

    const fallback = await host.readCompiler(distribution);

    assert.equal(fallback.headers.has(cacheHeader), false);
    assert.deepEqual(new Uint8Array(await fallback.arrayBuffer()), original);
}

test('Only automatic VP kits with the active recipe are reused', compilerRecipe);

test('Wasm transfers follow live memory and engine changes', typedImports);
test('A CPU trap restores legacy block counting', instructionUnits);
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
    host.dispatchInput();

    assert.deepEqual(calls, []);

    guest.busy = false;

    host.dispatchInput();
    host.dispatchInput();

    assert.deepEqual(calls, [['desktopCommand', calculator]]);

    guest.busy = false;

    host.dispatchInput();
    host.dispatchInput();

    assert.deepEqual(calls, [
        ['desktopCommand', calculator],
        ['desktopCommand', preferences],
    ]);

    host.command(calculator);
    host.discardInput();

    guest.busy = false;
    host.desktop = false;

    host.dispatchInput();
    host.command(preferences);

    assert.deepEqual(calls, [
        ['desktopCommand', calculator],
        ['desktopCommand', preferences],
        ['command', preferences],
    ]);
}

test('Guest menu commands survive a busy turn but never a window change', suspendedMenu);

/** Checks local toolbar coordinates, field offsets and the captured empty region. */
function controlClipPaths() {
    const host = script('file-browser.js', {});
    const left = 10; // Offset of one entry within its parent.
    const top = 4;
    const parts = [
        [0, 0, 12, 24],
        [22, 0, 40, 24],
    ];
    const displaced = parts.map(([l, t, r, b]) => [l + left, t + top, r + left, b + top]);
    const path = `path('M0 0H12V24H0Z M22 0H40V24H22Z')`;

    assert.equal(host.controlClip(parts), path);
    assert.equal(host.controlClip(displaced, left, top), path);
    assert.equal(host.controlClip([]), 'inset(50%)');
    assert.equal(host.controlClip(), '');
}

test('Clipping preserves separate button regions through capture and release', controlClipPaths);

/** Exercises PM capture during a suspended press on a live toolbar HWND. */
function pendingToolbar() {
    const handle = 0x218; // Synthetic PM button HWND.
    const guest = { busy: true };
    const calls = [];
    const host = script('menus.js', {
        desktop: true,
        guest,
        running: true,

        /** Records all arguments, including the last captured point. */
        send(...args) {
            calls.push(args);
        },
    });

    host.toolbarCommand(handle, 'down', 5, 7);
    host.toolbarCommand(handle, 'move', 2, 7);
    host.toolbarCommand(handle, 'move', -3, 7);
    host.toolbarCommand(handle, 'up', -3, 7);
    host.toolbarCommand(handle, 'key');

    assert.deepEqual(calls, []);

    guest.busy = false;

    for (const phase of ['down', 'move', 'up', 'key']) {
        host.dispatchInput();

        assert.equal(calls.at(-1)[2] ?? 'key', phase);
    }

    assert.deepEqual(calls, [
        ['desktopToolbarPointer', handle, 'down', 5, 7],
        ['desktopToolbarPointer', handle, 'move', -3, 7],
        ['desktopToolbarPointer', handle, 'up', -3, 7],
        ['desktopToolbarKey', handle],
    ]);

    host.desktop = false;

    host.toolbarCommand(handle, 'key');

    assert.deepEqual(calls.at(-1), ['toolbarKey', handle]);
}

test('Toolbar capture and keyboard activation survive a busy guest', pendingToolbar);

/** Checks coalescing and ordered release across two suspended PM callbacks. */
function pendingGestures() {
    const moves = 8192; // More physical samples than a typical PM input queue can hold.
    const palette = 0x330; // Synthetic desktop tool HWND.
    const other = 0x341;
    const command = 0x700;
    const noModifiers = 0;
    const pageDown = 18; // VK_PAGEDOWN while a single-line entry has focus.
    const escape = ['key', 0, 15, noModifiers]; // VK_ESC without a character.
    const cancel = ['press', -1, -1]; // Lost capture outside a PM control.
    const guest = { busy: true };
    const calls = [];
    const jobs = [];
    const host = script('menus.js', {
        desktop: false,
        guest,
        running: true,

        /** Keeps callback delivery deterministic, including window changes. */
        queueMicrotask(job) {
            jobs.push(job);
        },

        /** A press can suspend the guest again before the first move. */
        send(...args) {
            calls.push(args);

            if (args[0] === 'beginDrag') {
                guest.busy = true;
            }

            host.resumeInput();
        },
    });

    /** Models a resumed WASM turn, including cursor-only replies. */
    function resume() {
        guest.busy = false;

        host.resumeInput();

        while (jobs.length) {
            jobs.shift()();
        }
    }

    const press = ['beginDrag', 14, 19, noModifiers];
    const release = ['drag', 84, 42, true];
    const editor = [
        ['focusField', palette],
        ['entryKey', palette, 'Élan', pageDown, noModifiers],
        ['field', palette, 'A', 1],
        ['editDone', palette, 'A', true],
        ['listRow', other, 2, 0, noModifiers],
    ];

    host.deferInput(press);

    for (let step = 1; step <= moves; step++) {
        host.deferInput(['drag', step, 42, false]);
    }

    host.deferInput(release);

    for (const event of editor) {
        host.deferInput(event);
    }

    host.deferInput(escape);
    host.command(command);
    host.deferInput(['toolPointer', palette, 1, 3, 'enter']);
    host.deferInput(['toolPointer', palette, 3, 5, 'move']);
    host.deferInput(['toolPointer', palette, 5, 8, 'move']);
    host.deferInput(['toolPointer', other, 6, 8, 'move']);
    host.deferInput(['toolPress', other, 6, 8]);
    host.deferInput(cancel);

    assert.deepEqual(calls, []);

    resume();

    assert.deepEqual(calls, [press]);

    resume();

    assert.deepEqual(calls, [
        press,
        ['drag', moves, 42, false],
        release,
        ...editor,
        escape,
        ['command', command],
        ['toolPointer', palette, 1, 3, 'enter'],
        ['toolPointer', palette, 5, 8, 'move'],
        ['toolPointer', other, 6, 8, 'move'],
        ['toolPress', other, 6, 8],
        cancel,
    ]);

    guest.busy = true;

    host.deferInput(press);
    host.deferInput(release);
    host.discardInput();
    resume();

    assert.deepEqual(calls.at(-1), cancel);
    assert.equal(host.deferInput(press), false);

    for (const blocked of ['starting', 'fileRequest', 'videoInput']) {
        guest.busy = true;
        guest[blocked] = true;

        assert.equal(host.deferInput(release), false);

        delete guest[blocked];
    }
}

test('Pointer motion cannot displace a pending press, release or key', pendingGestures);

/** Exercises a keyboard cascade across a busy PM owner, Escape and a popup change. */
function pendingCascade() {
    const branch = 0x651; // Synthetic submenu ID and context HWND.
    const context = 0x740;
    const guest = { busy: true, context: { handle: context } };
    const root = { context };
    const calls = [];
    const jobs = [];
    const entries = [{ checked: true }];
    const parent = {
        isConnected: true,
        getBoundingClientRect: () => ({ right: 70, top: 15 }),
        setAttribute: (name, value) => calls.push([name, value]),
    };
    const child = {
        submenuID: branch,
        parentButton: parent,
        querySelector: () => ({ focus: () => calls.push(['focus']) }),
        remove: () => calls.push(['remove']),
    };
    const host = script('menus.js', {
        guest,
        running: true,
        menu: root,
        queueMicrotask: (job) => jobs.push(job),

        /** Supplies the live state only after WM_INITMENU. */
        pmAction(...args) {
            calls.push(args);

            return entries;
        },
    });

    host.menuLayer = (layer, items) => calls.push(['render', layer === child, items]);

    /** Starts with an unchecked fallback snapshot, as in a PM menu resource. */
    function open() {
        root.layers = [root, child];
        guest.busy = true;

        host.requestMenuLayer(child, [{ checked: false }]);
        host.focusMenu();

        assert.deepEqual(calls, []);
    }

    /** Delivers the next callback and any matching WM_MENUEND in order. */
    function resume() {
        guest.busy = false;

        host.resumeInput();

        while (jobs.length) {
            jobs.shift()();
        }
    }

    open();
    host.closeSubmenu(root);
    resume();

    assert.deepEqual(calls, [['aria-expanded', 'false'], ['remove']]);

    calls.length = 0;

    open();
    resume();

    assert.deepEqual(calls, [['submenu', branch, true], ['render', true, entries], ['focus']]);

    guest.busy = true;

    host.closeSubmenu(root);
    resume();

    assert.deepEqual(calls.at(-1), ['submenu', branch, false]);

    calls.length = 0;

    open();

    guest.context.handle = context + 1;

    resume();

    assert.deepEqual(calls, [['aria-expanded', 'false'], ['remove']]);
}

test('A busy submenu waits for its owner and cancels stale openings', pendingCascade);

/**
 * Exercises the background player's drain without a speaker or wall-clock waits.
 * Browsers can report a running state even when the output clock never advances.
 */
async function audioDrain() {
    const timers = new Set();
    const waiting = 1; // One clock check for the session, shared by both tracks.
    const idle = 0; // No timer can survive the drain.
    const duration = 2; // Seconds of queued sound, spanning a clock check.
    const startTime = 0; // AudioContext starts at zero seconds.
    const device = { currentTime: startTime, state: 'running' };
    const host = script('audio.js', {
        /** Exposes clock checks to the test without advancing device time. */
        setInterval(callback) {
            timers.add(callback);

            return callback;
        },

        /** Removes a completed check from the pending timer set. */
        clearInterval(callback) {
            timers.delete(callback);
        },
    });
    const player = vm.runInContext('new PMPlayback()', host);

    player.context = device;

    await player.drain();

    assert.equal(timers.size, idle);

    /** Mimics the browser's event after playing the last buffer of one track. */
    function queue(track, length = duration) {
        const source = new EventTarget();

        track.next = device.currentTime + length;

        track.sources.add(source);
        source.addEventListener('ended', () => track.sources.delete(source));

        return source;
    }

    const effect = queue(player.effects, duration / 2);
    const music = queue(player.music);
    const normal = player.drain();
    const [progress] = timers;

    assert.equal(timers.size, waiting);

    device.currentTime += duration / 2;

    progress();
    effect.dispatchEvent(new Event('ended'));

    assert.equal(timers.size, waiting);

    device.currentTime += duration / 2;

    music.dispatchEvent(new Event('ended'));

    assert.equal(timers.size, idle);

    await normal;

    const stalled = queue(player.effects);
    const drain = player.drain();
    const [noProgress] = timers;

    assert.equal(timers.size, waiting);

    noProgress();

    assert.equal(timers.size, idle);

    await drain;

    assert.ok(player.effects.sources.has(stalled), 'a stalled clock must not fake completion');

    stalled.dispatchEvent(new Event('ended'));

    const late = queue(player.music);
    const missingEvent = player.drain();
    const [pastEnd] = timers;

    device.currentTime += duration;

    pastEnd();

    assert.equal(timers.size, waiting);

    device.currentTime += duration;

    pastEnd();

    assert.equal(timers.size, idle);

    await missingEvent;

    late.dispatchEvent(new Event('ended'));
}

test('Web Audio waits for both tracks but releases stalled output', audioDrain);

/** Exercises a scaled DIVE hover, captured drag and departure in event order. */
function videoPointer() {
    const primaryMask = 1; // Browser buttons bit for the left mouse button.
    const primaryButton = 1; // OS/2 button ordinal.
    const noButtons = 0; // All browser buttons released.
    const noModifiers = 0; // No PM keyboard flags.
    const pointerId = 7; // Stable browser pointer through the captured gesture.
    const bounds = { left: 12, top: 30, width: 480, height: 300 }; // VGA at 150 percent.
    const actions = [];
    const listeners = new Map();
    const captured = new Map();
    const bitmap = {};
    const client = {
        clientWidth: 320,
        clientHeight: 200,
        getBoundingClientRect: () => bounds,
        contains: (target) => target === bitmap || target === client,
        setPointerCapture: (id) => assert.equal(id, pointerId),
        addEventListener: (name, handler) => captured.set(name, handler),
        removeEventListener: (name) => captured.delete(name),
    };
    const guest = { videoInput: true };
    const context = script('client.js', {
        guest,
        client,
        bitmap,
        running: true,
        document: { addEventListener: (name, handler) => listeners.set(name, handler) },
        pointerFlags: () => noModifiers,
        send: (...args) => actions.push(args),
    });
    const hover = {
        pointerId,
        isPrimary: true,
        target: bitmap,
        clientX: 42,
        clientY: 60,
        type: 'pointermove',
    };
    const drag = { ...hover, clientX: 27, clientY: 75, buttons: primaryMask };
    const leave = { ...hover, type: 'pointerout', clientX: 9, relatedTarget: null };
    const move = listeners.get('pointermove');
    const out = listeners.get('pointerout');

    move(hover);
    context.pressVideo({
        ...hover,
        type: 'pointerdown',
        buttons: primaryMask,
        preventDefault() {},
    });
    captured.get('pointermove')(drag);
    move(drag);
    out({ ...leave, relatedTarget: client });
    captured.get('pointerup')({ ...drag, type: 'pointerup', buttons: noButtons });
    out(leave);
    move({ ...hover, isPrimary: false });

    guest.videoInput = false;

    move(hover);

    assert.equal(captured.size, 0);
    assert.deepEqual(actions, [
        ['move', 20, 20, 'move'],
        ['videoButton', primaryButton, 20, 20, noModifiers, true],
        ['move', 10, 30, 'move'],
        ['videoButton', primaryButton, 10, 30, noModifiers, false],
        ['move', -2, 20, 'leave'],
    ]);
}

test('DIVE movement uses the same position and order as button edges', videoPointer);
