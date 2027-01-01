/**
 * @file Validates and compares expanded SysBench 0.9.5d result trees.
 */
'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');

// SysBench 0.9.5d reports 156 rows of 16 PM pels with the default devices.
// Include the blank rows between sections when requesting the complete tree.
const resultHeight = 156 * 16;

const sections = [
    ['Graphics', 'PM Graphics', 8],
    ['CPU integer', 'CPU integer', 4],
    ['CPU float', 'CPU floating point', 3],
    ['Direct Interface to video extensions - DIVE', 'DIVE', 3],
    ['File I/O - Drive C:', 'File I/O', 40],
    ['Memory', 'Memory', 27],
    ['Simultaneous Disk I/O', 'Simultaneous I/O', 2],
    ['Disk I/O disk 39-1:', 'Disk 1', 7],
    ['Disk I/O disk 39-2:', 'Disk 2', 7],
    ['CD-ROM I/O disk 39-1:', 'CD-ROM', 4],
];

/**
 * Reads the stock 0.9.5d result tree from a session with the default devices.
 * Each group must supply all measurements and a numeric total. DISKIT
 * can exit successfully after a failed raw read and report zero throughput.
 * @param {string[]} rows Text runs collected after Expand All.
 * @returns {Map<string, string>} Original decimal scores by group, test and unit.
 * @throws {Error} On a missing, duplicate, malformed or nonfinite score.
 */
function scores(rows) {
    const result = new Map();

    let index = 0;
    let group = '';
    let remaining = 0;

    for (const row of rows) {
        const text = row.trim();

        if (!text || /^[─¯]+$/.test(text)) {
            continue;
        }

        if (!group) {
            const section = sections[index];

            assert.ok(section && text.startsWith(section[0]), 'Unexpected group ' + text);

            [, group, remaining] = section;

            index++;
            continue;
        }

        const match = /^(.+?)\s+:\s+(\d+\.\d+)\s+(.+)$/.exec(text);

        assert.ok(match && Number.isFinite(Number(match[2])), 'Invalid result ' + text);

        const [, label, value, units] = match;
        const name = label.replace(/\s+/g, ' ');
        // The speed multiplier is another view of the value and changes on every run.
        const unit =
            group === 'CD-ROM'
                ? units.replace(/^(Kilobytes\/second) \(~\d+\.\d+X\)$/, '$1')
                : units;
        const key = JSON.stringify([group, name, unit]);

        if (
            group === 'Simultaneous I/O' &&
            (unit === 'Megabytes/second' || unit === 'Simultaneous I/O-marks')
        ) {
            assert.ok(Number(value) > 0, 'Invalid simultaneous disk measurement ' + text);
        }

        assert.equal(result.has(key), false, 'Duplicate result ' + text);
        result.set(key, value);

        if (name === 'Total') {
            assert.equal(remaining, 0, 'Incomplete group ' + group);

            group = '';
        } else {
            remaining--;
        }
    }

    assert.equal(group, '', 'Missing total for ' + group);
    assert.equal(index, sections.length, 'Missing groups');

    return result;
}

/**
 * Escapes text fields such as the DIVE label containing two commas.
 * @param {string} text One CSV column.
 * @returns {string} A quoted field with internal quotes escaped.
 */
function quote(text) {
    return '"' + text.replaceAll('"', '""') + '"';
}

/**
 * Identifies the virtual device model for a pair of runs. Old recordings
 * did not identify the mode, so only compare them with other unmarked runs.
 * @param {boolean|undefined} native Native controller pacing flag.
 * @param {boolean|undefined} offline Browser controller pacing flag.
 * @returns {string} Mode included with each measurement in the CSV.
 */
function mediaMode(native, offline) {
    assert.equal(native, offline, 'Incompatible virtual media pacing modes');

    if (native === undefined) {
        return 'unspecified';
    }

    assert.equal(typeof native, 'boolean', 'Invalid virtual media pacing mode');

    return native ? 'paced' : 'unpaced';
}

/**
 * Compares timing runs by guest label and virtual media setting. A zero native
 * baseline has no defined ratio, so its ratio cell stays empty.
 * @param {{rows: string[], title: string, seconds: number, mediaPacing?: boolean}} native Native result.
 * @param {{rows: string[], title: string, seconds: number, mediaPacing?: boolean}} offline Browser result.
 * @returns {string} A CSV table with one record per original measurement or total.
 */
function compare(native, offline) {
    assert.match(native.title, /^SysBench 0\.9\.5d - Ready$/);
    assert.equal(offline.title, native.title);

    for (const run of [native, offline]) {
        assert.ok(Number.isFinite(run.seconds) && run.seconds > 0, 'Invalid run duration');
    }

    const mode = mediaMode(native.mediaPacing, offline.mediaPacing);
    const baseline = scores(native.rows);
    const browser = scores(offline.rows);
    const lines = ['group,test,unit,native,offline_wasm,offline_percent_of_native,virtual_media'];

    for (const [key, left] of baseline) {
        assert.ok(browser.has(key), 'Missing browser result for ' + key);

        const right = browser.get(key);
        const ratio = Number(left) > 0 ? ((Number(right) * 100) / Number(left)).toFixed(3) : '';
        const fields = JSON.parse(key).map(quote);

        lines.push([...fields, left, right, ratio, mode].join(','));
    }

    return lines.join('\n') + '\n';
}

/**
 * Writes a comparison to a new file after both saved runs pass validation.
 * @param {string[]} args Paths to the native JSON, offline JSON and output CSV.
 */
function main(args) {
    assert.equal(args.length, 3, 'Expected native.json offline.json comparison.csv');

    const [left, right, output] = args;
    const native = JSON.parse(fs.readFileSync(left, 'utf8'));
    const offline = JSON.parse(fs.readFileSync(right, 'utf8'));
    const csv = compare(native, offline);

    fs.writeFileSync(output, csv, { flag: 'wx' });
    console.log('Compared 105 measurements and 10 totals in', output);
}

module.exports = { scores, compare, resultHeight };

if (require.main === module) {
    main(process.argv.slice(2));
}
