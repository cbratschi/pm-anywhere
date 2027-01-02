'use strict';

/**
 * Runs a Go js/wasm test binary under Node.js through go test -exec.
 * Go supplies the binary and test flags in process.argv. Resolve the SDK
 * before passing the temporary directory and opt-in fixtures. A large host
 * environment can exceed the Wasm startup buffer before any tests run.
 * @module wasm-exec
 */
const { execFileSync } = require('node:child_process');
const { existsSync, readFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const path = require('node:path');
const { instantiatePM } = require('../web/wasm.js');

const sdk = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
const failed = 1; // Unhandled host error or premature event-loop exit.

globalThis.fs = require('node:fs');
globalThis.crypto ??= require('node:crypto').webcrypto;

require(path.join(sdk, 'lib', 'wasm', 'wasm_exec.js'));

/**
 * Starts the test module with the same CPU imports as the desktop and compiler.
 * @returns {Promise<void>} Resolves after the Go test binary exits.
 */
async function runTests() {
    const cpu = path.join(__dirname, '../web/vendor/cpu.wasm');
    const fixtures = [
        'PMANYWHERE_GL_FIXTURES',
        'PMANYWHERE_TEST_4OS2',
        'PMANYWHERE_TEST_ANPM',
        'PMANYWHERE_TEST_BILLARDGL',
        'PMANYWHERE_TEST_BROWSERS',
        'PMANYWHERE_TEST_CONTROLS',
        'PMANYWHERE_TEST_DESKTOP_TOOLS',
        'PMANYWHERE_TEST_GLUT',
        'PMANYWHERE_TEST_PMSBMP',
        'PMANYWHERE_TEST_PMTREE',
        'PMANYWHERE_TEST_VXREXX',
        'PMANYWHERE_TEST_WARPIN',
    ];

    if (existsSync(cpu)) {
        globalThis.pmCPU = await require('../web/vendor/cpu.js')({
            wasmBinary: readFileSync(cpu),
        });

        /** Mirrors the browser's Unicorn entry point for CPUs without pmRunInstructions. */
        globalThis.pmEmulate = (handle, start, end, timeout, count) =>
            globalThis.pmCPU._uc_emu_start(
                handle,
                BigInt(start),
                BigInt(end),
                BigInt(timeout),
                count,
            );
    }

    const go = new Go();
    const temp = tmpdir();
    const args = process.argv.slice(2);
    const instance = await instantiatePM(go, readFileSync(args[0]));

    go.argv = args;
    go.env = { TEMP: temp, TMPDIR: temp };

    for (const name of fixtures) {
        if (process.env[name]) {
            go.env[name] = process.env[name];
        }
    }

    go.exit = process.exit;

    //a stalled Go promise must never report a passing test to the parent
    process.exitCode = failed;

    await go.run(instance);
}

/**
 * Reports a loader failure to the parent Go test process.
 * @param {Error} error Runtime or module initialization error.
 */
function reportFailure(error) {
    console.error(error);

    process.exitCode = failed;
}

runTests().catch(reportFailure);
