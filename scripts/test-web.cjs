// Exercise the built Go/Wasm adapter and x86 engine without a DOM.
// Run with Node from any directory after scripts/build-web.ps1 -Demo.
'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { File } = require('node:buffer');
const { setTimeout: sleep } = require('node:timers/promises');
const { folderEntries } = require('../web/file-browser.js');
const { instantiatePM } = require('../web/wasm.js');
const { checkIntegerCPU } = require('./check-x86.cjs');
const { resultHeight } = require('./sysbench.cjs');
const path = require('node:path');
const root = path.join(__dirname, '..');
const paceMedia = process.argv.includes('--pace-media');

/**
 * Reads a fixture relative to the repository root.
 * @param {string} file Relative file name.
 * @returns {Buffer} Original bytes.
 */
const read = (file) => fs.readFileSync(path.join(root, file));

globalThis.crypto ??= require('node:crypto').webcrypto;

require('../web/vendor/wasm_exec.js');

/**
 * Loads the generated x86 engine with the staged binary.
 * @returns {Promise<object>} Initialized Unicorn.js module.
 */
const cpu = () => require('../web/vendor/cpu.js')({ wasmBinary: read('web/vendor/cpu.wasm') });

/**
 * Calls the real Go adapter and treats a guest fault as a test failure.
 * @param {...unknown} args Operation name followed by its arguments.
 * @returns {*} Adapter result.
 * @throws {Error} If the adapter reports a failure.
 */
function run(...args) {
    let result = pmAction(...args);

    while (result?.starting || result?.paused) {
        assert.ok(result.busy);
        assert.equal(result.frameID, undefined);

        if (result.starting) {
            const running = -1; // The guest still has no exit status.

            assert.equal(result.code, running);
        } else {
            assert.ok(result.unchanged);
        }

        result = pmAction('resume');
    }

    if (typeof result === 'string') {
        throw Error(result);
    }

    return result;
}

// Check PMView's original trial title, guest-selected placement and Color menu.
/**
 * Exercises the English trial, its initial Show menu and the two bitmap fixtures.
 * @throws {Error} If a guest command or pixel assertion fails.
 */
function checkPMView() {
    const archive = 'pmvos2e_323.exe';
    const view = run(
        'load',
        archive,
        read('apps/' + archive),
        '',
        'SPIRAL.BMP',
        read('apps/SPIRAL.BMP'),
    );

    assert.match(view.title, /PMView Pro Trial Version.*SPIRAL\.BMP/);
    assert.equal(view.menus[0].label, '~File');
    assert.match(view.menus[1].children[0].label, /Undo/);
    assert.equal(view.toolbarHeight, 30);
    assert.equal(view.buttons.length, 13);
    assert.equal(view.buttons[0].icon.width, 23);
    assert.equal(view.buttons[0].icon.height, 22);
    assert.ok(view.canvas.statusText.length > 0);

    const show = view.menus
        .find((menu) => menu.label === '~View')
        .children.find((item) => item.label === '~Show');
    const initial = run('submenu', show.id, true);

    assert.ok(initial.find((item) => item.label === 'S~election Info').checked);
    assert.equal(run('submenu', show.id, false), null);

    const large = run('resize', 805, 601);
    const [x, y, width, height] = large.rect;

    assert.deepEqual([width, height], [640, 420]);
    assert.ok(Math.abs(805 - width - 2 * x) <= 1);
    assert.ok(Math.abs(601 - height - 2 * y) <= 1);

    const negativeCommand = 1087; // PMView 3.23, Color > Negative.
    const bytesPerPixel = 4; // Canvas stores one byte for each RGBA channel.
    const maxChannel = 255;
    const alpha = bytesPerPixel - 1;
    // A resized destination can reuse the image already painted by the host.
    const source = large.pixels ?? view.pixels;

    assert.deepEqual([source.width, source.height], [width, height]);

    const before = source.data.slice();
    const negative = run('command', negativeCommand);

    assert.deepEqual(negative.rect, large.rect);
    assert.deepEqual([negative.pixels.width, negative.pixels.height], [width, height]);
    assert.equal(before.length, width * height * bytesPerPixel);
    assert.equal(negative.pixels.data.length, before.length);

    for (let offset = 0; offset < before.length; offset++) {
        const value = before[offset];
        const expected = offset % bytesPerPixel === alpha ? value : maxChannel - value;

        assert.equal(negative.pixels.data[offset], expected);
    }

    const full = run('command', 1118);

    assert.ok(full.fullScreen && full.hidePointer);
    assert.equal(full.buttons.length, 0);

    const restored = run('key', 0, 15, 0);

    assert.ok(!restored.fullScreen && !restored.hidePointer);
    assert.equal(restored.buttons.length, 13);
    assert.equal(run('quit').code, 0);
    console.log('PMView Pro 3.23 trial, resize, Negative and full screen passed.');
}

/**
 * Checks navigation and bitmap layout across fresh guest sessions.
 */
