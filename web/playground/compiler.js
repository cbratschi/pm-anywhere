'use strict';

// A larger input is the original installer and needs unpacking in this worker.
const workerKitBytes = 8 * 1024 * 1024;

// Both engines live in the worker. VPC receives an isolated C: for each job.
// No source, diagnostic or executable is sent to a server.
if (!self.pmBinaries) {
    importScripts('../vendor/wasm_exec.js', '../vendor/cpu.js');
}

/**
 * Loads the worker's copy of a module when the desktop has no shared code.
 * @param {string} path Filename under the vendor directory.
 * @returns {Promise<WebAssembly.Module>} Compiled CPU or Go module.
 */
async function compileWorkerModule(path) {
    if (self.pmBinaries) {
        const data = self.pmBinaries[path];
        const bytes = Uint8Array.fromBase64
            ? Uint8Array.fromBase64(data)
            : Uint8Array.from(atob(data), (ch) => ch.charCodeAt(0));

        return WebAssembly.compile(bytes);
    }

    const response = await fetch('../vendor/' + path);

    if (!response.ok) {
        throw Error(path + ' could not be loaded');
    }

    return WebAssembly.compile(await response.arrayBuffer());
}

/**
 * Initializes the worker's isolated CPU and compiler runtime.
 */
async function boot(data) {
    const [engine, runtime] = await Promise.all([
        data.cpuModule || compileWorkerModule('cpu.wasm'),
        data.runtime || compileWorkerModule('pm.wasm'),
    ]);

    cpuModule = engine;
    self.pmEmulate = (handle, start, end, timeout, count) =>
        pmCPU._uc_emu_start(handle, BigInt(start), BigInt(end), BigInt(timeout), count);

    const go = new Go();
    const instance = await WebAssembly.instantiate(runtime, go.importObject);

    go.run(instance);
}

let installation, cpuModule, ready;
let commands = Promise.resolve();

self.pmProgress = (runs) => postMessage({ progress: true, runs });

/**
 * Keeps a request made during setup behind the asynchronous CPU initialization.
 * @param {MessageEvent} event Toolkit, source or IDE command from the owner.
 */
self.onmessage = ({ data }) => {
    commands = commands.then(() => handleCommand(data));
};

/**
 * Handles one toolkit, compilation or IDE request on the isolated worker.
 * @param {object} data Input from the current editor or terminal.
 * @returns {Promise<void>} Resolves after posting the reply or a diagnostic.
 */
async function handleCommand(data) {
    try {
        ready ??= boot(data);

        await ready;

        // Keep the compiled Wasm modules local for offline restarts. A fresh
        // linear memory isolates each tool session, including after CPU traps.
        if (!data.op || data.op === 'ide' || data.op === 'prepare') {
            pmAction('release');

            self.pmCPU = await MUnicorn({
                instantiateWasm(imports, receive) {
                    receive(new WebAssembly.Instance(cpuModule, imports), cpuModule);
                },
            });
        }

        const buildKit = data.pack?.byteLength > workerKitBytes;

        if (data.pack) {
            installation = undefined;

            const kit = buildKit ? pmAction('prepare-vp', data.pack) : data.pack;

            if (typeof kit === 'string') {
                throw Error(kit);
            }

            installation = kit;
        }

        if (!installation && (!data.op || data.op === 'ide' || data.op === 'prepare')) {
            throw Error('Virtual Pascal setup did not finish');
        }

        if (data.op === 'prepare') {
            postMessage({ prepared: true });

            return;
        }

        if (data.op === 'ide') {
            const state = pmAction('ide', installation, new TextEncoder().encode(data.source));

            if (buildKit && typeof state !== 'string') {
                state.kit = installation;
            }

            return postMessage(state);
        }

        if (data.op === 'mouse') {
            return postMessage(pmAction('ide-mouse', data.x, data.y, data.buttons));
        }

        if (data.op === 'key') {
            return postMessage(pmAction('ide-key', data.key, data.mods));
        }

        if (data.op === 'read') {
            const value = pmAction('export', data.name);

            if (typeof value === 'string') {
                return postMessage({ missing: data.name });
            }

            if (data.name === 'MAIN.PAS') {
                return postMessage({ saved: pmAction('decode', value) });
            }

            return postMessage({ exe: value }, [value.buffer]);
        }

        if (data.op === 'release') {
            pmAction('release');

            return;
        }

        const result = pmAction('compile', installation, new TextEncoder().encode(data.source));

        if (typeof result === 'string') {
            throw Error(result);
        }

        postMessage(result, [result.exe.buffer]);
    } catch (err) {
        if (data.op === 'prepare') {
            postMessage({ prepared: false, log: String(err) });

            return;
        }

        postMessage({ code: -1, log: String(err) });
    }
}
