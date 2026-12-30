/**
 * @file Measures original OS/2 programs in fresh native and browser sessions.
 * Run with --help for the workloads and host requirements.
 */
'use strict';

const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { parseArgs } = require('node:util');

const { runWeb } = require('./benchmark-web.cjs');

const project = path.resolve(__dirname, '..');
const bundled = ['bitmapViewer', 'fileBrowser', 'editor', 'mixomat'];
const downloads = new Map([
    ['pmview', 'pmvos2e_323.exe'],
    ['sysbench', 'sysb095d.zip'],
]);

const steps = 20;
const longFrame = 50;
const help = [
    'node scripts/benchmark.cjs [options]',
    '',
    '--host web|native|both   Default web. Native uses Tk on a graphical host.',
    '--apps list              Comma-separated shortcut IDs. Default ' + bundled.join(','),
    '                         Optional pmview and sysbench use originals in apps/.',
    '--runs N                 Fresh runs per program, default 3 or 1 with --extended.',
    '--drag                   Send 24 mouse moves at 60 Hz each way on resizable web frames.',
    '--extended               Include Dhrystone, PM Graphics and DIVE. Allow several minutes per run.',
    '--scale N                Browser pixel ratio, default 1. Native uses the monitor DPI.',
    '--web-root directory     Local offline desktop, default demo/.',
    '--out file               Save measurements and environment in a new JSON file.',
    '',
    'Browser runs require Playwright. Native runs require Go and the desktop dependencies.',
].join('\n');

/**
 * Parses explicit benchmark options before building or opening any windows.
 * @param {string[]} args Command-line arguments after the script name.
 * @returns {object} Validated workloads and runner settings.
 */
function settings(args) {
    const { values } = parseArgs({
        args,
        options: {
            host: { type: 'string', default: 'web' },
            apps: { type: 'string' },
            runs: { type: 'string' },
            drag: { type: 'boolean' },
            extended: { type: 'boolean' },
            scale: { type: 'string', default: '1' },
            'web-root': { type: 'string', default: path.join(project, 'demo') },
            out: { type: 'string' },
        },
    });
    const apps = values.apps?.split(',') ?? [...bundled];
    const runs = Number(values.runs ?? (values.extended ? 1 : 3));
    const scale = Number(values.scale);

    assert.ok(['native', 'web', 'both'].includes(values.host), 'Use --host native, web or both');
    assert.ok(!values.drag || values.host !== 'native', '--drag requires --host web or both');
    assert.ok(Number.isSafeInteger(runs) && runs > 0, '--runs requires a positive integer');
    assert.ok(scale >= 1 && scale <= 4, '--scale must be between 1 and 4');
    assert.equal(new Set(apps).size, apps.length, 'Duplicate application');

    if (values.extended && !apps.includes('sysbench')) {
        apps.push('sysbench');
    }

    for (const app of apps) {
        assert.ok(bundled.includes(app) || downloads.has(app), 'Unknown application ' + app);
    }

    if (values.drag) {
        assert.ok(
            apps.some((app) => app !== 'mixomat'),
            'Mixomat has a fixed frame',
        );
    }

    if (values.out !== undefined) {
        assert.ok(values.out && !fs.existsSync(values.out), '--out requires a new file');
        fs.accessSync(path.dirname(values.out), fs.constants.W_OK);
    }

    return {
        hosts: values.host === 'both' ? ['native', 'web'] : [values.host],
        apps,
        runs,
        steps,
        scale,
        extended: !!values.extended,
        drag: !!values.drag,
        root: path.resolve(values['web-root']),
        out: values.out,
    };
}

/**
 * Computes a median and nearest-rank p95 without mutating chronological samples.
 * @param {number[]} values Nonnegative measurements.
 * @returns {object} Count, median, 95th percentile and worst observation.
 */
function distribution(values) {
    assert.ok(values.length && values.every((v) => Number.isFinite(v) && v >= 0), 'Invalid sample');

    const sorted = [...values].sort((a, b) => a - b);
    const n = sorted.length;
    const middle = Math.floor(n / 2);

    return {
        n,
        median: (sorted[middle] + sorted[Math.floor((n - 1) / 2)]) / 2,
        p95: sorted[Math.ceil(n * 0.95) - 1],
        worst: sorted[n - 1],
    };
}

/**
 * Validates the guest's original numbers even when a test merely returned Ready.
 * @param {string[]} rows Expanded SysBench text.
 * @returns {object[]} Verified individual results with their original units.
 */