function gallery() {
    const asset = (name) => read('web/demos/bitmap-viewer/' + name);
    const view = run(
        'load',
        'bitmap.zip',
        asset('bitmap.zip'),
        { example: 'bitmap', arguments: 'C:\\GALLERY.BMP' },
        'SPIRAL.BMP',
        asset('spiral.bmp'),
        'JULIA.BMP',
        asset('julia.bmp'),
    );

    assert.match(view.title, /Bitmap Viewer 1\.20/);
    assert.deepEqual(view.files, ['C:\\GALLERY.BMP', 'C:\\JULIA.BMP', 'C:\\SPIRAL.BMP']);
    assert.deepEqual(
        view.buttons.map((b) => [b.x, b.width]),
        [
            [6, 25],
            [41, 25],
            [66, 25],
        ],
    );
    assert.equal(view.icon.width, 32);

    // Bitmap Viewer 1.20 has distinct IDs for the menu and its buttons.
    const nextTool = 0x20ca;
    const previousTool = 0x20cb;
    const nextMenu = 202;
    const previousMenu = 203;
    const next = run('command', nextMenu);

    assert.notEqual(next.pixels.data[0], view.pixels.data[0]);
    assert.deepEqual(run('command', previousMenu).pixels.data, view.pixels.data);

    const single = run('command', 24330, 'C:\\JULIA.BMP');

    assert.match(single.title, /JULIA.BMP/);
    assert.equal(single.buttons.find((b) => b.id === nextTool)?.disabled, true);
    assert.equal(single.buttons.find((b) => b.id === previousTool)?.disabled, true);

    const again = run('command', 24330, 'C:\\GALLERY.BMP');
    const active = again.buttons.find((b) => b.id === nextTool);

    assert.equal(active?.disabled, false);
    assert.notEqual(run('toolbarKey', active.handle).pixels.data[0], again.pixels.data[0]);
    assert.equal(run('quit').code, 0);
    run('release');
}

/**
 * Compiles both socket examples against the real OS/2 import tables. The
 * VIO check returns a ULONG with the same bits as the signed wait sentinel.
 * The PM client must handle denied network access without a host request.
 * @param {Uint8Array} kit Prepared Virtual Pascal toolkit.
 * @returns {Promise<void>} Resolves when both offline guests pass.
 */
async function socketSamples(kit) {
    const success = 0;
    const resumeLimit = 32; // Bound the background thread's final PM message.
    const textInsetX = 2; // Pels inside the painted Go label.
    const textInsetY = 4;

    for (const sample of ['NETCHECK', 'PMHTTP']) {
        globalThis.pmCPU = await cpu();

        const result = run('compile', kit, read('examples/pascal/' + sample + '.PAS'));

        assert.equal(result.code, success, result.log);

        let view = run('load', sample + '.EXE', result.exe, '');

        if (sample === 'NETCHECK') {
            assert.equal(view.code, success);
            assert.match(
                view.output,
                /IPv4 and byte order OK\nService lookup OK\nSocket lifetime OK/,
            );
        } else {
            assert.equal(view.title, 'PM HTTP 1.0');

            const go = view.canvas.runs.find(([, , , text]) => text === 'Go');

            assert.ok(go);

            const [x, y] = go;

            view = run('click', x + textInsetX, y + textInsetY);

            for (let turn = 0; turn < resumeLimit && view.busy; turn++) {
                view = run('resume');
            }

            assert.ok(view.canvas.runs.some(([, , , text]) => text.includes('Access denied')));
            assert.equal(run('quit').code, success);
        }

        run('release');
        console.log('Compiled and ran', sample + '.PAS offline');
    }
}

/**
 * Builds PMApp from the shipped archive and checks the compiler and VIO input.
 * The guest compiler builds each sample before a fresh LX process runs it.
 * @returns {Promise<void>} Resolves once the available Pascal tests complete.
 */
