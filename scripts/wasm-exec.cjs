'use strict';

/**
 * Runs a Go js/wasm test binary under Node.js through go test -exec.
 * Go supplies the binary and test flags in process.argv. Resolve the SDK
 * before starting the test with only the temporary directory. A large host
 * environment can exceed the Wasm startup buffer before any tests run.
 * @module wasm-exec
 */
const { execFileSync } = require('node:child_process');
const { tmpdir } = require('node:os');
const path = require('node:path');

const sdk = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
const runner = path.join(sdk, 'lib', 'wasm', 'wasm_exec_node.js');
const temp = tmpdir();

process.env = { TEMP: temp, TMPDIR: temp };

require(runner);