function sysbenchScores(rows) {
    const pixels = 'Million pixels/second';
    const frames = 'fps normalised to 640x480x256';
    const labels = new Map([
        ['Dhrystone', 'VAX 11/780 MIPS equivalent'],
        ['BitBlt S->S copy', pixels],
        ['BitBlt M->S copy', pixels],
        ['Filled Rectangle', pixels],
        ['Pattern Fill', pixels],
        ['Vertical Lines', pixels],
        ['Horizontal Lines', pixels],
        ['Diagonal Lines', pixels],
        ['Text Render', pixels],
        ['Video bus bandwidth', 'Megabytes/second'],
        ['DIVE fun', frames],
        ['M->S, DD, 1.00:1', frames],
        ['PM Graphics total', 'PM-Graphics-marks'],
        ['DIVE total', 'DIVE-marks'],
    ]);
    const totals = new Map([
        ['PM-Graphics-marks', 'PM Graphics total'],
        ['DIVE-marks', 'DIVE total'],
    ]);
    const results = new Map();

    for (const row of rows) {
        const match = /^(.+?)\s+:\s+(\d+\.\d+)\s+(.+)$/.exec(row.trim());

        if (!match) {
            continue;
        }

        const label = match[1].replace(/\s+/g, ' ');
        const unit = match[3];
        const name = label === 'Total' ? totals.get(unit) : label;
        const value = Number(match[2]);

        if (labels.has(name)) {
            assert.equal(unit, labels.get(name), 'Wrong SysBench unit for ' + name);
            assert.ok(!results.has(name), 'Duplicate result ' + name);
            assert.ok(Number.isFinite(value) && value > 0, 'Invalid result ' + name);
            results.set(name, { name, value, unit });
        }
    }

    for (const label of labels.keys()) {
        assert.ok(results.has(label), 'Missing SysBench result ' + label);
    }

    return [...results.values()];
}

/**
 * Checks that every requested action produced measurements before aggregation.
 * @param {object} options Program and run settings.
 * @param {object[]} samples Observations from a single fresh process or context.
 * @returns {object} Timings and only the selected numeric guest results.
 */
function validate(options, samples) {
    const { app, host, extended } = options;
    const expected = new Map([
        ['bitmapViewer', 'next'],
        ['fileBrowser', 'hover'],
        ['editor', 'type'],
        ['mixomat', 'tab'],
        ['pmview', 'negative'],
        ['sysbench', 'accept'],
    ]);
    const result = { host, app, samples };

    /** Counts repetitions without changing the timestamp order. */
    function count(step) {
        return samples.filter((sample) => sample.step === step).length;
    }

    for (const sample of samples) {
        assert.ok(
            Number.isFinite(sample.ms) && sample.ms >= 0,
            'Invalid timing for ' + sample.step,
        );
    }

    assert.equal(count('open'), 1);
    assert.equal(count(expected.get(app)), 1);
    assert.equal(count('resize'), app === 'mixomat' ? 0 : steps);

    if (host === 'web') {
        for (const sample of samples) {
            if (sample.step.endsWith('open')) {
                assert.ok(
                    sample.visible > 0 && sample.ms >= sample.visible,
                    'Launch timing missing',
                );
            }
        }

        assert.equal(count('repeat open'), 1);
        assert.equal(count('repeat ' + expected.get(app)), 1);

        if (app === 'bitmapViewer') {
            assert.equal(count('shortcuts'), 1);
        }

        if (options.drag && app !== 'mixomat') {
            for (const step of ['drag out', 'drag back']) {
                assert.equal(count(step), 1, 'Missing ' + step);

                const sample = samples.find((row) => row.step === step);

                assert.ok(sample.issued > 0 && sample.resizes > 0, 'Missing input or resize');
                assert.ok(sample.release >= 0 && sample.release <= sample.ms, 'Invalid release');
                assert.ok(sample.maxGap >= 0 && sample.maxGap <= sample.ms, 'Invalid frame gap');
            }
        }
    }

    if (app === 'pmview') {
        if (host === 'web') {
            const expectedVisits = 1; // Each label identifies one visit in this browser context.

            for (const prefix of ['', 'repeat ']) {
                for (const step of ['file dialog', 'file thumbnails', 'cancel file dialog']) {
                    const name = prefix + step;

                    assert.equal(count(name), expectedVisits, 'Missing or duplicate ' + name);
                }
            }
        }

        if (host === 'web' && options.drag) {
            assert.equal(count('selection'), 1, 'Missing PMView selection');
        }

        for (const action of ['undo', 'solarize dialog', 'solarize', 'undo solarize']) {
            assert.equal(count(action), 1, 'Missing PMView step ' + action);
        }
    }

    if (app === 'sysbench') {
        assert.equal(count('expand'), 1);
        assert.equal(count('scroll'), steps);

        if (extended) {
            for (const action of ['Dhrystone', 'PM Graphics', 'DIVE']) {
                assert.equal(count(action), 1, 'Missing SysBench step ' + action);
            }

            const dive = samples.find((item) => item.step === 'DIVE');

            result.scores = sysbenchScores(dive.rows);

            delete dive.rows;
        }
    }

    return result;
}