async function pascal() {
    globalThis.pmCPU = await cpu();

    const kit = run('prepare-vp', read('web/pascal/vp21b279.zip'));

    globalThis.pmCPU = await cpu();

    const bad = run('compile', kit, Buffer.from('program Oops;\nbegin BadName end.'));

    assert.notEqual(bad.code, 0);
    assert.match(bad.log, /MAIN\.PAS\(2\): Error.+BadName/);
    assert.equal(bad.exe.length, 0);

    for (const sample of ['CONSOLE', 'HELLO', 'COAST', 'LIFE', 'UTF8']) {
        globalThis.pmCPU = await cpu();

        const result = run('compile', kit, read('web/demos/pascal/' + sample + '.PAS'));

        assert.equal(result.code, 0, result.log);

        const view = run('load', 'MAIN.EXE', result.exe, '');

        if (sample === 'CONSOLE') {
            assert.equal(view.output, 'Hello World!\n');
            assert.equal(view.code, 0);
        } else {
            const original = run('resize', 500, 320).canvas;
            const changed = run('click', 120, 120).canvas;

            if (sample === 'HELLO') {
                assert.equal(changed.runs[0][3], 'Hallo Welt!');
                assert.match(changed.runs[1][3], /für/);
            } else if (sample === 'UTF8') {
                const lines = original.runs.map((line) => line[3]);

                assert.ok(lines.includes('Zürich  ·  Genève'));
                assert.ok(lines.includes('Preis  € 12.50'));
                assert.ok(lines.includes('Tokyo  東京'));
                assert.ok(
                    changed.runs.some(
                        (line) => line[3] === '54 6F 6B 79 6F 20 20 E6 9D B1 E4 BA AC',
                    ),
                );
            } else {
                assert.ok(changed.marks.length > 150);
                assert.notDeepEqual(original.marks, changed.marks);
            }

            if (sample === 'COAST') {
                // Older desktop frames passed undefined when no child scrollbars were present.
                assert.equal(changed.scrollControls, undefined);
                assert.deepEqual(run('scroll', true, false, undefined).canvas.marks, changed.marks);
                assert.deepEqual(run('scroll', false, false).canvas.marks, changed.marks);

                run('beginDrag', 120, 120, 0);

                const moving = run('drag', 300, 120, false).canvas;
                const released = run('drag', 400, 120, true).canvas;

                assert.notDeepEqual(moving.marks, changed.marks);
                assert.notDeepEqual(released.marks, moving.marks);
                assert.deepEqual(run('drag', 50, 120, false).canvas.marks, released.marks);
            }

            if (sample === 'LIFE') {
                assert.notDeepEqual(run('click', 30, 310).canvas.marks, changed.marks);
                assert.deepEqual(run('click', 440, 310).canvas.marks, original.marks);
            }

            assert.equal(run('quit').code, 0);
        }

        run('release');
        console.log('Compiled and ran', sample + '.PAS');
    }

    await socketSamples(kit);

    globalThis.pmCPU = await cpu();

    let progress;

    globalThis.pmProgress = (runs) => {
        progress = runs.map((run) => run[0]).join('');
    };

    /** Resume a timed VIO turn without replacing its pending mouse packet. */
    async function input(...args) {
        let view = pmAction(...args);

        while (view?.busy) {
            await sleep(view.workerDelay);

            view = pmAction('vio-resume');
        }

        return view;
    }

    const ide = await input('ide', kit, read('web/demos/pascal/CONSOLE.PAS'));

    if (typeof ide === 'string' && ide.includes('with -IDE')) {
        delete globalThis.pmProgress;

        return;
    }

    const screen = (view) => view.runs.map((r) => r[0]).join('');
    //VIO input uses zero-based cells and the same bit masks as the browser editor
    const editColumn = 8;
    const menuRow = 0;
    const primaryButton = 1;
    const noButtons = 0;
    const noModifiers = 0;
    const controlKey = 4;
    const launchAttempts = 2; // Run again after the first child exits.

    assert.match(screen(ide), /MAIN\.PAS/);
    await input('ide-mouse', editColumn, menuRow, primaryButton);
    assert.match(screen(await input('ide-mouse', editColumn, menuRow, noButtons)), /Undo previous/);
    await input('ide-key', 'ArrowRight', noModifiers);
    assert.match(
        screen(await input('ide-key', 'ArrowDown', noModifiers)),
        /Search for text and replace/,
    );
    await input('ide-key', 'Escape', noModifiers);
    await input('ide-key', ' ', noModifiers);
    await input('ide-key', 'F2', noModifiers);
    assert.match(pmAction('decode', run('export', 'MAIN.PAS')), /^ program/);

    /** Wait for a build to advance through all guest-owned VIO timer turns. */
    async function build(modifiers) {
        const timeout = 30_000; // Milliseconds including a cold compiler cache.
        const until = Date.now() + timeout;

        let result = await input('ide-key', 'F9', modifiers);
        let executable;

        while (result.workerDelay > 0) {
            executable ??= result.launch;

            if (
                modifiers
                    ? executable && !screen(result).includes('Loading program')
                    : screen(result).includes('Success.')
            ) {
                break;
            }

            assert.ok(Date.now() < until, 'The IDE did not finish its command');
            await sleep(result.workerDelay);

            result = await input('vio-resume');
        }

        return { ...result, launch: executable ?? result.launch };
    }

    const made = await build(noModifiers);

    delete globalThis.pmProgress;
    assert.match(progress, /Compiling/);

    assert.match(screen(made), /Success\./);

    const exe = run('export', 'MAIN.EXE');

    for (let attempt = 0; attempt < launchAttempts; attempt++) {
        const started = await build(controlKey);

        assert.deepEqual(started.launch, exe);
        assert.doesNotMatch(screen(started), /Error|Loading program/);
        assert.match(screen(await input('ide-key', 'F10', noModifiers)), /F1 Help/);
        await input('ide-key', 'Escape', noModifiers);
    }

    run('release');
    assert.equal(run('load', 'MAIN.EXE', exe, '').output, 'Hello World!\n');
    run('release');
    console.log('VP2 editor, F2 Save, F9 Make and generated LX passed.');
}

/**
 * Verifies repeated full and partial transfers using the same bounded view.
 * @param {object} cpu Loaded x86 engine.
 */
function checkMemoryTransfers(cpu) {
    const engine = new cpu.Unicorn(4, 4);
    const handle = cpu.getValue(engine.handle_ptr, '*');
    const start = 65536;
    const size = 65536;

    try {
        engine.mem_map(start, size, 7);

        const buffer = cpu.pmTransfer();

        assert.equal(buffer.length, size);

        for (let round = 1; round <= 32; round++) {
            buffer.fill(round);
            assert.equal(cpu.pmWrite(handle, start, size), 0);
            buffer.fill(0);
            assert.equal(cpu.pmWrite(handle, start, 17), 0);
            assert.equal(cpu.pmRead(handle, start, size), 0);
            assert.equal(cpu.pmTransfer(), buffer);
            assert.equal(buffer[16], 0);
            assert.equal(buffer[17], round);
            assert.equal(buffer[size - 1], round);
        }

        assert.throws(() => cpu.pmWrite(handle, start, size + 1), RangeError);
        assert.throws(() => cpu.pmRead(handle, start, -1), RangeError);
        assert.notEqual(cpu.pmWrite(handle, start + size, 1), 0);
        assert.notEqual(cpu.pmRead(handle, start + size, 1), 0);
    } finally {
        engine.close();
    }
}

// A straight run of INC EAX instructions crosses three full translated blocks.
// Test both the first stop and resuming at the exact saved guest instruction.
/**
 * Verifies the emulator can suspend and resume at the expected instruction.
 * @param {object} cpu Loaded x86 engine.
 */
function checkBlockBudget(cpu) {
    const engine = new cpu.Unicorn(4, 4);
    const handle = cpu.getValue(engine.handle_ptr, '*');
    const start = 65536;

    try {
        engine.mem_map(start, 4096, 7);
        engine.mem_write(start, new Uint8Array(96).fill(0x40));

        const runBlocks = (offset, count) =>
            cpu._uc_emu_start(handle, BigInt(start + offset), BigInt(start + 96), 0n, count);

        assert.equal(runBlocks(0, 1), 0);
        assert.equal(cpu.pmReadRegister(handle, 19), 16);
        assert.equal(cpu.pmReadRegister(handle, 26), start + 16);
        assert.equal(runBlocks(16, 2), 0);
        assert.equal(cpu.pmReadRegister(handle, 19), 48);
        assert.equal(cpu.pmReadRegister(handle, 26), start + 48);
    } finally {
        engine.close();
    }
}

