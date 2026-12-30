/**
 * @file Exercises the benchmark's validation and reporting without opening a window.
 */
'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');

const {
    distribution,
    linkBenchmarkLibraries,
    settings,
    summarize,
    sysbenchScores,
    validate,
} = require('./benchmark.cjs');

/**
 * Exercises relative lookup from an isolated benchmark process. Removing
 * the temporary link must preserve the checkout and its bundled files.
 * @param {import('node:test').TestContext} context Current test context.
 */
function nativeLibraries(context) {
    const checkout = fs.mkdtempSync(path.join(os.tmpdir(), 'pm benchmark '));
    const directory = path.join(checkout, 'process');
    const bundle = path.join(checkout, 'release', 'lib', 'pm-anywhere');
    const marker = path.join(bundle, 'sample');

    /** Remove only the private test tree. */
    function cleanTestDirectory() {
        fs.rmSync(checkout, { recursive: true, force: true });
    }

    context.after(cleanTestDirectory);
    fs.mkdirSync(directory);

    assert.equal(linkBenchmarkLibraries(checkout, directory), undefined);
    fs.mkdirSync(bundle, { recursive: true });
    fs.writeFileSync(marker, 'local');

    const link = linkBenchmarkLibraries(checkout, directory);

    if (process.platform === 'win32') {
        assert.equal(link, undefined);
    } else {
        assert.equal(link, path.join(directory, 'lib'));
        assert.ok(fs.lstatSync(link).isSymbolicLink());
        assert.equal(fs.readFileSync(path.join(link, 'pm-anywhere', 'sample'), 'utf8'), 'local');
        fs.unlinkSync(link);
    }

    assert.deepEqual(fs.readdirSync(directory), []);
    assert.equal(fs.readFileSync(marker, 'utf8'), 'local');
}

/** Checks that the quick run only needs programs included with the demo. */
function bundledDefaults() {
    const options = settings([]);

    assert.deepEqual(options.apps, ['bitmapViewer', 'fileBrowser', 'editor', 'mixomat']);
    assert.deepEqual(options.hosts, ['web']);
    assert.equal(options.extended, false);
    assert.equal(options.runs, 3);
}

/** Checks the optional guest list and explicit repetition count. */
function extendedWorkload() {
    const options = settings(['--extended', '--host', 'both', '--apps', 'pmview']);

    assert.deepEqual(options.apps, ['pmview', 'sysbench']);
    assert.deepEqual(options.hosts, ['native', 'web']);
    assert.equal(options.runs, 1);
    assert.equal(settings(['--runs=2', '--extended']).runs, 2);
    assert.deepEqual(settings(['--apps', 'sysbench', '--extended']).apps, ['sysbench']);
}

/** Rejects invalid or ambiguous workloads before opening a window. */
function rejectBadSettings() {
    assert.throws(() => settings(['--host=native', '--drag']));
    assert.throws(() => settings(['--apps=mixomat', '--drag']));

    for (const arg of [
        '--host=other',
        '--runs=0',
        '--runs=1.5',
        '--scale=0',
        '--apps=pmview,pmview',
        '--apps=unknown',
        '--out=' + __filename,
    ]) {
        assert.throws(() => settings([arg]));
    }
}

/** Keeps a single missed frame visible beside the median and p95. */
function tailLatency() {
    const times = [75, ...Array(19).fill(10)];

    assert.deepEqual(distribution(times), { n: 20, median: 10, p95: 10, worst: 75 });
    assert.equal(distribution([5, 10]).median, 7.5);
    assert.equal(times[0], 75);

    for (const input of [[], [-1], [NaN], [Infinity]]) {
        assert.throws(() => distribution(input));
    }
}

/** Distinguishes a missing counter on one host from zero on the other. */
function separateHosts() {
    const rows = summarize([
        { host: 'web', app: 'pmview', samples: [{ step: 'resize', ms: 65, emulation: 0 }] },
        { host: 'native', app: 'pmview', samples: [{ step: 'resize', ms: 25 }] },
    ]);

    assert.equal(rows.length, 2);
    assert.equal(rows[0].over50ms, 1);
    assert.equal(rows[0].emulation, 0);
    assert.equal(rows[1].emulation, undefined);
    assert.equal(rows[1].over50ms, 0);
}

/** Requires a full resize path and a verified first action for every guest. */
function completeSweep() {
    const options = { host: 'native', app: 'bitmapViewer' };
    const samples = [
        { step: 'open', ms: 100 },
        { step: 'next', ms: 50 },
        ...Array.from({ length: settings([]).steps }, () => ({ step: 'resize', ms: 10 })),
    ];

    assert.doesNotThrow(() => validate(options, samples));
    assert.throws(() => validate(options, samples.slice(1)));
    assert.throws(() => validate(options, samples.slice(0, -1)));
    assert.throws(() => validate({ ...options, host: 'web' }, samples));
    assert.throws(() => validate(options, [...samples, { step: 'extra', ms: NaN }]));
}