/**
 * Starts one disposable native process per launch. Build time and the process
 * loader are outside its clock. Each Tk session runs on the startup thread.
 * @param {string} executable Test binary built from this checkout.
 * @param {object} options Selected guest and optional SysBench workloads.
 * @returns {object[]} Verified native observations.
 */
function runNative(executable, options) {
    const env = {
        ...process.env,
        PMANYWHERE_BENCH_APP: options.app,
        PMANYWHERE_BENCH_EXTENDED: options.extended ? '1' : '0',
    };

    if (process.platform === 'win32') {
        env.PMANYWHERE_TK_DIR ||= path.join(project, 'release', 'tk');
        env.PMANYWHERE_UNICORN ||= path.join(project, 'release', 'unicorn.dll');
    }

    const output = execFileSync(executable, [], {
        cwd: path.join(project, 'internal', 'desktop'),
        encoding: 'utf8',
        env,
        timeout: (options.extended ? 20 : 2) * 60 * 1000,
    });

    return JSON.parse(output);
}

/**
 * Opens a dedicated headless browser using the project's PM_BROWSER setting.
 * @returns {Promise<import('playwright').Browser>} Browser owned by the caller.
 */
async function openBrowser() {
    const { chromium, firefox, webkit } = require('playwright');
    const engine = process.env.PM_BROWSER || (process.platform === 'win32' ? 'msedge' : 'chromium');

    switch (engine) {
        case 'firefox':
            return firefox.launch();

        case 'webkit':
            return webkit.launch();

        case 'chromium':
            return chromium.launch();

        default:
            return chromium.launch({ channel: engine });
    }
}

/**
 * Exposes the checkout's private Unix libraries at the relative path used by
 * hostlib.Directory. An unpackaged checkout keeps the normal system search.
 * @param {string} checkout PM Anywhere source directory.
 * @param {string} directory Private directory for one benchmark executable.
 * @returns {string|undefined} Temporary link to remove on exit, if created.
 */
function linkBenchmarkLibraries(checkout, directory) {
    if (process.platform === 'win32') {
        return;
    }

    const source = path.join(checkout, 'release', 'lib');
    const bundle = path.join(source, 'pm-anywhere');

    if (!fs.statSync(bundle, { throwIfNoEntry: false })) {
        return;
    }

    const link = path.join(directory, 'lib');

    fs.symlinkSync(source, link, 'dir');

    return link;
}

/**
 * Initializes one host at a time and runs workloads serially.
 * @param {string} host Native or web adapter.
 * @param {object} options Validated command-line options.
 * @param {object} report Receives the measured data and tool versions.
 */
async function runHost(host, options, report) {
    let executable;
    let browser;
    let directory;
    let libraries;

    try {
        if (host === 'native') {
            directory = fs.mkdtempSync(path.join(os.tmpdir(), 'pm-bench-'));
            executable = path.join(directory, process.platform === 'win32' ? 'bench.exe' : 'bench');

            libraries = linkBenchmarkLibraries(project, directory);

            execFileSync('go', ['test', '-c', '-o', executable, './internal/desktop'], {
                cwd: project,
                stdio: 'inherit',
            });

            report.go = execFileSync('go', ['version'], { cwd: project, encoding: 'utf8' }).trim();
        } else {
            browser = await openBrowser();

            report.browser = browser.browserType().name() + ' ' + browser.version();
            report.deviceScaleFactor = options.scale;
        }

        for (let round = 1; round <= options.runs; round++) {
            for (const app of options.apps) {
                const archive = downloads.has(app)
                    ? path.join(project, 'apps', downloads.get(app))
                    : null;
                const task = { ...options, host, app, archive };

                console.error(host, app, round + '/' + options.runs);

                const samples = browser ? await runWeb(browser, task) : runNative(executable, task);
                const data = validate(task, samples);

                report.runs.push({ round, ...data });
            }
        }
    } finally {
        if (browser) {
            await browser.close();
        }

        if (executable && fs.existsSync(executable)) {
            fs.unlinkSync(executable);
        }

        if (libraries) {
            fs.unlinkSync(libraries);
        }

        if (directory) {
            fs.rmdirSync(directory);
        }
    }
}