/**
 * Counts short x86 loops under one instruction allowance, then resumes the
 * same cached block in ordinary block mode. Each loop has a finite trip
 * count so that a missing hook returns an unexpected INT3 instead of hanging.
 * @param {object} cpu Generated x86 engine and its paired loader.
 */
function checkInstructionBudget(cpu) {
    const start = 0x10000;
    const pageBytes = 4096;
    const untilTrap = 0n;
    const noTimeout = 0n;
    const unit = 1; // 16 guest instructions in the typed CPU bridge.
    const turns = 64; // Enough to leave the branch taken across both calls.
    const invalid = 0; // Unicorn would disable its counter.
    const overflow = 0x10000000; // Multiplying by 16 wraps the Wasm32 counter.
    const loops = [
        // INC EAX, LOOP back, INT3. Eight two-instruction iterations fit.
        { bytes: [0x40, 0xe2, 0xfd, 0xcc], completed: 8 },
        // INC EAX, NOP, LOOP back, INT3. Stop before the sixth iteration.
        { bytes: [0x40, 0x90, 0xe2, 0xfc, 0xcc], completed: 5 },
    ];

    for (const { bytes, completed } of loops) {
        const engine = new cpu.Unicorn(cpu.ARCH_X86, cpu.MODE_32);
        const handle = cpu.getValue(engine.handle_ptr, '*');
        const entry = BigInt(start);

        try {
            engine.mem_map(start, pageBytes, cpu.PROT_READ | cpu.PROT_EXEC);
            engine.mem_write(start, Uint8Array.from(bytes));
            cpu.pmWriteRegister(handle, cpu.X86_REG_ECX, turns);

            for (const units of [invalid, overflow]) {
                assert.throws(
                    () => cpu.pmRunInstructions(handle, entry, untilTrap, noTimeout, units),
                    /Invalid CPU instruction allowance/,
                );
            }

            assert.equal(
                cpu.pmRunInstructions(handle, entry, untilTrap, noTimeout, unit),
                cpu.ERR_OK,
            );
            assert.equal(cpu.pmReadRegister(handle, cpu.X86_REG_EAX), completed);
            assert.equal(cpu.pmReadRegister(handle, cpu.X86_REG_EIP), start);
            assert.equal(cpu._uc_emu_start(handle, entry, untilTrap, noTimeout, unit), cpu.ERR_OK);
            assert.equal(cpu.pmReadRegister(handle, cpu.X86_REG_EAX), completed + 1);
            assert.equal(cpu.pmReadRegister(handle, cpu.X86_REG_EIP), start);
        } finally {
            engine.close();
        }
    }
}

/**
 * Runs one SysBench command through its last cooperative turn. Notices
 * from a helper count as failures even if the parent returns to Ready.
 * @param {number} command Menu command from the original application.
 * @returns {Promise<object>} Whether a delay was requested and the final guest log.
 */
async function runBenchmark(command) {
    let job = run('command', command);
    let waited = false;

    assert.ok(job.busy);

    for (;;) {
        assert.deepEqual(job.dialogs ?? [], []);

        if (!job.busy) {
            break;
        }

        if (job.delay > 0) {
            waited = true;

            await sleep(job.delay);
        }

        job = run('resume');
    }

    assert.match(job.title, /SysBench.*Ready/);

    return { waited, output: job.output || '' };
}

/**
 * Verifies CPU throughput, parallel virtual disks and a separate interval
 * measurement made by two synchronous launches of the original RUN helper.
 * @returns {Promise<boolean>} True if all disk rates are usable.
 */
async function checkSysbenchScores() {
    //original SysBench 0.9.5d commands, two virtual disks and percent CPU load
    const dhrystoneTest = 5121;
    const simultaneousIO = 5190;
    const cdProcessorUsage = 5308;
    const expandAll = 5108;
    const diskCount = 2;
    const fullLoad = 100;

    await runBenchmark(dhrystoneTest);

    const diskJob = await runBenchmark(simultaneousIO);
    const cdJob = await runBenchmark(cdProcessorUsage);

    assert.equal(diskJob.waited, paceMedia, 'Unexpected disk delay');
    assert.equal(cdJob.waited, paceMedia, 'Unexpected CD delay');

    const tree = run('command', expandAll).canvas;
    const rows = run('resize', tree.width, resultHeight).canvas.runs.map((row) => row[3]);
    const dhrystone = rows.find((row) => row.includes('Dhrystone'));
    const disks = rows.filter((row) => /^Disk .*Megabytes\/second/.test(row));
    const total = rows.find((row) => row.includes('Simultaneous I/O-marks'));
    const cdLoad = rows.find((row) => row.includes('CD-ROM use CPU load'));

    assert.match(dhrystone, /\d+\.\d+\s+VAX/);
    assert.equal(disks.length, diskCount);

    let failed = 0;

    for (const disk of disks) {
        assert.match(disk, /:\s+\d+\.\d+\s+Megabytes\/second\s*$/);

        if (/:\s+0+\.0+\s+Megabytes\/second/.test(disk)) {
            failed++;
        }
    }

    const errors = diskJob.output.match(/Disk read error\./g)?.length ?? 0;
    const zeroTotal = /:\s+0+\.0+\s+Simultaneous I\/O-marks/.test(total);

    assert.equal(failed, errors, 'Zero disk rates must match the guest read errors');
    assert.equal(zeroTotal, failed === diskCount, 'Inconsistent simultaneous disk total');
    assert.ok(!paceMedia || !failed, 'A paced disk test failed');
    assert.match(total, /:\s+\d+\.\d+\s+Simultaneous I\/O-marks\s*$/);
    assert.match(cdLoad, /:\s+\d+\.\d+\s+percent\s*$/);
    assert.ok(Number.parseFloat(cdLoad.split(':')[1]) <= fullLoad);

    return failed === 0;
}