/** Requires an outward and a return drag with complete timings. */
function mouseDirections() {
    const options = { host: 'web', app: 'editor', drag: true };
    const drag = { issued: 415, resizes: 3, maxGap: 50, release: 120 };
    const samples = [
        { step: 'open', ms: 100, visible: 80 },
        { step: 'type', ms: 50 },
        ...Array.from({ length: settings([]).steps }, () => ({ step: 'resize', ms: 10 })),
        { step: 'repeat open', ms: 50, visible: 50 },
        { step: 'repeat type', ms: 20 },
        { ...drag, step: 'drag out', ms: 570 },
        { ...drag, step: 'drag back', ms: 590 },
    ];

    assert.doesNotThrow(() => validate(options, samples));
    assert.throws(() => validate(options, samples.slice(0, -1)));
    assert.throws(() => validate(options, [{ ...samples[0], visible: 101 }, ...samples.slice(1)]));
    assert.throws(() =>
        validate(options, [...samples.slice(0, -1), { ...samples.at(-1), maxGap: 701 }]),
    );
    assert.throws(() =>
        validate(options, [...samples.slice(0, -1), { ...samples.at(-1), resizes: 0 }]),
    );
}

/** Keeps both file dialog visits and both returns to the document in the web sample. */
function pmViewDialogs() {
    const options = { host: 'web', app: 'pmview' };
    const actions = [
        'negative',
        'undo',
        'solarize dialog',
        'solarize',
        'undo solarize',
        'repeat negative',
    ];
    const dialogs = [
        'file dialog',
        'file thumbnails',
        'cancel file dialog',
        'repeat file dialog',
        'repeat file thumbnails',
        'repeat cancel file dialog',
    ];
    const visits = dialogs.map((step) => ({ step, ms: 70 }));
    const samples = [
        { step: 'open', ms: 100, visible: 90 },
        ...actions.map((step) => ({ step, ms: 70 })),
        ...Array.from({ length: settings([]).steps }, () => ({ step: 'resize', ms: 10 })),
        { step: 'repeat open', ms: 80, visible: 75 },
    ];

    assert.doesNotThrow(() => validate(options, [...samples, ...visits]));

    for (const visit of visits) {
        const remaining = visits.filter((row) => row !== visit);

        assert.throws(() => validate(options, [...samples, ...remaining]), /Missing or duplicate/);
        assert.throws(
            () => validate(options, [...samples, ...visits, visit]),
            /Missing or duplicate/,
        );
    }
}

/** Checks SysBench measurement names, units, totals and numeric results. */
function originalScores() {
    const rows = [
        'Dhrystone : 99.000 VAX 11/780 MIPS equivalent',
        'Sieve : --.--- Million Instructions Per Second',
        'Total : --.--- CPU integer-marks',
        'BitBlt S->S copy : 12.500 Million pixels/second',
        'BitBlt M->S copy : 12.500 Million pixels/second',
        'Filled Rectangle : 12.500 Million pixels/second',
        'Pattern Fill : 12.500 Million pixels/second',
        'Vertical Lines : 12.500 Million pixels/second',
        'Horizontal Lines : 12.500 Million pixels/second',
        'Diagonal Lines : 12.500 Million pixels/second',
        'Text Render : 12.500 Million pixels/second',
        'Total : 1.200 PM-Graphics-marks',
        'Video bus bandwidth : 25.000 Megabytes/second',
        'DIVE fun : 12.145 fps normalised to 640x480x256',
        'M->S, DD,   1.00:1    :    3.125   fps normalised to 640x480x256',
        'Total : 4.000 DIVE-marks',
    ];
    const results = sysbenchScores(rows);

    assert.equal(results.length, 14);
    assert.equal(results[0].value, 99);
    assert.equal(results.at(-2).name, 'M->S, DD, 1.00:1');
    assert.throws(() => sysbenchScores(rows.slice(1)), /Missing/);
    assert.throws(() => sysbenchScores(rows.slice(0, -1)), /Missing/);
    assert.throws(() => sysbenchScores([...rows, rows[0]]), /Duplicate/);
    assert.throws(() => sysbenchScores(['Dhrystone : 2.000 units', ...rows.slice(1)]), /unit/);
    assert.throws(
        () => sysbenchScores([rows[0].replace('99.', '0.'), ...rows.slice(1)]),
        /Invalid/,
    );
}

test('share the private Unix library directory with the temporary native host', nativeLibraries);
test('defaults use the four bundled guests and the offline desktop', bundledDefaults);
test('explicit longer runs include SysBench exactly once', extendedWorkload);
test('reject invalid workloads before any launch', rejectBadSettings);
test('report both median latency and a single missed frame', tailLatency);
test('keep hosts separate and distinguish absent timers from zero', separateHosts);
test('reject skipped interactions and incomplete resize sweeps', completeSweep);
test('require both drag directions for a web mouse run', mouseDirections);
test('check both PMView file dialog visits and cancellations', pmViewDialogs);
test('require twelve SysBench subtests and both completed group totals', originalScores);
