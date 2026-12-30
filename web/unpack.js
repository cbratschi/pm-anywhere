'use strict';

// The offline worker already includes both scripts. No CPU or guest is needed.
if (typeof Go === 'undefined') {
    const build = self.location.search;

    importScripts('vendor/wasm_exec.js' + build, 'wasm.js' + build);
}

/**
 * Checks and unpacks one original PMView installer in an isolated Go heap.
 * The worker transfers only the verified application files to the desktop.
 * @param {MessageEvent} event Compiled runtime and a copy of the installer.
 * @returns {Promise<void>} Resolves after returning the files or a failure.
 */
async function extractTrial(event) {
    try {
        const { runtime, archive } = event.data;
        const go = new Go();
        const instance = await instantiatePM(go, runtime);

        go.run(instance);

        const files = pmAction('prepare-pmview', archive);

        if (typeof files === 'string') {
            throw Error(files);
        }

        postMessage(files, [files.program.buffer, files.tips.buffer, files.help.buffer]);
    } catch (error) {
        postMessage({ error: String(error) });
    }
}

self.onmessage = extractTrial;