/**
 * Boots the web runtime in Node and runs the guest compatibility suite.
 * @returns {Promise<void>} Resolves when all applicable checks pass.
 */
async function test() {
    globalThis.pmCPU = await cpu();
    globalThis.pmEmulate = (handle, start, end, timeout, count) =>
        pmCPU._uc_emu_start(handle, BigInt(start), BigInt(end), BigInt(timeout), count);

    checkMemoryTransfers(pmCPU);
    checkBlockBudget(pmCPU);
    checkInstructionBudget(pmCPU);
    checkIntegerCPU(pmCPU);

    const go = new Go();
    const hpfs = process.argv.includes('--hpfs');

    if (paceMedia) {
        go.env.PMANYWHERE_PACE_MEDIA = '1';
    }

    if (hpfs) {
        go.env.PMANYWHERE_FILESYSTEM = 'HPFS';
    }

    const instance = await instantiatePM(go, read('web/vendor/pm.wasm'));

    go.run(instance);
    assert.equal(run('font').source, 'Workplace Sans');
    assert.equal(typeof pmAction('font', new Uint8Array(12)), 'string');

    if (process.env.PMANYWHERE_TEST_FACE) {
        const data = fs.readFileSync(process.env.PMANYWHERE_TEST_FACE);

        assert.ok(run('font', data).source);
    } else if (process.env.PMANYWHERE_TEST_FONT) {
        const data = fs.readFileSync(process.env.PMANYWHERE_TEST_FONT);

        assert.equal(run('font', data).source, 'WarpSans');
    }

    console.log('PM screen font', run('font').source);

    if (fs.existsSync(path.join(root, 'apps/pmvos2e_323.exe'))) {
        checkPMView();
    }

    if (fs.existsSync(path.join(root, 'apps/sysb095d.zip'))) {
        const selection = { member: 'SYSBENCH.EXE', example: 'sysbench' };

        let config = run('load', 'sysb095d.zip', read('apps/sysb095d.zip'), selection);

        while (config.busy) {
            config = run('resume');
        }

        assert.ok(config.modal && config.canvas.fields.length);
        assert.match(config.output, /config\.sys\.\.\.OK/i);
        assert.doesNotMatch(config.output, /DosOpen|DosDevIOCtl/);

        let main = run('command', 5279);

        while (main.busy) {
            main = run('resume');
        }

        assert.match(main.title, /SysBench.*Ready/);

        if (!process.env.PMANYWHERE_SKIP_SYSBENCH_SCORES) {
            const validRates = await checkSysbenchScores();

            console.log('SysBench Dhrystone and CD CPU usage passed.');
            console.log(
                validRates
                    ? 'SysBench simultaneous disk I/O passed.'
                    : 'Verified the disk boundary error. No valid simultaneous I/O score.',
            );
        }

        assert.equal(run('quit').code, 0);
        run('release');
        console.log('SysBench startup and virtual device detection passed.');
    }

    if (fs.existsSync(path.join(root, 'apps/mixom200.zip'))) {
        const settings = run('load', 'mixom200.zip', read('apps/mixom200.zip'), 'MIXOMAT.EXE');

        assert.ok(settings.modal);
        assert.equal(settings.letters, 'C');
        assert.equal(settings.canvas.controls.width, settings.canvas.width);
        assert.equal(settings.canvas.fields[0].text, '220H');

        const classic = run('theme', 'warp3').canvas;

        assert.ok(classic.width > settings.canvas.width);

        for (const theme of ['candybarz', 'ecs', 'warp4']) {
            const current = run('theme', theme).canvas;

            assert.equal(current.width, settings.canvas.width);
            assert.equal(current.fields[0].text, '220H');
            assert.ok(current.runs.some((r) => r[3] === 'General 1'));
        }

        const mix = run('command', 1);

        assert.ok(mix.canvas.dialog && mix.canvas.marks.length > 100);
        assert.match(mix.title, /Mixomat/);
        assert.equal(mix.icon.width, 40);
        assert.equal(mix.icon.height, 40);

        const moved = run('click', 210, 12);

        assert.notDeepEqual(moved.canvas.marks, mix.canvas.marks);
        assert.equal(run('quit').code, 0);
        run('release');
        console.log('Mixomat guest mixer passed.');
    }

    for (const name of ['edp100.zip', 'edp101b2.zip']) {
        if (!fs.existsSync(path.join(root, 'apps', name))) {
            continue;
        }

        const editor = run(
            'load',
            name,
            read('apps/' + name),
            '',
            'NOTES.TXT',
            new TextEncoder().encode('Hallo Welt!\r\nSecond Line\r\n'),
        );

        assert.ok(editor.canvas.caret);

        const about = run('command', 999);

        assert.equal(about.canvas.picture.image.width, 340);
        assert.equal(about.canvas.picture.image.height, 180);
        assert.equal(run('command', 1).modal, false);

        //the original 1.00 release has no toolbar
        assert.equal(editor.buttons.length, name === 'edp101b2.zip' ? 11 : 0);
        assert.ok(editor.buttons.every((button) => button.icon));
        assert.match(editor.title, /Editor\+/);

        const typed = run('key', 66, 0, 0);

        assert.equal(typed.canvas.runs[0][3], 'Ballo Welt!');
        run('key', 0, 33, 0);
        assert.equal(
            new TextDecoder().decode(run('export', 'C:\\NOTES.TXT')),
            'Ballo Welt!\r\nSecond Line\r\n',
        );

        if (name === 'edp101b2.zip') {
            const calc = run('command', 601);

            assert.equal(calc.title, 'Calc');
            assert.notEqual(calc.frameID, editor.frameID);
            assert.equal(run('quit').frameID, editor.frameID);

            const accept = 1; // DID_OK in each Editor+ options dialog.
            const optionsCommands = [701, 1001, 1002, 1003]; // Original commands that open Editor Options.

            for (const id of optionsCommands) {
                const options = run('command', id);

                assert.ok(options.modal);
                assert.equal(options.frameID, editor.frameID);

                const owner = run('ownerSnapshot');
                const restored = run('command', accept);

                assert.equal(restored.modal, false);

                for (const state of [owner, restored]) {
                    assert.equal(state.buttons.length, editor.buttons.length);
                    assert.ok(state.buttons.every((button) => button.icon));
                }
            }
        }

        assert.equal(run('quit').code, 0);
        run('release');
        console.log('Editor+ open, type and save passed', name);
    }

    await pascal();
    gallery();
    await fileBrowser(hpfs);
    gallery();
    console.log('WebAssembly Bitmap Viewer and File Browser passed.');
}