/**
 * Groups identical operations while retaining every slow step in a resize.
 * @param {object[]} runs Validated runs in execution order.
 * @returns {object[]} Stable table of per-host timings in milliseconds.
 */
function summarize(runs) {
    const groups = new Map();

    for (const { host, app, samples } of runs) {
        for (const sample of samples) {
            const key = [host, app, sample.step].join('/');

            if (!groups.has(key)) {
                groups.set(key, []);
            }

            groups.get(key).push(sample);
        }
    }

    const rows = [];

    for (const [key, samples] of groups) {
        const values = samples.map((sample) => sample.ms);
        const stats = distribution(values);

        /** Reports only measured components. Missing columns remain absent. */
        function median(field) {
            if (samples[0][field] !== undefined) {
                return distribution(samples.map((row) => row[field])).median;
            }
        }

        rows.push({
            key,
            ...stats,
            over50ms: values.filter((ms) => ms > longFrame).length,
            visible: median('visible'),
            prepare: median('prepare'),
            runtime: median('runtime'),
            emulation: median('emulation'),
            render: median('render'),
            longest: median('longest'),
            issued: median('issued'),
            moves: median('moves'),
            release: median('release'),
            releaseWait: median('releaseWait'),
            maxGap: median('maxGap'),
            inputWait: median('inputWait'),
            frameWidths: median('frameWidths'),
            resizes: median('resizes'),
        });
    }

    return rows;
}

/**
 * Keeps the console readable while JSON retains full precision and all columns.
 * @param {object[]} rows Measurements to display together.
 * @param {string[]} fields Columns relevant to this view.
 */
function printTable(rows, fields) {
    const table = [];

    for (const row of rows) {
        const record = { key: row.key };

        for (const field of fields) {
            const value = row[field];

            if (value !== undefined) {
                record[field] = Number(value.toFixed(1));
            }
        }

        table.push(record);
    }

    console.table(table);
}

/**
 * Prints the most useful comparisons and saves full precision only on request.
 * @param {string[]} args Command-line arguments after the script name.
 */
async function main(args) {
    if (args.includes('--help')) {
        console.log(help);

        return;
    }

    const options = settings(args);
    const report = {
        version: 1,
        platform: process.platform,
        arch: process.arch,
        runs: [],
    };

    for (const app of options.apps) {
        const file = downloads.get(app);

        if (file && !fs.existsSync(path.join(project, 'apps', file))) {
            throw Error('Missing apps/' + file + '. See docs/performance.md for optional inputs.');
        }
    }

    if (options.hosts.includes('web')) {
        const index = path.join(options.root, 'index.html');

        assert.ok(fs.existsSync(index), 'Missing offline desktop. Check --web-root.');
    }

    for (const host of options.hosts) {
        await runHost(host, options, report);
    }

    report.summary = summarize(report.runs);

    if (options.out) {
        fs.writeFileSync(options.out, JSON.stringify(report, null, 4) + '\n', { flag: 'wx' });
    }

    console.log('Milliseconds. Runtime includes emulation and can overlap rendering.');
    printTable(report.summary, [
        'n',
        'median',
        'p95',
        'worst',
        'over50ms',
        'runtime',
        'emulation',
        'render',
        'longest',
    ]);

    const gestures = report.summary.filter((row) => row.issued !== undefined);

    if (gestures.length) {
        console.log('Mouse drags. Median times in milliseconds and median event counts.');
        printTable(gestures, [
            'issued',
            'moves',
            'frameWidths',
            'resizes',
            'inputWait',
            'releaseWait',
            'maxGap',
            'release',
            'median',
        ]);
    }

    for (const { host, round, scores } of report.runs) {
        if (scores) {
            console.log(host, 'SysBench run', round);
            console.table(scores);
        }
    }
}

module.exports = {
    distribution,
    linkBenchmarkLibraries,
    settings,
    summarize,
    sysbenchScores,
    validate,
};

if (require.main === module) {
    main(process.argv.slice(2)).catch((error) => {
        console.error(error.message);

        process.exitCode = 1;
    });
}