// Drive actual guest-drawn rows. A precomputed list of host files cannot
// satisfy the paint, history, XML and reload checks.
/**
 * Drives File Browser through the same actions as a browser session.
 * @param {boolean} hpfs Check the optional HPFS allocation unit instead of JFS.
 * @returns {Promise<void>} Resolves once window and filesystem checks pass.
 */
async function fileBrowser(hpfs) {
    const asset = (name) => read('web/demos/file-browser/' + name);
    const open = run(
        'load',
        'fbrowser.zip',
        asset('fbrowser.zip'),
        { member: 'FBROWSER.EXE', example: 'files', arguments: 'C:\\' },
        'NOTES.TXT',
        asset('notes.txt'),
        'HELLO.XML',
        asset('hello.xml'),
    );

    assert.match(open.title, /File Browser/);

    const title = run('caption', 96);

    assert.ok(title.w > 0 && title.h > 0 && title.data.some((value) => value !== 0));
    assert.equal(run('caption', 144).width, Math.round(title.w * 1.5));
    assert.equal(open.notice, '');
    assert.equal(open.browser.address, 'C:\\');

    // The two empty floppy drives appear in the guest toolbar only.
    const navigationCount = 4;
    const labels = ['Unregistered', 'A:', 'B:', 'C:'];

    assert.equal(open.letters, 'C');
    assert.equal(open.buttons.length, navigationCount + labels.length);
    assert.deepEqual(
        open.buttons.slice(navigationCount).map((b) => b.label),
        labels,
    );
    assert.equal(open.browser.caption.text.trim(), 'Address:');
    assert.equal(open.browser.field.width, 300);

    const [tx, ty, , caption, ink, glyphs] = open.browser.toolText[0];

    assert.equal(caption, 'Address: ');

    if (process.env.PMANYWHERE_TEST_FONT && !process.env.PMANYWHERE_TEST_FACE) {
        assert.equal(glyphs.w, 42);
    }

    assert.equal(open.browser.caption.width, glyphs.w + 7);
    assert.equal(open.browser.field.height, glyphs.h + 6);
    assert.ok(open.browser.entry.width < open.browser.field.width);
    assert.ok(
        open.browser.toolMarks.some(
            ([x, y, w, h, rgb]) =>
                x === tx && y === ty + glyphs.h && w === glyphs.w && h === 1 && rgb === ink,
        ),
    );
    assert.ok(open.browser.icons.length >= 6);
    assert.equal(open.browser.tree, 128);
    assert.ok(open.browser.toolMarks.length >= 13);
    assert.ok(open.buttons.every((b) => b.ownerDraw));
    assert.ok(open.browser.icons.every((icon) => icon[4].width === 20 && icon[4].height === 20));

    for (const b of open.buttons.slice(0, navigationCount)) {
        assert.equal(b.icon.width, b.width);
        assert.equal(b.icon.height, b.height);
    }

    const root = run('resize', 740, 408);

    assert.ok(root.browser.runs.some((r) => r[3] === 'SDK'));

    const c = root.browser.runs.find(
        (r) => r[0] < root.browser.tree && r[1] >= root.browser.treeTop && r[3] === 'C:\\',
    );
    const tick = run('move', 18, c[1] + 6).browser;

    assert.equal(tick.hoverDelay, 100);

    await sleep(tick.hoverDelay);

    const rotated = run('workerWake').browser;

    assert.notEqual(rotated.hoverSerial, tick.hoverSerial);
    run('move', -1, -1);

    const preview = run('click', 18, c[1] + 6).browser;

    assert.ok(preview.runs.some((r) => r[0] < preview.tree && r[3] === 'SDK'));

    const row = root.browser.runs.find((r) => r[3] === 'NOTES.TXT');

    assert.ok(row);

    const hot = run('move', row[0] + 3, row[1] + 6);

    assert.ok(hot.browser.status.some((s) => s.includes('NOTES.TXT')));
    assert.equal(run('move', row[0] + 4, row[1] + 6).unchanged, true);

    const xmlRow = root.browser.runs.find((r) => r[3] === 'HELLO.XML');
    const other = run('move', xmlRow[0] + 3, xmlRow[1] + 6).browser;

    assert.equal(other.statusText.length, hot.browser.statusText.length);
    assert.ok(!other.status.some((s) => s.includes('NOTES.TXT')));

    const context = run('context', row[0] + 3, row[1] + 6);
    const openMenu = context.context.items.find((item) => item.id === 300);

    assert.equal(openMenu.defaultID, 110);
    assert.ok(openMenu.children.some((item) => item.id === 303));
    assert.ok(!context.context.items.some((item) => item.id === 303));

    const second = run('command', 100);

    assert.notEqual(second.frameID, context.frameID);
    assert.equal(run('address', 'C:\\SDK').browser.address, 'C:\\SDK');
    assert.equal(run('activateFrame', context.frameID), true);
    assert.equal(run('snapshot').browser.address, 'C:\\');
    assert.equal(run('activateFrame', second.frameID), true);
    assert.equal(run('quit').frameID, context.frameID);

    // The guest may replace the entire strip when the viewer changes.
    const nav = { back: 102, forward: 103, home: 104, reload: 105, cancel: 141 };

    /** Clicks the live button, including the same tracking path as the UI. */
    function activate(id) {
        const button = run('snapshot').buttons.find((b) => b.id === id);

        assert.ok(button && !button.disabled, 'expected enabled toolbar button ' + id);

        const x = Math.floor(button.width / 2);
        const y = Math.floor(button.height / 2);

        run('toolbarPointer', button.handle, 'enter', x, y);
        run('toolbarPointer', button.handle, 'down', x, y);

        const result = run('toolbarPointer', button.handle, 'up', x, y);

        run('toolbarPointer', button.handle, 'leave', x, y);

        return result.browser;
    }

    const notes = run('click', row[0] + 3, row[1] + 6);

    assert.match(notes.browser.address, /NOTES\.TXT/);
    assert.ok(notes.browser.runs.some((r) => r[3].includes('PM Anywhere')));
    assert.equal(activate(nav.back).address, 'C:\\');
    assert.equal(activate(nav.forward).address, notes.browser.address);
    assert.equal(activate(nav.back).address, 'C:\\');

    const noModifiers = 0; // No KC_* modifiers during a primary press.
    const escape = 15; // OS/2 VK_ESC.

    /** Click both controls through the physical pointer path used by the hosts. */
    function clickFrame(box, opensOnPress) {
        const x = Math.floor(box.x + box.width / 2);
        const y = -Math.ceil(box.y + box.height / 2);
        const down = run('beginDrag', x, y, noModifiers);

        assert.equal(Boolean(down.browser.popup), opensOnPress);

        return run('drag', x, y, true).browser;
    }

    const { field, entry } = open.browser;
    const buttonLeft = entry.x + entry.width;
    const arrow = { ...field, x: buttonLeft, width: field.x + field.width - buttonLeft };
    const popup = clickFrame(arrow, true).popup;

    assert.deepEqual(
        popup.runs.map((r) => r[3]),
        ['C:\\', notes.browser.address],
    );
    assert.equal(popup.width, open.browser.field.width);
    assert.equal(run('dismissPopup').browser.popup, null);
    clickFrame(arrow, true);
    assert.equal(run('popupKey', 24).browser.popup.runs[1][2], -45);
    assert.equal(run('popupKey', 30).browser.address, notes.browser.address);

    const previous = clickFrame(arrow, true).popup.runs[1];

    assert.equal(run('popupClick', previous[0] + 1, previous[1] + 6).browser.address, 'C:\\');
    clickFrame(arrow, true);
    assert.equal(run('popupKey', escape).browser.popup, null);

    run('import', 'TEST.TXT', Buffer.from('Reloaded in Wasm.'));
    assert.ok(activate(nav.reload).runs.some((r) => r[3] === 'TEST.TXT'));
    assert.ok(
        run('address', 'C:\\TEST.TXT').browser.runs.some((r) => r[3] === 'Reloaded in Wasm.'),
    );

    const xml = run('address', 'C:\\HELLO.XML');

    assert.ok(xml.browser.runs.some((r) => r[3] === 'hello'));
    assert.equal(activate(nav.home).address, 'about:help');
    run(
        'import',
        'LONG.TXT',
        Buffer.from(Array.from({ length: 75 }, (_, i) => 'Line ' + i).join('\r\n')),
    );

    const first = run('address', 'LONG.TXT').browser.runs[0][3];

    assert.equal(first, 'Line 0');
    assert.notEqual(run('scroll', true, true).browser.runs[0][3], first);

    const fileObject = new File(['Mounted inside Wasm.'], 'Readme.txt');
    const english = (en) => en;

    await assert.rejects(folderEntries([fileObject], english), /Folder selection/);
    Object.defineProperty(fileObject, 'webkitRelativePath', { value: 'Chosen/Manuals/Readme.txt' });

    const rows = await folderEntries([fileObject], english);

    assert.equal(rows[0][0], 'Manuals/Readme.txt');

    const beforeMount = run('snapshot').browser;
    const mounted = run('mount', 'D', rows);
    const snapshot = run('snapshot');
    const afterMount = snapshot.browser;

    assert.equal(mounted.path, 'D:\\');

    assert.equal(afterMount.address, beforeMount.address);
    assert.equal(snapshot.letters, 'CD');
    assert.deepEqual(
        afterMount.runs.map((row) => row[3]),
        beforeMount.runs.map((row) => row[3]),
    );

    const navigation = run('address', mounted.path);
    const drive = navigation.browser;

    assert.equal(navigation.letters, 'CD');
    assert.ok(drive.runs.some((r) => r[3] === 'MANUALS'));

    const folder = drive.icons.find((r) => r[0] >= drive.split + drive.tree);
    const sub = run('click', folder[0] + 10, folder[1] + 10).browser;

    assert.ok(sub.runs.some((r) => r[3] === 'README.TXT'));

    const note = sub.runs.find((r) => r[3] === 'README.TXT');
    // A change of font changes the gap between icon and text origins.
    const midline = note[1] + note[5].h / 2;
    const file = sub.icons.find(
        ([x, y, w, h]) => x >= sub.split + sub.tree && y <= midline && midline < y + h,
    );

    assert.ok(file, 'mounted file icon should align with the label');

    const doc = run('click', file[0] + 10, file[1] + 10).browser;

    assert.ok(doc.runs.some((r) => r[3] === 'Mounted inside Wasm.'));
    assert.equal(typeof pmAction('mount', 'E', [['../escape', Buffer.alloc(1)]]), 'string');

    // The guest only enumerates drives when the user reopens the tree.
    const showTree = 189; // File Browser 1.01, View > Show tree.

    let back = run('address', 'C:\\');

    for (const visible of [false, true]) {
        const pane = back.browser;
        const x = Math.floor((pane.width + pane.tree) / 2);
        const y = Math.floor(pane.height / 2);

        assert.ok(run('context', x, y).context);

        back = run('command', showTree);

        assert.equal(back.browser.tree > 0, visible);
    }

    assert.equal(back.letters, 'CD');
    assert.deepEqual(
        back.buttons.slice(navigationCount).map((b) => b.label),
        [...labels, 'D:'],
    );

    const rootD = activate(back.buttons.find((b) => b.label === 'D:').id);

    assert.equal(rootD.address, 'D:\\');

    const branch = rootD.runs.find(
        (r) => r[0] < rootD.tree && r[1] >= rootD.treeTop && r[3] === 'D:\\',
    );

    assert.ok(branch);

    let expanded = rootD;

    const child = (v) => v.runs.find((r) => r[0] < v.tree && r[3] === 'MANUALS');

    if (!child(expanded)) {
        expanded = run('click', 18, branch[1] + 6).browser;
    }

    const item = child(expanded);

    assert.ok(item);
    assert.equal(run('click', item[0] + 2, item[1] + 6).browser.address, 'D:\\MANUALS');

    const treeMenu = run('context', 24, branch[1] + 6).context;

    assert.ok(treeMenu.items.some((i) => i.label.includes('Rescan')));
    assert.equal(run('dismissContext').context, undefined);

    const folderMenu = run('context', 390, 195).context;

    assert.ok(folderMenu.items.some((i) => i.children.length));
    run('dismissContext');

    const opened = run('address', 'C:\\NOTES.TXT');
    const previousButton = opened.buttons.find((b) => b.id === nav.back);
    const historyPopup = run(
        'toolbarPointer',
        previousButton.handle,
        'context',
        Math.floor(previousButton.width / 2),
        Math.floor(previousButton.height / 2),
    ).browser.popup;

    assert.match(historyPopup.text, /History Back/);
    assert.equal(run('popupKey', escape).browser.popup, null);

    const textMenu = run('context', 390, 195).context;
    const goBack = textMenu.items.find((b) => b.label.includes('Back'));

    assert.ok(goBack);
    assert.equal(run('command', goBack.id).browser.address, 'D:\\MANUALS');

    const bookmarks = clickFrame(open.browser.caption, false).popup;
    const settings = bookmarks.runs.find((r) => r[3] === 'Settings');
    const hover = run('popupMove', bookmarks.handle, settings[0] + 3, settings[1] + 6).browser
        .popup;

    assert.ok(hover.serial && hover.delay);

    await sleep(hover.delay);

    const submenu = run('workerWake').browser.popup;

    assert.equal(submenu.parents.length, 1);

    const drives = bookmarks.runs.find((r) => r[3] === 'Drives');
    const returned = run('popupMove', bookmarks.handle, drives[0] + 3, drives[1] + 6).browser.popup;

    assert.equal(returned.handle, bookmarks.handle);

    const reopened = run('popupMove', bookmarks.handle, settings[0] + 3, settings[1] + 6).browser
        .popup;

    await sleep(reopened.delay);

    const again = run('workerWake').browser.popup;
    const general = again.runs.find((r) => r[3] === 'General');
    const form = run('popupClick', general[0] + 3, general[1] + 6).browser;

    assert.equal(form.address, 'about:settings(general)');
    assert.ok(form.runs.some((r) => r[3] === 'Save last link'));
    assert.ok(form.runs.some((r) => r[3] === 'Save'));
    assert.ok(form.runs.some((r) => r[3] === 'Open new window with same URL'));

    const maximum = form.fields.find((f) => f.text === '10');

    assert.ok(maximum);

    const changed = run('field', maximum.handle, '17', -1).browser.fields;

    assert.ok(changed.some((f) => f.text === '17'));
    assert.ok(changed.some((f) => f.choices?.includes('Bottom')));

    const cancelled = activate(nav.cancel);

    assert.ok(cancelled.fields.some((f) => f.text === '10'));

    const replacements = run('address', 'about:settings(replacelist)').browser.fields;

    assert.ok(replacements.some((field) => field.list && field.choices.includes('localhost')));
    assert.ok(replacements.some((field) => field.text === 'http://127.0.0.1'));

    const colors = run('address', 'about:settings(color)').browser.fields;

    assert.ok(colors.some((field) => field.list && field.choices.includes('Background')));
    assert.equal(run('address', 'C:\\').browser.fields.length, 0);

    // File Browser formats these values from FILESTATUS3 inside the guest.
    const startup = run('address', 'about:file(C:\\AUTOEXEC.BAT)').browser;
    const library = run('address', 'about:file(C:\\FBCHOOK.DLL)').browser;
    const startupAllocation = hpfs ? '512 bytes' : '4 KB';
    const libraryAllocation = hpfs ? '36.500 KB' : '40 KB';

    assert.ok(startup.runs.some((row) => row[3] === '40 bytes'));
    assert.ok(startup.runs.some((row) => row[3] === startupAllocation));
    assert.ok(!startup.runs.some((row) => row[3].includes('-1980 ')));
    assert.ok(library.runs.some((row) => row[3] === '2-10-2001 5:47:48 pm'));
    assert.ok(library.runs.some((row) => row[3] === '36.381 KB'));
    assert.ok(library.runs.some((row) => row[3] === libraryAllocation));
    assert.equal(run('quit').code, 0);
    run('release');
}

test().catch((error) => {
    console.error(error);

    process.exitCode = 1;
});
